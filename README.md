# odn

`odn` is a command-line tool for [Odin](https://odin-lang.org/) projects. Start a project, install its toolchain, and build, run, test, or format it from one command. It also builds WebAssembly for the browser and WASI.

## Install

### Arch Linux

Install [`odn-bin` from the AUR](https://aur.archlinux.org/packages/odn-bin) with `paru`:

```sh
paru -S odn-bin
```

To use the included PKGBUILD instead, install `base-devel` and run this from the repository root:

```sh
(cd packaging/arch && makepkg -si)
```

The PKGBUILD downloads the matching GitHub release. The package installs `odn` and shell completions for Zsh and Bash. Zsh uses `compinit`; Bash uses `bash-completion`.

### Linux binaries

Download the x86-64 or ARM64 archive from [GitHub Releases](https://github.com/skorotkiewicz/just-odin/releases), extract it, and put `odn` on your `PATH`.

### Build from source

With Go 1.25 or newer, run this from the repository root:

```sh
(cd cli && CGO_ENABLED=0 go build -o ../build/odn .)
./build/odn --help
```

Put the resulting binary on your `PATH` to use it from any project. Go is not needed to run it.

## Quick start

Install a C toolchain for native builds (GCC on Arch or Xcode Command Line Tools on macOS), then create a project:

```sh
mkdir my-app && cd my-app
odn init
odn run     # Hello, Odin!
odn test
```

`odn init` installs Odin, the Odin Language Server (OLS), and `odinfmt`, and leaves existing files alone. Use `odn init raylib` for a raylib starter or `odn init --no-setup` to scaffold without downloading tools. Automatic toolchain installation supports Linux on x86-64 and ARM64, and macOS on Apple Silicon.

| Command | What it does |
| --- | --- |
| `odn run -- ARG...` | Debug-build and run, passing any arguments after `--` |
| `odn build` | Build an optimized executable |
| `odn watch` | Rerun when Odin files change |
| `odn test` | Run Odin tests |
| `odn fmt` | Format files in the selected package |
| `odn ci` | Check formatting, lint, test, and build |
| `odn doctor` | Check the toolchain and prerequisites |

Run `odn --help` for the full command list.

## Configure a project

`odin-project.toml` sets the project name, source and output directories, and Odin and OLS release tags. Commands find the nearest parent containing that file, or use the current directory if there is none. Use `odn -C DIR COMMAND` to select a project explicitly.

Toolchains go in `~/odin-dev` by default. `ODIN_HOME` changes the base directory; `ODIN_VERSION` and `OLS_VERSION` override release tags. Pinned versions use separate directories so projects can share the tool without replacing each other's compilers.

```sh
odn config          # show effective project settings
odn path odin_home  # print the selected toolchain directory
odn setup-odin      # install only the compiler
odn update          # reinstall the selected releases
```

## WebAssembly

```sh
odn run-wasm      # build and serve at http://127.0.0.1:8080
odn build-wasm    # build a static site without serving it
odn path web_dir  # locate the generated site
odn run-wasi      # build and run with Wasmtime
```

The CLI starter uses Odin's JavaScript runtime and doesn't need an SDK. The raylib starter (`odn init raylib`) and this repository's example use [Emscripten](https://emscripten.org/): activate the SDK so `emcc` is on your `PATH` before running `odn run-wasm`. Raylib needs Emscripten to link its static library; changing its builder to `odin` won't work.

The Emscripten builder accepts `shell`, `libraries`, `js_libraries`, and `exports`. To use your own build script, set `builder = "custom"` and `script = "web/build.sh"`. `odn` runs the Bash script with the compiler path, source directory, and staging directory as arguments. Write `index.html` and any assets to the staging directory.

To deploy to a static host, upload the contents of `odn path web_dir`, excluding the `.just-odin` cleanup marker.

## Tab completion

If you installed the Arch package, the scripts are already in your shell's system completion directory. For a manual install, generate them with `odn completions`:

**Zsh**

```zsh
mkdir -p ~/.zsh/completions
odn completions zsh > ~/.zsh/completions/_odn
```

Add `fpath=(~/.zsh/completions $fpath)` to `~/.zshrc` before `compinit` or your shell framework. If your shell doesn't initialize completion yet, add `autoload -Uz compinit && compinit` after the `fpath` line.

**Bash:** Add `source <(odn completions bash)` to `~/.bashrc`.

Open a new shell and try `odn init ra<Tab>`.

## License

[MIT](LICENSE)
