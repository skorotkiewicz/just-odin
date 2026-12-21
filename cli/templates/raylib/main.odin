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
