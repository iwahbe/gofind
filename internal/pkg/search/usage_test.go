package search

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFindSymbolUsage(t *testing.T) {
	tests := []struct {
		name          string
		projectFiles  map[string]string
		symbol        string
		includeTests  bool
		expectedUsage []string // file:line:column format
		expectedError bool
	}{
		{
			name: "direct function usage",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func Target() {
	println("target")
}

func Caller() {
	Target()
}

func main() {
	Caller()
}
`,
			},
			symbol: "Target",
			expectedUsage: []string{
				"main.go:7:6",  // Caller function (direct)
				"main.go:11:6", // main function (transitive through Caller)
			},
		},
		{
			name: "transitive function usage",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func Target() {
	println("target")
}

func DirectCaller() {
	Target()
}

func IndirectCaller() {
	DirectCaller()
}

func main() {
	IndirectCaller()
}
`,
			},
			symbol: "Target",
			expectedUsage: []string{
				"main.go:7:6",  // DirectCaller (direct)
				"main.go:11:6", // IndirectCaller (transitive)
				"main.go:15:6", // main (transitive)
			},
		},
		{
			name: "no usage found",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func Target() {
	println("target")
}

func Other() {
	println("other")
}

func main() {
	Other()
}
`,
			},
			symbol:        "Target",
			expectedUsage: nil,
		},
		{
			name: "multiple direct usage",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func Target() {
	println("target")
}

func Caller1() {
	Target()
}

func Caller2() {
	Target()
}

func main() {
	Caller1()
	Caller2()
}
`,
			},
			symbol: "Target",
			expectedUsage: []string{
				"main.go:7:6",  // Caller1 (direct)
				"main.go:11:6", // Caller2 (direct)
				"main.go:15:6", // main function (transitive through both)
			},
		},
		{
			name: "cross-package usage",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"pkg/utils.go": `package pkg

func Target() string {
	return "target"
}
`,
				"main.go": `package main

import "test.example.com/myproject/pkg"

func Caller() {
	pkg.Target()
}

func main() {
	Caller()
}
`,
			},
			symbol: "Target",
			expectedUsage: []string{
				"main.go:5:6", // Caller function (direct)
				"main.go:9:6", // main function (transitive)
			},
		},
		{
			name: "package alias usage",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"pkg/utils.go": `package pkg

func Target() string {
	return "target"
}
`,
				"main.go": `package main

import util "test.example.com/myproject/pkg"

func Caller() {
	util.Target()
}

func main() {
	Caller()
}
`,
			},
			symbol: "Target",
			expectedUsage: []string{
				"main.go:5:6", // Caller function (direct)
				"main.go:9:6", // main function (transitive)
			},
		},
		{
			name: "cycle detection",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func Target() {
	println("target")
}

func A() {
	B()
	Target()
}

func B() {
	A()
}

func main() {
	A()
}
`,
			},
			symbol: "Target",
			expectedUsage: []string{
				"main.go:7:6",  // A function (direct)
				"main.go:12:6", // B function (transitive through A)
				"main.go:16:6", // main function (transitive through A)
			},
		},
		{
			name: "self-reference",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func Target() {
	Target() // recursive call
}

func Caller() {
	Target()
}

func main() {
	Caller()
}
`,
			},
			symbol: "Target",
			expectedUsage: []string{
				"main.go:7:6",  // Caller function (direct)
				"main.go:11:6", // main function (transitive)
			},
		},
		{
			name: "variable usage",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

var Target = "target value"

func Caller() {
	println(Target)
}

func main() {
	Caller()
}
`,
			},
			symbol: "Target",
			expectedUsage: []string{
				"main.go:5:6", // Caller function (direct)
				"main.go:9:6", // main function (transitive)
			},
		},
		{
			name: "constant usage",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

const Target = 42

func Caller() {
	println(Target)
}

func main() {
	Caller()
}
`,
			},
			symbol: "Target",
			expectedUsage: []string{
				"main.go:5:6", // Caller function (direct)
				"main.go:9:6", // main function (transitive)
			},
		},
		{
			name: "type usage",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

type Target struct {
	Value string
}

func Caller() {
	var t Target
	t.Value = "test"
}

func main() {
	Caller()
}
`,
			},
			symbol: "Target",
			expectedUsage: []string{
				"main.go:7:6",  // Caller function (direct)
				"main.go:12:6", // main function (transitive)
			},
		},
		{
			name: "test file inclusion",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func Target() {
	println("target")
}

func Caller() {
	Target()
}
`,
				"main_test.go": `package main

import "testing"

func TestTarget(t *testing.T) {
	Target()
}
`,
			},
			symbol:       "Target",
			includeTests: true,
			expectedUsage: []string{
				"main.go:7:6",      // Caller function
				"main_test.go:5:6", // TestTarget function
			},
		},
		{
			name: "test file exclusion",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func Target() {
	println("target")
}

func Caller() {
	Target()
}
`,
				"main_test.go": `package main

import "testing"

func TestTarget(t *testing.T) {
	Target()
}
`,
			},
			symbol:       "Target",
			includeTests: false, // This is the default
			expectedUsage: []string{
				"main.go:7:6", // Only Caller, not TestTarget
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temporary project directory
			projectDir := createTempProject(t, tt.projectFiles)
			defer os.RemoveAll(projectDir)

			// Create shared cache for both operations
			cache, err := NewPackageCache(t.Context(), projectDir, tt.includeTests)
			require.NoError(t, err, "failed to create package cache")

			// First find the symbol definition
			symbols, err := FindSymbolDefinitions(t.Context(), tt.symbol, cache)
			if tt.expectedError {
				require.Error(t, err, "expected error finding symbol definition")
				return
			}
			require.NoError(t, err, "failed to find symbol definition")
			require.NotEmpty(t, symbols, "symbol not found")

			// Find usage of the symbol
			usage, err := FindSymbolUsage(t.Context(), symbols[0], cache)
			require.NoError(t, err, "failed to find symbol usage")

			// Convert usage to relative paths for comparison
			var actualUsage []string
			for _, u := range usage {
				rel, err := filepath.Rel(projectDir, u.Filename)
				require.NoError(t, err)
				actualUsage = append(actualUsage, fmt.Sprintf("%s:%d:%d", rel, u.Line, u.Column))
			}

			// Sort both slices for consistent comparison
			sort.Strings(actualUsage)
			sort.Strings(tt.expectedUsage)

			assert.Equal(t, tt.expectedUsage, actualUsage)
		})
	}
}

func createTempProject(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()

	for filePath, content := range files {
		fullPath := filepath.Join(dir, filePath)

		// Create directory if needed
		if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
			t.Fatalf("failed to create directory for %s: %v", filePath, err)
		}

		// Write file
		if err := os.WriteFile(fullPath, []byte(content), 0644); err != nil {
			t.Fatalf("failed to write file %s: %v", filePath, err)
		}
	}

	return dir
}
