package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

var buildFlags = map[string][]string{
	"build":         {"-o:speed"},
	"build-debug":   {"-debug", "-o:none"},
	"build-size":    {"-o:size"},
	"build-native":  {"-o:aggressive", "-microarch:native"},
	"build-release": {"-o:speed", "-no-bounds-check", "-disable-assert"},
	"build-wasi":    {"-target:wasi_wasm32", "-o:size"},
}

type console struct {
	in       io.Reader
	out, err io.Writer
}

type app struct {
	console
	project
}

type usageError string

func (e usageError) Error() string { return string(e) }

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := runCLI(ctx, console{os.Stdin, os.Stdout, os.Stderr}, os.Args[1:]); err != nil {
		var status *exec.ExitError
		if errors.As(err, &status) && status.ExitCode() > 0 {
			os.Exit(status.ExitCode())
		}
		fmt.Fprintln(os.Stderr, "odn:", err)
		var badUsage usageError
		if errors.As(err, &badUsage) {
			fmt.Fprintln(os.Stderr, "Run 'odn --help' for usage.")
			os.Exit(2)
		}
		os.Exit(1)
	}
}

func runCLI(ctx context.Context, con console, args []string) error {
	var dir string
	if len(args) > 0 && args[0] == "-C" {
		if len(args) < 2 || args[1] == "" {
			return usageError("-C requires a directory")
		}
		dir, args = args[1], args[2:]
	}
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		return writeHelp(con.out, helpColor(con.out))
	}
	name, ok := commandNames[args[0]]
	if !ok {
		return usageError(fmt.Sprintf("unknown command %q", args[0]))
	}
	args = args[1:]
	if name == "completions" {
		return writeCompletions(con.out, args)
	}
	var force, noSetup bool
	template := "cli"
	port := 8080
	switch name {
	case "init":
		seen := false
		for _, arg := range args {
			switch {
			case arg == "--no-setup" && !noSetup:
				noSetup = true
			case (arg == "cli" || arg == "raylib") && !seen:
				template, seen = arg, true
			default:
				return usageError("usage: odn init [cli|raylib] [--no-setup]")
			}
		}
	case "setup-odin", "setup-ols":
		if len(args) == 1 && (args[0] == "--force" || args[0] == "true" || args[0] == "false") {
			force = args[0] != "false"
		} else if len(args) != 0 {
			return usageError("usage: odn " + name + " [--force]")
		}
	case "config":
		if len(args) != 0 && (len(args) != 2 || args[0] != "--get") {
			return usageError("usage: odn config [--get SECTION.KEY]")
		}
	case "path":
		if len(args) != 1 {
			return usageError("usage: odn path NAME")
		}
	case "run-wasm":
		var err error
		if len(args) > 0 {
			port, err = parsePort(args[0])
		}
		if len(args) > 1 || err != nil {
			return usageError("usage: odn run-wasm [PORT] (0–65535)")
		}
	case "run", "exec", "run-wasi", "test":
		if len(args) > 0 && args[0] == "--" {
			args = args[1:]
		}
	default:
		if len(args) != 0 {
			return usageError(name + " does not take arguments")
		}
	}

	root, err := projectRoot(dir, name != "init")
	if err != nil {
		return err
	}
	p, err := loadProject(root)
	if err != nil {
		return err
	}
	a := app{con, p}
	if _, ok := buildFlags[name]; ok {
		return a.build(ctx, name)
	}
	switch name {
	case "config":
		if len(args) == 0 {
			return a.writeConfig(a.out)
		}
		return a.writeSetting(a.out, args[1])
	case "path":
		path, err := a.path(args[0])
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(a.out, path)
		return err
	case "init":
		if !noSetup {
			if err := a.setup(ctx, false); err != nil {
				return err
			}
		}
		return a.initProject(ctx, template)
	case "clean":
		return a.clean()
	case "setup", "update":
		return a.setup(ctx, name == "update")
	case "setup-odin", "setup-ols":
		return a.installTool(ctx, strings.TrimPrefix(name, "setup-"), force)
	case "info":
		return a.info(ctx)
	case "doctor":
		return a.doctor(ctx)
	case "uninstall-toolchain":
		return a.uninstallToolchain()
	case "build-wasm":
		return a.buildWeb(ctx)
	case "run":
		return a.odinRun(ctx, args)
	case "exec":
		if err := a.build(ctx, "build"); err != nil {
			return err
		}
		return a.command(ctx, a.abs(a.binary()), args...).Run()
	case "run-wasi":
		if _, err := exec.LookPath("wasmtime"); err != nil {
			return fmt.Errorf("missing wasmtime: %w", err)
		}
		if err := a.build(ctx, "build-wasi"); err != nil {
			return err
		}
		return a.command(ctx, "wasmtime", append([]string{"run", "--dir=.", a.wasiBinary()}, args...)...).Run()
	case "run-wasm":
		if err := a.buildWeb(ctx); err != nil {
			return err
		}
		return a.serveWeb(ctx, port)
	case "watch":
		return a.watch(ctx)
	case "test":
		return a.test(ctx, args)
	case "check", "lint", "doc":
		return a.check(ctx, name)
	case "fmt", "fmt-check":
		return a.format(ctx, name == "fmt-check")
	case "all", "ci":
		if err := a.format(ctx, name == "ci"); err != nil {
			return err
		}
		if err := a.check(ctx, "lint"); err != nil {
			return err
		}
		if err := a.test(ctx, nil); err != nil {
			return err
		}
		return a.build(ctx, "build")
	}
	return fmt.Errorf("unimplemented command %q", name)
}

func (a app) command(ctx context.Context, program string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = a.root
	cmd.Stdin, cmd.Stdout, cmd.Stderr = a.in, a.out, a.err
	return cmd
}

func projectRoot(dir string, search bool) (string, error) {
	if dir != "" {
		search = false
	} else {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	if !isDir(dir) {
		return "", fmt.Errorf("not a directory: %s", dir)
	}
	for current := dir; search; current = filepath.Dir(current) {
		if _, err := os.Stat(filepath.Join(current, manifestName)); !errors.Is(err, os.ErrNotExist) {
			return current, err
		}
		if current == filepath.Dir(current) {
			break
		}
	}
	return dir, nil
}
