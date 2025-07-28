package search

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
)

var ErrNotFound = errors.New("not found")

type SymbolLocation struct {
	Decl       ast.Decl
	Filename   string
	Line       int
	Column     int
	SymbolName string
}

// FindSymbolDefinitions find where the symbol is declared.
//
// Symbols can be declared with an absolute path (`<module>/<package...>.name`). For
// example:
//
// - github.com/iwahbe/gofind/internal/pkg/search.FindSymbolDefinitions
//
// Symbols can also be declared just by name:
//
// - FindSymbolDefinitions
//
// If a symbol is declared by name, then FindSymbolDefinitions will error when it finds
// multiple symbols with the same name.
func FindSymbolDefinitions(ctx context.Context, symbolName string, cache *PackageCache) ([]*SymbolLocation, error) {
	moduleRoot, modFile := cache.getModuleInfo()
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
		pkg, err := cache.getBuildPackage(filepath.Join(moduleRoot, inModulePath))
		if err != nil {
			return nil, fmt.Errorf("could not import expected package at %s", filepath.Join(moduleRoot, inModulePath))
		}
		packages = []*build.Package{pkg}
	} else {
		// It must be just a symbol, so find all packages in the module
		var err error
		packages, err = cache.findAllPackages()
		if err != nil {
			return nil, fmt.Errorf("failed to find packages in module: %w", err)
		}
	}

	var symbols []*SymbolLocation
	for _, p := range packages {
		location, err := findSymbolInPackage(ctx, cache, p, symbolName)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("error searching package %s: %w", p.ImportPath, err)
		}
		symbols = append(symbols, location)
	}

	return symbols, nil
}

func findSymbolInPackage(_ context.Context, cache *PackageCache, pkg *build.Package, symbolName string) (*SymbolLocation, error) {
	moduleRoot, _ := cache.getModuleInfo()
	rel, err := filepath.Rel(moduleRoot, pkg.Dir)
	if err != nil {
		return nil, fmt.Errorf("unable to get relative path for package %s: %w", pkg.ImportPath, err)
	}

	astPkg, err := cache.parsePackage(rel)
	if err != nil {
		return nil, fmt.Errorf("unable to parse package %s: %w", pkg.ImportPath, err)
	}

	fset := cache.fset

	for _, file := range astPkg.Files {
		for _, decl := range file.Decls {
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
									Decl:       decl,
									Filename:   position.Filename,
									Line:       position.Line,
									Column:     position.Column,
									SymbolName: symbolName,
								}, nil
							}
						}
					}
				}
			}

			if name == symbolName {
				position := fset.Position(pos)
				return &SymbolLocation{
					Decl:       decl,
					Filename:   position.Filename,
					Line:       position.Line,
					Column:     position.Column,
					SymbolName: symbolName,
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
