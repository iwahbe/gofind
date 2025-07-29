package search

import (
	"context"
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

// PackageCache provides shared caching for package parsing and module information
// to avoid duplicate work when using both FindSymbolDefinitions and FindSymbolUsage.
// Note: The new analysis-based implementation in usage.go doesn't rely heavily on this cache,
// but it's maintained for compatibility and for the definitions functionality.
type PackageCache struct {
	moduleRoot       string
	modFile          *modfile.File
	includeTestFiles bool

	// Caching for performance
	packageCache  map[string]*ast.Package
	buildPackages map[string]*build.Package
	importGraph   map[string][]string
	fset          *token.FileSet
}

// NewPackageCache creates a new PackageCache for the given module root.
func NewPackageCache(ctx context.Context, cwd string, includeTestFiles bool) (*PackageCache, error) {
	moduleRoot, modFile, err := findGoMod(ctx, cwd)
	if err != nil {
		return nil, fmt.Errorf("unable to find enclosing go.mod: %w", err)
	}

	return &PackageCache{
		moduleRoot:       moduleRoot,
		modFile:          modFile,
		includeTestFiles: includeTestFiles,
		packageCache:     make(map[string]*ast.Package),
		buildPackages:    make(map[string]*build.Package),
		importGraph:      make(map[string][]string),
		fset:             token.NewFileSet(),
	}, nil
}

// GetModuleInfo returns the module root and parsed mod file.
func (c *PackageCache) getModuleInfo() (string, *modfile.File) {
	return c.moduleRoot, c.modFile
}

// parsePackage parses a package at the given relative path within the module,
// using the cache to avoid duplicate parsing.
func (c *PackageCache) parsePackage(packagePath string) (*ast.Package, error) {
	if pkg, exists := c.packageCache[packagePath]; exists {
		return pkg, nil
	}

	fullPath := filepath.Join(c.moduleRoot, packagePath)

	// Custom file filter to handle test files
	filter := func(info os.FileInfo) bool {
		if !strings.HasSuffix(info.Name(), ".go") {
			return false
		}
		if !c.includeTestFiles && strings.HasSuffix(info.Name(), "_test.go") {
			return false
		}
		return true
	}

	pkgs, err := parser.ParseDir(c.fset, fullPath, filter, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("failed to parse package at %s: %w", fullPath, err)
	}

	// Find the main package (not _test package)
	for name, pkg := range pkgs {
		if !strings.HasSuffix(name, "_test") {
			c.packageCache[packagePath] = pkg
			return pkg, nil
		}
	}

	return nil, fmt.Errorf("no suitable package found at %s", fullPath)
}

// getBuildPackage returns build.Package information for the given path,
// using the cache to avoid duplicate imports.
func (c *PackageCache) getBuildPackage(path string) (*build.Package, error) {
	if pkg, exists := c.buildPackages[path]; exists {
		return pkg, nil
	}

	pkg, err := build.Default.ImportDir(path, build.ImportComment)
	if err != nil {
		return nil, err
	}

	c.buildPackages[path] = pkg
	return pkg, nil
}

// findAllPackages discovers all packages in the module, using the cache
// to avoid duplicate directory walking.
func (c *PackageCache) findAllPackages() ([]*build.Package, error) {
	// If we already have some build packages cached, we might have done the walk
	// For simplicity, we'll do a full walk each time, but cache individual packages
	var packages []*build.Package

	err := filepath.Walk(c.moduleRoot, func(path string, info os.FileInfo, err error) error {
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
			pkg, err := c.getBuildPackage(path)
			if err == nil {
				packages = append(packages, pkg)
			}
		}
		return nil
	})

	return packages, err
}

// buildImportGraph builds the import graph for cross-package reference finding.
func (c *PackageCache) buildImportGraph() error {
	if len(c.importGraph) > 0 {
		return nil
	}

	return filepath.Walk(c.moduleRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil || !info.IsDir() || strings.HasPrefix(info.Name(), ".") {
			return err
		}

		pkg, err := c.getBuildPackage(path)
		if err != nil {
			return nil
		}

		rel, err := filepath.Rel(c.moduleRoot, path)
		if err != nil {
			return nil
		}

		for _, imp := range pkg.Imports {
			if strings.HasPrefix(imp, c.modFile.Module.Mod.Path) {
				importRel, _ := strings.CutPrefix(imp, c.modFile.Module.Mod.Path+"/")
				c.importGraph[importRel] = append(c.importGraph[importRel], rel)
			}
		}

		return nil
	})
}

// getImportingPackages returns the packages that import the given package path.
func (c *PackageCache) getImportingPackages(packagePath string) ([]string, error) {
	if err := c.buildImportGraph(); err != nil {
		return nil, err
	}

	importingPkgs, exists := c.importGraph[packagePath]
	if !exists {
		return nil, nil
	}

	return importingPkgs, nil
}

// getPackagePathFromFilename extracts the package path from a filename relative to module root.
func (c *PackageCache) getPackagePathFromFilename(filename string) string {
	rel, err := filepath.Rel(c.moduleRoot, filename)
	if err != nil {
		return filepath.Dir(filename)
	}
	return filepath.Dir(rel)
}
