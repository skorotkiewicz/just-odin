#compdef odn
# Install as _odn in a directory on fpath before calling compinit.
{{template "candidates.sh" .}}
local candidates_text
local -a candidates
if (( CURRENT == 3 )) && [[ ${words[2]} == -C ]]; then
    _directories
    return
fi
candidates_text=$(_odn_candidates "${(@)words[2,CURRENT-1]}")
[[ -n $candidates_text ]] || return 1
candidates=("${(@f)candidates_text}")
_describe 'odn' candidates
