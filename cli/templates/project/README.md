# {{name}}

An Odin project. Run `odn --help` to list all commands.

## Everyday commands

- `odn run`: debug build and run; pass program arguments after `--`
- `odn build`: optimized build into `{{out}}/`
- `odn watch`: rerun on file changes
- `odn test`: run @(test) procedures
- `odn fmt` / `odn lint`: format / strict checks
- `odn ci`: fmt-check, lint, test, build

## WebAssembly

- `odn run-wasi`: build and run the WASI module (requires wasmtime)
- `odn build-wasm`: publish `{{out}}/{{name}}-web/` for static hosting
- `odn run-wasm`: build and serve the browser module at http://127.0.0.1:8080
- The CLI starter uses `builder = "odin"` (`js_wasm32` and `odin.js`).
  The raylib starter uses Emscripten; activate the SDK so `emcc` is on your `PATH`.
- `builder = "emscripten"` requires `emcc` and a freestanding WASM entry point.
  Set `shell` (HTML), `libraries` (e.g. `["raylib"]` or local archives),
  `js_libraries` (JS files) and `exports` (function names without the C prefix) as needed.
- `builder = "custom"` runs the Bash file at `script` with the compiler, source directory
  and staging directory as arguments. Write `index.html` and assets to the staging directory.

## Toolchain

- `odn setup`: install missing Odin/OLS into `$ODIN_HOME`
- `odn update`: force-update to the selected releases
- `odn doctor` checks the environment; `odn config` prints effective settings
- Edit `odin-project.toml` to set the binary name, source, output and release tags.
- `ODIN_VERSION` and `OLS_VERSION` override the manifest. Run `odn setup` after changing pins.
- Put the selected toolchain on your editor's PATH (`odn path odin_home`).
