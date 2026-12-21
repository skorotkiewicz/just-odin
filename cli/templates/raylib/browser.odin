#+build freestanding
package main

import "base:runtime"
import rl "vendor:raylib"

foreign import emscripten "env.o"
foreign emscripten {
	emscripten_set_main_loop :: proc "c" (callback: proc "c" (), fps, simulate_infinite_loop: i32) ---
}

@(export)
web_start :: proc "c" () {
	context = runtime.default_context()
	rl.InitWindow(800, 450, "{{name}}")
	emscripten_set_main_loop(web_frame, 0, 0)
}

web_frame :: proc "c" () {
	context = runtime.default_context()
	frame()
}
