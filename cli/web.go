package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const webMarker = ".just-odin"

func (a app) webString(key string) string { value, _ := a.web[key].(string); return value }
func (a app) webList(key string) []string { value, _ := a.web[key].([]string); return value }
func (a app) jsRuntime() string           { return a.tool("core/sys/wasm/js/odin.js") }

func (a app) webLibraries() []string {
	libs := slices.Clone(a.webList("libraries"))
	for i, lib := range libs {
		if lib == "raylib" {
			libs[i] = a.tool("vendor/raylib/wasm/libraylib.web.a")
		} else {
			libs[i] = a.abs(lib)
		}
	}
	return libs
}

func (a app) checkWeb() error {
	var inputs []string
	switch a.webString("builder") {
	case "odin":
		inputs = append(inputs, a.jsRuntime())
	case "emscripten":
		if _, err := exec.LookPath("emcc"); err != nil {
			return errors.New("missing emcc: activate Emscripten before building for the browser")
		}
		inputs = a.webLibraries()
		for _, lib := range a.webList("js_libraries") {
			inputs = append(inputs, a.abs(lib))
		}
	case "custom":
		if _, err := exec.LookPath("bash"); err != nil {
			return errors.New("the custom web builder requires Bash")
		}
	}
	for _, key := range []string{"shell", "script"} {
		if path := a.webString(key); path != "" {
			inputs = append(inputs, a.abs(path))
		}
	}
	for _, path := range inputs {
		if !isFile(path) {
			return fmt.Errorf("missing web input: %s", path)
		}
	}
	return nil
}

func (a app) buildSite(ctx context.Context, site, work string) error {
	wasm := filepath.Base(a.webBinary())
	switch a.webString("builder") {
	case "custom":
		return a.command(ctx, "bash", a.webString("script"), a.tool("odin"), a.source, site).Run()
	case "odin":
		if err := a.odin(ctx, "build", a.source, "-target:js_wasm32", "-o:size", "-out:"+filepath.Join(work, wasm)); err != nil {
			return err
		}
		for name, path := range map[string]string{wasm: filepath.Join(work, wasm), "odin.js": a.jsRuntime()} {
			if err := copyFile(filepath.Join(site, name), path); err != nil {
				return err
			}
		}
		html := fmt.Sprintf(`<!doctype html>
<meta charset="utf-8">
<title>%s</title>
<style>body{background:#111;color:#8f8;font:14px/1.4 monospace}</style>
<pre id="console"></pre>
<script src="odin.js"></script>
<script>
const output = document.getElementById('console');
odin.runWasm(%q, output).catch(err => { output.textContent += String(err); });
</script>
`, a.name, wasm)
		return os.WriteFile(filepath.Join(site, "index.html"), []byte(html), 0644)
	case "emscripten":
		obj := filepath.Join(work, "main.o")
		compile := []string{"build", a.source, "-target:freestanding_wasm32", "-build-mode:obj", "-no-entry-point", "-o:size"}
		link := append([]string{obj}, a.webLibraries()...)
		link = append(link, "-O2", "--no-entry", "-sSTACK_SIZE=2MB")
		if slices.Contains(a.webList("libraries"), "raylib") {
			compile = append(compile, "-define:RAYLIB_WASM_LIB=env.o")
			link = append(link, "-sUSE_GLFW=3")
		}
		if shell := a.webString("shell"); shell != "" {
			link = append(link, "--shell-file", a.abs(shell))
		}
		if exports := a.webList("exports"); len(exports) > 0 {
			link = append(link, "-sEXPORTED_FUNCTIONS=_"+strings.Join(exports, ",_"))
		}
		for _, library := range a.webList("js_libraries") {
			link = append(link, "--js-library", a.abs(library))
		}
		if err := a.odin(ctx, append(compile, "-out:"+obj)...); err != nil {
			return err
		}
		return a.command(ctx, "emcc", append(link, "-o", filepath.Join(site, "index.html"))...).Run()
	}
	return errors.New("unknown web builder")
}

func copyFile(dest, source string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	return writeFile(dest, in, 0644)
}

