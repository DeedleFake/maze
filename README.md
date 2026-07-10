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

## Current status

Black window titled **Maze**, ESC quits. The raylib build loads and unloads the
classic texture set after `InitWindow` (nothing drawn with them yet). Logic
packages and maze generation land in follow-up work.

## License

MIT — see [LICENSE](LICENSE).
