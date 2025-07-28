package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/iwahbe/gofind/internal/pkg/search"
	"github.com/spf13/cobra"
)

func GoFind() *cobra.Command {
	root := &cobra.Command{
		Use:           "gofind",
		Short:         "A Go application with Cobra CLI",
		Long:          `A Go application built with Cobra for command line interface`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	definitionCmd := &cobra.Command{
		Use:   "definition <symbol>",
		Short: "Find the definition of a symbol",
		Args:  cobra.ExactArgs(1),
	}
	definitionCmd.RunE = func(cmd *cobra.Command, args []string) error {
		symbolName := args[0]
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}

		cache, err := search.NewPackageCache(cmd.Context(), cwd, false)
		if err != nil {
			return err
		}

		locations, err := search.FindSymbolDefinitions(cmd.Context(), symbolName, cache)
		if err != nil {
			return err
		}
		writeSymbolLocation(cmd.OutOrStdout(), locations)

		if len(locations) == 0 {
			return errors.New("")
		}
		return nil
	}

	usageCmd := &cobra.Command{
		Use:   "usage <symbol>",
		Short: "Find usages of a symbol",
		Args:  cobra.ExactArgs(1),
	}
	includeTests := usageCmd.Flags().Bool("include-tests", false, "Include test files in usage search")
	explain := usageCmd.Flags().Bool("explain", false, "Show call chain explaining how each usage is reached")
	usageCmd.RunE = func(cmd *cobra.Command, args []string) error {
		symbolName := args[0]
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}

		// Create shared cache to avoid parsing packages twice
		cache, err := search.NewPackageCache(cmd.Context(), cwd, *includeTests)
		if err != nil {
			return err
		}

		locations, err := search.FindSymbolDefinitions(cmd.Context(), symbolName, cache)
		if err != nil {
			return err
		}

		if len(locations) == 0 {
			return errors.New("")
		}

		if *explain {
			usages, err := search.FindSymbolUsageWithChain(cmd.Context(), locations[0], cache)
			if err != nil {
				return err
			}
			writeSymbolChain(cmd.OutOrStdout(), usages)
		} else {
			usages, err := search.FindSymbolUsage(cmd.Context(), locations[0], cache)
			if err != nil {
				return err
			}
			writeSymbolLocation(cmd.OutOrStdout(), usages)
		}

		return nil
	}

	root.AddCommand(definitionCmd, usageCmd)
	return root
}

func writeSymbolLocation(out io.Writer, locations []*search.SymbolLocation) {
	for _, location := range locations {
		fmt.Fprintf(out, "%s:%d:%d %s\n", location.Filename, location.Line, location.Column, location.SymbolName)
	}
}

func writeSymbolChain(out io.Writer, chains []*search.SymbolChain) {
	for _, chain := range chains {
		parts := make([]string, len(chain.Chain))
		// Reverse the chain so target appears on the right
		for i, location := range chain.Chain {
			reverseIndex := len(chain.Chain) - 1 - i
			parts[reverseIndex] = fmt.Sprintf("%s:%d:%d %s", location.Filename, location.Line, location.Column, location.SymbolName)
		}
		fmt.Fprintf(out, "%s\n", strings.Join(parts, " <- "))
	}
}
