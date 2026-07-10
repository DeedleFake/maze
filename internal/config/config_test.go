package config

import (
	"errors"
	"flag"
	"strings"
	"testing"
)

func TestDefaults(t *testing.T) {
	cfg := Defaults()

	if cfg.Width != 16 || cfg.Height != 16 {
		t.Errorf("default size = %dx%d, want 16x16", cfg.Width, cfg.Height)
	}
	if cfg.ControlMode != ModeAuto {
		t.Errorf("ControlMode = %q, want %q", cfg.ControlMode, ModeAuto)
	}
	if !cfg.Sound {
		t.Error("Sound default should be true")
	}
	if cfg.Seed != 0 {
		t.Errorf("Seed = %d, want 0 (time-based)", cfg.Seed)
	}
	if cfg.CellSize != 2 {
		t.Errorf("CellSize = %v, want 2", cfg.CellSize)
	}
	if cfg.InvertSeconds != 0.6 {
		t.Errorf("InvertSeconds = %v, want 0.6", cfg.InvertSeconds)
	}
	if cfg.WindowW != 1280 || cfg.WindowH != 720 {
		t.Errorf("window = %dx%d, want 1280x720", cfg.WindowW, cfg.WindowH)
	}
	if cfg.TextureSet != "classic" {
		t.Errorf("TextureSet = %q, want classic", cfg.TextureSet)
	}
	if !cfg.RatEnabled || !cfg.RocksEnabled || !cfg.LogosEnabled {
		t.Error("props should default to enabled")
	}
	if cfg.QuitOnInput != nil {
		t.Error("QuitOnInput should default to nil")
	}
	if !cfg.VSync {
		t.Error("VSync default should be true")
	}
	if cfg.FOV != 60 {
		t.Errorf("FOV = %v, want 60", cfg.FOV)
	}
	if err := cfg.Validate(); err != nil {
		t.Errorf("Defaults().Validate() = %v", err)
	}
}

func TestInvalidSize(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"width too small", func(c *Config) { c.Width = 7 }, "width"},
		{"width too large", func(c *Config) { c.Width = 129 }, "width"},
		{"height too small", func(c *Config) { c.Height = 0 }, "height"},
		{"height too large", func(c *Config) { c.Height = 200 }, "height"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Defaults()
			tc.mutate(&cfg)
			err := cfg.Validate()
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not mention %q", err, tc.want)
			}
		})
	}
}

func TestSizeBoundsInclusive(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{"width min 8", func(c *Config) { c.Width = MinMazeSize }},
		{"width max 128", func(c *Config) { c.Width = MaxMazeSize }},
		{"height min 8", func(c *Config) { c.Height = MinMazeSize }},
		{"height max 128", func(c *Config) { c.Height = MaxMazeSize }},
		{"both min", func(c *Config) { c.Width, c.Height = MinMazeSize, MinMazeSize }},
		{"both max", func(c *Config) { c.Width, c.Height = MaxMazeSize, MaxMazeSize }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Defaults()
			tc.mutate(&cfg)
			if err := cfg.Validate(); err != nil {
				t.Fatalf("Validate() = %v, want nil", err)
			}
		})
	}

	// Parse path also accepts inclusive endpoints.
	cfg, err := Parse([]string{"-width", "8", "-height", "128"})
	if err != nil {
		t.Fatalf("Parse width=8 height=128: %v", err)
	}
	if cfg.Width != 8 || cfg.Height != 128 {
		t.Errorf("size = %dx%d, want 8x128", cfg.Width, cfg.Height)
	}
}

