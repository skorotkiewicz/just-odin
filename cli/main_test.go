package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func newFixture(t *testing.T, manifest string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ODIN_HOME", filepath.Join(t.TempDir(), "tools"))
	t.Setenv("ODIN_VERSION", "latest")
	t.Setenv("OLS_VERSION", "latest")
	if manifest != "" {
		put(t, filepath.Join(root, manifestName), manifest, 0644)
	}
	return root
}

func put(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func invoke(t *testing.T, root string, args ...string) (string, error) {
	t.Helper()
	var output bytes.Buffer
	err := runCLI(t.Context(), console{strings.NewReader(""), &output, &output}, append([]string{"-C", root}, args...))
	return output.String(), err
}

func TestConfigAndPath(t *testing.T) {
	root := newFixture(t, `[project]
name = "hello"
source = 'my source'
output = 'my build'
[toolchain]
odin = 'dev-2025-06'
[web]
builder = "emscripten"
js_libraries = [
  "web/runtime.js", # multiline TOML
]
exports = []
`)
	t.Setenv("ODIN_VERSION", "dev-2026-10")
	t.Setenv("OLS_VERSION", "dev-2026-09")
	p, err := loadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	var config bytes.Buffer
	if err := p.writeConfig(&config); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(root, manifestName), config.String(), 0644)
	decoded, err := loadProject(root)
	if err != nil || !reflect.DeepEqual(p, decoded) {
		t.Fatalf("config didn't round trip: %+v, %v", decoded, err)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"path", "web_dir"}, filepath.Join(root, "my build", "hello-web")},
		{[]string{"path", "odin_home"}, filepath.Join(os.Getenv("ODIN_HOME")+"-versions", "dev-2026-10", "dev-2026-09")},
		{[]string{"config", "--get", "web.builder"}, "emscripten"},
		{[]string{"config", "--get", "web.exports"}, "[]"},
	} {
		if out, err := invoke(t, root, tc.args...); err != nil || out != tc.want+"\n" {
			t.Errorf("%v: got %q, %v; want %q", tc.args, out, err, tc.want)
		}
	}
	sub := filepath.Join(root, "my source", "sub")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sub)
	if found, err := projectRoot("", true); err != nil || found != root {
		t.Fatalf("root = %s, %v; want %s", found, err, root)
	}
}

func TestRejectBadManifest(t *testing.T) {
	for _, manifest := range []string{
		"web = []",
		"[project]\nname = '../escape'",
		"[project]\noutput = '.'",
		"[project]\noutput = 'src/nested'",
		"[project]\nsource = 'build/inside'",
		"[project]\nsource = 'src/../other'",
		"[project]\noutput = 'linked/out'",
		"[web]\nbuilder = 'custom'",
		"[web]\nbuilder = 'custom'\nscript = 'linked/outside.sh'",
		"[web]\nbuilder = 'emscripten'\nexports = ['foo-bar']",
		"[web]\nbuilder = 'emscripten'\njs_libraries = [true]",
		"[web]\nbuilder = 'odin'\nshell = 'web/index.html'",
	} {
		t.Run(manifest, func(t *testing.T) {
			root := newFixture(t, manifest)
			if err := os.Symlink(t.TempDir(), filepath.Join(root, "linked")); err != nil {
				t.Fatal(err)
			}
			if _, err := loadProject(root); err == nil {
				t.Fatal("accepted an invalid manifest")
			}
		})
	}
}

func TestNativeArguments(t *testing.T) {
	root := newFixture(t, "[project]\nname = 'demo'\nsource = 'my src'\noutput = 'my build'\n")
	put(t, filepath.Join(os.Getenv("ODIN_HOME"), "odin"), "#!/bin/sh\nprintf '%s\\n' \"$PWD\" \"$@\"\n", 0755)
	for _, tc := range []struct {
		args, want []string
	}{
		{[]string{"b"}, []string{"build", "my src", "-out:my build/demo", "-o:speed"}},
		{[]string{"r", "--", "--flag", "foo bar", "$(false)"}, []string{"run", "my src", "-out:my build/demo-run", "-debug", "--", "--flag", "foo bar", "$(false)"}},
		{[]string{"t", "-define:TEST=1"}, []string{"test", "my src", "-out:my build/demo-test", "-define:TEST=1"}},
		{[]string{"build-wasi"}, []string{"build", "my src", "-out:my build/demo-wasi.wasm", "-target:wasi_wasm32", "-o:size"}},
	} {
		out, err := invoke(t, root, tc.args...)
		want := strings.Join(append([]string{root}, tc.want...), "\n") + "\n"
		if err != nil || out != want {
			t.Errorf("%v: got %q, %v; want %q", tc.args, out, err, want)
		}
	}
	if _, err := invoke(t, root, "build", "unexpected"); err == nil {
		t.Fatal("accepted unexpected command arguments")
	}
}

