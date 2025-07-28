package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefinitionCommand(t *testing.T) {
	tests := []struct {
		name           string
		projectFiles   map[string]string
		symbol         string
		expectedOutput string
		expectedError  bool
	}{
		{
			name: "find exported function",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

import "fmt"

func HelloWorld() {
	fmt.Println("Hello, World!")
}

func main() {
	HelloWorld()
}
`,
			},
			symbol:         "HelloWorld",
			expectedOutput: "main.go:5:6 HelloWorld",
		},
		{
			name: "find type definition",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"types.go": `package main

type User struct {
	Name string
	Age  int
}

type Status int
`,
			},
			symbol:         "User",
			expectedOutput: "types.go:3:6 User",
		},
		{
			name: "find constant definition",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"constants.go": `package main

const (
	MaxRetries = 3
	Timeout    = 30
)
`,
			},
			symbol:         "MaxRetries",
			expectedOutput: "constants.go:4:2 MaxRetries",
		},
		{
			name: "find top level definition",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"constants.go": `package main

const MaxRetries = 3
`,
			},
			symbol:         "MaxRetries",
			expectedOutput: "constants.go:3:7 MaxRetries",
		},
		{
			name: "symbol not found",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func main() {
	println("hello")
}
`,
			},
			symbol:        "NonExistent",
			expectedError: true,
		},
		{
			name: "find in subpackage",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func main() {
	println("hello")
}
`,
				"pkg/utils.go": `package pkg

func Helper() string {
	return "help"
}
`,
			},
			symbol:         "Helper",
			expectedOutput: "pkg/utils.go:3:6 Helper",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temporary project directory
			projectDir := createTempProject(t, tt.projectFiles)
			defer os.RemoveAll(projectDir)

			// Run gofind definition command
			cmd := GoFind()
			cmd.SetArgs([]string{"definition", tt.symbol})
			t.Chdir(projectDir)

			var stdout, stderr bytes.Buffer
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)

			err := cmd.Execute()

			if tt.expectedError {
				require.Error(t, err, "expected error but command succeeded")
				return
			}

			require.NoError(t, err)

			output := strings.TrimSpace(stdout.String())

			// Convert expected output to absolute path for comparison
			parts := strings.Split(tt.expectedOutput, ":")
			require.Len(t, parts, 3)
			expectedFile := filepath.Join(projectDir, parts[0])
			expectedOutput := expectedFile + ":" + parts[1] + ":" + parts[2]

			assert.Equal(t, expectedOutput, output)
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
