package search

import (
	"context"
	"fmt"
	"go/ast"
	"strings"
)

type SymbolChain struct {
	Chain []*SymbolLocation
}

type usageAnalyzer struct {
	cache *PackageCache

	// Work queue and tracking
	workQueue        []*SymbolLocation
	processedSymbols map[string]bool
	markedFunctions  []*SymbolLocation
}

type chainAnalyzer struct {
	*usageAnalyzer
	// Track call chains - each symbol can have multiple chains leading to it
	symbolToChains map[string][][]*SymbolLocation
	chains         []*SymbolChain
}

// FindSymbolUsage finds the set of functions that refer to symbol, either directly or indirectly.
func FindSymbolUsage(ctx context.Context, symbol *SymbolLocation, cache *PackageCache) ([]*SymbolLocation, error) {
	analyzer := &usageAnalyzer{
		cache:            cache,
		processedSymbols: make(map[string]bool),
	}

	// Initialize with target symbol
	analyzer.workQueue = append(analyzer.workQueue, symbol)

	// Process queue until empty
	for len(analyzer.workQueue) > 0 {
		current := analyzer.workQueue[0]
		analyzer.workQueue = analyzer.workQueue[1:]

		symbolKey := analyzer.getSymbolKey(current)
		if analyzer.processedSymbols[symbolKey] {
			continue
		}
		analyzer.processedSymbols[symbolKey] = true

		// Find direct references in same package
		if err := analyzer.findDirectReferences(ctx, current); err != nil {
			return nil, err
		}

		// Find references in importing packages
		if err := analyzer.findCrossPackageReferences(ctx, current); err != nil {
			return nil, err
		}
	}

	return analyzer.markedFunctions, nil
}

// FindSymbolUsageWithChain finds the set of functions that refer to symbol and returns their call chains.
func FindSymbolUsageWithChain(ctx context.Context, symbol *SymbolLocation, cache *PackageCache) ([]*SymbolChain, error) {
	baseAnalyzer := &usageAnalyzer{
		cache:            cache,
		processedSymbols: make(map[string]bool),
	}

	analyzer := &chainAnalyzer{
		usageAnalyzer:  baseAnalyzer,
		symbolToChains: make(map[string][][]*SymbolLocation),
		chains:         []*SymbolChain{},
	}

	// Initialize with target symbol - this is the start of all chains
	targetKey := analyzer.getSymbolKey(symbol)
	analyzer.symbolToChains[targetKey] = [][]*SymbolLocation{{symbol}}
	analyzer.workQueue = append(analyzer.workQueue, symbol)

	// Process queue until empty
	for len(analyzer.workQueue) > 0 {
		current := analyzer.workQueue[0]
		analyzer.workQueue = analyzer.workQueue[1:]

		symbolKey := analyzer.getSymbolKey(current)
		if analyzer.processedSymbols[symbolKey] {
			continue
		}
		analyzer.processedSymbols[symbolKey] = true

		// Find direct references in same package
		if err := analyzer.findDirectReferencesWithChain(ctx, current); err != nil {
			return nil, err
		}

		// Find references in importing packages
		if err := analyzer.findCrossPackageReferencesWithChain(ctx, current); err != nil {
			return nil, err
		}
	}

	// Convert all chains to final result format
	for _, chains := range analyzer.symbolToChains {
		for _, chain := range chains {
			// Only include chains that are longer than 1 (i.e., have actual usage)
			if len(chain) > 1 {
				analyzer.chains = append(analyzer.chains, &SymbolChain{Chain: chain})
			}
		}
	}

	return analyzer.chains, nil
}

func (a *usageAnalyzer) getSymbolKey(symbol *SymbolLocation) string {
	packagePath := a.cache.getPackagePathFromFilename(symbol.Filename)
	symbolName := a.getSymbolName(symbol)
	return fmt.Sprintf("%s:%s", packagePath, symbolName)
}

