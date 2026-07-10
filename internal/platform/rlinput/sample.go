//go:build raylib

// Package rlinput samples raylib input into pure input.State.
package rlinput

import "maze/internal/input"

// Sample polls the current keyboard/mouse state from raylib.
// Stub: returns a zero State until playable-mode wiring lands.
func Sample() input.State {
	return input.State{}
}
