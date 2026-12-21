package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestToolchainPathProtection(t *testing.T) {
	root := newFixture(t, "")
	for _, target := range []string{root, filepath.Dir(root), filepath.Join(root, "unrelated"), filepath.Join(root, ".git", "tools")} {
		t.Setenv("ODIN_HOME", target)
		if filepath.Base(target) == "unrelated" {
			put(t, filepath.Join(target, "important"), "user data", 0644)
		}
		p, err := loadProject(root)
		if err != nil {
			t.Fatal(err)
		}
		a := app{project: p}
		if err := a.safeToolHome(); err == nil {
			t.Errorf("accepted unsafe toolchain path %s", target)
		}
	}
}

func TestToolchainReplacementRollsBack(t *testing.T) {
	tmp := t.TempDir()
	home, stage := filepath.Join(tmp, "home"), filepath.Join(tmp, "stage")
	unpack := filepath.Join(stage, "unpack")
	put(t, filepath.Join(home, "odin"), "old Odin", 0755)
	put(t, filepath.Join(home, "ols"), "keep OLS", 0755)
	put(t, filepath.Join(unpack, "odin"), "new Odin", 0755)
	put(t, filepath.Join(unpack, "core", "package.odin"), "new core", 0644)
	original := errors.New("compiler verification failed")
	keep, err := replaceToolFiles(home, stage, unpack, []string{"odin", "core"}, func() error {
		if read(t, filepath.Join(home, "odin")) != "new Odin" {
			t.Error("new compiler not installed before verification")
		}
		return original
	})
	if keep || !errors.Is(err, original) || read(t, filepath.Join(home, "odin")) != "old Odin" ||
		read(t, filepath.Join(home, "ols")) != "keep OLS" || isDir(filepath.Join(home, "core")) {
		t.Fatalf("rollback did not restore old files, keep=%t: %v", keep, err)
	}
}

func TestReleaseArchiveExtraction(t *testing.T) {
	root := t.TempDir()
	makeArchive := func(name string, archive func(io.Writer) error) string {
		t.Helper()
		path := filepath.Join(root, name)
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(archive(file), file.Close()); err != nil {
			t.Fatal(err)
		}
		return path
	}
	makeTar := func(w io.Writer, name string) error {
		gz := gzip.NewWriter(w)
		tw := tar.NewWriter(gz)
		err := tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0755, Size: 4})
		if err == nil {
			_, err = io.WriteString(tw, "data")
		}
		return errors.Join(err, tw.Close(), gz.Close())
	}
	out := filepath.Join(root, "unpack")
	path := makeArchive("odin.tar.gz", func(w io.Writer) error { return makeTar(w, "odin-linux-amd64/odin") })
	if err := unpackTar(path, out); err != nil || !executable(filepath.Join(out, "odin")) {
		t.Fatalf("extract compiler: %v", err)
	}
	invalid := makeArchive("bad.tar.gz", func(w io.Writer) error { return makeTar(w, "odin-linux-amd64/../escape") })
	if err := unpackTar(invalid, out); err == nil || isFile(filepath.Join(root, "escape")) {
		t.Fatal("tar extractor accepted a path outside the installation")
	}
	zipPath := makeArchive("ols.zip", func(w io.Writer) error {
		zw := zip.NewWriter(w)
		entry, err := zw.Create("builtin/builtin.odin")
		if err == nil {
			_, err = io.WriteString(entry, "package builtin")
		}
		return errors.Join(err, zw.Close())
	})
	if err := unpackZip(zipPath, out); err != nil || read(t, filepath.Join(out, "builtin", "builtin.odin")) != "package builtin" {
		t.Fatalf("extract OLS builtin assets: %v", err)
	}
}