func TestParseFlags(t *testing.T) {
	cfg, err := Parse([]string{
		"-width", "24",
		"-height", "24",
		"-seed", "42",
		"-mode", "play",
		"-map",
		"-fullscreen",
	})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if cfg.Width != 24 || cfg.Height != 24 {
		t.Errorf("size = %dx%d, want 24x24", cfg.Width, cfg.Height)
	}
	if cfg.Seed != 42 {
		t.Errorf("Seed = %d, want 42", cfg.Seed)
	}
	if cfg.ControlMode != ModePlay {
		t.Errorf("ControlMode = %q, want %q", cfg.ControlMode, ModePlay)
	}
	if !cfg.ShowMap {
		t.Error("ShowMap should be true")
	}
	if !cfg.Fullscreen {
		t.Error("Fullscreen should be true")
	}
	// Unset flags keep defaults.
	if !cfg.Sound {
		t.Error("Sound should remain default true")
	}
}

func TestParseSoundFalse(t *testing.T) {
	cfg, err := Parse([]string{"-sound=false"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if cfg.Sound {
		t.Error("Sound should be false")
	}
}

func TestParseInvalidWidthFlag(t *testing.T) {
	_, err := Parse([]string{"-width", "4"})
	if err == nil {
		t.Fatal("expected error for width 4")
	}
	if !strings.Contains(err.Error(), "width") {
		t.Errorf("error %q should mention width", err)
	}
}

func TestParseInvalidMode(t *testing.T) {
	_, err := Parse([]string{"-mode", "fly"})
	if err == nil {
		t.Fatal("expected error for mode fly")
	}
	if !strings.Contains(err.Error(), "mode") {
		t.Errorf("error %q should mention mode", err)
	}
}

func TestParseHelp(t *testing.T) {
	_, err := Parse([]string{"-h"})
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("Parse(-h) = %v, want flag.ErrHelp", err)
	}
}

func TestParseModeCaseNormalize(t *testing.T) {
	cfg, err := Parse([]string{"-mode", "PLAY"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if cfg.ControlMode != ModePlay {
		t.Errorf("ControlMode = %q, want %q", cfg.ControlMode, ModePlay)
	}
}

func TestEffectiveQuitOnInput(t *testing.T) {
	t.Run("nil auto fullscreen", func(t *testing.T) {
		cfg := Defaults()
		cfg.ControlMode = ModeAuto
		cfg.Fullscreen = true
		if !cfg.EffectiveQuitOnInput() {
			t.Error("want true for auto+fullscreen")
		}
	})
	t.Run("nil auto windowed", func(t *testing.T) {
		cfg := Defaults()
		cfg.ControlMode = ModeAuto
		cfg.Fullscreen = false
		if cfg.EffectiveQuitOnInput() {
			t.Error("want false for auto+windowed")
		}
	})
	t.Run("nil play fullscreen", func(t *testing.T) {
		cfg := Defaults()
		cfg.ControlMode = ModePlay
		cfg.Fullscreen = true
		if cfg.EffectiveQuitOnInput() {
			t.Error("want false for play")
		}
	})
	t.Run("nil hybrid fullscreen", func(t *testing.T) {
		cfg := Defaults()
		cfg.ControlMode = ModeHybrid
		cfg.Fullscreen = true
		if cfg.EffectiveQuitOnInput() {
			t.Error("want false for hybrid (play-friendly after takeover)")
		}
	})
	t.Run("explicit override", func(t *testing.T) {
		cfg := Defaults()
		cfg.ControlMode = ModePlay
		v := true
		cfg.QuitOnInput = &v
		if !cfg.EffectiveQuitOnInput() {
			t.Error("explicit true should win")
		}
	})
	t.Run("flag quit-on-input", func(t *testing.T) {
		cfg, err := Parse([]string{"-quit-on-input", "true", "-mode", "play"})
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if cfg.QuitOnInput == nil || !*cfg.QuitOnInput {
			t.Error("QuitOnInput should be true")
		}
		if !cfg.EffectiveQuitOnInput() {
			t.Error("EffectiveQuitOnInput should be true")
		}
	})
}

func TestTextureSetRejectDotDot(t *testing.T) {
	cfg := Defaults()
	cfg.TextureSet = "../escape"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for .. path")
	}
}
