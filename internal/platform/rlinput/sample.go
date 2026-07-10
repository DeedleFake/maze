//go:build raylib

// Package rlinput samples raylib input into pure input.State.
package rlinput

import (
	"maze/internal/input"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Sample polls the current keyboard/mouse state from raylib.
// Playable-mode movement lands fully in a later PR; map toggle (M) is live.
func Sample() input.State {
	return input.State{
		ToggleMap: rl.IsKeyPressed(rl.KeyM),
	}
}
