# just-odin • Copy this file into a project and run `just init` or `just init raylib`.
# Linux/macOS: just, bash, Python 3.11+ (stdlib tomllib). Setup: curl, jq, tar, unzip.
# On macOS install Xcode Command Line Tools. Run `just doctor` to check your setup.
# Optional odin-project.toml: `just config` prints effective values in TOML format.
# Environment overrides: ODIN_VERSION, OLS_VERSION, ODIN_HOME (default ~/odin-dev).

set shell := ["bash", "-euo", "pipefail", "-c"]
set script-interpreter := ["bash", "-euo", "pipefail"]
set positional-arguments := true

# Read once, next to the justfile. Treat TOML as data, never as shell commands.
parsed := ```
    python3 - <<'PY'
    import json, os, re, sys
    from pathlib import Path
    if sys.version_info < (3, 11):
        sys.exit('just-odin requires Python 3.11+ for tomllib')
    import tomllib

    manifest = Path('odin-project.toml')
    def fail(message):
        sys.exit(f'{manifest}: {message}')

    try:
        data = tomllib.loads(manifest.read_text(encoding='utf-8')) if manifest.exists() else {}
    except (OSError, ValueError) as err:
        fail(err)

    def setting(section, key, default):
        table = data.get(section, {})
        if not isinstance(table, dict):
            fail(f'[{section}] must be a table')
        value = table.get(key, default)
        if not isinstance(value, str) or not value.strip():
            fail(f'{section}.{key} must be a non-empty string')
        return value

    def directory(key, default):
        raw = setting('project', key, default)
        path = Path(raw)
        if path.is_absolute() or '..' in path.parts or '.git' in path.parts:
            fail(f'project.{key} must stay inside the project, outside .git')
        if not re.fullmatch(r'[A-Za-z0-9_./ -]+', raw) or str(path).startswith('-'):
            fail(f'invalid project.{key}: {raw!r}')
        if any(part.is_symlink() for part in (path, *path.parents)):
            fail(f'project.{key} cannot traverse a symlink')
        if path.exists() and not path.is_dir():
            fail(f'project.{key} is not a directory: {path}')
        return path

    default = re.sub(r'[^A-Za-z0-9_.-]+', '-', Path.cwd().name).strip('.-') or 'app'
    name = setting('project', 'name', default)
    if not re.fullmatch(r'[A-Za-z0-9_][A-Za-z0-9_.-]*', name):
        fail('project.name must be a filename like my-app')
    source = directory('source', 'src')
    output = directory('output', 'build')
    if output == Path('.') or output == source or output in source.parents:
        fail('project.output cannot be the project root, source, or a parent of source')
    if source != Path('.') and source in output.parents:
        fail('project.output must be outside project.source')
    print(f'name={name}\nsource={source}\noutput={output}')
    for key in ('odin', 'ols'):
        tag = os.getenv(key.upper() + '_VERSION', setting('toolchain', key, 'latest'))
        if not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9_.+-]*', tag):
            fail(f'invalid {key} release tag: {tag!r}')
        print(f'{key}={tag}')

    # Print normalized TOML for just config and the web recipes. No shell evaluation.
    builder = setting('web', 'builder', 'odin')
    web = data.get('web', {})
    options = {
        'odin': (),
        'emscripten': ('shell', 'libraries', 'js_libraries', 'exports'),
        'custom': ('script',),
    }
    if builder not in options:
        fail('web.builder must be odin, emscripten, or custom')
    unknown = web.keys() - {'builder', *options[builder]}
    if unknown:
        fail(f'unsupported [web] settings for {builder}: {sorted(unknown)}')
    if builder == 'custom' and 'script' not in web:
        fail('web.script is required for the custom builder')
    print(f'[web]\nbuilder = "{builder}"')
    for key in options[builder]:
        if key not in web:
            continue
        value = web[key]
        items = [value] if key in ('script', 'shell') else value
        if not isinstance(items, list) or not all(isinstance(s, str) and s.strip() for s in items):
            fail(f'invalid web.{key}: expected a path or array of non-empty strings')
        for item in items:
            if key == 'exports':
                if not re.fullmatch(r'[A-Za-z_][A-Za-z0-9_]*', item):
                    fail(f'invalid web export: {item!r}')
                continue
            if key == 'libraries' and item == 'raylib':
                continue
            path = Path(item)
            if (path.is_absolute() or '..' in path.parts or '.git' in path.parts or
                    not re.fullmatch(r'[A-Za-z0-9_./ -]+', item) or str(path).startswith('-') or
                    not path.resolve().is_relative_to(Path.cwd())):
                fail(f'invalid project-relative path in web.{key}: {item!r}')
        print(f'{key} = {json.dumps(value)}')
    PY
    ```

