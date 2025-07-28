package search

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
)

var ErrNotFound = errors.New("not found")

type SymbolLocation struct {
	Decl     ast.Decl
	Filename string
	Line     int
	Column   int
}

type Usage struct {
	Pkg      build.Package
	Function ast.FuncDecl
}

// FindSymbolDefinition find where the symbol is declared.
//
// Symbols can be declared with an absolute path (`<module>/<package...>.name`). For
// example:
//
// - github.com/iwahbe/gofind/internal/pkg/search.FindSymbolDefinition
//
// Symbols can also be declared just by name:
//
// - FindSymbolDefinition
//
// If a symbol is declared by name, then FindSymbolDefinition will error when it finds
// multiple symbols with the same name.
func FindSymbolDefinition(ctx context.Context, cwd, symbolName string) (*SymbolLocation, error) {
	moduleRoot, modFile, err := findGoMod(ctx, cwd)
	if err != nil {
		return nil, fmt.Errorf("unable to find enclosing go.mod: %w", err)
	}

	var packages []*build.Package

	// This is an absolute name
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
		inModulePath = inModulePath[:i]
		pkg, err := build.Default.ImportDir(filepath.Join(moduleRoot, inModulePath), build.FindOnly)
		if err != nil {
			return nil, fmt.Errorf("could not import expected package at %s", filepath.Join(moduleRoot, inModulePath))
		}
		packages = []*build.Package{pkg}
	} else {
		// It must be just a symbol, so find all packages in the module
		err := filepath.Walk(moduleRoot, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if !info.IsDir() || strings.HasPrefix(info.Name(), ".") {
				return nil
			}

			// Check if this directory contains Go files
			entries, err := os.ReadDir(path)
			if err != nil {
				return nil // Skip directories we can't read
			}

			hasGoFiles := false
			for _, entry := range entries {
				if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
					hasGoFiles = true
					break
				}
			}

			if hasGoFiles {
				pkg, err := build.Default.ImportDir(path, 0)
				if err == nil {
					packages = append(packages, pkg)
				}
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("failed to walk module directory: %w", err)
		}
	}

	var foundLocation *SymbolLocation
	for _, p := range packages {
		location, err := findSymbolInPackage(ctx, p, symbolName)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("error searching package %s: %w", p.ImportPath, err)
		}
		if foundLocation != nil {
			return nil, errors.New("found multiple decls that match that symbol")
		}
		foundLocation = location
	}
	if foundLocation == nil {
		return nil, ErrNotFound
	}

	return foundLocation, nil
}

func findSymbolInPackage(_ context.Context, pkg *build.Package, symbolName string) (*SymbolLocation, error) {
	fset := token.NewFileSet()

	for _, filename := range pkg.GoFiles {
		fullPath := filepath.Join(pkg.Dir, filename)
		src, err := parser.ParseFile(fset, fullPath, nil, 0)
		if err != nil {
			return nil, fmt.Errorf("unable to parse %s: %w", fullPath, err)
		}

		for _, decl := range src.Decls {
			var name string
			var pos token.Pos
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Name != nil {
					name = d.Name.Name
					pos = d.Name.Pos()
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						if s.Name != nil {
							name = s.Name.Name
							pos = s.Name.Pos()
						}
					case *ast.ValueSpec:
						for _, ident := range s.Names {
							if ident != nil && ident.Name == symbolName {
								position := fset.Position(ident.Pos())
								return &SymbolLocation{
									Decl:     decl,
									Filename: position.Filename,
									Line:     position.Line,
									Column:   position.Column,
								}, nil
							}
						}
					}
				}
			}

			if name == symbolName {
				position := fset.Position(pos)
				return &SymbolLocation{
					Decl:     decl,
					Filename: position.Filename,
					Line:     position.Line,
					Column:   position.Column,
				}, nil
			}
		}
	}

	return nil, ErrNotFound
}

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

func SearchForSymbol(ctx context.Context, moduleRoot string, includeTestFiles bool) ([]Usage, error) {
	panic("TODO")
}
