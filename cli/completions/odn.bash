# Bash completion for odn. Load with: source <(odn completions bash)
{{template "candidates.sh" .}}
_odn_complete() {
    local cur=${COMP_WORDS[COMP_CWORD]} candidate
    COMPREPLY=()
    if [[ $COMP_CWORD == 2 && ${COMP_WORDS[1]} == -C ]]; then
        while IFS= read -r candidate; do
            COMPREPLY+=("$candidate")
        done < <(compgen -d -- "$cur")
        if [[ ${#COMPREPLY[@]} -gt 0 ]] && type compopt >/dev/null 2>&1; then
            compopt -o filenames
        fi
        return 0
    fi
    while IFS= read -r candidate; do
        candidate=${candidate%%:*}
        if [[ $candidate == "$cur"* ]]; then
            COMPREPLY+=("$candidate")
        fi
    done < <(_odn_candidates "${COMP_WORDS[@]:1:COMP_CWORD-1}")
}

if type compopt >/dev/null 2>&1; then
    complete -F _odn_complete odn
else
    complete -o filenames -F _odn_complete odn
fi
