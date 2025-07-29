package cmd

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/iwahbe/gofind/internal/pkg/search"
	"github.com/spf13/cobra"
)

func GoFind() *cobra.Command {
	root := &cobra.Command{
		Use:   "gofind",
		Short: "Find Go symbols in your src code",
		Long: `gofind finds go symbols in your source code for you.

It expects that your source code is a valid Go module.`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	root.AddCommand(
		definition(),
		usage(),
	)
	return root
}

func definition() *cobra.Command {
	definitionCmd := &cobra.Command{
		Use:   "definition <symbol>",
		Short: "Find the definition of a symbol",
		Long: `Find the definition of a symbol in the current module.

<symbol> can be either an unqualified name, such as "MyFunc" or a fully qualified name,
such as "github.com/example/myrepo/pkg/myproject.MyFunc".`,
		Args: cobra.ExactArgs(1),
	}
	definitionCmd.RunE = func(cmd *cobra.Command, args []string) error {
		symbolName := args[0]
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}

		locations, err := search.FindSymbolDefinitions(cmd.Context(), cwd, symbolName, false)
		if err != nil {
			return err
		}
		writeSymbolLocation(cmd.OutOrStdout(), locations)

		if len(locations) == 0 {
			return errors.New("")
		}
		return nil
	}
	return definitionCmd
}

func usage() *cobra.Command {
	usageCmd := &cobra.Command{
		Use:   "usage <symbol>",
		Short: "Find transitive usages of a symbol",
		Long: `Find transitive usages of a symbol in the current module.

<symbol> can be either an unqualified name, such as "MyFunc" or a fully qualified name,
such as "github.com/example/myrepo/pkg/myproject.MyFunc".`,
		Args: cobra.ExactArgs(1),
	}
	includeTests := usageCmd.Flags().Bool("include-tests", false, "Include test files in usage search")
	explain := usageCmd.Flags().Bool("explain", false, "Show call chain explaining how each usage is reached")
	usageCmd.RunE = func(cmd *cobra.Command, args []string) error {
		symbolName := args[0]
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}

		locations, err := search.FindSymbolUsage(cmd.Context(), cwd, symbolName, *includeTests)
		if err != nil {
			return err
		}
		writeSymbolLocation(cmd.OutOrStdout(), locations)

		if len(locations) == 0 {
			return errors.New("no usage found")
		}
		_ = explain
		return nil
	}
	return usageCmd
}

func writeSymbolLocation(out io.Writer, locations []*search.SymbolLocation) {
	slices.SortFunc(locations, func(a, b *search.SymbolLocation) int {
		if x := cmp.Compare(a.Filename, b.Filename); x != 0 {
			return x
		}
		if x := cmp.Compare(a.Line, b.Line); x != 0 {
			return x
		}
		if x := cmp.Compare(a.Column, b.Column); x != 0 {
			return x
		}
		return cmp.Compare(a.SymbolName, b.SymbolName)
	})
	var last *search.SymbolLocation
	for _, location := range locations {
		if last != nil && *location == *last {
			continue // Skip duplicates
		}
		last = location
		fmt.Fprintf(out, "%s:%d:%d %s\n", location.Filename, location.Line, location.Column, location.SymbolName)
	}
}
