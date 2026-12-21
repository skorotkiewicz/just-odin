package main

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed all:templates
var templates embed.FS

func (a app) initProject(ctx context.Context, kind string) error {
	if err := os.MkdirAll(a.abs(a.source), 0755); err != nil {
		return err
	}
	entries, err := os.ReadDir(a.abs(a.source))
	if err != nil {
		return err
	}
	hasOdin := false
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == ".odin" {
			hasOdin = true
			break
		}
	}
	newRaylib := kind == "raylib" && !hasOdin
	if newRaylib {
		if err := checkPath(a.root, "web", true); err != nil {
			return err
		}
		// Use Emscripten to link raylib's static archive. createFile preserves
		// any manifest the user already has.
		a.web = map[string]any{
			"builder": "emscripten", "shell": "web/index.html",
			"libraries": []string{"raylib"}, "exports": []string{"web_start"},
		}
	}
	var cfg bytes.Buffer
	if err := a.writeConfig(&cfg); err != nil {
		return err
	}
	if err := a.createFile(manifestName, cfg.String()); err != nil {
		return err
	}
	if !hasOdin {
		if err := a.writeTemplates(kind, a.source); err != nil {
			return err
		}
	}
	if newRaylib {
		if err := os.MkdirAll(a.abs("web"), 0755); err != nil {
			return err
		}
		if err := a.writeTemplates("raylib-web", "web"); err != nil {
			return err
		}
	}
	if err := a.writeTemplates("project", "."); err != nil {
		return err
	}
	if err := a.addGitignore(); err != nil {
		return err
	}
	if _, err := exec.LookPath("git"); err == nil {
		inside := a.command(ctx, "git", "rev-parse", "--is-inside-work-tree")
		inside.Stderr, inside.Stdout = nil, nil
		if err := inside.Run(); err != nil {
			if err := a.command(ctx, "git", "init", "-q").Run(); err != nil {
				return err
			}
		}
	}
	fmt.Fprintln(a.out, "Project initialized")
	return nil
}

func (a app) writeTemplates(folder, dest string) error {
	base := "templates/" + folder
	entries, err := templates.ReadDir(base)
	if err != nil {
		return err
	}
	replace := strings.NewReplacer("{{name}}", a.name, "{{source}}", a.source, "{{out}}", a.output)
	for _, entry := range entries {
		data, err := templates.ReadFile(base + "/" + entry.Name())
		if err != nil {
			return err
		}
		if err := a.createFile(filepath.Join(dest, entry.Name()), replace.Replace(string(data))); err != nil {
			return err
		}
	}
	return nil
}

func (a app) createFile(rel, content string) error {
	err := writeFile(a.abs(rel), strings.NewReader(content), 0644)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err == nil {
		fmt.Fprintln(a.out, "Created", rel)
	}
	return err
}

func (a app) addGitignore() error {
	const name = ".gitignore"
	line := "/" + filepath.ToSlash(a.output) + "/"
	info, err := os.Lstat(a.abs(name))
	if errors.Is(err, os.ErrNotExist) {
		return a.createFile(name, line+"\n")
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	raw, err := os.ReadFile(a.abs(name))
	if err != nil {
		return err
	}
	for existing := range strings.SplitSeq(string(raw), "\n") {
		if strings.TrimSuffix(existing, "\r") == line {
			return nil
		}
	}
	if len(raw) != 0 && raw[len(raw)-1] != '\n' {
		line = "\n" + line
	}
	file, err := os.OpenFile(a.abs(name), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(file, line)
	return errors.Join(err, file.Close())
}
