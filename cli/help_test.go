package main

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
)

func TestHelpLayoutAndColor(t *testing.T) {
	var plain, styled bytes.Buffer
	if err := writeHelp(&plain, false); err != nil {
		t.Fatal(err)
	}
	if err := writeHelp(&styled, true); err != nil {
		t.Fatal(err)
	}
	ansi := regexp.MustCompile(`\x1b\[[0-9;]+m`)
	if ansi.Match(plain.Bytes()) || !ansi.Match(styled.Bytes()) {
		t.Fatal("expected ANSI styles only in colored help")
	}
	if got := ansi.ReplaceAllString(styled.String(), ""); got != plain.String() {
		t.Fatal("colored output changed the layout")
	}
	for _, group := range []string{"project", "toolchain", "build", "run", "quality"} {
		if !strings.Contains(plain.String(), "\n    ["+group+"]\n") {
			t.Errorf("help is missing group %s", group)
		}
	}
	column := -1
	for line := range strings.SplitSeq(plain.String(), "\n") {
		if idx := strings.Index(line, "# "); idx != -1 {
			if column == -1 {
				column = idx
			} else if idx != column {
				t.Errorf("description isn't aligned: %s", line)
			}
		}
	}
	if column < 0 || !strings.Contains(plain.String(), "[alias: b]") {
		t.Fatal("help is missing descriptions or aliases")
	}
}
