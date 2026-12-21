package main

import rl "vendor:raylib"

x: f32 = 400

move :: proc(x, direction, dt: f32) -> f32 {
	return clamp(x + direction * dt * 240, 12, 788)
}

frame :: proc() {
	direction := f32(int(rl.IsKeyDown(.RIGHT)) - int(rl.IsKeyDown(.LEFT)))
	x = move(x, direction, rl.GetFrameTime())
	rl.BeginDrawing()
	rl.ClearBackground(rl.DARKBLUE)
	rl.DrawRectangle(i32(x) - 12, 213, 24, 24, rl.GOLD)
	rl.DrawText("Move with the arrow keys", 20, 20, 20, rl.RAYWHITE)
	rl.EndDrawing()
}
