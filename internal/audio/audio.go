//go:build raylib

// Package audio loads and plays the minimal SFX set (footstep, turn, exit).
//
// All files carry //go:build raylib. Call Load after InitWindow (audio device
// is initialized here). Missing files fall back to no-op: Play* is silent.
//
// Resolution order per name:
//  1. Optional override directory (e.g. "assets/sounds")
//  2. Embedded WAVs under sounds/ (//go:embed)
//  3. Silent no-op (invalid Sound — not an error)
package audio

import (
	"os"
	"path/filepath"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// System holds loaded SFX and the master enable flag (config.Sound).
type System struct {
	enabled bool

	footstep rl.Sound
	turn     rl.Sound
	exit     rl.Sound

	deviceReady bool
}

// Load initializes the audio device (if needed) and loads the classic SFX set.
// enabled maps to config.Sound (false → mute; still returns a usable System).
// dir may be empty (embed only) or a path like "assets/sounds".
//
// Never fails hard: missing/invalid files leave that slot as a no-op Sound.
func Load(enabled bool, dir string) *System {
	s := &System{enabled: enabled}
	if !rl.IsAudioDeviceReady() {
		rl.InitAudioDevice()
	}
	s.deviceReady = rl.IsAudioDeviceReady()
	if !s.deviceReady {
		return s
	}
	s.footstep = loadOne(dir, NameFootstep)
	s.turn = loadOne(dir, NameTurn)
	s.exit = loadOne(dir, NameExit)
	return s
}

// SetEnabled toggles mute without unloading (config.Sound / runtime).
func (s *System) SetEnabled(on bool) {
	if s == nil {
		return
	}
	s.enabled = on
}

// Enabled reports whether playback is allowed.
func (s *System) Enabled() bool {
	return s != nil && s.enabled
}

// Unload releases sounds and closes the audio device if we opened it.
// Safe on nil.
func (s *System) Unload() {
	if s == nil {
		return
	}
	unloadIfValid(&s.footstep)
	unloadIfValid(&s.turn)
	unloadIfValid(&s.exit)
	if s.deviceReady && rl.IsAudioDeviceReady() {
		rl.CloseAudioDevice()
	}
	s.deviceReady = false
}

// PlayMove plays the footstep SFX (auto step or play cell change).
func (s *System) PlayMove() { s.play(s.footstep) }

// PlayTurn plays the turn SFX (auto 90° turn).
func (s *System) PlayTurn() { s.play(s.turn) }

// PlayExit plays the exit / maze-complete SFX.
func (s *System) PlayExit() { s.play(s.exit) }

func (s *System) play(snd rl.Sound) {
	if s == nil || !s.enabled || !s.deviceReady {
		return
	}
	if !rl.IsSoundValid(snd) {
		return
	}
	rl.PlaySound(snd)
}

func loadOne(dir, name string) rl.Sound {
	// 1) Override directory file.
	if dir != "" {
		path := filepath.Join(dir, name)
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			snd := rl.LoadSound(path)
			if rl.IsSoundValid(snd) {
				return snd
			}
		}
	}
	// 2) Embed.
	data, err := soundFS.ReadFile("sounds/" + name)
	if err != nil || len(data) == 0 {
		return rl.Sound{}
	}
	wave := rl.LoadWaveFromMemory(".wav", data, int32(len(data)))
	// Wave with zero frames is unusable.
	if wave.FrameCount == 0 {
		return rl.Sound{}
	}
	snd := rl.LoadSoundFromWave(wave)
	rl.UnloadWave(wave)
	if !rl.IsSoundValid(snd) {
		return rl.Sound{}
	}
	return snd
}

func unloadIfValid(snd *rl.Sound) {
	if snd == nil {
		return
	}
	if rl.IsSoundValid(*snd) {
		rl.UnloadSound(*snd)
	}
	*snd = rl.Sound{}
}
