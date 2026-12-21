package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/pmezard/go-difflib/difflib"
)

func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular() && syscall.Access(path, 1) == nil // X_OK
}

func (a app) odinCommand(ctx context.Context, args ...string) (*exec.Cmd, error) {
	odin := a.tool("odin")
	if !executable(odin) {
		return nil, fmt.Errorf("Odin not found at %s; run 'odin-project setup-odin'", odin)
	}
	return a.command(ctx, odin, args...), nil
}

func (a app) odin(ctx context.Context, args ...string) error {
	cmd, err := a.odinCommand(ctx, args...)
	if err != nil {
		return err
	}
	return cmd.Run()
}

func (a app) prepareOutput(path string) error {
	if err := checkPath(a.root, path, false); err != nil {
		return err
	}
	return os.MkdirAll(a.abs(a.output), 0755)
}

func (a app) build(ctx context.Context, mode string) error {
	path := a.binary()
	if mode == "build-wasi" {
		path = a.wasiBinary()
	}
	if err := a.prepareOutput(path); err != nil {
		return err
	}
	return a.odin(ctx, append([]string{"build", a.source, "-out:" + path}, buildFlags[mode]...)...)
}

func (a app) runCommand(ctx context.Context, args []string) (*exec.Cmd, error) {
	path := a.binary() + "-run"
	if err := a.prepareOutput(path); err != nil {
		return nil, err
	}
	return a.odinCommand(ctx, append([]string{"run", a.source, "-out:" + path, "-debug", "--"}, args...)...)
}

func (a app) odinRun(ctx context.Context, args []string) error {
	cmd, err := a.runCommand(ctx, args)
	if err != nil {
		return err
	}
	return cmd.Run()
}

func (a app) test(ctx context.Context, flags []string) error {
	if err := a.prepareOutput(a.testBinary()); err != nil {
		return err
	}
	return a.odin(ctx, append([]string{"test", a.source, "-out:" + a.testBinary()}, flags...)...)
}

func (a app) check(ctx context.Context, mode string) error {
	switch mode {
	case "doc":
		return a.odin(ctx, "doc", a.source)
	case "lint":
		return a.odin(ctx, "check", a.source, "-vet", "-vet-tabs", "-vet-style", "-strict-style", "-warnings-as-errors")
	default:
		return a.odin(ctx, "check", a.source)
	}
}

func (a app) format(ctx context.Context, check bool) error {
	entries, err := os.ReadDir(a.abs(a.source))
	if err != nil {
		return err
	}
	formatter := a.tool("odinfmt")
	if !executable(formatter) {
		return fmt.Errorf("odinfmt not found at %s; run 'odin-project setup-ols'", formatter)
	}
	changed := false
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".odin" {
			continue
		}
		path := filepath.Join(a.source, entry.Name())
		if !check {
			if err := a.command(ctx, formatter, "-w", path).Run(); err != nil {
				return err
			}
			continue
		}
		original, err := os.ReadFile(a.abs(path))
		if err != nil {
			return err
		}
		cmd := a.command(ctx, formatter, path)
		cmd.Stdout = nil
		formatted, err := cmd.Output()
		if err != nil {
			return fmt.Errorf("format %s: %w", path, err)
		}
		if !bytes.Equal(original, formatted) {
			changed = true
			if err := difflib.WriteUnifiedDiff(a.out, difflib.UnifiedDiff{
				A: diffLines(original), B: diffLines(formatted),
				FromFile: path, ToFile: path + " (odinfmt)", Context: 3,
			}); err != nil {
				return err
			}
		}
	}
	if changed {
		return errors.New("formatting differs; run 'odin-project fmt'")
	}
	return nil
}

// Keep a missing final newline visible to the unified diff.
func diffLines(data []byte) []string {
	var lines []string
	for _, line := range bytes.SplitAfter(data, []byte{'\n'}) {
		if len(line) == 0 {
			continue
		}
		text := string(line)
		if line[len(line)-1] != '\n' {
			text += "\n\\ No newline at end of file\n"
		}
		lines = append(lines, text)
	}
	return lines
}

func (a app) clean() error {
	if err := a.cleanWeb(); err != nil {
		return err
	}
	for _, path := range []string{a.binary(), a.binary() + "-run", a.testBinary(), a.wasiBinary(), a.webBinary()} {
		info, err := os.Lstat(a.abs(path))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if info.IsDir() {
			continue
		}
		if err := os.Remove(a.abs(path)); err != nil {
			return err
		}
	}
	return removeEmptyDir(a.abs(a.output))
}

func removeEmptyDir(path string) error {
	err := syscall.Rmdir(path)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTEMPTY) || errors.Is(err, syscall.EEXIST) {
		return nil
	}
	return err
}

type fileStamp struct {
	modified time.Time
	size     int64
}

func (a app) watchFiles() (map[string]fileStamp, error) {
	files := make(map[string]fileStamp)
	err := filepath.WalkDir(a.abs(a.source), func(path string, entry fs.DirEntry, err error) error {
		if errors.Is(err, os.ErrNotExist) && path != a.abs(a.source) {
			return nil // An editor can remove a file between reading it and statting it.
		}
		if err != nil {
			return err
		}
		if entry.IsDir() && (path == a.abs(a.output) || entry.Name() == ".git") {
			return filepath.SkipDir
		}
		if entry.Type().IsRegular() && filepath.Ext(path) == ".odin" {
			info, err := entry.Info()
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			files[path] = fileStamp{info.ModTime(), info.Size()}
		}
		return nil
	})
	return files, err
}

func (a app) watch(ctx context.Context) error {
	files, err := a.watchFiles()
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no .odin files under %s", a.source)
	}
	if !executable(a.tool("odin")) {
		return errors.New("Odin is not installed; run 'odin-project setup-odin'")
	}
	var cmd *exec.Cmd
	var done chan error
	stop := func() {
		if done != nil {
			_ = cmd.Cancel()
			<-done
			done = nil
		}
	}
	defer stop()
	start := func() error {
		cmd, err = a.runCommand(ctx, nil)
		if err != nil {
			return err
		}
		// Stop both the compiler and any program it started before restarting.
		cmd.Stdin = nil
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		process := cmd
		cmd.Cancel = func() error {
			if err := syscall.Kill(-process.Process.Pid, syscall.SIGKILL); errors.Is(err, syscall.ESRCH) {
				return os.ErrProcessDone
			} else {
				return err
			}
		}
		if err := cmd.Start(); err != nil {
			return err
		}
		result := make(chan error, 1)
		done = result
		go func() { result <- process.Wait() }()
		return nil
	}
	if err := start(); err != nil {
		return err
	}
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-done:
			done = nil
			if err != nil && ctx.Err() == nil {
				fmt.Fprintln(a.err, "watch:", err)
			}
		case <-ticker.C:
			current, err := a.watchFiles()
			if err != nil {
				return err
			}
			if !maps.Equal(files, current) {
				files = current
				stop()
				if len(files) > 0 && ctx.Err() == nil {
					if err := start(); err != nil {
						return err
					}
				}
			}
		}
	}
}
