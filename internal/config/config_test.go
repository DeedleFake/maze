package config

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"runtime"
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
	isolateConfigLookup(t)
	cfg, err := Parse([]string{"-width", "8", "-height", "128"})
	if err != nil {
		t.Fatalf("Parse width=8 height=128: %v", err)
	}
	if cfg.Width != 8 || cfg.Height != 128 {
		t.Errorf("size = %dx%d, want 8x128", cfg.Width, cfg.Height)
	}
}

func TestParseFlags(t *testing.T) {
	isolateConfigLookup(t)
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
	// Unset flags keep defaults (no ambient maze.toml).
	if !cfg.Sound {
		t.Error("Sound should remain default true")
	}
}

func TestParseSoundFalse(t *testing.T) {
	isolateConfigLookup(t)
	cfg, err := Parse([]string{"-sound=false"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if cfg.Sound {
		t.Error("Sound should be false")
	}
}

func TestParseInvalidWidthFlag(t *testing.T) {
	isolateConfigLookup(t)
	_, err := Parse([]string{"-width", "4"})
	if err == nil {
		t.Fatal("expected error for width 4")
	}
	if !strings.Contains(err.Error(), "width") {
		t.Errorf("error %q should mention width", err)
	}
}

func TestParseInvalidMode(t *testing.T) {
	isolateConfigLookup(t)
	_, err := Parse([]string{"-mode", "fly"})
	if err == nil {
		t.Fatal("expected error for mode fly")
	}
	if !strings.Contains(err.Error(), "mode") {
		t.Errorf("error %q should mention mode", err)
	}
}

func TestParseHelp(t *testing.T) {
	isolateConfigLookup(t)
	_, err := Parse([]string{"-h"})
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("Parse(-h) = %v, want flag.ErrHelp", err)
	}
}

func TestParseModeCaseNormalize(t *testing.T) {
	isolateConfigLookup(t)
	cfg, err := Parse([]string{"-mode", "PLAY"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if cfg.ControlMode != ModePlay {
		t.Errorf("ControlMode = %q, want %q", cfg.ControlMode, ModePlay)
	}
}

func TestParseTextureSetClassicNormalize(t *testing.T) {
	isolateConfigLookup(t)
	cfg, err := Parse([]string{"-texture-set", "Classic"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if cfg.TextureSet != "classic" {
		t.Errorf("TextureSet = %q, want classic", cfg.TextureSet)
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
		isolateConfigLookup(t)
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
	cases := []string{
		"../escape",
		"foo/../../escape",
		"..",
		filepath.Join("a", "..", "..", "b"),
	}
	for _, path := range cases {
		t.Run(path, func(t *testing.T) {
			cfg := Defaults()
			cfg.TextureSet = path
			if err := cfg.Validate(); err == nil {
				t.Fatalf("expected error for texture set %q", path)
			}
		})
	}
}

func TestTextureSetAccepts(t *testing.T) {
	cases := []string{
		"classic",
		"Classic",
		"assets/textures",
		filepath.Join("assets", "textures"),
		"./assets/textures",
	}
	for _, path := range cases {
		t.Run(path, func(t *testing.T) {
			cfg := Defaults()
			cfg.TextureSet = path
			if err := cfg.Validate(); err != nil {
				t.Fatalf("Validate(%q) = %v", path, err)
			}
		})
	}
}

func TestConfineTexturePath(t *testing.T) {
	got, err := confineTexturePath("assets/textures/../textures")
	if err != nil {
		t.Fatalf("confineTexturePath: %v", err)
	}
	want := filepath.Clean("assets/textures/../textures")
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if _, err := confineTexturePath("../nope"); err == nil {
		t.Fatal("expected error for ../nope")
	}
}

func TestApplyTOMLFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "maze.toml")
	content := `
version = 1
width = 24
height = 20
seed = 99
mode = "play"
show_map = true
sound = false
texture_set = "assets/textures"
fov = 75.5
quit_on_input = true
rat = false
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := Defaults()
	if err := applyTOMLFile(path, &cfg); err != nil {
		t.Fatalf("applyTOMLFile: %v", err)
	}
	if cfg.Width != 24 || cfg.Height != 20 {
		t.Errorf("size = %dx%d, want 24x20", cfg.Width, cfg.Height)
	}
	if cfg.Seed != 99 {
		t.Errorf("Seed = %d, want 99", cfg.Seed)
	}
	if cfg.ControlMode != "play" {
		t.Errorf("ControlMode = %q, want play", cfg.ControlMode)
	}
	if !cfg.ShowMap {
		t.Error("ShowMap should be true")
	}
	if cfg.Sound {
		t.Error("Sound should be false")
	}
	if cfg.TextureSet != "assets/textures" {
		t.Errorf("TextureSet = %q", cfg.TextureSet)
	}
	if cfg.FOV != 75.5 {
		t.Errorf("FOV = %v, want 75.5", cfg.FOV)
	}
	if cfg.QuitOnInput == nil || !*cfg.QuitOnInput {
		t.Error("QuitOnInput should be true")
	}
	if cfg.RatEnabled {
		t.Error("RatEnabled should be false")
	}
	// Unset keys keep defaults.
	if cfg.WindowW != 1280 {
		t.Errorf("WindowW = %d, want default 1280", cfg.WindowW)
	}
}

func TestApplyTOMLPartialKeepsDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "partial.toml")
	if err := os.WriteFile(path, []byte("width = 32\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Defaults()
	if err := applyTOMLFile(path, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 32 {
		t.Errorf("Width = %d, want 32", cfg.Width)
	}
	if cfg.Height != 16 {
		t.Errorf("Height = %d, want default 16", cfg.Height)
	}
	if cfg.ControlMode != ModeAuto {
		t.Errorf("ControlMode = %q, want auto", cfg.ControlMode)
	}
}

func TestApplyTOMLUnsupportedVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.toml")
	if err := os.WriteFile(path, []byte("version = 99\nwidth = 16\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Defaults()
	err := applyTOMLFile(path, &cfg)
	if err == nil {
		t.Fatal("expected version error")
	}
	if !strings.Contains(err.Error(), "version") {
		t.Errorf("error %q should mention version", err)
	}
}

func TestApplyTOMLInvalidSyntax(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.toml")
	if err := os.WriteFile(path, []byte("width = [not valid\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Defaults()
	if err := applyTOMLFile(path, &cfg); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestParseCLIOverridesTOML(t *testing.T) {
	dir := isolateConfigLookup(t)
	// Write maze.toml in a temp dir and chdir so loadFile finds it.
	path := filepath.Join(dir, "maze.toml")
	content := `
version = 1
width = 20
height = 20
mode = "auto"
sound = false
texture_set = "assets/textures"
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Parse([]string{"-width", "32", "-mode", "play", "-texture-set", "classic"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if cfg.Width != 32 {
		t.Errorf("Width = %d, want CLI 32 (over file 20)", cfg.Width)
	}
	if cfg.Height != 20 {
		t.Errorf("Height = %d, want file 20", cfg.Height)
	}
	if cfg.ControlMode != ModePlay {
		t.Errorf("ControlMode = %q, want play from CLI", cfg.ControlMode)
	}
	if cfg.Sound {
		t.Error("Sound should be false from file")
	}
	if cfg.TextureSet != "classic" {
		t.Errorf("TextureSet = %q, want classic from CLI (over file assets/textures)", cfg.TextureSet)
	}
}

func TestParseLoadsMazeTOML(t *testing.T) {
	dir := isolateConfigLookup(t)
	if err := os.WriteFile(filepath.Join(dir, "maze.toml"), []byte(`
version = 1
width = 12
mode = "hybrid"
`), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Parse(nil)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if cfg.Width != 12 {
		t.Errorf("Width = %d, want 12", cfg.Width)
	}
	if cfg.ControlMode != ModeHybrid {
		t.Errorf("ControlMode = %q, want hybrid", cfg.ControlMode)
	}
}

func TestParseLoadsUserConfigDir(t *testing.T) {
	// Empty cwd; config only under the isolated user config dir.
	isolateConfigLookup(t)

	userDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("UserConfigDir: %v", err)
	}
	mazeDir := filepath.Join(userDir, "maze")
	if err := os.MkdirAll(mazeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(mazeDir, "maze.toml")
	if err := os.WriteFile(path, []byte(`
version = 1
width = 28
mode = "play"
sound = false
`), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Parse(nil)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if cfg.Width != 28 {
		t.Errorf("Width = %d, want 28 from user config dir", cfg.Width)
	}
	if cfg.ControlMode != ModePlay {
		t.Errorf("ControlMode = %q, want play", cfg.ControlMode)
	}
	if cfg.Sound {
		t.Error("Sound should be false from user config dir")
	}
}

func TestParseCWDBeatsUserConfigDir(t *testing.T) {
	dir := isolateConfigLookup(t)

	userDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("UserConfigDir: %v", err)
	}
	mazeDir := filepath.Join(userDir, "maze")
	if err := os.MkdirAll(mazeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mazeDir, "maze.toml"), []byte(`
version = 1
width = 40
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "maze.toml"), []byte(`
version = 1
width = 18
`), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Parse(nil)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if cfg.Width != 18 {
		t.Errorf("Width = %d, want 18 from cwd (over user config 40)", cfg.Width)
	}
}

func TestParseNoConfigFile(t *testing.T) {
	isolateConfigLookup(t)
	cfg, err := Parse(nil)
	if err != nil {
		t.Fatalf("Parse with no file: %v", err)
	}
	if cfg.Width != 16 {
		t.Errorf("Width = %d, want default 16", cfg.Width)
	}
	if !cfg.Sound {
		t.Error("Sound should remain default true with no config file")
	}
}

func TestParseTextureSetFlag(t *testing.T) {
	isolateConfigLookup(t)
	cfg, err := Parse([]string{"-texture-set", "assets/textures"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := filepath.Clean("assets/textures")
	if cfg.TextureSet != want {
		t.Errorf("TextureSet = %q, want %q", cfg.TextureSet, want)
	}
}

func TestParseTextureSetRejectsDotDot(t *testing.T) {
	isolateConfigLookup(t)
	_, err := Parse([]string{"-texture-set", "../escape"})
	if err == nil {
		t.Fatal("expected error for -texture-set ../escape")
	}
}

// isolateConfigLookup chdirs to a temp dir and redirects the OS user config
// location so loadFile cannot see a repo maze.toml or the developer's config.
// Returns the isolated cwd.
//
// Covers Linux (XDG_CONFIG_HOME), Windows (AppData), and Darwin (HOME →
// ~/Library/Application Support via os.UserConfigDir).
func isolateConfigLookup(t *testing.T) string {
	t.Helper()
	cwd := t.TempDir()
	configRoot := t.TempDir()
	home := t.TempDir()

	// Unix: UserConfigDir prefers XDG_CONFIG_HOME when set.
	t.Setenv("XDG_CONFIG_HOME", configRoot)
	// Windows: UserConfigDir uses %AppData%.
	t.Setenv("AppData", configRoot)
	// Darwin / Unix fallback: HOME controls UserConfigDir when XDG is unset;
	// keep HOME under our control even when XDG is set (defense in depth).
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	// Ensure Darwin path under HOME cannot accidentally exist from a prior run.
	// (UserConfigDir on Darwin is $HOME/Library/Application Support.)
	if runtime.GOOS == "darwin" {
		// configRoot is still not used on Darwin; isolation is via empty HOME.
		_ = configRoot
	}

	t.Chdir(cwd)
	return cwd
}