# --dry-run deliberately skips backticks. Use explicit placeholders for that preview.
settings := if parsed =~ '^name=' { parsed } else {
    "name=<name>\nsource=<source>\noutput=<output>\nodin=latest\nols=latest\n[web]\nbuilder = \"odin\""
}
name         := replace_regex(settings, '(?ms)\A.*?^name=([^\n]+).*\z', '$1')
source       := replace_regex(settings, '(?ms)\A.*?^source=([^\n]+).*\z', '$1')
out          := replace_regex(settings, '(?ms)\A.*?^output=([^\n]+).*\z', '$1')
odin_version := replace_regex(settings, '(?ms)\A.*?^odin=([^\n]+).*\z', '$1')
ols_version  := replace_regex(settings, '(?ms)\A.*?^ols=([^\n]+).*\z', '$1')

web_config   := replace_regex(settings, '(?ms)\A.*?^\[web\]\n', "[web]\n")

# Keep the original default installation. A pin selects an isolated pair of tools,
# so switching projects never replaces another project's compiler or formatter.
base_home := env("ODIN_HOME", env("HOME") / "odin-dev")
odin_home := if odin_version + "/" + ols_version == "latest/latest" {
    base_home
} else {
    (base_home + "-versions") / odin_version / ols_version
}
odin      := odin_home / "odin"
ols       := odin_home / "ols"
odinfmt   := odin_home / "odinfmt"

binary      := out / name
test_binary := out / (name + "-test")
wasi_binary := out / (name + "-wasi.wasm")
web_binary  := out / (name + "-web.wasm")
web_dir     := out / (name + "-web")

odin_api := (
    "https://api.github.com/repos/odin-lang/Odin/releases/" +
    (if odin_version == "latest" { "latest" } else { "tags/" + odin_version })
)

ols_api := (
    "https://api.github.com/repos/DanielGavin/ols/releases/" +
    (if ols_version == "latest" { "latest" } else { "tags/" + ols_version })
)

alias b := build
alias r := run
alias t := test
alias f := fmt
alias w := watch

[private]
default:
    @just --justfile {{quote(justfile())}} --list --unsorted

# --- toolchain --------------------------------------------------------------

# Print the effective odin-project.toml, including environment overrides.
[group('project')]
[script]
config:
    cat <<'TOML'
    [project]
    name = "{{name}}"
    source = "{{source}}"
    output = "{{out}}"

    [toolchain]
    odin = "{{odin_version}}"
    ols = "{{ols_version}}"
    TOML
    printf '\n%s\n' {{quote(web_config)}}

# Diagnose the selected toolchain without installing or changing anything.
[group('toolchain')]
[script]
doctor: && (web-task "doctor")
    home={{quote(odin_home)}}
    printf 'Project: %s (%s → %s)\nToolchain: %s\n' '{{name}}' '{{source}}' '{{binary}}' "$home"
    missing=0
    check() {
        if command -v "$1" >/dev/null; then
            printf '  ✓ %s\n' "${1##*/}"
        elif [[ "${2:-}" == optional ]]; then
            printf '  ○ %s (optional)\n' "$1"
        else
            printf '  ✗ %s (missing)\n' "$1"
            missing=1
        fi
    }
    for cmd in bash python3 curl jq tar unzip cc "$home/odin" "$home/ols" "$home/odinfmt"; do check "$cmd"; done
    for cmd in git entr wasmtime; do check "$cmd" optional; done
    if [[ -d "$home/vendor/raylib" ]]; then echo '  ✓ raylib'; else echo '  ○ raylib (optional)'; fi
    if [[ ! -d "$home/core" || ! -d "$home/builtin" ]]; then
        echo 'Missing core or builtin packages.'
        missing=1
    fi
    if (( missing )); then echo 'Install prerequisites, then run `just setup`.'; exit 1; fi
    "$home/odin" version
    printf 'OLS: %s\n' "$(cat "$home/.ols-version" 2>/dev/null || echo unknown)"

