// Package input holds pure keyboard/mouse state for the maze app.
// It never imports raylib; platform sampling lives in platform/rlinput.
package input

// State is one frame of polled input. Pure data only — no raylib types.
type State struct {
	Forward, Back, Left, Right bool
	TurnLeft, TurnRight        bool
	MouseDX, MouseDY           float32
	MouseMoved                 bool // any nonzero mouse delta this frame
	AnyKey                     bool // for screensaver quit
	ToggleMap                  bool
	Quit                       bool // ESC
}
