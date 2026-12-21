package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

func (a app) setup(ctx context.Context, force bool) error {
	if err := a.installTool(ctx, "odin", force); err != nil {
		return err
	}
	return a.installTool(ctx, "ols", force)
}

func (a app) info(ctx context.Context) error {
	for _, arg := range []string{"version", "report"} {
		if err := a.odin(ctx, arg); err != nil {
			return err
		}
	}
	fmt.Fprintf(a.out, "OLS:     %s\nodinfmt: %s\n", a.tool("ols"), a.tool("odinfmt"))
	return nil
}

func (a app) doctor(ctx context.Context) error {
	fmt.Fprintf(a.out, "Project: %s (%s → %s)\nToolchain: %s\n", a.name, a.source, a.binary(), a.toolHome)
	missing := false
	check := func(name string, found, optional bool) {
		switch {
		case found:
			fmt.Fprintln(a.out, "  ✓", name)
		case optional:
			fmt.Fprintln(a.out, "  ○", name, "(optional)")
		default:
			fmt.Fprintln(a.out, "  ✗", name, "(missing)")
			missing = true
		}
	}
	for _, program := range []string{"cc", "git", "wasmtime"} {
		_, err := exec.LookPath(program)
		check(program, err == nil, program != "cc")
	}
	for _, tool := range []string{"odin", "ols", "odinfmt"} {
		check(tool, executable(a.tool(tool)), false)
	}
	for _, dir := range []string{"core", "builtin", "vendor/raylib"} {
		check(dir, isDir(a.tool(dir)), dir == "vendor/raylib")
	}
	webErr := a.checkWeb()
	if webErr != nil {
		fmt.Fprintf(a.out, "Web: %s (%v)\n", a.webString("builder"), webErr)
	} else {
		fmt.Fprintf(a.out, "Web: %s (inputs found)\n", a.webString("builder"))
	}
	if missing {
		return errors.New("install prerequisites, then run 'odin-project setup'")
	}
	if webErr != nil {
		return webErr
	}
	if err := a.odin(ctx, "version"); err != nil {
		return err
	}
	version := a.stamp("ols")
	if version == "" {
		version = "unknown"
	}
	fmt.Fprintln(a.out, "OLS:", version)
	return nil
}

func (a app) stamp(tool string) string {
	raw, _ := os.ReadFile(a.tool("." + tool + "-version"))
	return strings.TrimSpace(string(raw))
}