func TestInitAndFormatting(t *testing.T) {
	root := newFixture(t, "[project]\nname = 'demo'\nsource = 'source code'\noutput = 'artifacts'\n")
	ignore := filepath.Join(root, ".gitignore")
	put(t, ignore, "keep-me", 0644)
	if _, err := invoke(t, root, "init", "raylib", "--no-setup"); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "source code")
	if !strings.Contains(read(t, filepath.Join(src, "main.odin")), `rl.InitWindow(800, 450, "demo")`) {
		t.Fatal("missing raylib starter")
	}
	if !strings.Contains(read(t, filepath.Join(root, "ols.json")), `"source code"`) {
		t.Fatal("incorrect source path in ols.json")
	}
	path := filepath.Join(src, "main.odin")
	put(t, path, "local edit", 0644)
	if _, err := invoke(t, root, "init", "--no-setup"); err != nil {
		t.Fatal(err)
	}
	if read(t, path) != "local edit" || read(t, ignore) != "keep-me\n/artifacts/\n" {
		t.Fatal("init overwrote or duplicated project files")
	}
	put(t, filepath.Join(src, "nested", "keep.odin"), "nested", 0644)
	put(t, filepath.Join(os.Getenv("ODIN_HOME"), "odinfmt"), `#!/bin/sh
if [ "$1" = "-w" ]; then
  printf 'formatted\n' > "$2"
else
  printf 'formatted\n'
fi
`, 0755)
	out, err := invoke(t, root, "fmt-check")
	if err == nil || !strings.Contains(out, "+formatted") || read(t, path) != "local edit" {
		t.Fatalf("fmt-check: %q, %v", out, err)
	}
	if _, err := invoke(t, root, "f"); err != nil {
		t.Fatal(err)
	}
	if read(t, path) != "formatted\n" || read(t, filepath.Join(src, "nested", "keep.odin")) != "nested" {
		t.Fatal("format didn't limit its edits to the selected package")
	}
	if _, err := invoke(t, root, "fmt-check"); err != nil {
		t.Fatal(err)
	}
}

func TestInitWebBuilderForStarter(t *testing.T) {
	for _, starter := range []struct{ kind, builder string }{{"cli", "odin"}, {"raylib", "emscripten"}} {
		t.Run(starter.kind, func(t *testing.T) {
			root := newFixture(t, "")
			if _, err := invoke(t, root, "init", starter.kind, "--no-setup"); err != nil {
				t.Fatal(err)
			}
			p, err := loadProject(root)
			if err != nil {
				t.Fatal(err)
			}
			if got := p.web["builder"]; got != starter.builder {
				t.Fatalf("web builder = %v; want %s", got, starter.builder)
			}
			shell := filepath.Join(root, "web", "index.html")
			if starter.kind == "cli" {
				if isFile(shell) {
					t.Fatal("CLI starter should not need a browser shell")
				}
				return
			}
			want := map[string]any{"builder": "emscripten", "shell": "web/index.html", "libraries": []string{"raylib"}, "exports": []string{"web_start"}}
			if !reflect.DeepEqual(p.web, want) {
				t.Fatalf("raylib web settings = %#v; want %#v", p.web, want)
			}
			if html := read(t, shell); !strings.Contains(html, `<canvas id="canvas"`) || !strings.Contains(html, `{{{ SCRIPT }}}`) {
				t.Fatal("missing Emscripten canvas or script placeholder")
			}
			if src := read(t, filepath.Join(root, p.source, "browser.odin")); !strings.Contains(src, "emscripten_set_main_loop(web_frame, 0, 0)") {
				t.Fatal("raylib starter did not generate a browser frame loop")
			}
		})
	}
}
