package search

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/checker"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/packages"
)

var ErrNotFound = errors.New("not found")

type SymbolLocation struct {
	Filename   string
	Line       int
	Column     int
	SymbolName string
}

func runAnalysis(ctx context.Context, wd, symbolName string, includeTestFiles bool) ([]*SymbolLocation, error) {

	modRoot, modFile, err := findGoMod(ctx, wd)
	if err != nil {
		return nil, err
	}

	// Load packages with appropriate configuration
	cfg := &packages.Config{
		Context: ctx,
		Mode:    packages.LoadAllSyntax,
		Tests:   includeTestFiles,
		Dir:     modRoot,
	}

	// Load all packages in the module using a pattern relative to the module root
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		return nil, fmt.Errorf("failed to load packages: %w", err)
	}

	var pkgPath string
	if strings.ContainsRune(symbolName, '/') {
		inModulePath, ok := strings.CutPrefix(symbolName, modFile.Module.Mod.Path)
		if !ok {
			return nil, fmt.Errorf("symbol %q not in module %q", symbolName, modFile.Module.Mod.Path)
		}
		i := strings.LastIndexByte(inModulePath, '.')
		if i < 0 {
			return nil, fmt.Errorf("expected %s%s.<symbolName>: could not find symbol name", modFile.Module.Mod.Path, inModulePath)
		}
		symbolName = inModulePath[i+1:]
		pkgPath = inModulePath[:i]

	}

	markObject := func(pass *analysis.Pass, name *ast.Ident) {
		obj := pass.TypesInfo.ObjectOf(name)
		if (pkgPath == "" || pass.Pkg.Path() == pkgPath) && name.Name == symbolName {
			pass.ExportObjectFact(obj, &isDefinition{})
		}
	}

	definitions := &analysis.Analyzer{
		Name: "definitions",
		Doc:  "Finding symbols in Go modules",
		Run: func(pass *analysis.Pass) (any, error) {
			inspect := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
			inspect.Preorder([]ast.Node{&ast.FuncDecl{}, &ast.GenDecl{}}, func(n ast.Node) {
				switch n := n.(type) {
				case *ast.FuncDecl:
					markObject(pass, n.Name)
				case *ast.GenDecl:
					for _, spec := range n.Specs {
						switch spec := spec.(type) {
						case *ast.TypeSpec:
							markObject(pass, spec.Name)
						case *ast.ValueSpec:
							for _, name := range spec.Names {
								markObject(pass, name)
							}
						case *ast.ImportSpec:
							// Do nothing
						}
					}
				}
			})
			return nil, nil
		},
		Requires:  []*analysis.Analyzer{inspect.Analyzer},
		FactTypes: []analysis.Fact{new(isDefinition)},
	}

	graph, err := checker.Analyze([]*analysis.Analyzer{definitions}, pkgs, &checker.Options{
		Sequential:  false,
		SanityCheck: true,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to run analysis: %w", err)
	}

	found := []*SymbolLocation{}
	for act := range graph.All() {
		facts := act.AllObjectFacts()
		for _, fact := range facts {
			switch fact.Fact.(type) {
			case *isDefinition:
				pos := fact.Object.Pos()
				file := act.Package.Fset.File(pos)
				line := file.Line(pos)
				found = append(found, &SymbolLocation{
					Filename:   file.Name(),
					Line:       line,
					Column:     file.Offset(pos) - file.Offset(file.LineStart(line)) + 1,
					SymbolName: symbolName,
				})
			default:
				panic("Unexpected fact")
			}
		}
	}
	return found, nil
}

type isDefinition struct{}

func (*isDefinition) AFact() {}

func findGoMod(_ context.Context, dir string) (moduleRoot string, file *modfile.File, _ error) {
	currentDir := dir
	for {
		modPath := filepath.Join(currentDir, "go.mod")
		if _, err := os.Stat(modPath); errors.Is(err, os.ErrNotExist) {
			parent := filepath.Dir(currentDir)
			if parent == currentDir {
				return "", nil, fmt.Errorf("no go.mod found in %s or any parent directory", dir)
			}
			currentDir = parent
			continue
		} else if err != nil {
			return "", nil, fmt.Errorf("failed to stat go.mod at %s: %w", modPath, err)
		}

		data, err := os.ReadFile(modPath)
		if err != nil {
			return "", nil, fmt.Errorf("failed to read go.mod at %s: %w", modPath, err)
		}

		parsedFile, err := modfile.Parse(modPath, data, nil)
		if err != nil {
			return "", nil, fmt.Errorf("failed to parse go.mod at %s: %w", modPath, err)
		}

		return currentDir, parsedFile, nil
	}
}
