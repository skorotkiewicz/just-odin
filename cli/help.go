package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

type helpCommand struct {
	name, args, description, alias string
}

type helpGroup struct {
	name     string
	commands []helpCommand
}

var helpGroups = []helpGroup{
	{"project", []helpCommand{
		{"config", "[--get SECTION.KEY]", "Show effective odin-project.toml settings", ""},
		{"init", "[cli|raylib] [--no-setup]", "Scaffold a project without overwriting files", ""},
		{"path", "NAME", "Print a path such as web_dir or odin_home", ""},
		{"clean", "", "Remove known build outputs", ""},
		{"completions", "bash|zsh", "Print a shell completion script", ""},
	}},
	{"toolchain", []helpCommand{
		{"doctor", "", "Check the toolchain and prerequisites", ""},
		{"setup-odin", "[--force]", "Install or reinstall Odin", ""},
		{"setup-ols", "[--force]", "Install or reinstall OLS and odinfmt", ""},
		{"setup", "", "Install missing Odin, OLS, and odinfmt", ""},
		{"update", "", "Reinstall the selected Odin and OLS releases", ""},
		{"info", "", "Show the installed toolchain", ""},
		{"uninstall-toolchain", "", "Remove the selected toolchain after confirmation", ""},
	}},
	{"build", []helpCommand{
		{"build", "", "Build an optimized executable", "b"},
		{"build-debug", "", "Build with debug symbols and no optimization", ""},
		{"build-size", "", "Optimize the executable for size", ""},
		{"build-native", "", "Optimize for the host CPU", ""},
		{"build-release", "", "Build without bounds checks or asserts", ""},
		{"build-wasi", "", "Build a WASI module (wasm32)", ""},
		{"build-wasm", "", "Build a static site with the selected web builder", ""},
	}},
	{"run", []helpCommand{
		{"run", "[-- ARGS...]", "Debug-build and run the executable", "r"},
		{"exec", "[-- ARGS...]", "Build and run the optimized executable", ""},
		{"run-wasi", "[-- ARGS...]", "Build and run the module with Wasmtime", ""},
		{"run-wasm", "[PORT]", "Build and serve on localhost (default port 8080)", ""},
		{"watch", "", "Rerun when .odin files change", "w"},
	}},
	{"quality", []helpCommand{
		{"test", "[FLAGS...]", "Run Odin tests", "t"},
		{"check", "", "Type-check without generating code", ""},
		{"lint", "", "Check strict style and warnings", ""},
		{"fmt", "", "Format files in the selected package", "f"},
		{"fmt-check", "", "Show formatting differences without editing files", ""},
		{"doc", "", "Generate package documentation", ""},
		{"all", "", "Format, lint, test, and build", ""},
		{"ci", "", "Check formatting, lint, test, and build", ""},
	}},
}

// Keep the names and aliases that dispatch accepts in sync with the help.
var commandNames = func() map[string]string {
	names := make(map[string]string)
	for _, group := range helpGroups {
		for _, cmd := range group.commands {
			names[cmd.name] = cmd.name
			if cmd.alias != "" {
				names[cmd.alias] = cmd.name
			}
		}
	}
	return names
}()

func helpColor(out io.Writer) bool {
	f, ok := out.(*os.File)
	return ok && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" && term.IsTerminal(int(f.Fd()))
}

func writeHelp(out io.Writer, color bool) error {
	style := func(code, text string) string {
		if !color {
			return text
		}
		return "\x1b[" + code + "m" + text + "\x1b[0m"
	}
	width := 0
	for _, group := range helpGroups {
		for _, cmd := range group.commands {
			width = max(width, len(cmd.invocation()))
		}
	}
	var text strings.Builder
	fmt.Fprintf(&text, "%s odn [-C DIR] COMMAND [ARGS...]\n\n", style("1", "Usage:"))
	text.WriteString("Available commands:\n")
	for _, group := range helpGroups {
		fmt.Fprintf(&text, "    %s\n", style("1;93", "["+group.name+"]"))
		for _, cmd := range group.commands {
			fmt.Fprintf(&text, "    %s", cmd.name)
			if cmd.args != "" {
				fmt.Fprintf(&text, " %s", style("36", cmd.args))
			}
			text.WriteString(strings.Repeat(" ", width-len(cmd.invocation())+2))
			text.WriteString(style("94", "# "+cmd.description))
			if cmd.alias != "" {
				fmt.Fprintf(&text, " %s", style("95", "[alias: "+cmd.alias+"]"))
			}
			text.WriteByte('\n')
		}
		text.WriteByte('\n')
	}
	text.WriteString("Without -C, commands use the nearest parent containing odin-project.toml,\n" +
		"or the current directory if none exists. init defaults to the current directory.\n")
	_, err := io.WriteString(out, text.String())
	return err
}

func (cmd helpCommand) invocation() string {
	if cmd.args == "" {
		return cmd.name
	}
	return cmd.name + " " + cmd.args
}
