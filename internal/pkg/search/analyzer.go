package search

import (
	"context"
	"errors"
	"fmt"
	"go/token"
	"iter"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/checker"
	"golang.org/x/tools/go/packages"
)

var ErrNotFound = errors.New("not found")

type SymbolLocation struct {
	Filename   string
	Line       int
	Column     int
	SymbolName string
}

func runAnalysis(ctx context.Context, wd string, includeTestFiles bool, buildTags []string, a func(modFile *modfile.File) ([]*analysis.Analyzer, error)) ([]*SymbolLocation, error) {
	modRoot, modFile, err := findGoMod(ctx, wd)
	if err != nil {
		return nil, err
	}

	var buildFlags []string
	if len(buildTags) > 0 {
		buildFlags = append([]string{"-tags"}, strings.Join(buildTags, ","))
	}

	// Load packages with appropriate configuration
	cfg := &packages.Config{
		Context:    ctx,
		Mode:       packages.LoadAllSyntax,
		Tests:      includeTestFiles,
		Dir:        modRoot,
		BuildFlags: buildFlags,
	}

	// Load all packages in the module using a pattern relative to the module root
	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		return nil, fmt.Errorf("failed to load packages: %w", err)
	}

	analysers, err := a(modFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load analyzers: %w", err)
	}

	graph, err := checker.Analyze(analysers, pkgs, &checker.Options{
		Sequential:  false,
		SanityCheck: true,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to run analysis: %w", err)
	}

	found := []*SymbolLocation{}
	for act := range graph.All() {
		if act.Result == nil {
			continue
		}
		facts := act.Result.(result)
		for pos, name := range facts.GetResults() {
			file := act.Package.Fset.File(pos)
			line := file.Line(pos)
			found = append(found, &SymbolLocation{
				Filename:   file.Name(),
				Line:       line,
				Column:     file.Offset(pos) - file.Offset(file.LineStart(line)) + 1,
				SymbolName: name,
			})
		}
	}
	return found, nil
}

type result interface {
	GetResults() iter.Seq2[token.Pos, string]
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
