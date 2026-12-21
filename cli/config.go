package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const manifestName = "odin-project.toml"

var (
	invalidName = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)
	projectName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
	releaseTag  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.+-]*$`)
	projectPath = regexp.MustCompile(`^[A-Za-z0-9_./ -]+$`)
	webExport   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

type project struct {
	root, name, source, output string
	odinVersion, olsVersion    string
	toolHome                   string
	web                        map[string]any
}

func loadProject(root string) (project, error) {
	p, err := readProject(root)
	if err != nil {
		return project{}, fmt.Errorf("%s: %w", manifestName, err)
	}
	return p, nil
}

func readProject(root string) (project, error) {
	var data map[string]any
	raw, err := os.ReadFile(filepath.Join(root, manifestName))
	switch {
	case err == nil:
		if err := toml.Unmarshal(raw, &data); err != nil {
			return project{}, err
		}
	case !errors.Is(err, os.ErrNotExist):
		return project{}, err
	}
	tables := map[string]map[string]any{}
	for _, name := range []string{"project", "toolchain", "web"} {
		if value, ok := data[name]; ok {
			table, ok := value.(map[string]any)
			if !ok {
				return project{}, fmt.Errorf("[%s] must be a table", name)
			}
			tables[name] = table
		}
	}
	p := project{root: root}
	name := strings.Trim(invalidName.ReplaceAllString(filepath.Base(root), "-"), ".-")
	if name == "" {
		name = "app"
	}
	if p.name, err = setting(tables["project"], "project", "name", name); err != nil {
		return p, err
	}
	if !projectName.MatchString(p.name) {
		return p, errors.New("project.name must be a filename like my-app")
	}
	if p.source, err = projectDirectory(root, tables["project"], "source", "src"); err != nil {
		return p, err
	}
	if p.output, err = projectDirectory(root, tables["project"], "output", "build"); err != nil {
		return p, err
	}
	if p.output == "." || within(p.output, p.source) || (p.source != "." && within(p.source, p.output)) {
		return p, errors.New("project.output must be outside project.source and not contain it (and cannot be the project root)")
	}
	if p.odinVersion, err = toolVersion(tables["toolchain"], "odin"); err != nil {
		return p, err
	}
	if p.olsVersion, err = toolVersion(tables["toolchain"], "ols"); err != nil {
		return p, err
	}
	home, ok := os.LookupEnv("ODIN_HOME")
	if !ok {
		home, err = os.UserHomeDir()
		if err != nil {
			return p, err
		}
		home = filepath.Join(home, "odin-dev")
	}
	if !filepath.IsAbs(home) {
		return p, errors.New("ODIN_HOME must be an absolute path")
	}
	p.toolHome = filepath.Clean(home)
	if p.odinVersion != "latest" || p.olsVersion != "latest" {
		p.toolHome = filepath.Join(p.toolHome+"-versions", p.odinVersion, p.olsVersion)
	}
	p.web, err = readWeb(root, tables["web"])
	return p, err
}

func setting(table map[string]any, section, key, fallback string) (string, error) {
	value, ok := table[key]
	if !ok {
		return fallback, nil
	}
	if s, ok := value.(string); ok && strings.TrimSpace(s) != "" {
		return s, nil
	}
	return "", fmt.Errorf("%s.%s must be a non-empty string", section, key)
}

func projectDirectory(root string, table map[string]any, key, fallback string) (string, error) {
	raw, err := setting(table, "project", key, fallback)
	if err != nil {
		return "", err
	}
	if !validProjectPath(raw) {
		return "", fmt.Errorf("invalid project.%s: %q must be a path inside the project, outside .git", key, raw)
	}
	dir := filepath.Clean(raw)
	if err := checkPath(root, dir, true); err != nil {
		return "", fmt.Errorf("project.%s: %w", key, err)
	}
	return dir, nil
}

func validProjectPath(path string) bool {
	return strings.TrimSpace(path) != "" && projectPath.MatchString(path) && !filepath.IsAbs(path) &&
		!hasPart(path, "..") && !hasPart(path, ".git") && !strings.HasPrefix(filepath.Clean(path), "-")
}

func hasPart(path, part string) bool {
	for _, name := range strings.Split(filepath.ToSlash(path), "/") {
		if name == part {
			return true
		}
	}
	return false
}

func within(parent, path string) bool {
	rel, err := filepath.Rel(parent, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// checkPath rejects symlinks, non-directory parents, and non-regular files.
// A missing component is fine: callers can create it later.
func checkPath(base, rel string, directory bool) error {
	if rel == "." {
		return nil
	}
	parts := strings.Split(rel, string(filepath.Separator))
	for i, part := range parts {
		base = filepath.Join(base, part)
		info, err := os.Lstat(base)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("cannot traverse a symlink: %s", base)
		}
		if i < len(parts)-1 || directory {
			if !info.IsDir() {
				return fmt.Errorf("not a directory: %s", base)
			}
		} else if !info.Mode().IsRegular() {
			return fmt.Errorf("not a regular file: %s", base)
		}
	}
	return nil
}

func toolVersion(table map[string]any, tool string) (string, error) {
	value, err := setting(table, "toolchain", tool, "latest")
	if err != nil {
		return "", err
	}
	if override, ok := os.LookupEnv(strings.ToUpper(tool) + "_VERSION"); ok {
		value = override
	}
	if !releaseTag.MatchString(value) {
		return "", fmt.Errorf("invalid %s release tag: %q", tool, value)
	}
	return value, nil
}

func readWeb(root string, table map[string]any) (map[string]any, error) {
	builder, err := setting(table, "web", "builder", "odin")
	if err != nil {
		return nil, err
	}
	var supported []string
	switch builder {
	case "odin":
	case "emscripten":
		supported = []string{"shell", "libraries", "js_libraries", "exports"}
	case "custom":
		supported = []string{"script"}
		if _, ok := table["script"]; !ok {
			return nil, errors.New("web.script is required for the custom builder")
		}
	default:
		return nil, errors.New("web.builder must be odin, emscripten, or custom")
	}
	web := map[string]any{"builder": builder}
	for _, key := range supported {
		raw, ok := table[key]
		if !ok {
			continue
		}
		if key == "script" || key == "shell" {
			value, err := setting(table, "web", key, "")
			if err != nil {
				return nil, err
			}
			if err := validateWebPath(root, key, value); err != nil {
				return nil, err
			}
			web[key] = value
			continue
		}
		items, ok := raw.([]any)
		if !ok {
			return nil, fmt.Errorf("web.%s must be an array of non-empty strings", key)
		}
		values := make([]string, 0, len(items))
		for _, item := range items {
			value, ok := item.(string)
			if !ok || strings.TrimSpace(value) == "" {
				return nil, fmt.Errorf("web.%s must be an array of non-empty strings", key)
			}
			if key == "exports" {
				if !webExport.MatchString(value) {
					return nil, fmt.Errorf("invalid web export: %q", value)
				}
			} else if key != "libraries" || value != "raylib" {
				if err := validateWebPath(root, key, value); err != nil {
					return nil, err
				}
			}
			values = append(values, value)
		}
		web[key] = values
	}
	var unknown []string
	for key := range table {
		if _, ok := web[key]; !ok {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) != 0 {
		sort.Strings(unknown)
		return nil, fmt.Errorf("unsupported [web] settings for %s: %s", builder, strings.Join(unknown, ", "))
	}
	return web, nil
}

func validateWebPath(root, key, path string) error {
	if !validProjectPath(path) {
		return fmt.Errorf("invalid project-relative path in web.%s: %q", key, path)
	}
	resolved, err := resolveExisting(filepath.Join(root, path))
	if err != nil {
		return fmt.Errorf("web.%s: %w", key, err)
	}
	if !within(root, resolved) {
		return fmt.Errorf("web.%s path leaves the project: %q", key, path)
	}
	return nil
}

// Like EvalSymlinks, but allow a tail of components that don't exist yet.
func resolveExisting(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if !errors.Is(err, os.ErrNotExist) {
		return resolved, err
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("broken symlink: %s", path)
	}
	parent := filepath.Dir(path)
	if path == parent {
		return "", err
	}
	resolved, err = resolveExisting(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(resolved, filepath.Base(path)), nil
}

type configDocument struct {
	Project   map[string]string `toml:"project"`
	Toolchain map[string]string `toml:"toolchain"`
	Web       map[string]any    `toml:"web"`
}

func (p project) config() configDocument {
	return configDocument{
		Project:   map[string]string{"name": p.name, "source": p.source, "output": p.output},
		Toolchain: map[string]string{"odin": p.odinVersion, "ols": p.olsVersion},
		Web:       p.web,
	}
}

func (p project) writeConfig(out io.Writer) error {
	return toml.NewEncoder(out).SetIndentTables(false).Encode(p.config())
}

func (p project) writeSetting(out io.Writer, key string) error {
	section, setting, _ := strings.Cut(key, ".")
	cfg := p.config()
	var value any
	var ok bool
	switch section {
	case "project":
		value, ok = cfg.Project[setting]
	case "toolchain":
		value, ok = cfg.Toolchain[setting]
	case "web":
		value, ok = cfg.Web[setting]
	}
	if !ok {
		return fmt.Errorf("unknown or unset setting %q", key)
	}
	if s, ok := value.(string); ok {
		_, err := fmt.Fprintln(out, s)
		return err
	}
	data, err := toml.Marshal(map[string]any{setting: value})
	if err != nil {
		return err
	}
	_, err = io.WriteString(out, strings.TrimPrefix(string(data), setting+" = "))
	return err
}

func (p project) abs(rel string) string { return filepath.Join(p.root, rel) }
func (p project) binary() string        { return filepath.Join(p.output, p.name) }
func (p project) testBinary() string    { return p.binary() + "-test" }
func (p project) wasiBinary() string    { return p.binary() + "-wasi.wasm" }
func (p project) webBinary() string     { return p.binary() + "-web.wasm" }
func (p project) webDir() string        { return p.binary() + "-web" }
func (p project) tool(name string) string {
	return filepath.Join(p.toolHome, name)
}

func (p project) path(name string) (string, error) {
	switch name {
	case "root":
		return p.root, nil
	case "odin_home":
		return p.toolHome, nil
	case "odin", "ols", "odinfmt":
		return p.tool(name), nil
	}
	paths := map[string]string{
		"source": p.source, "out": p.output, "output": p.output, "binary": p.binary(),
		"test_binary": p.testBinary(), "wasi_binary": p.wasiBinary(), "web_binary": p.webBinary(), "web_dir": p.webDir(),
	}
	if path, ok := paths[name]; ok {
		return p.abs(path), nil
	}
	return "", usageError(fmt.Sprintf("unknown path %q (use root, source, output, binary, test_binary, wasi_binary, web_binary, web_dir, odin_home, odin, ols or odinfmt)", name))
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
