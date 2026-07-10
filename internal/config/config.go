// Package config holds application configuration: defaults, optional TOML file,
// CLI flags, and validation. Pure Go only — no raylib.
//
// Priority (high → low): CLI flags → maze.toml → Defaults().
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Control modes for config.ControlMode.
const (
	ModeAuto   = "auto"
	ModePlay   = "play"
	ModeHybrid = "hybrid"
)

// Maze dimension bounds (cells). Hard cap 128 for safety.
const (
	MinMazeSize = 8
	MaxMazeSize = 128
)

// Config is the runtime configuration for the maze app.
// Generator is intentionally omitted in v1 (always recursive backtracker).
type Config struct {
	Width, Height    int     // maze cells, default 16,16; valid [8,128]
	Seed             int64   // 0 = time-based once per process
	CellSize         float32 // default 2
	MoveSeconds      float32
	TurnSeconds      float32
	InvertSeconds    float32 // default 0.6
	ControlMode      string  // auto|play|hybrid
	ShowMap          bool
	ShowCompass      bool
	ShowFPS          bool
	Fullscreen       bool
	VSync            bool
	WindowW, WindowH int
	TextureSet       string // "classic" or directory path under validation
	MouseLook        bool
	InvertMouseY     bool
	Sound            bool  // default true; mute with -sound=false
	QuitOnInput      *bool // nil → default from mode+fullscreen
	WallThickness    float32
	FOV              float32
	RatEnabled       bool // default true
	RocksEnabled     bool // default true
	LogosEnabled     bool // default true
}

// Defaults returns a Config with v1 default values.
func Defaults() Config {
	return Config{
		Width:         16,
		Height:        16,
		Seed:          0,
		CellSize:      2,
		MoveSeconds:   0.5,
		TurnSeconds:   0.5,
		InvertSeconds: 0.6,
		ControlMode:   ModeAuto,
		ShowMap:       false,
		ShowCompass:   false,
		ShowFPS:       false,
		Fullscreen:    false,
		VSync:         true,
		WindowW:       1280,
		WindowH:       720,
		TextureSet:    "classic",
		MouseLook:     false,
		InvertMouseY:  false,
		Sound:         true,
		QuitOnInput:   nil,
		WallThickness: 0.25, // ~0.125 × CellSize at default CellSize=2
		FOV:           60,
		RatEnabled:    true,
		RocksEnabled:  true,
		LogosEnabled:  true,
	}
}

// EffectiveQuitOnInput returns whether input should quit the app.
// If QuitOnInput is set, that value wins; otherwise true only for
// auto mode + fullscreen (classic screensaver behavior).
func (c Config) EffectiveQuitOnInput() bool {
	if c.QuitOnInput != nil {
		return *c.QuitOnInput
	}
	return strings.EqualFold(c.ControlMode, ModeAuto) && c.Fullscreen
}

// Validate checks bounds and enums. It does not mutate c.
func (c Config) Validate() error {
	if c.Width < MinMazeSize || c.Width > MaxMazeSize {
		return fmt.Errorf("width %d out of range [%d, %d]", c.Width, MinMazeSize, MaxMazeSize)
	}
	if c.Height < MinMazeSize || c.Height > MaxMazeSize {
		return fmt.Errorf("height %d out of range [%d, %d]", c.Height, MinMazeSize, MaxMazeSize)
	}
	switch strings.ToLower(c.ControlMode) {
	case ModeAuto, ModePlay, ModeHybrid:
		// ok
	default:
		return fmt.Errorf("control mode %q must be auto, play, or hybrid", c.ControlMode)
	}
	if c.CellSize <= 0 {
		return fmt.Errorf("cell size must be positive, got %v", c.CellSize)
	}
	if c.MoveSeconds <= 0 {
		return fmt.Errorf("move seconds must be positive, got %v", c.MoveSeconds)
	}
	if c.TurnSeconds <= 0 {
		return fmt.Errorf("turn seconds must be positive, got %v", c.TurnSeconds)
	}
	if c.InvertSeconds <= 0 {
		return fmt.Errorf("invert seconds must be positive, got %v", c.InvertSeconds)
	}
	if c.WindowW <= 0 || c.WindowH <= 0 {
		return fmt.Errorf("window size must be positive, got %dx%d", c.WindowW, c.WindowH)
	}
	if c.WallThickness <= 0 {
		return fmt.Errorf("wall thickness must be positive, got %v", c.WallThickness)
	}
	if c.FOV <= 0 || c.FOV >= 180 {
		return fmt.Errorf("FOV must be in (0, 180), got %v", c.FOV)
	}
	if err := validateTextureSet(c.TextureSet); err != nil {
		return err
	}
	return nil
}

// validateTextureSet accepts the built-in name "classic" or a directory path.
// Paths are filepath.Clean'd and rejected if any ".." segment remains (path
// confinement). Callers that load files under TextureSet must Join names under
// that cleaned root; Clean alone does not stop all symlink escapes.
func validateTextureSet(set string) error {
	if set == "" {
		return fmt.Errorf("texture set must not be empty")
	}
	if strings.EqualFold(set, "classic") {
		return nil
	}
	clean, err := confineTexturePath(set)
	if err != nil {
		return err
	}
	_ = clean
	return nil
}

// confineTexturePath cleans set and rejects paths that escape via "..".
// Returns the cleaned path on success. Absolute paths are allowed when clean.
func confineTexturePath(set string) (string, error) {
	clean := filepath.Clean(set)
	// After Clean, a surviving ".." means the path walks above its start root.
	if clean == ".." || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("texture set path %q must not escape via ..", set)
	}
	for _, part := range strings.Split(clean, string(os.PathSeparator)) {
		if part == ".." {
			return "", fmt.Errorf("texture set path %q must not contain ..", set)
		}
	}
	// Relative path with volume/root quirks: ensure Clean did not produce empty.
	if clean == "" || clean == "." {
		return "", fmt.Errorf("texture set path %q is not a usable directory", set)
	}
	return clean, nil
}

// Parse builds a Config from defaults, optional maze.toml, and CLI args.
// CLI flags override file values. args should not include the program name
// (same as flag.FlagSet.Parse).
func Parse(args []string) (Config, error) {
	cfg := Defaults()
	if err := loadFile(&cfg); err != nil {
		return Config{}, err
	}
	if err := applyFlags(args, &cfg); err != nil {
		return Config{}, err
	}
	cfg.ControlMode = strings.ToLower(cfg.ControlMode)
	// Normalize built-in texture name; clean directory paths.
	if strings.EqualFold(cfg.TextureSet, "classic") {
		cfg.TextureSet = "classic"
	} else if cfg.TextureSet != "" {
		if clean, err := confineTexturePath(cfg.TextureSet); err == nil {
			cfg.TextureSet = clean
		}
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Load parses configuration from os.Args[1:].
func Load() (Config, error) {
	return Parse(os.Args[1:])
}