func (a *usageAnalyzer) getSymbolName(symbol *SymbolLocation) string {
	switch decl := symbol.Decl.(type) {
	case *ast.FuncDecl:
		if decl.Name != nil {
			return decl.Name.Name
		}
	case *ast.GenDecl:
		for _, spec := range decl.Specs {
			switch s := spec.(type) {
			case *ast.TypeSpec:
				if s.Name != nil {
					return s.Name.Name
				}
			case *ast.ValueSpec:
				for _, name := range s.Names {
					if name != nil {
						return name.Name
					}
				}
			}
		}
	}
	return "unknown"
}

func (a *usageAnalyzer) buildImportGraph() error {
	return a.cache.buildImportGraph()
}

func (a *usageAnalyzer) findDirectReferences(ctx context.Context, symbol *SymbolLocation) error {
	packagePath := a.cache.getPackagePathFromFilename(symbol.Filename)
	pkg, err := a.cache.parsePackage(packagePath)
	if err != nil {
		return err
	}

	symbolName := a.getSymbolName(symbol)

	for _, file := range pkg.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			if fn, ok := n.(*ast.FuncDecl); ok {
				if a.functionReferencesSymbol(fn, symbolName, packagePath) {
					location := a.createSymbolLocation(fn, file)
					if location != nil && !a.isDuplicate(location) {
						a.markedFunctions = append(a.markedFunctions, location)
						a.workQueue = append(a.workQueue, location)
					}
				}
			}
			return true
		})
	}

	return nil
}

func (a *usageAnalyzer) functionReferencesSymbol(fn *ast.FuncDecl, symbolName, packagePath string) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.CallExpr:
			if a.isCallToSymbol(node, symbolName) {
				found = true
				return false
			}
		case *ast.Ident:
			if node.Name == symbolName {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func (a *usageAnalyzer) isCallToSymbol(call *ast.CallExpr, symbolName string) bool {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return fun.Name == symbolName
	case *ast.SelectorExpr:
		return fun.Sel.Name == symbolName
	}
	return false
}

func (a *usageAnalyzer) createSymbolLocation(fn *ast.FuncDecl, file *ast.File) *SymbolLocation {
	if fn.Name == nil {
		return nil
	}

	pos := a.cache.fset.Position(fn.Name.Pos())
	return &SymbolLocation{
		Decl:       fn,
		Filename:   pos.Filename,
		Line:       pos.Line,
		Column:     pos.Column,
		SymbolName: fn.Name.Name,
	}
}

func (a *usageAnalyzer) isDuplicate(location *SymbolLocation) bool {
	key := a.getSymbolKey(location)
	if a.processedSymbols[key] {
		return true
	}

	// Also check if it's already in the marked functions list
	for _, existing := range a.markedFunctions {
		if a.getSymbolKey(existing) == key {
			return true
		}
	}

	return false
}

func (a *usageAnalyzer) findCrossPackageReferences(ctx context.Context, symbol *SymbolLocation) error {
	if err := a.buildImportGraph(); err != nil {
		return err
	}

	symbolPkgPath := a.cache.getPackagePathFromFilename(symbol.Filename)
	symbolName := a.getSymbolName(symbol)

	importingPkgs, err := a.cache.getImportingPackages(symbolPkgPath)
	if err != nil {
		return err
	}
	if len(importingPkgs) == 0 {
		return nil
	}

	for _, importingPkg := range importingPkgs {
		pkg, err := a.cache.parsePackage(importingPkg)
		if err != nil {
			continue
		}

		for _, file := range pkg.Files {
			ast.Inspect(file, func(n ast.Node) bool {
				if fn, ok := n.(*ast.FuncDecl); ok {
					if a.functionUsesImportedSymbol(fn, symbolName, symbolPkgPath, file) {
						location := a.createSymbolLocation(fn, file)
						if location != nil && !a.isDuplicate(location) {
							a.markedFunctions = append(a.markedFunctions, location)
							a.workQueue = append(a.workQueue, location)
						}
					}
				}
				return true
			})
		}
	}

	return nil
}

