# gofind

A Go tool for finding symbol definitions and usages across Go projects.

## Installation

```bash
go install github.com/iwahbe/gofind@latest
```

## Usage

```
gofind finds go symbols in your source code for you.

It expects that your source code is a valid Go module.

Usage:
  gofind [command]

Available Commands:
  completion  Generate the autocompletion script for the specified shell
  definition  Find the definition of a symbol
  help        Help about any command
  usage       Find transitive usages of a symbol

Flags:
  -h, --help   help for gofind

Use "gofind [command] --help" for more information about a command.
```

### Find Symbol Definitions

Find where a symbol is defined:

```bash
gofind definition <symbol>
```

```
Find the definition of a symbol in the current module.

<symbol> can be either an unqualified name, such as "MyFunc" or a fully qualified name,
such as "github.com/example/myrepo/pkg/myproject.MyFunc".

Usage:
  gofind definition <symbol> [flags]

Flags:
  -h, --help               help for definition
      --tags stringArray   Build tags to set
```

### Find Symbol Usages

Find all places where a symbol is used:

```bash
gofind usage <symbol>
```

```
Find transitive usages of a symbol in the current module.

<symbol> can be either an unqualified name, such as "MyFunc" or a fully qualified name,
such as "github.com/example/myrepo/pkg/myproject.MyFunc".

Usage:
  gofind usage <symbol> [flags]

Flags:
  -h, --help               help for usage
      --include-tests      Include test files in usage search
      --tags stringArray   Build tags to set
```

#### Flags

- `--include-tests`: Include test files (`*_test.go`) in the search results
- `--tags`: Set build tags for conditional compilation (can be used multiple times)

## Examples

Find every test that refers to the global variable `Fuzzy`:

``` bash
gofind usage 'github.com/example/repo/pkg/stuff.Fuzzy --include-tests | rg '.* Test.*'
```

Find the definition of every function called `MyFunction`:
```bash
gofind definition MyFunction
```

## Output Format

Results are displayed in the format:
```
filename:line:column symbol_name
```

For example:
```
main.go:15:6 ProcessData
utils.go:42:2 ProcessData
```
