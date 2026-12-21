# Accept only words before the cursor; the shell filters by the current word.
_odn_candidates() {
    local used_dir='' used_template='' used_no_setup='' arg
    if [ "${1-}" = -C ]; then
        [ "$#" -ge 2 ] || return 0
        shift 2
        used_dir=1
    fi
    if [ "$#" -eq 0 ]; then
        if [ -z "$used_dir" ]; then
            printf '%s\n' '-C:Choose the project directory'
        fi
        printf '%s\n' 'help:Show help' '--help:Show help' '-h:Show help'{{ range . }} \
            {{ quote . }}{{ end }}
        return 0
    fi
    case "$1" in
        init)
            shift
            for arg; do
                case "$arg" in
                    cli|raylib) used_template=1 ;;
                    --no-setup) used_no_setup=1 ;;
                esac
            done
            if [ -z "$used_template" ]; then
                printf '%s\n' 'cli:Command-line starter' 'raylib:Raylib starter'
            fi
            if [ -z "$used_no_setup" ]; then
                printf '%s\n' '--no-setup:Skip toolchain installation'
            fi
            ;;
        setup-odin|setup-ols)
            if [ "$#" -eq 1 ]; then
                printf '%s\n' '--force:Reinstall the selected release'
            fi
            ;;
        config)
            if [ "$#" -eq 1 ]; then
                printf '%s\n' '--get:Print one setting'
            elif [ "$#" -eq 2 ] && [ "$2" = --get ]; then
                printf '%s\n' project.name project.source project.output toolchain.odin toolchain.ols \
                    web.builder web.shell web.libraries web.js_libraries web.exports web.script
            fi
            ;;
        path)
            if [ "$#" -eq 1 ]; then
                printf '%s\n' root source output out binary test_binary wasi_binary web_binary web_dir odin_home odin ols odinfmt
            fi
            ;;
        completions)
            if [ "$#" -eq 1 ]; then
                printf '%s\n' bash zsh
            fi
            ;;
    esac
}
