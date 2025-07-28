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

func TestUsageCommand(t *testing.T) {
	tests := []struct {
		name           string
		projectFiles   map[string]string
		symbol         string
		includeTests   bool
		expectedOutput []string
		expectedError  bool
	}{
		{
			name: "find function usage",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

import "fmt"

func HelloWorld() {
	fmt.Println("Hello, World!")
}

func Caller() {
	HelloWorld()
}

func main() {
	Caller()
	HelloWorld()
}
`,
			},
			symbol: "HelloWorld",
			expectedOutput: []string{
				"main.go:9:6 Caller",
				"main.go:13:6 main",
			},
		},
		{
			name: "find type usage",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"types.go": `package main

type User struct {
	Name string
	Age  int
}

func CreateUser() *User {
	return &User{Name: "John", Age: 30}
}

func ProcessUser(u User) {
	// process user
}
`,
			},
			symbol: "User",
			expectedOutput: []string{
				"types.go:8:6 CreateUser",
				"types.go:12:6 ProcessUser",
			},
		},
		{
			name: "no usage found",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func UnusedFunction() {
	println("unused")
}

func main() {
	println("hello")
}
`,
			},
			symbol:         "UnusedFunction",
			expectedOutput: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temporary project directory
			projectDir := createTempProject(t, tt.projectFiles)
			defer os.RemoveAll(projectDir)

			// Run gofind usage command
			cmd := GoFind()
			args := []string{"usage", tt.symbol}
			if tt.includeTests {
				args = append(args, "--include-tests")
			}
			cmd.SetArgs(args)
			t.Chdir(projectDir)

			var stdout, stderr bytes.Buffer
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)

			err := cmd.Execute()

			if tt.expectedError {
				require.Error(t, err, "expected error but command succeeded")
				return
			}

			if len(tt.expectedOutput) == 0 {
				// Should succeed but have no output for unused symbols
				require.NoError(t, err)
				output := strings.TrimSpace(stdout.String())
				assert.Empty(t, output)
				return
			}

			require.NoError(t, err)

			output := strings.TrimSpace(stdout.String())
			outputLines := strings.Split(output, "\n")

			// Convert expected outputs to absolute paths
			expectedLines := make([]string, len(tt.expectedOutput))
			for i, expected := range tt.expectedOutput {
				parts := strings.Split(expected, ":")
				require.Len(t, parts, 3)
				expectedFile := filepath.Join(projectDir, parts[0])
				expectedLines[i] = expectedFile + ":" + parts[1] + ":" + parts[2]
			}

			assert.ElementsMatch(t, expectedLines, outputLines)
		})
	}
}

func TestUsageCommandWithExplain(t *testing.T) {
	tests := []struct {
		name           string
		projectFiles   map[string]string
		symbol         string
		expectedChains []string
		expectedError  bool
	}{
		{
			name: "simple call chain",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

import "fmt"

func Target() {
	fmt.Println("target")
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
			expectedChains: []string{
				"main.go:9:6 Caller <- main.go:5:6 Target",
				"main.go:13:6 main <- main.go:9:6 Caller <- main.go:5:6 Target",
			},
		},
		{
			name: "multiple call paths",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

import "fmt"

func Target() {
	fmt.Println("target")
}

func CallerA() {
	Target()
}

func CallerB() {
	Target()
}

func main() {
	CallerA()
	CallerB()
}
`,
			},
			symbol: "Target",
			expectedChains: []string{
				"main.go:9:6 CallerA <- main.go:5:6 Target",
				"main.go:13:6 CallerB <- main.go:5:6 Target", 
				"main.go:17:6 main <- main.go:9:6 CallerA <- main.go:5:6 Target",
			},
		},
		{
			name: "deep call chain",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

import "fmt"

func Target() {
	fmt.Println("target")
}

func Level1() {
	Target()
}

func Level2() {
	Level1()
}

func main() {
	Level2()
}
`,
			},
			symbol: "Target",
			expectedChains: []string{
				"main.go:9:6 Level1 <- main.go:5:6 Target",
				"main.go:13:6 Level2 <- main.go:9:6 Level1 <- main.go:5:6 Target",
				"main.go:17:6 main <- main.go:13:6 Level2 <- main.go:9:6 Level1 <- main.go:5:6 Target",
			},
		},
		{
			name: "no usage with explain",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func UnusedFunction() {
	println("unused")
}

func main() {
	println("hello")
}
`,
			},
			symbol:         "UnusedFunction",
			expectedChains: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temporary project directory
			projectDir := createTempProject(t, tt.projectFiles)
			defer os.RemoveAll(projectDir)

			// Run gofind usage command with --explain
			cmd := GoFind()
			cmd.SetArgs([]string{"usage", "--explain", tt.symbol})
			t.Chdir(projectDir)

			var stdout, stderr bytes.Buffer
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)

			err := cmd.Execute()

			if tt.expectedError {
				require.Error(t, err, "expected error but command succeeded")
				return
			}

			if len(tt.expectedChains) == 0 {
				// Should succeed but have no output for unused symbols
				require.NoError(t, err)
				output := strings.TrimSpace(stdout.String())
				assert.Empty(t, output)
				return
			}

			require.NoError(t, err)

			output := strings.TrimSpace(stdout.String())
			outputLines := strings.Split(output, "\n")

			// Convert expected chains to absolute paths
			expectedLines := make([]string, len(tt.expectedChains))
			for i, expected := range tt.expectedChains {
				// Split chain by " <- " and convert each part
				parts := strings.Split(expected, " <- ")
				convertedParts := make([]string, len(parts))
				for j, part := range parts {
					locationParts := strings.Split(part, ":")
					require.Len(t, locationParts, 3, "invalid location format: %s", part)
					expectedFile := filepath.Join(projectDir, locationParts[0])
					convertedParts[j] = expectedFile + ":" + locationParts[1] + ":" + locationParts[2]
				}
				expectedLines[i] = strings.Join(convertedParts, " <- ")
			}

			assert.ElementsMatch(t, expectedLines, outputLines)
		})
	}
}