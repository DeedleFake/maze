package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

const (
	// configFileName is the optional TOML file looked up relative to the process CWD,
	// then under the user config directory (…/maze/maze.toml).
	configFileName = "maze.toml"

	// supportedConfigVersion is the only TOML schema version accepted when set.
	supportedConfigVersion = 1
)

// fileConfig mirrors maze.toml keys. Pointer fields mean "unset" so missing keys
// leave Defaults() values intact when applied.
type fileConfig struct {
	Version       *int     `toml:"version"`
	Width         *int     `toml:"width"`
	Height        *int     `toml:"height"`
	Seed          *int64   `toml:"seed"`
	CellSize      *float32 `toml:"cell_size"`
	MoveSeconds   *float32 `toml:"move_seconds"`
	TurnSeconds   *float32 `toml:"turn_seconds"`
	InvertSeconds *float32 `toml:"invert_seconds"`
	Mode          *string  `toml:"mode"`
	ShowMap       *bool    `toml:"show_map"`
	ShowCompass   *bool    `toml:"show_compass"`
	ShowFPS       *bool    `toml:"show_fps"`
	Fullscreen    *bool    `toml:"fullscreen"`
	VSync         *bool    `toml:"vsync"`
	WindowW       *int     `toml:"window_w"`
	WindowH       *int     `toml:"window_h"`
	TextureSet    *string  `toml:"texture_set"`
	MouseLook     *bool    `toml:"mouse_look"`
	InvertMouseY  *bool    `toml:"invert_mouse_y"`
	Sound         *bool    `toml:"sound"`
	QuitOnInput   *bool    `toml:"quit_on_input"`
	WallThickness *float32 `toml:"wall_thickness"`
	FOV           *float32 `toml:"fov"`
	RatEnabled    *bool    `toml:"rat"`
	RocksEnabled  *bool    `toml:"rocks"`
	LogosEnabled  *bool    `toml:"logos"`
}

// loadFile applies an optional maze.toml onto cfg (defaults already applied).
// Missing file is not an error. Invalid TOML or unsupported version is an error.
// Lookup order: ./maze.toml, then $UserConfigDir/maze/maze.toml.
func loadFile(cfg *Config) error {
	path, err := findConfigFile()
	if err != nil {
		return err
	}
	if path == "" {
		return nil
	}
	return applyTOMLFile(path, cfg)
}

// findConfigFile returns the first existing maze.toml path, or "" if none.
func findConfigFile() (string, error) {
	if st, err := os.Stat(configFileName); err == nil && !st.IsDir() {
		return configFileName, nil
	} else if err != nil && !os.IsNotExist(err) {
		return "", fmt.Errorf("config: stat %s: %w", configFileName, err)
	}

	dir, err := os.UserConfigDir()
	if err != nil {
		// No usable config dir — treat as "no file".
		return "", nil
	}
	p := filepath.Join(dir, "maze", configFileName)
	if st, err := os.Stat(p); err == nil && !st.IsDir() {
		return p, nil
	} else if err != nil && !os.IsNotExist(err) {
		return "", fmt.Errorf("config: stat %s: %w", p, err)
	}
	return "", nil
}

// applyTOMLFile decodes path and merges non-nil fields into cfg.
// Package-visible for tests; production uses loadFile.
func applyTOMLFile(path string, cfg *Config) error {
	var fc fileConfig
	// Unknown keys are ignored by design (md.Undecoded not checked in v1).
	if _, err := toml.DecodeFile(path, &fc); err != nil {
		return fmt.Errorf("config: read %s: %w", path, err)
	}
	if err := applyFileConfig(&fc, cfg); err != nil {
		return fmt.Errorf("config: %s: %w", path, err)
	}
	return nil
}

func applyFileConfig(fc *fileConfig, cfg *Config) error {
	if fc.Version != nil && *fc.Version != supportedConfigVersion {
		return fmt.Errorf("unsupported version %d (want %d)", *fc.Version, supportedConfigVersion)
	}
	if fc.Width != nil {
		cfg.Width = *fc.Width
	}
	if fc.Height != nil {
		cfg.Height = *fc.Height
	}
	if fc.Seed != nil {
		cfg.Seed = *fc.Seed
	}
	if fc.CellSize != nil {
		cfg.CellSize = *fc.CellSize
	}
	if fc.MoveSeconds != nil {
		cfg.MoveSeconds = *fc.MoveSeconds
	}
	if fc.TurnSeconds != nil {
		cfg.TurnSeconds = *fc.TurnSeconds
	}
	if fc.InvertSeconds != nil {
		cfg.InvertSeconds = *fc.InvertSeconds
	}
	if fc.Mode != nil {
		cfg.ControlMode = *fc.Mode
	}
	if fc.ShowMap != nil {
		cfg.ShowMap = *fc.ShowMap
	}
	if fc.ShowCompass != nil {
		cfg.ShowCompass = *fc.ShowCompass
	}
	if fc.ShowFPS != nil {
		cfg.ShowFPS = *fc.ShowFPS
	}
	if fc.Fullscreen != nil {
		cfg.Fullscreen = *fc.Fullscreen
	}
	if fc.VSync != nil {
		cfg.VSync = *fc.VSync
	}
	if fc.WindowW != nil {
		cfg.WindowW = *fc.WindowW
	}
	if fc.WindowH != nil {
		cfg.WindowH = *fc.WindowH
	}
	if fc.TextureSet != nil {
		cfg.TextureSet = *fc.TextureSet
	}
	if fc.MouseLook != nil {
		cfg.MouseLook = *fc.MouseLook
	}
	if fc.InvertMouseY != nil {
		cfg.InvertMouseY = *fc.InvertMouseY
	}
	if fc.Sound != nil {
		cfg.Sound = *fc.Sound
	}
	if fc.QuitOnInput != nil {
		v := *fc.QuitOnInput
		cfg.QuitOnInput = &v
	}
	if fc.WallThickness != nil {
		cfg.WallThickness = *fc.WallThickness
	}
	if fc.FOV != nil {
		cfg.FOV = *fc.FOV
	}
	if fc.RatEnabled != nil {
		cfg.RatEnabled = *fc.RatEnabled
	}
	if fc.RocksEnabled != nil {
		cfg.RocksEnabled = *fc.RocksEnabled
	}
	if fc.LogosEnabled != nil {
		cfg.LogosEnabled = *fc.LogosEnabled
	}
	return nil
}
