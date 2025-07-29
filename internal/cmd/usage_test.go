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
		{
			name: "transitive dependency tracking across multiple packages",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"core/core.go": `package core

func CoreFunction() {
	println("core function called")
}
`,
				"middleware/middleware.go": `package middleware

import "test.example.com/myproject/core"

func MiddlewareFunction() {
	core.CoreFunction()
}
`,
				"main.go": `package main

import "test.example.com/myproject/middleware"

func main() {
	middleware.MiddlewareFunction()
}
`,
			},
			symbol: "CoreFunction",
			expectedOutput: []string{
				"main.go:5:6 main",
				"middleware/middleware.go:5:6 MiddlewareFunction",
			},
		},
		{
			name: "exclude test files by default",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func Helper() string {
	return "help"
}

func main() {
	println("main")
}
`,
				"main_test.go": `package main

import "testing"

func TestHelper(t *testing.T) {
	result := Helper()
	if result != "help" {
		t.Errorf("expected 'help', got %s", result)
	}
}
`,
			},
			symbol:         "Helper",
			expectedOutput: []string{},
			expectedError:  true,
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

func TestUsageCommandIncludeTests(t *testing.T) {
	tests := []struct {
		name           string
		projectFiles   map[string]string
		symbol         string
		includeTests   bool
		expectedOutput []string
		expectedError  bool
	}{
		{
			name: "include test files with --include-tests flag",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func Helper() string {
	return "help"
}

func main() {
	println("main")
}
`,
				"main_test.go": `package main

import "testing"

func TestHelper(t *testing.T) {
	result := Helper()
	if result != "help" {
		t.Errorf("expected 'help', got %s", result)
	}
}
`,
			},
			symbol:       "Helper",
			includeTests: true,
			expectedOutput: []string{
				"main_test.go:5:6 TestHelper",
			},
		},
		{
			name: "exclude test files without --include-tests flag",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func Helper() string {
	return "help"
}

func main() {
	println("main")
}
`,
				"main_test.go": `package main

import "testing"

func TestHelper(t *testing.T) {
	result := Helper()
	if result != "help" {
		t.Errorf("expected 'help', got %s", result)
	}
}
`,
			},
			symbol:        "Helper",
			includeTests:  false,
			expectedError: true,
		},
		{
			name: "include both main and test file usage",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"utils.go": `package main

func Utility() string {
	return "utility"
}
`,
				"main.go": `package main

func main() {
	Utility()
}
`,
				"utils_test.go": `package main

import "testing"

func TestUtility(t *testing.T) {
	Utility()
}
`,
			},
			symbol:       "Utility",
			includeTests: true,
			expectedOutput: []string{
				"main.go:3:6 main",
				"main.go:3:6 main", // TODO: Fix duplicate output - main function should only appear once
				"utils_test.go:5:6 TestUtility",
			},
		},
		{
			name: "find usage in conditional statements",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

import "os"

func Helper() string {
	return "help"
}

func ProcessWithCondition() {
	if len(os.Args) > 1 {
		result := Helper()
		println(result)
	}
}

func ProcessWithElse() {
	condition := true
	if condition {
		println("true branch")
	} else {
		Helper()
	}
}

func ProcessWithSwitch() {
	switch os.Args[0] {
	case "test":
		Helper()
	default:
		println("default")
	}
}

func main() {
	ProcessWithCondition()
	ProcessWithElse()
	ProcessWithSwitch()
}
`,
			},
			symbol: "Helper",
			expectedOutput: []string{
				"main.go:9:6 ProcessWithCondition",
				"main.go:16:6 ProcessWithElse",
				"main.go:25:6 ProcessWithSwitch",
				"main.go:34:6 main",
			},
		},
		{
			name: "mutual recursion with target function usage",
			projectFiles: map[string]string{
				"go.mod": "module test.example.com/myproject\n\ngo 1.21\n",
				"main.go": `package main

func TargetFunction() string {
	return "target"
}

func FunctionA(n int) {
	if n > 0 {
		FunctionB(n - 1)
	}
	println("A")
}

func FunctionB(n int) {
	if n > 0 {
		FunctionA(n - 1)
	}
	println(TargetFunction())
}

func main() {
	FunctionA(5)
}
`,
			},
			symbol: "TargetFunction",
			expectedOutput: []string{
				"main.go:7:6 FunctionA",
				"main.go:15:6 FunctionB",
				"main.go:22:6 main",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create temporary project directory
			projectDir := createTempProject(t, tt.projectFiles)

			// Run gofind usage command with --include-tests flag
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