func writeFile(dest string, in io.Reader, mode fs.FileMode) error {
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// Keep the marker compatible with the Justfile, including older empty markers.
func (a app) managedWeb() (map[string]bool, bool, error) {
	files := make(map[string]bool)
	dest := a.abs(a.webDir())
	if _, err := os.Lstat(dest); errors.Is(err, os.ErrNotExist) {
		return files, true, nil
	} else if err != nil {
		return nil, false, err
	}
	if err := checkPath(a.root, filepath.Join(a.webDir(), webMarker), false); err != nil {
		return nil, false, nil
	}
	marker := filepath.Join(dest, webMarker)
	raw, err := os.ReadFile(marker)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var names []string
	if len(raw) == 0 {
		names = []string{"index.html", "odin.js", filepath.Base(a.webBinary())}
	} else if err := json.Unmarshal(raw, &names); err != nil || names == nil {
		return nil, false, fmt.Errorf("invalid web output list: %s", marker)
	}
	for _, rel := range names {
		if err := webOutputPath(dest, rel); err != nil {
			return nil, false, err
		}
		files[rel] = true
	}
	return files, true, nil
}

func webOutputPath(dest, rel string) error {
	if !fs.ValidPath(rel) || rel == "." || strings.SplitN(rel, "/", 2)[0] == webMarker {
		return fmt.Errorf("unsafe web output: %q", rel)
	}
	return checkPath(dest, filepath.FromSlash(rel), false)
}

func removeWebFiles(dest string, previous, keep map[string]bool) error {
	dirs := make(map[string]bool)
	for rel := range previous {
		if keep[rel] {
			continue
		}
		path := filepath.Join(dest, filepath.FromSlash(rel))
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		for parent := filepath.Dir(path); parent != dest; parent = filepath.Dir(parent) {
			dirs[parent] = true
		}
	}
	// Children sort after their parents, so remove in reverse order.
	for _, path := range slices.Backward(slices.Sorted(maps.Keys(dirs))) {
		if err := removeEmptyDir(path); err != nil {
			return err
		}
	}
	return nil
}

func writeWebMarker(dest string, files map[string]bool) error {
	names := slices.Sorted(maps.Keys(files))
	if names == nil {
		names = []string{}
	}
	raw, err := json.Marshal(names)
	if err != nil {
		return err
	}
	// Replace rather than truncate, so a pre-existing hard link isn't modified.
	file, err := os.CreateTemp(dest, ".marker-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(append(raw, '\n'))
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dest, webMarker))
}

func (a app) cleanWeb() error {
	previous, managed, err := a.managedWeb()
	if err != nil || !managed {
		return err
	}
	dest := a.abs(a.webDir())
	if err := removeWebFiles(dest, previous, nil); err != nil {
		return err
	}
	entries, err := os.ReadDir(dest)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(entries) != 1 || entries[0].Name() != webMarker {
		return writeWebMarker(dest, nil) // Keep allowing builds beside unrelated files.
	}
	if err := os.Remove(filepath.Join(dest, webMarker)); err != nil {
		return err
	}
	return removeEmptyDir(dest)
}

func (a app) buildWeb(ctx context.Context) error {
	if err := a.checkWeb(); err != nil {
		return err
	}
	previous, managed, err := a.managedWeb()
	if err != nil {
		return err
	}
	dest := a.abs(a.webDir())
	if !managed {
		return fmt.Errorf("refusing to overwrite unmanaged web directory: %s", dest)
	}
	if a.webString("builder") == "odin" {
		if err := checkPath(a.root, a.webBinary(), false); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(a.abs(a.output), 0755); err != nil {
		return err
	}
	work, err := os.MkdirTemp(a.abs(a.output), ".web-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	site := filepath.Join(work, "site")
	if err := os.Mkdir(site, 0755); err != nil {
		return err
	}
	if err := a.buildSite(ctx, site, work); err != nil {
		return err
	}
	if err := checkPath(work, filepath.Join("site", "index.html"), false); err != nil || !isFile(filepath.Join(site, "index.html")) {
		return errors.New("web builder must produce a regular index.html in its output directory")
	}
	files := make(map[string]bool)
	if err := fs.WalkDir(os.DirFS(site), ".", func(rel string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("non-regular file in web output: %s", rel)
		}
		if err := webOutputPath(dest, rel); err != nil {
			return err
		}
		if !previous[rel] && isFile(filepath.Join(dest, filepath.FromSlash(rel))) {
			return fmt.Errorf("refusing to replace unrelated web file: %s", rel)
		}
		files[rel] = true
		return nil
	}); err != nil {
		return err
	}
	for _, rel := range slices.Sorted(maps.Keys(files)) {
		path := filepath.Join(dest, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		if err := os.Rename(filepath.Join(site, filepath.FromSlash(rel)), path); err != nil {
			return err
		}
	}
	if err := removeWebFiles(dest, previous, files); err != nil {
		return err
	}
	if err := writeWebMarker(dest, files); err != nil {
		return err
	}
	if a.webString("builder") == "odin" {
		if err := os.Rename(filepath.Join(work, filepath.Base(a.webBinary())), a.abs(a.webBinary())); err != nil {
			return err
		}
	}
	fmt.Fprintf(a.out, "Browser build: %s\n", filepath.Join(a.webDir(), "index.html"))
	return nil
}

func parsePort(raw string) (int, error) {
	value, err := strconv.ParseUint(raw, 10, 16)
	return int(value), err
}

func (a app) serveWeb(ctx context.Context, port int) error {
	root, err := os.OpenRoot(a.abs(a.webDir()))
	if err != nil {
		return err
	}
	defer root.Close()
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return err
	}
	defer listener.Close()
	server := &http.Server{Handler: http.FileServerFS(root.FS()), ReadHeaderTimeout: 5 * time.Second}
	stop := context.AfterFunc(ctx, func() { _ = server.Close() })
	defer stop()
	fmt.Fprintf(a.out, "Serving http://%s (Ctrl-C to stop)\n", listener.Addr())
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