# Protect both installation and uninstallation, including symlinked parents.
[private]
[script]
check-toolchain-path:
    python3 - {{quote(odin_home)}} <<'PY'
    import sys
    from pathlib import Path
    path = Path(sys.argv[1])
    target = path.resolve()
    if (not path.is_absolute() or path.is_symlink() or '.git' in target.parts or
            any(target == p or target in p.parents for p in (Path.home().resolve(), Path.cwd()))):
        sys.exit(f'Unsafe ODIN_HOME: {path}')
    if target.exists() and not target.is_dir():
        sys.exit(f'Not a directory: {target}')
    if target.is_dir() and any(target.iterdir()) and not (
            ((target/'odin').is_file() and (target/'core').is_dir()) or
            ((target/'ols').is_file() and (target/'builtin').is_dir())):
        sys.exit(f'Not an Odin toolchain: {target}')
    PY

# Install Odin or OLS; stage downloads and restore old files on failure.
[private]
[script]
install-tool tool force="false": check-toolchain-path
    home={{quote(odin_home)}}
    if [[ "{{tool}}" == odin ]]; then
        if [[ {{quote(force)}} != true && -x "$home/odin" && -d "$home/core" ]]; then
            installed="$("$home/odin" version)"
            stamp="$(cat "$home/.odin-version" 2>/dev/null || true)"
            if [[ "{{odin_version}}" == latest || "$stamp" == "{{odin_version}}" ]]; then
                printf '%s\n' "$installed"
                exit 0
            fi
        fi
        api='{{odin_api}}'
        format=tar
    else
        if [[ {{quote(force)}} != true && -x "$home/ols" && -x "$home/odinfmt" && -d "$home/builtin" ]]; then
            stamp="$(cat "$home/.ols-version" 2>/dev/null || true)"
            if [[ "{{ols_version}}" == latest || "$stamp" == "{{ols_version}}" ]]; then
                echo 'OLS and odinfmt already installed'
                exit 0
            fi
        fi
        api='{{ols_api}}'
        format=unzip
    fi

    for cmd in curl jq "$format"; do
        command -v "$cmd" >/dev/null || { echo "Missing: $cmd" >&2; exit 1; }
    done
    case "$(uname -s)-$(uname -m)" in
        Linux-x86_64)  odin_platform=linux-amd64; ols_platform=x86_64-unknown-linux-gnu ;;
        Linux-aarch64) odin_platform=linux-arm64; ols_platform=arm64-unknown-linux-gnu ;;
        Darwin-arm64)  odin_platform=macos-arm64; ols_platform=arm64-darwin ;;
        *) echo "Unsupported platform: $(uname -sm)" >&2; exit 1 ;;
    esac
    release="$(curl -fsSL --retry 3 "$api")"
    tag="$(jq -er '.tag_name' <<< "$release")"
    if [[ "{{tool}}" == odin ]]; then
        asset="odin-$odin_platform-$tag.tar.gz"
    else
        asset="ols-$ols_platform.zip"
    fi
    url="$(jq -er --arg a "$asset" '.assets[] | select(.name == $a) | .browser_download_url' <<< "$release")"

    mkdir -p "$(dirname "$home")"
    tmp="$(mktemp -d "$(dirname "$home")/.{{tool}}-stage.XXXXXXXX")"
    swapped=""
    cleanup() {
        status=$?
        trap - EXIT
        if (( status != 0 )); then
            if [[ "{{tool}}" == odin ]]; then
                if [[ -d "$tmp/previous" ]]; then
                    rm -rf "$home"
                    mv "$tmp/previous" "$home"
                elif [[ "$swapped" == odin ]]; then
                    rm -rf "$home"
                fi
            else
                for entry in $swapped; do
                    rm -rf "$home/$entry"
                    [[ ! -e "$tmp/previous/$entry" ]] || mv "$tmp/previous/$entry" "$home/$entry"
                done
            fi
        fi
        rm -rf "$tmp"
        exit "$status"
    }
    trap cleanup EXIT
    curl -fL --retry 3 "$url" -o "$tmp/archive"
    mkdir "$tmp/unpack"

    if [[ "{{tool}}" == odin ]]; then
        tar -xzf "$tmp/archive" --strip-components=1 -C "$tmp/unpack"
        [[ -x "$tmp/unpack/odin" && -d "$tmp/unpack/core" ]] || { echo 'Invalid Odin archive' >&2; exit 1; }
        if [[ -d "$home" ]]; then
            shopt -s nullglob dotglob
            for entry in "$home"/*; do
                case "${entry##*/}" in odin|core|base|vendor|shared|.odin-version) continue ;; esac
                cp -R "$entry" "$tmp/unpack/"
            done
            mv "$home" "$tmp/previous"
        fi
        printf '%s\n' "$tag" > "$tmp/unpack/.odin-version"
        mv "$tmp/unpack" "$home"
        swapped=odin
        "$home/odin" version
    else
        unzip -q "$tmp/archive" -d "$tmp/unpack"
        [[ -f "$tmp/unpack/ols-$ols_platform" && -f "$tmp/unpack/odinfmt-$ols_platform" && -d "$tmp/unpack/builtin" ]] || {
            echo 'Invalid OLS archive' >&2; exit 1;
        }
        mkdir -p "$home"
        mkdir "$tmp/next" "$tmp/previous"
        install -m 755 "$tmp/unpack/ols-$ols_platform" "$tmp/next/ols"
        install -m 755 "$tmp/unpack/odinfmt-$ols_platform" "$tmp/next/odinfmt"
        cp -R "$tmp/unpack/builtin" "$tmp/next/"
        printf '%s\n' "$tag" > "$tmp/next/.ols-version"
        for entry in ols odinfmt builtin .ols-version; do
            [[ ! -e "$home/$entry" ]] || mv "$home/$entry" "$tmp/previous/$entry"
            swapped="$swapped $entry"
            mv "$tmp/next/$entry" "$home/$entry"
        done
        echo 'OLS and odinfmt installed'
    fi

