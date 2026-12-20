#+build freestanding
package main

import "base:runtime"

foreign import browser "env.o"
foreign browser {
	show_greeting :: proc "c" (data: rawptr, size: i32) ---
}

@(export)
web_start :: proc "c" () {
	context = runtime.default_context()
	message := greeting()
	show_greeting(raw_data(message), i32(len(message)))
}
