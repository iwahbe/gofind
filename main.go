package main

import (
	"fmt"
	"os"

	"github.com/iwahbe/gofind/internal/cmd"
)

func main() {
	if err := cmd.GoFind().Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