// An install or uninstall may only target an absent, empty, or recognizable
// toolchain directory, never the project, working directory, or home itself.
func (a app) safeToolHome() error {
	path := a.toolHome
	info, err := os.Lstat(path)
	if err == nil && !info.IsDir() {
		return fmt.Errorf("ODIN_HOME must be a directory, not a file or symlink: %s", path)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	resolved, err := resolveExisting(path)
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	home, err = resolveExisting(home)
	if err != nil {
		return err
	}
	cwd, err := projectRoot("", false)
	if err != nil {
		return err
	}
	if hasPart(resolved, ".git") || within(resolved, home) || within(resolved, a.root) || within(resolved, cwd) {
		return fmt.Errorf("unsafe ODIN_HOME: %s", path)
	}
	entries, err := os.ReadDir(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(entries) != 0 && !(isFile(a.tool("odin")) && isDir(a.tool("core"))) &&
		!(isFile(a.tool("ols")) && isDir(a.tool("builtin"))) {
		return fmt.Errorf("not an Odin toolchain: %s", path)
	}
	return nil
}

func (a app) uninstallToolchain() error {
	if err := a.safeToolHome(); err != nil {
		return err
	}
	if !isDir(a.toolHome) {
		fmt.Fprintln(a.out, "Toolchain is already absent.")
		return nil
	}
	target, err := filepath.EvalSymlinks(a.toolHome)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Remove the entire toolchain directory (%s)? [y/N] ", target)
	answer, err := bufio.NewReader(a.in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if !strings.EqualFold(strings.TrimSpace(answer), "y") {
		fmt.Fprintln(a.out, "Cancelled")
		return nil
	}
	if err := a.safeToolHome(); err != nil {
		return err
	}
	return os.RemoveAll(a.toolHome)
}

type toolRelease struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

var releaseHTTP = &http.Client{Timeout: 5 * time.Minute}

func releaseGet(ctx context.Context, url string) (io.ReadCloser, error) {
	var failure error
	for i := 0; i < 3; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Second * time.Duration(i)):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		res, err := releaseHTTP.Do(req)
		if err != nil {
			failure = err
			continue
		}
		if res.StatusCode == http.StatusOK {
			return res.Body, nil
		}
		res.Body.Close()
		failure = fmt.Errorf("GET %s: %s", url, res.Status)
		if res.StatusCode < 500 && res.StatusCode != http.StatusTooManyRequests {
			break
		}
	}
	return nil, failure
}

func releaseAsset(ctx context.Context, repo, version string, assetName func(string) string) (string, string, error) {
	endpoint := "latest"
	if version != "latest" {
		endpoint = "tags/" + version
	}
	body, err := releaseGet(ctx, "https://api.github.com/repos/"+repo+"/releases/"+endpoint)
	if err != nil {
		return "", "", err
	}
	defer body.Close()
	var release toolRelease
	if err := json.NewDecoder(io.LimitReader(body, 4<<20)).Decode(&release); err != nil {
		return "", "", err
	}
	if !releaseTag.MatchString(release.Tag) || (version != "latest" && release.Tag != version) {
		return "", "", fmt.Errorf("unexpected release tag: %q", release.Tag)
	}
	name := assetName(release.Tag)
	for _, asset := range release.Assets {
		if asset.Name == name && strings.HasPrefix(asset.URL, "https://github.com/") {
			return release.Tag, asset.URL, nil
		}
	}
	return "", "", fmt.Errorf("%s release %s has no asset %s", repo, release.Tag, name)
}

func (a app) installTool(ctx context.Context, tool string, force bool) error {
	if err := a.safeToolHome(); err != nil {
		return err
	}
	version, repo := a.odinVersion, "odin-lang/Odin"
	if tool == "ols" {
		version, repo = a.olsVersion, "DanielGavin/ols"
	}
	if !force && (version == "latest" || a.stamp(tool) == version) {
		if tool == "odin" && executable(a.tool("odin")) && isDir(a.tool("core")) {
			return a.odin(ctx, "version")
		}
		if tool == "ols" && executable(a.tool("ols")) && executable(a.tool("odinfmt")) && isDir(a.tool("builtin")) {
			fmt.Fprintln(a.out, "OLS and odinfmt already installed")
			return nil
		}
	}
	var odinPlatform, olsPlatform string
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "linux/amd64":
		odinPlatform, olsPlatform = "linux-amd64", "x86_64-unknown-linux-gnu"
	case "linux/arm64":
		odinPlatform, olsPlatform = "linux-arm64", "arm64-unknown-linux-gnu"
	case "darwin/arm64":
		odinPlatform, olsPlatform = "macos-arm64", "arm64-darwin"
	default:
		return fmt.Errorf("%s release installation is not supported on %s/%s", tool, runtime.GOOS, runtime.GOARCH)
	}
	tag, url, err := releaseAsset(ctx, repo, version, func(tag string) string {
		if tool == "ols" {
			return "ols-" + olsPlatform + ".zip"
		}
		return "odin-" + odinPlatform + "-" + tag + ".tar.gz"
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Downloading %s %s\n", tool, tag)
	parent := filepath.Dir(a.toolHome)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, "."+tool+"-stage-")
	if err != nil {
		return err
	}
	keepStage := false
	defer func() {
		if !keepStage {
			_ = os.RemoveAll(stage)
		}
	}()
	archive, unpack := filepath.Join(stage, "archive"), filepath.Join(stage, "unpack")
	body, err := releaseGet(ctx, url)
	if err != nil {
		return err
	}
	err = writeFile(archive, body, 0600)
	body.Close()
	if err != nil {
		return err
	}
	if err := os.Mkdir(unpack, 0755); err != nil {
		return err
	}
	var managed []string
	if tool == "odin" {
		if err := unpackTar(archive, unpack); err != nil {
			return err
		}
		if !executable(filepath.Join(unpack, "odin")) || !isDir(filepath.Join(unpack, "core")) {
			return errors.New("invalid Odin archive")
		}
		managed = []string{"odin", "core", "base", "vendor", "shared"}
		// Add bundled extras (e.g. examples) when they won't replace local files.
		entries, err := os.ReadDir(unpack)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			name := entry.Name()
			if slices.Contains(managed, name) || slices.Contains([]string{"ols", "odinfmt", "builtin", ".ols-version", ".odin-version"}, name) {
				continue
			}
			if _, err := os.Lstat(a.tool(name)); errors.Is(err, os.ErrNotExist) {
				managed = append(managed, name)
			} else if err != nil {
				return err
			}
		}
	} else {
		if err := unpackZip(archive, unpack); err != nil {
			return err
		}
		if !isDir(filepath.Join(unpack, "builtin")) {
			return errors.New("invalid OLS archive: missing builtin")
		}
		for _, name := range []string{"ols", "odinfmt"} {
			from, to := filepath.Join(unpack, name+"-"+olsPlatform), filepath.Join(unpack, name)
			if !isFile(from) {
				return fmt.Errorf("invalid OLS archive: missing %s", name)
			}
			if err := os.Rename(from, to); err != nil {
				return err
			}
			if err := os.Chmod(to, 0755); err != nil {
				return err
			}
		}
		managed = []string{"ols", "odinfmt", "builtin"}
	}
	stamp := "." + tool + "-version"
	if err := writeFile(filepath.Join(unpack, stamp), strings.NewReader(tag+"\n"), 0644); err != nil {
		return err
	}
	managed = append(managed, stamp)
	if err := a.safeToolHome(); err != nil {
		return err
	}
	keepStage, err = replaceToolFiles(a.toolHome, stage, unpack, managed, func() error {
		if tool == "odin" {
			return a.odin(ctx, "version")
		}
		return nil
	})
	if err == nil && tool == "ols" {
		fmt.Fprintln(a.out, "OLS and odinfmt installed")
	}
	return err
}

