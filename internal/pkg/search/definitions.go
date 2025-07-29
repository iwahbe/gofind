package search

import (
	"context"
)

func FindSymbolDefinitions(ctx context.Context, wd, symbolName string, includeTestFiles bool) ([]*SymbolLocation, error) {
	return runAnalysis(ctx, wd, symbolName, includeTestFiles)
}
