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

Packages that import raylib (including `cmd/maze`, `internal/platform/rlinput`,
`internal/assets`, `internal/render`, `internal/ui`, and `internal/audio`) use
the build constraint `//go:build raylib`. Pure logic packages have no such tag.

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

# Screensaver-like: auto + fullscreen (mouse/key quits; ESC always quits)
go run -tags=raylib ./cmd/maze -fullscreen

# Playable mode (WASD / arrows; no quit-on-mouse-move)
go run -tags=raylib ./cmd/maze -mode play -map -compass

# Mute SFX
go run -tags=raylib ./cmd/maze -sound=false
```

### Idiom hygiene (`go fix` / modernize)

Go 1.26’s `go fix` applies standard **modernizers** that update code toward current
language and library idioms. Run `go fix ./...` periodically and before large
refactors. Optionally surface the same class of suggestions via the
[modernize](https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/modernize)
analyzer (golangci-lint or gopls) without auto-applying.

## Features

| Area | Behavior |
|------|----------|
| **Maze** | Perfect maze (recursive backtracker); seed stream on exit cycle |
| **Auto agent** | Right-hand wall-follow; left-hand after invert; smooth move/turn |
| **Exit cycle** | Smiley contact → walls lower → regenerate → raise; **invert persists** |
| **Rocks** | Polyhedra; contact freezes motion, camera invert (floor/ceiling swap underfoot via `CameraUp` only) |
| **Play / hybrid** | Continuous move + slide collision; hybrid takes over on first input |
| **Map / HUD** | Optional 2D vector map and compass; FPS / debug phase line |
| **Textures** | Classic recreated PNGs (brick, wood, asbestos tile, start/exit/rat/logo) |
| **Sound** | Minimal SFX (footstep, turn, exit); **on by default**; `-sound=false` mutes |
| **Quit policy** | ESC always; quit-on-input default **only** for auto+fullscreen |

### Screensaver quit policy

| Mode | Fullscreen | Mouse / key quit (default) |
|------|------------|----------------------------|
| `auto` | yes | **yes** (classic screensaver) |
| `auto` | no | no (dev-friendly windowed) |
| `play` / `hybrid` | either | **no** (so look/move work) |

Override with `-quit-on-input true|false`. Window close always exits.

### Fidelity notes

- **Wall thickness** and single emission per undirected edge (brick **or** globe — no double draw / Z-fight).
- Wall mesh **omits bottom faces** coplanar with the floor plane.
- **Invert** rolls camera `Up` only; floor/ceiling textures stay on geometric planes.
- Exit billboard uses alpha blend with depth-write off for the translucent smiley.
- **No Windows `.scr` packaging** — normal desktop binary only.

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

## Sounds

Minimal original-inspired WAV SFX (not a full soundtrack):

| File | When |
|------|------|
| `footstep.wav` | Auto move step starts; play mode enters a new cell |
| `turn.wav` | Auto turn starts; play mode cardinal facing changes via turn keys |
| `exit.wav` | Exit trigger (maze complete) |

| Path | Role |
|------|------|
| `internal/audio/sounds/` | `//go:embed` sources |
| `assets/sounds/` | Design/shipping layout; preferred at runtime when present |

`audio.Load(enabled, dir)` resolution: override dir → embed → silent no-op if
missing. Mute with `-sound=false` (default is on). `TestSoundTreesInSync`
keeps the dual trees identical.

## Configuration (CLI highlights)

```text
-width / -height     maze cells (default 16×16, range [8,128])
-seed                0 = time-based once per process
-mode                auto | play | hybrid
-map -compass -fps   overlays
-fullscreen -vsync
-sound               default true; -sound=false mutes
-quit-on-input       true|false; default depends on mode+fullscreen
-texture-set         "classic" or directory path
-mouse-look          capture mouse for play look
-move-seconds / -turn-seconds / -invert-seconds
-wall-thickness -fov -cell-size
-rat -rocks -logos   prop toggles
```

## Current status

Playable recreation of the classic 3D Maze loop: generate → raise walls →
auto-solve or play → exit regenerate (invert-aware), rocks, map HUD, minimal
SFX, and screensaver quit-on-input. Ship as a normal desktop binary (not
`.scr`).

## Releases

Multi-platform binaries are built on **version tag** pushes (e.g. `v0.1.0`) by
[`.github/workflows/release.yml`](.github/workflows/release.yml):

1. Tag and push (semver-style `v*`):
   ```bash
   git tag v0.1.0
   git push origin v0.1.0
   ```
2. CI runs a **native** matrix (Linux amd64, Windows amd64, macOS arm64) with:
   ```bash
   go build -tags=raylib ./cmd/maze
   ```
3. Artifacts attach to the GitHub Release as:
   - `maze-v0.1.0-linux-amd64`
   - `maze-v0.1.0-windows-amd64.exe`
   - `maze-v0.1.0-darwin-arm64`
   - `SHA256SUMS` (checksums for all binaries)

Pure logic CI stays in [`.github/workflows/test.yml`](.github/workflows/test.yml)
(`go test ./...` only). There is **no Makefile** — local and CI use the `go`
tool directly. No Windows `.scr` packaging.

## License

MIT — see [LICENSE](LICENSE).
