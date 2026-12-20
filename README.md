# just-odin

A small Odin starter powered by `just`. The same “Hello, Odin!” program runs as a native executable and in the browser. The browser build uses Odin’s JavaScript runtime, so it doesn’t need Emscripten.

## Get started

Requirements: `just`, Bash, Python 3.11+, `curl`, `jq`, `tar`, and a C toolchain. `just setup` also uses `unzip` to install the language server and formatter.

```sh
just setup-odin  # install the Odin compiler selected in odin-project.toml
just run         # print Hello, Odin! in the terminal
just test        # run the example test
just run-wasm    # open http://127.0.0.1:8080 to see Hello, Odin! in the browser
```

Edit `src/` to make it your own. Set the project name and toolchain versions in `odin-project.toml`. Run `just` to list recipes, or `just doctor` to check your setup. For editor tooling and `just ci`, run `just setup` first.

## Publish to GitHub Pages

In **Settings → Pages**, choose **GitHub Actions** as the source, then push to `main` or run **CI and Pages** manually from `main`. The workflow tests and builds the native and browser versions; pull requests run the same checks without deploying.

For other static hosts, run `just build-wasm` and upload the contents of `build/just-odin-web/`, excluding `.just-odin` (a local cleanup marker).

## Start from a single file

If you don’t want the example files or GitHub workflow, copy only `justfile` to a new directory and run `just init`.
