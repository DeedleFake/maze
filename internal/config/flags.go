package config

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// applyFlags overlays CLI flags onto cfg. Unknown flags are errors.
// -h / -help prints flag usage to stderr and returns flag.ErrHelp.
func applyFlags(args []string, cfg *Config) error {
	fs := flag.NewFlagSet("maze", flag.ContinueOnError)
	// Capture FlagSet chatter (usage, bad-flag messages); re-emit help to stderr.
	var out strings.Builder
	fs.SetOutput(&out)

	fs.IntVar(&cfg.Width, "width", cfg.Width, "maze width in cells")
	fs.IntVar(&cfg.Height, "height", cfg.Height, "maze height in cells")
	fs.Int64Var(&cfg.Seed, "seed", cfg.Seed, "RNG seed (0 = time-based once per process)")
	fs.Var(float32Flag{&cfg.CellSize}, "cell-size", "cell size in world units")
	fs.Var(float32Flag{&cfg.MoveSeconds}, "move-seconds", "seconds per auto move step")
	fs.Var(float32Flag{&cfg.TurnSeconds}, "turn-seconds", "seconds per auto turn")
	fs.Var(float32Flag{&cfg.InvertSeconds}, "invert-seconds", "seconds for invert animation")
	fs.StringVar(&cfg.ControlMode, "mode", cfg.ControlMode, "control mode: auto, play, or hybrid")
	fs.BoolVar(&cfg.ShowMap, "map", cfg.ShowMap, "show 2D map overlay")
	fs.BoolVar(&cfg.ShowCompass, "compass", cfg.ShowCompass, "show compass")
	fs.BoolVar(&cfg.ShowFPS, "fps", cfg.ShowFPS, "show FPS counter")
	fs.BoolVar(&cfg.Fullscreen, "fullscreen", cfg.Fullscreen, "start fullscreen")
	fs.BoolVar(&cfg.VSync, "vsync", cfg.VSync, "enable vertical sync")
	fs.IntVar(&cfg.WindowW, "window-w", cfg.WindowW, "window width in pixels")
	fs.IntVar(&cfg.WindowH, "window-h", cfg.WindowH, "window height in pixels")
	fs.StringVar(&cfg.TextureSet, "texture-set", cfg.TextureSet, `texture set name ("classic") or directory path`)
	fs.BoolVar(&cfg.MouseLook, "mouse-look", cfg.MouseLook, "enable mouse look in play mode")
	fs.BoolVar(&cfg.InvertMouseY, "invert-mouse-y", cfg.InvertMouseY, "invert mouse Y axis")
	fs.BoolVar(&cfg.Sound, "sound", cfg.Sound, "enable sound (use -sound=false to mute)")
	fs.Var(float32Flag{&cfg.WallThickness}, "wall-thickness", "wall thickness in world units")
	fs.Var(float32Flag{&cfg.FOV}, "fov", "field of view in degrees")
	fs.BoolVar(&cfg.RatEnabled, "rat", cfg.RatEnabled, "enable rat agent")
	fs.BoolVar(&cfg.RocksEnabled, "rocks", cfg.RocksEnabled, "enable invert rocks")
	fs.BoolVar(&cfg.LogosEnabled, "logos", cfg.LogosEnabled, "enable logo props")

	// Optional: empty means leave QuitOnInput as nil (mode+fullscreen default).
	quitOnInput := ""
	fs.StringVar(&quitOnInput, "quit-on-input", "", "quit on mouse/key input (true/false); default depends on mode+fullscreen")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			// Parse already wrote usage into out; print it for discovery.
			if out.Len() == 0 {
				fs.SetOutput(os.Stderr)
				fs.Usage()
			} else {
				fmt.Fprint(os.Stderr, out.String())
			}
			return flag.ErrHelp
		}
		return fmt.Errorf("flags: %w", err)
	}
	if quitOnInput != "" {
		v, err := strconv.ParseBool(quitOnInput)
		if err != nil {
			return fmt.Errorf("flags: invalid -quit-on-input %q: %w", quitOnInput, err)
		}
		cfg.QuitOnInput = &v
	}
	return nil
}

// float32Flag implements flag.Value for float32 fields.
type float32Flag struct {
	p *float32
}

func (f float32Flag) String() string {
	if f.p == nil {
		return "0"
	}
	return strconv.FormatFloat(float64(*f.p), 'g', -1, 32)
}

func (f float32Flag) Set(s string) error {
	v, err := strconv.ParseFloat(s, 32)
	if err != nil {
		return err
	}
	*f.p = float32(v)
	return nil
}

func (f float32Flag) IsBoolFlag() bool { return false }
