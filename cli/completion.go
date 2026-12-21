package main

import (
	"embed"
	"io"
	"strings"
	"text/template"
)

//go:embed completions/*
var completionFiles embed.FS

var completionScripts = template.Must(template.New("completions").Funcs(template.FuncMap{
	"quote": func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" },
}).ParseFS(completionFiles, "completions/*"))

func writeCompletions(out io.Writer, args []string) error {
	if len(args) != 1 || (args[0] != "bash" && args[0] != "zsh") {
		return usageError("usage: odn completions bash|zsh")
	}
	var candidates []string
	for _, group := range helpGroups {
		for _, cmd := range group.commands {
			candidates = append(candidates, cmd.name+":"+cmd.description)
			if cmd.alias != "" {
				candidates = append(candidates, cmd.alias+":Alias for "+cmd.name)
			}
		}
	}
	return completionScripts.ExecuteTemplate(out, "odn."+args[0], candidates)
}