# Install Odin if missing; reinstall on `just setup-odin true`.
[group('toolchain')]
setup-odin force="false": (install-tool "odin" force)

# Install OLS, odinfmt, and builtin symbols if missing.
[group('toolchain')]
setup-ols force="false": (install-tool "ols" force)

# Install whatever is missing.
[group('toolchain')]
setup: setup-odin setup-ols

# Force-download the selected releases (latest by default).
[group('toolchain')]
update: (setup-odin "true") (setup-ols "true")

# Show the installed toolchain.
[group('toolchain')]
info:
    {{quote(odin)}} version
    {{quote(odin)}} report
    @printf 'OLS:     %s\nodinfmt: %s\n' {{quote(ols)}} {{quote(odinfmt)}}

# --- project ----------------------------------------------------------------

# Validate the template before setup so a typo never triggers a download.
[private]
validate-template template:
    @case {{quote(template)}} in cli|raylib) ;; *) echo 'Usage: just init [cli|raylib]' >&2; exit 1 ;; esac

# Create a CLI (default) or raylib project. Never replace existing source or config.
[group('project')]
[script]
init template="cli": (validate-template template) setup
	write() {
	    if [[ -e "$1" || -L "$1" ]]; then return; fi
	    cat > "$1"
	    printf 'Created %s\n' "$1"
	}
	if [[ ! -e odin-project.toml && ! -L odin-project.toml ]]; then
	    just --justfile {{quote(justfile())}} config > odin-project.toml
	    echo 'Created odin-project.toml'
	fi
	mkdir -p "{{source}}"
	if ! compgen -G "{{source}}/*.odin" > /dev/null; then
	    if [[ {{quote(template)}} == raylib ]]; then
	        write "{{source}}/main.odin" <<'EOF'
	package main

	import rl "vendor:raylib"

	main :: proc() {
		rl.InitWindow(800, 450, "{{name}}")
		defer rl.CloseWindow()
		rl.SetTargetFPS(60)
		x: f32 = 400
		for !rl.WindowShouldClose() {
			direction := f32(int(rl.IsKeyDown(.RIGHT)) - int(rl.IsKeyDown(.LEFT)))
			x = move(x, direction, rl.GetFrameTime())
			rl.BeginDrawing()
			rl.ClearBackground(rl.DARKBLUE)
			rl.DrawRectangle(i32(x) - 12, 213, 24, 24, rl.GOLD)
			rl.DrawText("Move with the arrow keys", 20, 20, 20, rl.RAYWHITE)
			rl.EndDrawing()
		}
	}
	EOF
	        write "{{source}}/app.odin" <<'EOF'
	package main

	move :: proc(x, direction, dt: f32) -> f32 {
		return clamp(x + direction * dt * 240, 12, 788)
	}
	EOF
	        write "{{source}}/app_test.odin" <<'EOF'
	#+test
	package main

	import "core:testing"

	@(test)
	test_movement :: proc(t: ^testing.T) {
		testing.expect_value(t, move(20, -1, 1), 12)
		testing.expect_value(t, move(780, 1, 1), 788)
	}
	EOF
	    else
	        write "{{source}}/main.odin" <<'EOF'
	package main

	import "core:fmt"

	main :: proc() {
		fmt.println(greeting())
	}
	EOF
	        write "{{source}}/app.odin" <<'EOF'
	package main

	greeting :: proc() -> string {
		return "Hello, Odin!"
	}
	EOF
	        write "{{source}}/app_test.odin" <<'EOF'
	#+test
	package main

	import "core:testing"

	@(test)
	test_greeting :: proc(t: ^testing.T) {
		testing.expect_value(t, greeting(), "Hello, Odin!")
	}
	EOF
	    fi
	fi

	write ols.json <<'EOF'
	{
	  "$schema": "https://raw.githubusercontent.com/DanielGavin/ols/master/misc/ols.schema.json",
	  "odin_command": "odin",
	  "enable_document_symbols": true,
	  "enable_hover": true,
	  "enable_snippets": true,
	  "profile": "default",
	  "profiles": [{"name": "default", "checker_path": ["{{source}}"]}]
	}
	EOF

	write odinfmt.json <<'EOF'
	{
	  "$schema": "https://raw.githubusercontent.com/DanielGavin/ols/master/misc/odinfmt.schema.json",
	  "character_width": 100,
	  "tabs": true,
	  "tabs_width": 4,
	  "newline_limit": 2,
	  "newline_style": "LF",
	  "sort_imports": true
	}
	EOF

	write .editorconfig <<'EOF'
	root = true

	[*]
	charset = utf-8
	end_of_line = lf
	insert_final_newline = true
	trim_trailing_whitespace = true

	[*.odin]
	indent_style = tab
	indent_size = 4
	tab_width = 4
	EOF

	write .gitattributes <<'EOF'
	* text=auto
	*.odin text eol=lf
	*.json text eol=lf
	*.wasm binary
	EOF

	touch .gitignore
	grep -Fxq '/{{out}}/' .gitignore || printf '/%s/\n' '{{out}}' >> .gitignore

	write README.md <<'EOF'
	# {{name}}

	An Odin project. Run `just` to list all recipes.

	## Everyday commands

	- `just run`: debug build and run; extra arguments go to the program
	- `just build`: optimized build into `{{out}}/`
	- `just watch`: rerun on file changes (requires entr)
	- `just test`: run @(test) procedures
	- `just fmt` / `just lint`: format / strict checks
	- `just ci`: fmt-check, lint, test, build

	## WebAssembly

	- `just run-wasi`: build and run the WASI module (requires wasmtime)
	- `just build-wasm`: publish `{{out}}/{{name}}-web/` for static hosting
	- `just run-wasm`: build and serve the browser module at http://127.0.0.1:8080
	- `[web]` is optional. The default `builder = "odin"` uses `js_wasm32` and `odin.js`.
	- `builder = "emscripten"` requires `emcc` and a freestanding WASM entry point.
	  Set `shell` (HTML), `libraries` (e.g. `["raylib"]` or local archives),
	  `js_libraries` (JS files) and `exports` (function names without the C prefix) as needed.
	- `builder = "custom"` runs the Bash file at `script` with the compiler, source directory
	  and staging directory as arguments. Write `index.html` and assets to the staging directory.

	## Toolchain

	- `just setup`: install missing Odin/OLS into `$ODIN_HOME`
	- `just update`: force-update to the selected releases
	- `just doctor` checks the environment; `just config` prints effective settings
	- Edit `odin-project.toml` to set the binary name, source, output and release tags.
	- `ODIN_VERSION` and `OLS_VERSION` override the manifest. Run `just setup` after changing pins.
	- Put the selected toolchain on your editor's PATH (`just --evaluate odin_home`).
	EOF

	if command -v git >/dev/null && ! git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
	    git init -q
	fi
	echo "Project initialized"

