package search

import (
	"context"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"iter"
	"reflect"

	"golang.org/x/mod/modfile"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

func FindSymbolUsage(ctx context.Context, wd, symbolName string, includeTestFiles bool, buildTags []string) ([]*SymbolLocation, error) {
	return runAnalysis(ctx, wd, includeTestFiles, buildTags, func(modFile *modfile.File) ([]*analysis.Analyzer, error) {
		definition, err := findDefinitions(symbolName, modFile)
		if err != nil {
			return nil, err
		}
		return []*analysis.Analyzer{findUsage(definition)}, nil
	})
}

func findUsage(definition *analysis.Analyzer) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name: "usage",
		Doc:  "Finding symbol usage in Go modules",
		Run: func(pass *analysis.Pass) (any, error) {
			inspect := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
			definitions := pass.ResultOf[definition].(definitions)

			witnessed := map[types.Object]struct{}{}
			processed := map[types.Object]struct{}{}

			mustRepeat := true
			for mustRepeat {
				mustRepeat = false
				for n := range inspect.PreorderSeq(new(ast.FuncDecl)) {
					f := n.(*ast.FuncDecl)
					if f.Body == nil {
						continue
					}

					fObj := pass.TypesInfo.Defs[f.Name]

					// We have found some mutual recursion, so we need
					// to repeat the analysis to make sure we didn't
					// miss any functions.
					_, alreadyWitnessed := witnessed[fObj]
					_, alreadyProcessed := processed[fObj]
					if alreadyWitnessed && !alreadyProcessed {
						mustRepeat = true
					}

					for n := range ast.Preorder(f.Body) {
						switch n := n.(type) {
						case *ast.Ident:
							obj := pass.TypesInfo.Uses[n]
							if obj == nil {
								continue
							}

							witnessed[obj] = struct{}{}

							markFunction := func(fact analysis.Fact) {
								if !pass.ImportObjectFact(fObj, fact) {
									mustRepeat = true
									pass.ExportObjectFact(fObj, fact)
								}
							}

							if _, ok := definitions.all[obj]; ok {
								markFunction(new(directlyUsed))
								break // This is the strongest statement we can make, so we can be done with this function.
							} else if pass.ImportObjectFact(obj, new(directlyUsed)) {
								markFunction(new(transitivlyUsed))
							} else if pass.ImportObjectFact(obj, new(transitivlyUsed)) {
								markFunction(new(transitivlyUsed))
							}
						}
					}
					// Mark this struct as having been seen
					processed[fObj] = struct{}{}
				}
			}

			var usage usage
			for _, fact := range pass.AllObjectFacts() {
				// Only mark as the result from this package what was added in this pkg.
				if fact.Object.Pkg() != pass.Pkg {
					continue
				}
				switch fact.Fact.(type) {
				case *directlyUsed:
					usage.tags = append(usage.tags, fact.Object)
				case *transitivlyUsed:
					usage.tags = append(usage.tags, fact.Object)
				default:
					panic(fmt.Sprintf("Unknown fact type %T: %[1]v", fact.Fact))
				}
			}

			return usage, nil
		},
		Requires:   []*analysis.Analyzer{inspect.Analyzer, definition},
		FactTypes:  []analysis.Fact{new(directlyUsed), new(transitivlyUsed)},
		ResultType: reflect.TypeFor[usage](),
	}
}

type usage struct{ tags []types.Object }

func (d usage) GetResults() iter.Seq2[token.Pos, string] {
	return func(yield func(token.Pos, string) bool) {
		for _, obj := range d.tags {
			if !yield(obj.Pos(), obj.Name()) {
				break
			}
		}
	}
}

type directlyUsed struct{}

func (*directlyUsed) AFact() {}

type transitivlyUsed struct{}

func (*transitivlyUsed) AFact() {}
