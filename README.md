# odn

`odn` is a standalone command-line tool for Odin projects. It scaffolds projects, installs their selected toolchains, and handles everyday commands such as build, run, test, and format. The example in this repository prints “Hello, Odin!” both as a native executable and in the browser.

## Build and try the CLI

Building the CLI from source requires **Go 1.25 or newer**. Linux (x86-64/ARM64) and Apple Silicon macOS are supported for automatic toolchain installation. Install a C toolchain for native Odin builds (Xcode Command Line Tools on macOS).

From the repository root:

```sh
(cd cli && CGO_ENABLED=0 go build -o ../build/odn .)
./build/odn --help
./build/odn setup        # Odin, OLS, and odinfmt
./build/odn run          # Hello, Odin!
./build/odn test
./build/odn ci           # fmt-check, lint, test, build
```

Put `odn` on your `PATH` to use it from any project. The binary itself does not need Go, Just, Python, or the source checkout. `setup-odin` installs only the compiler. `watch` and the local web server are built in; Wasmtime is needed only for `run-wasi`.

## Install on Arch Linux

With `base-devel` installed, install `odn-bin` from the prebuilt
[GitHub release](https://github.com/skorotkiewicz/just-odin/releases):

```sh
(cd packaging/arch && makepkg -si)
```

This works once the release matching `pkgver` is published. No Go compiler is
needed. To publish a new release, update `pkgver` in the PKGBUILD and push the
matching tag (for example `v0.1.0`). The **Release CLI** workflow builds the
x86-64 and ARM64 archives and publishes them with their SHA-256 checksums.

The package puts `odn` on your `PATH` and installs the Zsh and Bash completion
scripts in the system-wide locations. Open a new shell to pick them up. Zsh
uses `compinit`; Bash uses the `bash-completion` package.

## Enable Tab completion manually

If you built `odn` by hand instead of installing the Arch package, put it on
your `PATH` and generate a completion script once for your shell:

**Zsh**

```zsh
mkdir -p ~/.zsh/completions
odn completions zsh > ~/.zsh/completions/_odn
```

Add `fpath=(~/.zsh/completions $fpath)` to `~/.zshrc` **before** your existing
`compinit` call (or before your shell framework loads). If you don't already
initialize completion, add `autoload -Uz compinit && compinit` after that line.
Open a new shell, then try `odn bu<Tab>` or `odn init <Tab>`.

**Bash**: Add `source <(odn completions bash)` to `~/.bashrc`, then open a new shell.

## Start a project

```sh
mkdir my-app && cd my-app
odn init                 # use `init raylib` for the raylib template
odn run
odn watch
```

Use `init --no-setup` to scaffold without downloading tools. `init` preserves existing source and config. Other commands use the nearest parent containing `odin-project.toml`, or the current directory if there is no manifest. Use `odn -C DIR COMMAND` to select a directory explicitly.

Set the project name, source and output directories, and release tags in `odin-project.toml`. `ODIN_VERSION` and `OLS_VERSION` override release tags. Tools go into `~/odin-dev` by default (`ODIN_HOME` overrides it); version pins use a separate directory for each Odin/OLS pair. Run `odn config` for the effective settings, `odn path odin_home` for the selected install directory, and `odn doctor` to check your setup.

## Build for the browser

New projects default to the Odin JavaScript runtime (`js_wasm32` and `odin.js`) with no SDK required. This repository's manifest selects Emscripten to demonstrate that builder. Install and activate [Emscripten](https://emscripten.org/docs/getting_started/downloads.html) so `emcc` is on your `PATH`, or replace the `[web]` table with `builder = "odin"` to try the pure Odin version.

```sh
odn run-wasm            # build and serve at http://127.0.0.1:8080
odn build-wasm          # build a static site without serving it
odn path web_dir        # print the site's absolute path
```

The Emscripten builder accepts `shell`, `libraries` (including `"raylib"`), `js_libraries`, and `exports`. For other workflows, set `builder = "custom"` and `script = "path/to/build.sh"`. The CLI runs the Bash script with the compiler path, source directory, and staging directory as arguments. The script must write `index.html` and any assets to the staging directory.

For GitHub Pages, choose **GitHub Actions** as the source in **Settings → Pages**, then push to `main` or run **CI and Pages** manually from `main`. For other static hosts, upload the contents of the web directory, excluding `.just-odin`, the local cleanup marker.

The original `justfile` remains available for existing Just-based workflows.

## License

[MIT](LICENSE).
