# Maze

A faithful recreation of the classic Windows **3D Maze** screensaver, written in
**Go 1.26+** and rendered with [raylib](https://www.raylib.com/) via
[raylib-go](https://github.com/gen2brain/raylib-go).

Design notes live in [`docs/design.md`](docs/design.md).

## Requirements

| What | Notes |
|------|--------|
| **Go 1.26+** | Module declares `go 1.26` |
| **CGO + system OpenGL/raylib deps** | Only for builds with `-tags=raylib` |
| **No Makefile** | Use the `go` tool directly |

### System packages (CGO / raylib builds)

Needed only when you run or build with `-tags=raylib` (not for default tests):

- **Linux:** OpenGL and X11 (or Wayland) development libraries, e.g. on Debian/Ubuntu:
  ```bash
  sudo apt install libgl1-mesa-dev libx11-dev libxcursor-dev libxrandr-dev \
    libxinerama-dev libxi-dev libxxf86vm-dev
  ```
  See [raylib-go requirements](https://github.com/gen2brain/raylib-go#requirements) for other distros.
- **macOS:** Xcode Command Line Tools
- **Windows:** MinGW-w64 or MSVC (CGO-capable toolchain)

## Build tags

Packages that import raylib (including `cmd/maze` and `internal/platform/rlinput`)
use the build constraint `//go:build raylib`. Pure logic packages have no such tag.

| Command | What runs |
|---------|-----------|
| `go test ./...` | Pure packages only (default local + CI path; no CGO) |
| `go build -tags=raylib ./cmd/maze` | Full application |
| `go run -tags=raylib ./cmd/maze` | Run the app |
| `go test -tags=raylib ./...` | All packages when system deps are present |

## Everyday commands

```bash
# Pure logic (default; no CGO / no system OpenGL)
go test ./...
go test -race ./...
go vet ./...
go fix ./...

# Full app (needs raylib system deps + CGO)
go build -tags=raylib -o maze ./cmd/maze
go run -tags=raylib ./cmd/maze

# Optional: modernize diagnostics via golangci-lint or gopls (not required)
# golangci-lint run --enable-only=modernize ./...
```

### Idiom hygiene (`go fix` / modernize)

Go 1.26’s `go fix` applies standard **modernizers** that update code toward current
language and library idioms. Run `go fix ./...` periodically and before large
refactors. Optionally surface the same class of suggestions via the
[modernize](https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/modernize)
analyzer (golangci-lint or gopls) without auto-applying.

## Textures

Classic recreated PNGs (not Microsoft originals) ship in two places that must
stay identical:

| Path | Role |
|------|------|
| `internal/assets/textures/` | `//go:embed` sources (rebuild required after edits) |
| `assets/textures/` | Design/shipping layout; used at runtime when present via `Load("assets/textures")` |

`assets.Load(dir)` resolution per file: override dir → embed → procedural
`GenImage*` fallback. A pure test (`TestTextureTreesInSync`) fails if the two
trees diverge.

With `texture_set = "classic"` (default), the app prefers `assets/textures/` when
that directory exists, otherwise embed + procedural. Set `texture_set` (or
`-texture-set`) to another directory of the same PNG basenames to override.
A missing override directory (or missing files inside it) is not a hard error:
each texture falls back to embed, then procedural `GenImage*`.

## Configuration

Priority (**high → low**): **CLI flags** → optional **`maze.toml`** → built-in defaults.

### Config file

Optional TOML, looked up in order:

1. `./maze.toml` (process working directory)
2. `$UserConfigDir/maze/maze.toml` (e.g. `~/.config/maze/maze.toml` on Linux)

Missing file is fine. Unknown keys are ignored; only set keys override defaults.
`version` must be `1` when present. Copy the checked-in example to enable a
local file (gitignored as `maze.toml`):

```bash
cp maze.example.toml maze.toml
```

See [`maze.example.toml`](maze.example.toml) for the full key list.

```toml
version = 1
width = 24
height = 24
mode = "play"
show_map = true
sound = true
texture_set = "classic"   # or a directory path (no ".." escape)
```

### CLI flags

```bash
go run -tags=raylib ./cmd/maze -h   # full flag list

# Examples
go run -tags=raylib ./cmd/maze -width 24 -height 24 -seed 42 -mode play -map
go run -tags=raylib ./cmd/maze -sound=false -fullscreen
go run -tags=raylib ./cmd/maze -texture-set assets/textures
go run -tags=raylib ./cmd/maze -width 32   # overrides width from maze.toml
```

| Flag | TOML key | Default | Notes |
|------|----------|---------|--------|
| `-width` / `-height` | `width` / `height` | 16 / 16 | Cells; valid **[8, 128]** |
| `-seed` | `seed` | 0 | 0 = time-based once per process |
| `-mode` | `mode` | `auto` | `auto` \| `play` \| `hybrid` |
| `-map` / `-compass` / `-fps` | `show_map` / `show_compass` / `show_fps` | false | HUD toggles |
| `-fullscreen` | `fullscreen` | false | |
| `-vsync` | `vsync` | true | |
| `-window-w` / `-window-h` | `window_w` / `window_h` | 1280 / 720 | Pixels |
| `-texture-set` | `texture_set` | `classic` | Name or directory; paths cleaned, `..` rejected |
| `-sound` | `sound` | true | Use `-sound=false` to mute |
| `-quit-on-input` | `quit_on_input` | (mode+fullscreen) | Explicit true/false; default true only for auto+fullscreen |
| `-cell-size` | `cell_size` | 2 | World units |
| `-move-seconds` / `-turn-seconds` / `-invert-seconds` | same snake_case | 0.5 / 0.5 / 0.6 | Timing |
| `-wall-thickness` | `wall_thickness` | 0.25 | World units |
| `-fov` | `fov` | 60 | Degrees, (0, 180) |
| `-mouse-look` / `-invert-mouse-y` | `mouse_look` / `invert_mouse_y` | false | Play mode |
| `-rat` / `-rocks` / `-logos` | `rat` / `rocks` / `logos` | true | Prop toggles |

## Current status

Black window titled **Maze**, ESC quits. The raylib build loads and unloads the
texture set after `InitWindow` (nothing drawn with them yet). Config supports
CLI flags and optional `maze.toml`. Logic packages and maze generation land in
follow-up work.

## License

MIT — see [LICENSE](LICENSE).
