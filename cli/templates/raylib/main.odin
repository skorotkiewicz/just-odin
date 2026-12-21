#+build !freestanding
package main

import rl "vendor:raylib"

main :: proc() {
	rl.InitWindow(800, 450, "{{name}}")
	defer rl.CloseWindow()
	rl.SetTargetFPS(60)
	for !rl.WindowShouldClose() {
		frame()
	}
}