// Move managed files into place and restore them if any move or validation fails.
func replaceToolFiles(home, stage, unpack string, names []string, verify func() error) (keepStage bool, failure error) {
	backup := filepath.Join(stage, "previous")
	if err := os.Mkdir(backup, 0755); err != nil {
		return false, err
	}
	if err := os.MkdirAll(home, 0755); err != nil {
		return false, err
	}
	type change struct {
		name           string
		old, installed bool
	}
	changes := make([]change, 0, len(names))
	defer func() {
		if failure == nil {
			return
		}
		var undo error
		for _, c := range slices.Backward(changes) {
			path := filepath.Join(home, c.name)
			if c.installed {
				undo = errors.Join(undo, os.RemoveAll(path))
			}
			if c.old {
				undo = errors.Join(undo, os.Rename(filepath.Join(backup, c.name), path))
			}
		}
		if undo != nil {
			keepStage = true
			failure = errors.Join(failure, fmt.Errorf("could not restore toolchain; backups are in %s: %w", backup, undo))
		}
	}()
	for _, name := range names {
		path, next := filepath.Join(home, name), filepath.Join(unpack, name)
		changes = append(changes, change{name: name})
		c := &changes[len(changes)-1]
		if err := os.Rename(path, filepath.Join(backup, name)); err == nil {
			c.old = true
		} else if !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
		if err := os.Rename(next, path); err == nil {
			c.installed = true
		} else if !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
	}
	return false, verify()
}

func archiveName(name string) (string, error) {
	name = strings.TrimSuffix(strings.TrimPrefix(name, "./"), "/")
	if !fs.ValidPath(name) || name == "." || strings.Contains(name, "\\") {
		return "", fmt.Errorf("unsafe archive path: %q", name)
	}
	return name, nil
}

func unpackTar(archive, dest string) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gzipReader.Close()
	tr := tar.NewReader(gzipReader)
	var top string
	for {
		entry, err := tr.Next()
		if errors.Is(err, io.EOF) {
			// Read through the gzip trailer, so a bad checksum fails the install.
			_, err = io.Copy(io.Discard, gzipReader)
			return err
		}
		if err != nil {
			return err
		}
		if entry.Typeflag == tar.TypeDir && (entry.Name == "./" || entry.Name == ".") {
			continue
		}
		name, err := archiveName(entry.Name)
		if err != nil {
			return err
		}
		prefix, rel, ok := strings.Cut(name, "/")
		if top != "" && top != prefix {
			return errors.New("expected a single top-level directory in the Odin archive")
		}
		top = prefix
		if !ok && entry.Typeflag == tar.TypeDir {
			continue
		}
		if !ok {
			return fmt.Errorf("expected an enclosing directory for %s", name)
		}
		path := filepath.Join(dest, filepath.FromSlash(rel))
		switch entry.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(path, 0755)
		case tar.TypeReg:
			if err = os.MkdirAll(filepath.Dir(path), 0755); err == nil {
				err = writeFile(path, tr, entry.FileInfo().Mode().Perm()&0755|0600)
			}
		default:
			err = fmt.Errorf("unsupported archive member: %q", name)
		}
		if err != nil {
			return err
		}
	}
}

func unpackZip(archive, dest string) error {
	zipReader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer zipReader.Close()
	for _, entry := range zipReader.File {
		name, err := archiveName(entry.Name)
		if err != nil {
			return err
		}
		path := filepath.Join(dest, filepath.FromSlash(name))
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(path, 0755); err != nil {
				return err
			}
			continue
		}
		if !entry.Mode().IsRegular() {
			return fmt.Errorf("unsupported archive member: %q", name)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		in, err := entry.Open()
		if err != nil {
			return err
		}
		err = writeFile(path, in, 0644)
		in.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
