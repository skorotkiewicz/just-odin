# {{name}}

An Odin project. Run `odin-project --help` to list all commands.

## Everyday commands

- `odin-project run`: debug build and run; pass program arguments after `--`
- `odin-project build`: optimized build into `{{out}}/`
- `odin-project watch`: rerun on file changes
- `odin-project test`: run @(test) procedures
- `odin-project fmt` / `odin-project lint`: format / strict checks
- `odin-project ci`: fmt-check, lint, test, build

## WebAssembly

- `odin-project run-wasi`: build and run the WASI module (requires wasmtime)
- `odin-project build-wasm`: publish `{{out}}/{{name}}-web/` for static hosting
- `odin-project run-wasm`: build and serve the browser module at http://127.0.0.1:8080
- `[web]` is optional. The default `builder = "odin"` uses `js_wasm32` and `odin.js`.
- `builder = "emscripten"` requires `emcc` and a freestanding WASM entry point.
  Set `shell` (HTML), `libraries` (e.g. `["raylib"]` or local archives),
  `js_libraries` (JS files) and `exports` (function names without the C prefix) as needed.
- `builder = "custom"` runs the Bash file at `script` with the compiler, source directory
  and staging directory as arguments. Write `index.html` and assets to the staging directory.

## Toolchain

- `odin-project setup`: install missing Odin/OLS into `$ODIN_HOME`
- `odin-project update`: force-update to the selected releases
- `odin-project doctor` checks the environment; `odin-project config` prints effective settings
- Edit `odin-project.toml` to set the binary name, source, output and release tags.
- `ODIN_VERSION` and `OLS_VERSION` override the manifest. Run `odin-project setup` after changing pins.
- Put the selected toolchain on your editor's PATH (`odin-project path odin_home`).