# Delete known generated files only. Preserve source, configuration and unrelated files.
[group('project')]
[script]
clean: (web-task "clean")
    rm -f -- '{{binary}}' '{{binary}}-run' '{{test_binary}}' '{{wasi_binary}}' '{{web_binary}}'
    rmdir '{{out}}' 2>/dev/null || true

# Uninstall the selected toolchain only, after confirmation.
[group('toolchain')]
[script]
uninstall-toolchain: check-toolchain-path
    home={{quote(odin_home)}}
    if [[ ! -d "$home" ]]; then echo 'Toolchain is already absent.'; exit 0; fi
    target="$(cd -P -- "$home" && pwd -P)"
    printf 'Remove the entire toolchain directory (%s)? [y/N] ' "$target"
    read -r answer
    [[ "$answer" == [yY] ]] || { echo 'Cancelled'; exit 0; }
    rm -rf -- "$target"

# --- build ------------------------------------------------------------------

# Shared build driver: output path plus any `odin build` flags.
[private]
compile output *flags:
    @test -x {{quote(odin)}} || { echo "Odin is not installed; run: just setup" >&2; exit 1; }
    @mkdir -p "{{out}}"
    {{quote(odin)}} build "{{source}}" -out:{{quote(output)}} "${@:2}"

# Optimized executable.
[group('build')]
build: (compile binary "-o:speed")

