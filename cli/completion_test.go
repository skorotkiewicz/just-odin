package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompletionScripts(t *testing.T) {
	root := newFixture(t, "not valid TOML") // Completion must work outside of a configured project.
	for _, shell := range []string{"bash", "zsh"} {
		out, err := invoke(t, root, "completions", shell)
		if err != nil {
			t.Fatal(err)
		}
		for name := range commandNames {
			if !strings.Contains(out, "'"+name+":") {
				t.Errorf("%s script is missing command %q", shell, name)
			}
		}
	}
	if _, err := invoke(t, root, "completions", "unsupported"); err == nil {
		t.Fatal("accepted an unsupported shell")
	}
}

func TestBashCompletionCandidates(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("requires Bash")
	}
	root := newFixture(t, "")
	out, err := invoke(t, root, "completions", "bash")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "odn.bash")
	put(t, path, out, 0644)
	for _, tc := range []struct {
		words []string
		want  string
	}{
		{[]string{"odn", "build-s"}, "build-size\n"},
		{[]string{"odn", "-C", "project with spaces", "bu"}, "build\nbuild-debug\nbuild-size\nbuild-native\nbuild-release\nbuild-wasi\nbuild-wasm\n"},
		{[]string{"odn", "init", "--no-setup", ""}, "cli\nraylib\n"},
		{[]string{"odn", "init", "raylib", "--n"}, "--no-setup\n"},
		{[]string{"odn", "config", "--get", "web.b"}, "web.builder\n"},
		{[]string{"odn", "run", "--", "--"}, ""},
	} {
		args := append([]string{"-ec", `
source "$1"
shift
COMP_WORDS=("$@")
COMP_CWORD=$(($# - 1))
_odn_complete
for candidate in "${COMPREPLY[@]}"; do printf '%s\n' "$candidate"; done
`, "_", path}, tc.words...)
		result, err := exec.CommandContext(t.Context(), bash, args...).CombinedOutput()
		if err != nil || string(result) != tc.want {
			t.Errorf("words %q: got %q (%v), want %q", tc.words, result, err, tc.want)
		}
	}
}
