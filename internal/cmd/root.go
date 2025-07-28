package cmd

import (
	"context"
	"fmt"
	"os"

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
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Println("Hello from gofind!")
		},
	}

	definitionCmd := &cobra.Command{
		Use:   "definition <symbol>",
		Short: "Find the definition of a symbol",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			symbolName := args[0]
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}

			location, err := search.FindSymbolDefinition(cmd.Context(), cwd, symbolName)
			if err != nil {
				return err
			}

			fmt.Fprintf(cmd.OutOrStdout(), "%s:%d:%d\n", location.Filename, location.Line, location.Column)
			return nil
		},
	}

	root.AddCommand(definitionCmd)
	return root
}