# Executable with debug symbols and no optimization.
[group('build')]
build-debug: (compile binary "-debug" "-o:none")

# Executable optimized for size.
[group('build')]
build-size: (compile binary "-o:size")

# Executable tuned for the host CPU.
[group('build')]
build-native: (compile binary "-o:aggressive" "-microarch:native")

# Release executable: optimized, no bounds checks or asserts.
[group('build')]
build-release: (compile binary "-o:speed" "-no-bounds-check" "-disable-assert")

# WASI module (wasm32).
[group('build')]
build-wasi: (compile wasi_binary "-target:wasi_wasm32" "-o:size")

# Build a static site using the selected [web] builder. No implicit project hooks.
[group('build')]
build-wasm: (web-task "build")

# Stage every builder's output before publishing. The marker lists only generated files.
[private]
[script]
web-task action:
    python3 - {{quote(action)}} {{quote(web_config)}} {{quote(odin)}} {{quote(source)}} {{quote(web_dir)}} <<'PY'
    import json, shutil, subprocess, sys, tempfile, tomllib
    from pathlib import Path

    action, config, compiler, source, destination = sys.argv[1:]
    web = tomllib.loads(config)['web']
    builder = web['builder']
    home = Path(compiler).parent
    dest = Path(destination)
    marker = dest / '.just-odin'
    wasm_name = '{{name}}-web.wasm'
    runtime = home / 'core/sys/wasm/js/odin.js'
    raylib = home / 'vendor/raylib/wasm/libraylib.web.a'
    libs = [raylib if lib == 'raylib' else Path(lib) for lib in web.get('libraries', [])]

    def run(*cmd):
        result = subprocess.run(cmd)
        if result.returncode:
            sys.exit(result.returncode)

    def build(site, work):
        if builder == 'custom':
            run('bash', web['script'], compiler, source, site)
        elif builder == 'odin':
            run(compiler, 'build', source, '-target:js_wasm32', '-o:size', f'-out:{work/wasm_name}')
            shutil.copyfile(work/wasm_name, site/wasm_name)
            shutil.copyfile(runtime, site/'odin.js')
            (site/'index.html').write_text('''<!doctype html>
    <meta charset="utf-8">
    <title>{{name}}</title>
    <style>body{background:#111;color:#8f8;font:14px/1.4 monospace}</style>
    <pre id="console"></pre>
    <script src="odin.js"></script>
    <script>
    const output = document.getElementById('console');
    odin.runWasm("{{name}}-web.wasm", output).catch(err => { output.textContent += String(err); });
    </script>
    ''', encoding='utf-8')
        else:
            obj = work/'main.o'
            flags, link = [], []
            if 'raylib' in web.get('libraries', []):
                # env.o requests plain symbols for the final Emscripten link.
                flags.append('-define:RAYLIB_WASM_LIB=env.o')
                link.append('-sUSE_GLFW=3')
            if 'shell' in web:
                link.extend(['--shell-file', web['shell']])
            if web.get('exports'):
                link.append('-sEXPORTED_FUNCTIONS=' + ','.join('_' + fn for fn in web['exports']))
            for library in web.get('js_libraries', []):
                link.extend(['--js-library', library])
            run(compiler, 'build', source, '-target:freestanding_wasm32', '-build-mode:obj',
                '-no-entry-point', '-o:size', *flags, f'-out:{obj}')
            run('emcc', obj, *libs, '-O2', '--no-entry', '-sSTACK_SIZE=2MB', *link, '-o', site/'index.html')

    def checked_file(name):
        rel = Path(name)
        path = dest / rel
        if (rel.is_absolute() or not rel.parts or '..' in rel.parts or path == marker or
                any(p.is_symlink() for p in (path, *path.parents))):
            sys.exit(f'Unsafe web output: {name}')
        return path

    def remove_files(names):
        parents = set()
        for name in names:
            path = checked_file(name)
            path.unlink(missing_ok=True)
            while path.parent != dest:
                path = path.parent
                parents.add(path)
        for directory in sorted(parents, key=lambda p: len(p.parts), reverse=True):
            if directory.is_dir() and not any(directory.iterdir()):
                directory.rmdir()

    def publish():
        if dest.is_symlink() or marker.is_symlink() or (dest.exists() and not marker.is_file()):
            if action == 'clean':
                return
            sys.exit(f'Refusing to overwrite unmanaged web directory: {dest}')
        previous = set()
        if marker.exists():
            text = marker.read_text()
            # Older justfiles marked a managed directory with an empty file.
            names = json.loads(text) if text else ['index.html', 'odin.js', wasm_name]
            if not isinstance(names, list) or not all(isinstance(n, str) for n in names):
                sys.exit(f'Invalid web output list: {marker}')
            previous = set(names)
        for name in previous:
            checked_file(name)
        if action == 'clean':
            remove_files(previous)
            if marker.exists():
                if any(entry != marker for entry in dest.iterdir()):
                    marker.write_text('[]')  # Allow a rebuild beside unrelated files.
                else:
                    marker.unlink()
                    dest.rmdir()
            return
        dest.parent.mkdir(parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(dir=dest.parent.resolve()) as tmp:
            work = Path(tmp)
            site = work / 'site'
            site.mkdir()
            build(site, work)
            if site.is_symlink() or not (site/'index.html').is_file():
                sys.exit('Web builder must produce index.html in its output directory')
            files = set()
            for path in site.rglob('*'):
                if path.is_symlink():
                    sys.exit(f'Symlinks not supported in web output: {path}')
                if path.is_file():
                    name = str(path.relative_to(site))
                    if checked_file(name).exists() and name not in previous:
                        sys.exit(f'Refusing to replace unrelated file: {dest/name}')
                    files.add(name)
            dest.mkdir(exist_ok=True)
            for name in files:
                (dest/name).parent.mkdir(parents=True, exist_ok=True)
                (site/name).replace(dest/name)
            remove_files(previous - files)
            marker.write_text(json.dumps(sorted(files)))
            if builder == 'odin':
                (work/wasm_name).replace(dest.parent / wasm_name)
            print(f'Browser build: {dest}/index.html')

    try:
        if action != 'clean':
            if builder == 'emscripten' and not shutil.which('emcc'):
                sys.exit('Missing emcc: activate Emscripten before building for the browser.')
            required = [runtime] if builder == 'odin' else libs.copy()
            required += [Path(web[key]) for key in ('shell', 'script') if key in web]
            required += [Path(js) for js in web.get('js_libraries', [])]
            for path in required:
                if not path.is_file():
                    sys.exit(f'Missing web input: {path}')
        if action == 'doctor':
            print(f'Web: {builder} (inputs found)')
        else:
            publish()
    except (OSError, ValueError) as err:
        sys.exit(f'Web {action}: {err}')
    PY

# --- run --------------------------------------------------------------------

# Compile in debug mode and run; extra arguments go to the program.
[group('run')]
run *args:
    @mkdir -p "{{out}}"
    {{quote(odin)}} run "{{source}}" -out:"{{binary}}-run" -debug -- "$@"

# Build the optimized executable, then run it with program arguments.
[group('run')]
exec *args: build
    "./{{binary}}" "$@"

# Build and run the WASI module with Wasmtime (cwd is preopened).
[group('run')]
run-wasi *args: build-wasi
    @command -v wasmtime >/dev/null || { echo "Missing wasmtime" >&2; exit 1; }
    wasmtime run --dir=. "./{{wasi_binary}}" "$@"

# Build the browser module and serve it at http://127.0.0.1:PORT.
[group('run')]
[script]
run-wasm port="8080": build-wasm
    port={{quote(port)}}
    echo "Serving http://127.0.0.1:$port (Ctrl-C to stop)"
    python3 -m http.server "$port" --bind 127.0.0.1 --directory "{{web_dir}}"

# Rerun on edits; refresh the list when files are added or removed. Requires entr.
[group('run')]
[script]
watch:
    command -v entr >/dev/null || { echo "Install entr (Arch: sudo pacman -S entr)" >&2; exit 1; }
    while :; do
        files="$(find "{{source}}" -type f -name '*.odin' -print)"
        [[ -n "$files" ]] || { echo "No .odin files under {{source}}" >&2; exit 1; }
        status=0
        printf '%s\n' "$files" | entr -rcd just --justfile {{quote(justfile())}} run || status=$?
        # entr exits 2 when directory entries change: rebuild the watch list.
        [[ "$status" -eq 2 ]] || exit "$status"
    done

# --- quality ----------------------------------------------------------------

# Run @(test) procedures; extra flags go to `odin test`.
[group('quality')]
test *flags:
    @mkdir -p "{{out}}"
    {{quote(odin)}} test "{{source}}" -out:"{{test_binary}}" "$@"

# Type-check without generating code.
[group('quality')]
check:
    {{quote(odin)}} check "{{source}}"

# Strict vet and style checks; warnings are errors.
[group('quality')]
lint:
    {{quote(odin)}} check "{{source}}" -vet -vet-tabs -vet-style -strict-style -warnings-as-errors

# Format only the selected package directory, not nested packages.
[group('quality')]
[script]
fmt:
    [[ -d "{{source}}" ]] || { echo "Missing {{source}}" >&2; exit 1; }
    while IFS= read -r -d '' file; do
        {{quote(odinfmt)}} -w "$file"
    done < <(find "{{source}}" -maxdepth 1 -type f -name '*.odin' -print0)

# Show formatting diffs without touching files.
[group('quality')]
[script]
fmt-check:
    [[ -d "{{source}}" ]] || { echo "Missing {{source}}" >&2; exit 1; }
    failed=0
    while IFS= read -r -d '' file; do
        {{quote(odinfmt)}} "$file" | diff -u -L "$file" -L "$file (odinfmt)" "$file" - || failed=1
    done < <(find "{{source}}" -maxdepth 1 -type f -name '*.odin' -print0)
    exit "$failed"

# Generate package documentation from doc comments.
[group('quality')]
doc:
    {{quote(odin)}} doc "{{source}}"

# Format, lint, test, build.
[group('quality')]
all: fmt lint test build

# Non-mutating checks for CI.
[group('quality')]
ci: fmt-check lint test build
