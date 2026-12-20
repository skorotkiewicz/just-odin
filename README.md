# just-odin

A small Odin starter powered by `just`. The same “Hello, Odin!” program runs as a native executable and in the browser. The default browser build uses Odin’s JavaScript runtime and doesn’t need Emscripten.

## Get started

Requirements: `just`, Bash, Python 3.11+, `curl`, `jq`, `tar`, and a C toolchain. `just setup` also uses `unzip` to install the language server and formatter.

```sh
just setup-odin  # install the Odin compiler selected in odin-project.toml
just run         # print Hello, Odin! in the terminal
just test        # run the example test
just run-wasm    # open http://127.0.0.1:8080 to see Hello, Odin! in the browser
```

Edit `src/` to make it your own. Set the project name and toolchain versions in `odin-project.toml`. Run `just` to list recipes, or `just doctor` to check your setup. For editor tooling and `just ci`, run `just setup` first.

## Use Emscripten instead

Install and activate [Emscripten](https://emscripten.org/docs/getting_started/downloads.html) so `emcc` is on your `PATH`. In `odin-project.toml`, replace the `[web]` table with:

```toml
[web]
builder = "emscripten"
shell = "web/index.html"
js_libraries = ["web/bridge.js"]
exports = ["web_start"]
```

Run `just run-wasm` again. The plain HTML page in `web/` displays the same Odin greeting. This is a starting point for projects that need Emscripten to link C or raylib libraries; the default Odin builder is lighter for pure Odin projects. GitHub Actions installs and caches the SDK only when this builder is selected.

## Publish to GitHub Pages

In **Settings → Pages**, choose **GitHub Actions** as the source, then push to `main` or run **CI and Pages** manually from `main`. The workflow tests and builds the native and browser versions; pull requests run the same checks without deploying.

For other static hosts, run `just build-wasm` and upload the contents of `build/just-odin-web/`, excluding `.just-odin` (a local cleanup marker).

## Start from a single file

If you don’t want the example files or GitHub workflow, copy only `justfile` to a new directory and run `just init`.
