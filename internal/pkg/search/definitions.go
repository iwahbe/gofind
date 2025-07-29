package search

import (
	"context"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"iter"
	"reflect"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

func FindSymbolDefinitions(ctx context.Context, wd, symbolName string, includeTestFiles bool, buildFlags []string) ([]*SymbolLocation, error) {
	return runAnalysis(ctx, wd, includeTestFiles, buildFlags, func(modFile *modfile.File) ([]*analysis.Analyzer, error) {
		find, err := findDefinitions(symbolName, modFile)
		if err != nil {
			return nil, err
		}
		return []*analysis.Analyzer{find}, nil

	})
}

type definitions struct {
	local []types.Object
	all   map[types.Object]struct{}
}

func (d definitions) GetResults() iter.Seq2[token.Pos, string] {
	return func(yield func(token.Pos, string) bool) {
		for _, obj := range d.local {
			if !yield(obj.Pos(), obj.Name()) {
				break
			}
		}
	}
}

func findDefinitions(symbolName string, modFile *modfile.File) (*analysis.Analyzer, error) {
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
		pkgPath = modFile.Module.Mod.Path + inModulePath[:i]
	}

	markObject := func(pass *analysis.Pass, name *ast.Ident) {
		obj := pass.TypesInfo.ObjectOf(name)
		if (pkgPath == "" || pass.Pkg.Path() == pkgPath) && name.Name == symbolName {
			pass.ExportObjectFact(obj, &isDefinition{})
		}
	}

	return &analysis.Analyzer{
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

			result := definitions{all: map[types.Object]struct{}{}}
			for _, fact := range pass.AllObjectFacts() {
				if fact.Object.Pkg() == pass.Pkg {
					result.local = append(result.local, fact.Object)
				}
				_ = fact.Fact.(*isDefinition)
				result.all[fact.Object] = struct{}{}
			}

			return result, nil
		},
		Requires:   []*analysis.Analyzer{inspect.Analyzer},
		ResultType: reflect.TypeFor[definitions](),
		FactTypes:  []analysis.Fact{new(isDefinition)},
	}, nil
}

type isDefinition struct{}

func (*isDefinition) AFact() {}
