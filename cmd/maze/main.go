//go:build raylib

package main

import (
	"maze/internal/assets"

	rl "github.com/gen2brain/raylib-go/raylib"
)

func main() {
	rl.InitWindow(800, 600, "Maze")
	defer rl.CloseWindow()
	rl.SetTargetFPS(60)

	// GPU textures need an active OpenGL context (after InitWindow).
	res := assets.Load("")
	defer res.Unload()

	// WindowShouldClose is true on the window close button and on ESC
	// (raylib default exit key). Later PRs may SetExitKey(0) and route
	// quit through input.State.Quit / shouldQuit instead.
	for !rl.WindowShouldClose() {
		rl.BeginDrawing()
		rl.ClearBackground(rl.Black)
		rl.EndDrawing()
	}
}
