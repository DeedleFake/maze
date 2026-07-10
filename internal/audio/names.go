package audio

// Sound file basenames (v1 minimal SFX set). Pure — no raylib.
// Used by Load (raylib build) and dual-tree sync tests.
const (
	NameFootstep = "footstep.wav"
	NameTurn     = "turn.wav"
	NameExit     = "exit.wav"
)

// ClassicSoundNames is the ordered minimal SFX set for both trees and Load.
var ClassicSoundNames = []string{
	NameFootstep,
	NameTurn,
	NameExit,
}
