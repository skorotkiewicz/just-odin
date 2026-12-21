package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCustomWebOutputOwnership(t *testing.T) {
	root := newFixture(t, `[project]
name = 'demo'
[web]
builder = 'custom'
script = 'web/build site.sh'
`)
	script := filepath.Join(root, "web", "build site.sh")
	put(t, script, `set -eu
[ "$2" = src ]
mkdir -p "$3/assets"
printf first > "$3/index.html"
printf old > "$3/assets/old.js"
`, 0644)
	dest := filepath.Join(root, "build", "demo-web")
	index := filepath.Join(dest, "index.html")
	put(t, index, "unmanaged", 0644)
	if _, err := invoke(t, root, "build-wasm"); err == nil || !strings.Contains(err.Error(), "unmanaged") {
		t.Fatalf("refusal of unmanaged site: %v", err)
	}
	if _, err := invoke(t, root, "clean"); err != nil || read(t, index) != "unmanaged" {
		t.Fatalf("clean unmanaged site: %v", err)
	}
	if err := os.RemoveAll(dest); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke(t, root, "build-wasm"); err != nil {
		t.Fatal(err)
	}
	if got := read(t, index); got != "first" {
		t.Fatalf("index: %q", got)
	}
	local := filepath.Join(dest, "keep.txt")
	put(t, local, "keep", 0644)
	put(t, script, `printf broken > "$3/index.html"; exit 9`, 0644)
	if _, err := invoke(t, root, "build-wasm"); err == nil || read(t, index) != "first" {
		t.Fatal("failed build replaced published files")
	}
	put(t, script, `printf second > "$3/index.html"; printf bad > "$3/keep.txt"`, 0644)
	if _, err := invoke(t, root, "build-wasm"); err == nil || read(t, index) != "first" || read(t, local) != "keep" {
		t.Fatal("build did not protect unrelated files before publishing")
	}
	put(t, script, `printf second > "$3/index.html"`, 0644)
	if _, err := invoke(t, root, "build-wasm"); err != nil {
		t.Fatal(err)
	}
	if read(t, index) != "second" || isDir(filepath.Join(dest, "assets")) {
		t.Fatal("stale files remained after rebuilding")
	}
	if _, err := invoke(t, root, "clean"); err != nil || isFile(index) || read(t, local) != "keep" {
		t.Fatalf("cleanup did not preserve unrelated files: %v", err)
	}
	if _, err := invoke(t, root, "build-wasm"); err != nil {
		t.Fatalf("rebuild after clean: %v", err)
	}
	outside := filepath.Join(root, "build", "outside")
	put(t, outside, "do not remove", 0644)
	put(t, filepath.Join(dest, webMarker), `["../outside"]`, 0644)
	if _, err := invoke(t, root, "clean"); err == nil || read(t, outside) != "do not remove" {
		t.Fatal("clean accepted an unsafe marker entry")
	}
}
