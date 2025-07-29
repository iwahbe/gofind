package cmd

import (
	"bytes"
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
		expectedOutput []string
		expectedError  bool
	}{
		{
			name: "find function usage",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func F1() { }

func main() { F1() }
`,
			},
			symbol:         "F1",
			expectedOutput: []string{"main.go:5:6 main"},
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

func CreateUser() User {
	return User{Name: "John", Age: 30}
}

func ProcessUser(u User) {
	println(u.Name)
}
`,
			},
			symbol: "User",
			expectedOutput: []string{
				"types.go:8:6 CreateUser",
			},
		},
		{
			name: "find constant usage",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"constants.go": `package main

const MaxRetries = 3

func retry() {
	for i := 0; i < MaxRetries; i++ {
		println("retrying")
	}
}
`,
			},
			symbol:         "MaxRetries",
			expectedOutput: []string{"constants.go:5:6 retry"},
		},
		{
			name: "find usage across files",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"utils.go": `package main

func Helper() string {
	return "help"
}
`,
				"main.go": `package main

import "fmt"

func main() {
	result := Helper()
	fmt.Println(result)
}
`,
			},
			symbol:         "Helper",
			expectedOutput: []string{"main.go:5:6 main"},
		},
		{
			name: "symbol not used",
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
			symbol:        "UnusedFunction",
			expectedError: true,
		},
		{
			name: "multiple functions using same symbol",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func Helper() string {
	return "help"
}

func UseHelper1() {
	result := Helper()
	println(result)
}

func UseHelper2() {
	Helper()
}

func main() {
	UseHelper1()
	UseHelper2()
}
`,
			},
			symbol: "Helper",
			expectedOutput: []string{
				"main.go:7:6 UseHelper1",
				"main.go:12:6 UseHelper2",
				"main.go:16:6 main",
			},
		},
		{
			name: "transitive function calls",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func CoreFunction() {
	println("core")
}

func DirectCaller() {
	CoreFunction()
}

func IndirectCaller() {
	DirectCaller()
}

func VeryIndirectCaller() {
	IndirectCaller()
}

func main() {
	VeryIndirectCaller()
}
`,
			},
			symbol: "CoreFunction",
			expectedOutput: []string{
				"main.go:7:6 DirectCaller",
				"main.go:11:6 IndirectCaller",
				"main.go:15:6 VeryIndirectCaller",
				"main.go:19:6 main",
			},
		},
		{
			name: "method call on global variable",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

type HasMethod struct{}

func (HasMethod) Method() {}

var hasMethod HasMethod

func UseMethod() { hasMethod.Method() }

func main() { UseMethod() }
`,
			},
			symbol: "hasMethod",
			expectedOutput: []string{
				"main.go:9:6 UseMethod",
				"main.go:11:6 main",
			},
		},
		{
			name: "field access on global variable",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

type HasField struct {
	Field string
}

var hasField HasField

func UseField() {
	println(hasField.Field)
}

func main() { UseField() }
`,
			},
			symbol: "hasField",
			expectedOutput: []string{
				"main.go:9:6 UseField",
				"main.go:13:6 main",
			},
		},
		{
			name: "global variable access across package boundary",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"config/config.go": `package config

var DatabaseURL string = "localhost:5432"
`,
				"main.go": `package main

import "test.example.com/myproject/config"

func ConnectDB() {
	println(config.DatabaseURL)
}

func main() { ConnectDB() }
`,
			},
			symbol: "DatabaseURL",
			expectedOutput: []string{
				"main.go:5:6 ConnectDB",
				"main.go:9:6 main",
			},
		},
		{
			name: "global variable usage inside anonymous function",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

var counter int

func ProcessItems() {
	items := []string{"a", "b", "c"}

	process := func(item string) {
		counter++
		println(item, counter)
	}

	for _, item := range items {
		process(item)
	}
}

func main() { ProcessItems() }
`,
			},
			symbol: "counter",
			expectedOutput: []string{
				"main.go:5:6 ProcessItems",
				"main.go:18:6 main",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temporary project directory
			projectDir := createTempProject(t, tt.projectFiles)

			// Run gofind usage command
			cmd := GoFind()
			cmd.SetArgs([]string{"usage", tt.symbol})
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
			var outputLines []string

			for output := range strings.SplitSeq(output, "\n") {
				outputLines = append(outputLines, strings.TrimPrefix(output, projectDir+"/"))
			}

			assert.Equal(t, tt.expectedOutput, outputLines)
		})
	}
}