func (a *usageAnalyzer) functionUsesImportedSymbol(fn *ast.FuncDecl, symbolName, symbolPkgPath string, file *ast.File) bool {
	packageAlias := a.getPackageAlias(symbolPkgPath, file)
	if packageAlias == "" {
		return false
	}

	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.CallExpr:
			if sel, ok := node.Fun.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok {
					if id.Name == packageAlias && sel.Sel.Name == symbolName {
						found = true
						return false
					}
				}
			}
		case *ast.SelectorExpr:
			if id, ok := node.X.(*ast.Ident); ok {
				if id.Name == packageAlias && node.Sel.Name == symbolName {
					found = true
					return false
				}
			}
		}
		return true
	})
	return found
}

func (a *usageAnalyzer) getPackageAlias(targetPkgPath string, file *ast.File) string {
	for _, imp := range file.Imports {
		importPath := strings.Trim(imp.Path.Value, `"`)

		if strings.HasSuffix(importPath, targetPkgPath) {
			if imp.Name != nil {
				return imp.Name.Name
			}
			parts := strings.Split(targetPkgPath, "/")
			if len(parts) > 0 {
				return parts[len(parts)-1]
			}
		}
	}
	return ""
}

func (a *chainAnalyzer) findDirectReferencesWithChain(ctx context.Context, symbol *SymbolLocation) error {
	packagePath := a.cache.getPackagePathFromFilename(symbol.Filename)
	pkg, err := a.cache.parsePackage(packagePath)
	if err != nil {
		return err
	}

	symbolName := a.getSymbolName(symbol)
	symbolKey := a.getSymbolKey(symbol)
	currentChains := a.symbolToChains[symbolKey]

	for _, file := range pkg.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			if fn, ok := n.(*ast.FuncDecl); ok {
				if a.functionReferencesSymbol(fn, symbolName, packagePath) {
					location := a.createSymbolLocation(fn, file)
					if location != nil && !a.isDuplicate(location) {
						locationKey := a.getSymbolKey(location)

						// Create chains for this new symbol
						for _, chain := range currentChains {
							newChain := make([]*SymbolLocation, len(chain)+1)
							copy(newChain, chain)
							newChain[len(chain)] = location
							a.symbolToChains[locationKey] = append(a.symbolToChains[locationKey], newChain)
						}

						a.markedFunctions = append(a.markedFunctions, location)
						a.workQueue = append(a.workQueue, location)
					}
				}
			}
			return true
		})
	}

	return nil
}

func (a *chainAnalyzer) findCrossPackageReferencesWithChain(ctx context.Context, symbol *SymbolLocation) error {
	if err := a.buildImportGraph(); err != nil {
		return err
	}

	symbolPkgPath := a.cache.getPackagePathFromFilename(symbol.Filename)
	symbolName := a.getSymbolName(symbol)
	symbolKey := a.getSymbolKey(symbol)
	currentChains := a.symbolToChains[symbolKey]

	importingPkgs, err := a.cache.getImportingPackages(symbolPkgPath)
	if err != nil {
		return err
	}
	if len(importingPkgs) == 0 {
		return nil
	}

	for _, importingPkg := range importingPkgs {
		pkg, err := a.cache.parsePackage(importingPkg)
		if err != nil {
			continue
		}

		for _, file := range pkg.Files {
			ast.Inspect(file, func(n ast.Node) bool {
				if fn, ok := n.(*ast.FuncDecl); ok {
					if a.functionUsesImportedSymbol(fn, symbolName, symbolPkgPath, file) {
						location := a.createSymbolLocation(fn, file)
						if location != nil && !a.isDuplicate(location) {
							locationKey := a.getSymbolKey(location)

							// Create chains for this new symbol
							for _, chain := range currentChains {
								newChain := make([]*SymbolLocation, len(chain)+1)
								copy(newChain, chain)
								newChain[len(chain)] = location
								a.symbolToChains[locationKey] = append(a.symbolToChains[locationKey], newChain)
							}

							a.markedFunctions = append(a.markedFunctions, location)
							a.workQueue = append(a.workQueue, location)
						}
					}
				}
				return true
			})
		}
	}

	return nil
}
