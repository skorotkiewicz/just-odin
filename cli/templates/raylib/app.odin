package main

move :: proc(x, direction, dt: f32) -> f32 {
	return clamp(x + direction * dt * 240, 12, 788)
}
