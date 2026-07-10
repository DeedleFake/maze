//go:build raylib

// Package rlinput samples raylib input into pure input.State.
package rlinput

import (
	"maze/internal/input"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Sample polls the current keyboard/mouse state from raylib into a pure State.
// Call once per frame from cmd/maze (not from pure packages).
func Sample() input.State {
	var s input.State

	s.Forward = rl.IsKeyDown(rl.KeyW) || rl.IsKeyDown(rl.KeyUp)
	s.Back = rl.IsKeyDown(rl.KeyS) || rl.IsKeyDown(rl.KeyDown)
	// Strafe on A/D only (arrows are turn).
	s.Left = rl.IsKeyDown(rl.KeyA)
	s.Right = rl.IsKeyDown(rl.KeyD)
	s.TurnLeft = rl.IsKeyDown(rl.KeyLeft)
	s.TurnRight = rl.IsKeyDown(rl.KeyRight)

	d := rl.GetMouseDelta()
	s.MouseDX = d.X
	s.MouseDY = d.Y
	s.MouseMoved = d.X != 0 || d.Y != 0

	s.ToggleMap = rl.IsKeyPressed(rl.KeyM)
	s.Quit = rl.IsKeyPressed(rl.KeyEscape)

	// AnyKey: non-modifier key activity for classic screensaver quit-on-input.
	// GetKeyPressed drains one code; also treat held movement keys and mouse.
	if rl.GetKeyPressed() != 0 {
		s.AnyKey = true
	}
	if s.Forward || s.Back || s.Left || s.Right || s.TurnLeft || s.TurnRight || s.ToggleMap {
		s.AnyKey = true
	}
	// Common letter/digit keys that may not be in the movement set.
	for _, k := range []int32{
		rl.KeySpace, rl.KeyEnter, rl.KeyTab,
		rl.KeyQ, rl.KeyE, rl.KeyR, rl.KeyF, rl.KeyM,
		rl.KeyOne, rl.KeyTwo, rl.KeyThree,
	} {
		if rl.IsKeyPressed(k) {
			s.AnyKey = true
			break
		}
	}

	return s
}
