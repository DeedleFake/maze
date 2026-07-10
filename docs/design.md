# Design Document: Windows 3D Maze Screensaver Recreation (Go + Raylib)

| Field | Value |
|-------|-------|
| **Title** | Maze — Faithful Windows 3D Maze Screensaver Recreation |
| **Author** | TBD |
| **Date** | 2026-07-09 |
| **Status** | Draft (revised ×3; open questions closed by user) |
| **Stack** | Go 1.26+ · [gen2brain/raylib-go](https://github.com/gen2brain/raylib-go) · OpenGL (via raylib) |
| **Workspace** | `/home/deedles/devel/maze` (greenfield) |
| **Module path (v1)** | `maze` (local module; rename to a hosted path when published) |

---

## Overview

This document specifies a complete, implementable recreation of the classic Microsoft **3D Maze** screensaver (Windows 95 through ME, OpenGL-based). The product is a cross-platform desktop application written in **Go** and rendered with **raylib** through the **raylib-go** bindings. The primary experience matches the original: a first-person camera walks an automatically solved, procedurally generated simply-connected maze with brick walls, wooden floor, asbestos-tile ceiling, decorative props (rat, OpenGL logo, rotating polyhedra, smiley exit), wall-raise animation, and optional map overlay.

Beyond pure screensaver fidelity, the design supports **playable mode** (keyboard / mouse look with collision), **configuration** (maze size, speed, textures, overlays), and clean packaging for Linux, Windows, and macOS. Maze generation, agent logic, and rendering are deliberately decoupled so pure Go packages can be unit-tested without a GPU.

---

## Background & Motivation

### Original product behavior

The Windows **3D Maze** screensaver (`ssmaze.scr`) presented a randomly generated maze each run. The "player" spawned facing a floating **Start** button and then auto-traversed the maze with the **right-hand rule** (wall-following). Because mazes were **simply connected** (perfect mazes: no loops, one path between any two cells), wall-following is guaranteed to reach the exit.

Default materials:

| Surface | Texture |
|---------|---------|
| Walls | Red brick (occasional OpenGL Programming Guide globe decal) |
| Floor | Wooden planks / checker-style wood |
| Ceiling | Asbestos-tile pattern |

Decorative and interactive objects:

| Object | Behavior |
|--------|----------|
| **Start button** | Billboard at spawn-facing cell; visual only |
| **Smiley face (exit)** | Translucent floating goal; contact collapses walls, regenerates maze, raises walls again |
| **Rat** | Independent 2D sprite agent also wall-following (often faster tick rate) |
| **OpenGL logo** | Floating billboard; cosmetic |
| **Gray polyhedra** (tetra/octa/icosa/dodeca-style rocks) | Rotate in place; contact freezes motion, **inverts camera** (ceiling appears underfoot), switches hand rule L↔R, removes the rock |
| **Map overlay** | Vector 2D plan: walls white; player blue triangle; start red; exit green; rocks white rotating; logos white static; rat orange |

**Invert persistence (original):** If the maze is completed and reset while upside down, the **next** maze may still be traversed upside down (left-hand wall-follow; camera upside-down so floor/ceiling planes trade underfoot/overhead appearance) until another rock flips orientation again. This recreation **preserves** that behavior (see [Session orientation](#session-orientation-invert-persistence)).

Later versions allowed custom / animated textures. Configuration historically covered maze dimensions (commonly ~16×16), speed, texture sets, and map visibility.

### Why recreate it now

- Nostalgic, self-contained demo of **procedural generation + 3D navigation + simple AI**
- Excellent teaching / portfolio project for Go systems structure with real-time graphics
- Original binary is discontinued and awkward to run; open reimplementations (WebGL, XScreenSaver Maze3D) prove demand
- Greenfield workspace allows a clean module layout without legacy constraints

### Pain points of naïve ports

| Pain point | Mitigation in this design |
|------------|---------------------------|
| Hardcoding graphics into generation | Separate `maze` (pure logic) from `render` |
| Paper-thin walls / Z-fighting | Explicit wall thickness + epsilon offsets |
| Untestable simulation | Headless packages + fixed-seed tests |
| Asset legality | Ship original-inspired *recreations*, document provenance |
| CGO / raylib friction | Document system deps; pin raylib-go version; early logic CI |

---

## Goals & Non-Goals

### Goals

1. **Visual fidelity** — First-person corridor look recognizably matching classic 3D Maze (brick, wood, tile, billboards, polyhedra, wall raise/lower).
2. **Behavioral fidelity** — Perfect maze generation; right-hand (and inverted left-hand) auto-solve; exit → regenerate cycle **preserving invert state**; rat, rocks, logos, map overlay; camera invert makes floor/ceiling planes trade visual roles (textures stay on geometry).
3. **Playable mode** — Optional human control with collision against walls (including invert-aware camera).
4. **Configurability** — Maze size, seed, speed, textures, map, sound (on by default with minimal SFX), auto vs manual, fullscreen.
5. **Cross-platform** — Linux (primary dev), Windows, macOS via raylib-go.
6. **Testability** — Generation, pathfinding, collision, and config parseable without opening a window.
7. **Incremental delivery** — Ordered PRs from skeleton → generate → render → agents → polish; early CI for pure packages.

### Non-Goals

- Bit-identical reverse engineering of `ssmaze.scr` (behavior and look are targets, not instruction-level fidelity).
- Shipping Microsoft-owned original texture bitmaps without clear license clearance.
- Multiplayer, VR, or web/WASM as v1 requirements (WASM is a future stretch).
- **Windows `.scr` packaging** — permanently out of scope (not v1, not post-1.0, never). Ship a normal desktop binary only.
- Physically based rendering, dynamic global illumination, or modern AAA lighting.
- Network features or telemetry.
- Multiple maze generators in v1 (interface reserved; only recursive backtracker ships).
- Large or fully scored soundtrack — only a **minimal** SFX set for 1.0 (see audio decisions).

---

## Proposed Design

### High-level architecture

```mermaid
flowchart TB
  subgraph app ["cmd/maze"]
    Main[main.go]
    Loop[Game Loop]
    RLInput[platform/rlinput Sample]
  end

  subgraph pure ["pure packages — no raylib/CGO"]
    Config[config]
    Maze[maze]
    Agent[agent]
    World[world]
    Collide[collision]
    Input[input State only]
  end

  subgraph gfx ["graphics packages — may use raylib"]
    Assets[assets]
    Render[render]
    UI[ui]
    Audio[audio]
  end

  Main --> Config
  Main --> RLInput
  Main --> Loop
  RLInput --> Input
  Loop --> World
  Loop --> Render
  Loop --> UI
  Loop --> Audio

  World --> Maze
  World --> Agent
  World --> Collide
  World --> Input
  Render --> Assets
  Render --> World
  Agent --> Maze
  Collide --> Maze
```

**Design principle:** Pure logic packages (`maze`, `agent`, `collision`, `config`, `world`, `input`) never import raylib, never depend on GPU resources, and **contain no `.go` file that imports raylib**. Graphics packages (`render`, `ui`, `audio`, `assets`) and the **platform adapter** `internal/platform/rlinput` (or sampling code in `cmd/maze`) may use raylib. `world` owns simulation state (grid, agents, props as pure data); `cmd` calls `rlinput.Sample() → input.State` and passes that into `world.Update`. `render` maps world state + `assets.Resources` to draw calls.

**Why `Sample` is not in `input`:** In Go, importing a package compiles **all** of its files. Putting `Sample()` (raylib) next to pure `State` in the same package would force CGO when `world` imports `input` for the `State` type, breaking headless `go test ./...` and early CI. Split is mandatory.

**Layering rule:** `world.New` takes only `config.Config` (seed already in config). It must **not** accept `assets.Resources`, raylib types, or anything from `platform/rlinput`.

**No Makefile:** Prefer the `go` tool alone (`go build`, `go test`, `go run`, `go fix`, `go vet`). Go projects structured correctly do not need Make wrappers for everyday workflows. Document commands in the README; CI invokes `go` directly.

**Build tags for CGO / raylib boundary:** Every package that imports raylib (and `cmd/maze`) uses the build constraint `//go:build raylib` on its source files. Pure packages have **no** such tag. Consequences:

| Command | What builds |
|---------|-------------|
| `go test ./...` | Pure packages only (no CGO/raylib) — default local + CI path |
| `go build -tags=raylib ./cmd/maze` | Full application |
| `go run -tags=raylib ./cmd/maze` | Run the screensaver |
| `go test -tags=raylib ./...` | All packages when system raylib/OpenGL deps are present |

This keeps pure testing as plain `go test ./...` without package-path lists or Make targets. Document `-tags=raylib` in the README for build/run (and in CI release jobs).

### Project layout

```
maze/                          # module path: maze
├── go.mod                     # module maze; go 1.26
├── go.sum
├── README.md                  # go test ./... ; go run -tags=raylib ./cmd/maze
├── LICENSE
├── .github/
│   └── workflows/
│       ├── test.yml           # go test ./... (pure; raylib packages tagged out)
│       └── release.yml        # go build -tags=raylib (multi-OS)
├── cmd/
│   └── maze/
│       └── main.go            # //go:build raylib — entry: flags, InitWindow, loop
├── internal/
│   ├── config/
│   │   ├── config.go          # Config struct, defaults, validation
│   │   ├── flags.go           # CLI flags
│   │   └── file.go            # optional TOML load/save
│   ├── maze/
│   │   ├── maze.go            # Grid, Cell, Wall bitflags, RemoveWall/HasWall
│   │   ├── generate.go        # Recursive backtracker
│   │   └── maze_test.go
│   ├── agent/
│   │   ├── agent.go           # Pose, Mover (no raylib types)
│   │   ├── wallfollow.go      # parameterized hand-rule state machine
│   │   ├── player.go          # human input → intended motion
│   │   └── agent_test.go
│   ├── collision/
│   │   ├── collision.go       # circle vs wall segments
│   │   └── collision_test.go
│   ├── input/
│   │   └── state.go           # pure State only — NO raylib imports in this package
│   ├── platform/
│   │   └── rlinput/
│   │       └── sample.go      # //go:build raylib — Sample() → input.State
│   ├── world/
│   │   ├── world.go           # owns Maze, agents, props, phase, session orient
│   │   ├── props.go           # deterministic prop placement
│   │   ├── animate.go         # wall raise/lower, invert flip
│   │   ├── triggers.go        # cell-based prop triggers
│   │   └── world_test.go
│   ├── assets/                # all files: //go:build raylib
│   │   ├── loader.go          # LoadTexture / unload; embed FS
│   │   └── embed.go           # //go:embed for default textures
│   ├── render/                # all files: //go:build raylib
│   │   ├── camera.go          # agent.Pose → rl.Camera3D
│   │   ├── mesh.go            # wall/floor/ceiling ModelSet
│   │   ├── draw.go            # opaque pass then alpha billboards
│   │   ├── billboard.go       # start, exit, rat, logos
│   │   ├── polyhedra.go       # rock meshes + rotation
│   │   └── mapoverlay.go      # 2D vector map HUD
│   ├── ui/                    # all files: //go:build raylib
│   │   ├── hud.go             # optional compass, FPS, phase debug text
│   │   └── menu.go            # deferred past v1 (CLI/config only)
│   └── audio/                 # all files: //go:build raylib
│       └── audio.go           # load/play minimal SFX; silent fallback if missing
├── assets/
│   ├── textures/
│   │   ├── wall.png           # hand-made or simple recreated PNGs
│   │   ├── floor.png
│   │   ├── ceiling.png
│   │   ├── wall_globe.png
│   │   ├── start.png
│   │   ├── exit.png
│   │   ├── rat.png
│   │   └── opengl_logo.png
│   └── sounds/                # v1 minimal SFX (footstep, turn, exit); embed preferred
└── docs/
    └── design.md              # this document
```

Optional one-off tools (e.g. procedural texture helpers) live as `go run`able packages under `internal/` or a small `cmd/` helper—not Makefile targets.

**Module path (closed for v1):** `maze` via `go mod init maze`. Rename when publishing; no product decision needed to start coding.

**v1 asset strategy (closed):** Ship simple hand-made / recreated PNGs under `assets/textures/` plus runtime procedural fallback (`GenImageChecked` / noise) if a file is missing. No Microsoft BMPs in the repo.

### Runtime game loop

```mermaid
sequenceDiagram
  participant Main
  participant Input
  participant World
  participant Agent
  participant Render
  participant UI

  Main->>Main: InitWindow, LoadAssets
  Main->>World: World.New(config)
  loop each frame
    Main->>Main: rlinput.Sample() → input.State
    Main->>Main: maybe QuitOnInput policy
    Main->>Main: dt = GetFrameTime()
    Main->>World: Update(dt, input.State)
    World->>Agent: Auto or Player step
    World->>World: Cell triggers, phase transitions
    Main->>Render: Draw(World, assets)
    Render->>Render: Mode3D opaque then alpha props
    Main->>UI: Draw overlays (map, HUD)
    Main->>Main: EndDrawing
  end
  Main->>Main: Unload assets, CloseWindow
```

Note: sequence participant “Input” is the pure `input.State` value, not a raylib package. Sampling lives in `cmd` / `platform/rlinput`.

**Frame budget target:** 60 FPS desktop; update O(1) per agent + prop checks; draw uses static wall mesh + floor/ceiling models (no per-frame mesh rebuild).

### World phases

```mermaid
stateDiagram-v2
  [*] --> Generating
  Generating --> RaisingWalls: maze + props ready
  RaisingWalls --> Running: walls at full height
  Running --> Inverting: hit polyhedron
  Inverting --> Running: flip complete
  Running --> LoweringWalls: hit exit smiley
  LoweringWalls --> Generating: walls flat; session orientation kept
```

| Phase | Camera / agents | Walls | Notes |
|-------|-----------------|-------|-------|
| `Generating` | Frozen | Height factor 0 | New grid + props; **session invert/hand kept** |
| `RaisingWalls` | Frozen | 0 → 1 over ~1–1.5 s | Y-scale wall model only |
| `Running` | Active | Full | Triggers armed |
| `Inverting` | Flip animation; motion frozen | Full | Snap to cell center first |
| `LoweringWalls` | Frozen | 1 → 0 | Then `Generating` with advanced seed |

### Session orientation (invert persistence)

`World` is the **single source of truth** for orientation fields that **survive maze regenerate**. Agents do **not** own independent invert/hand state (see [Pose](#motion-model)).

| Field | Meaning | Survives regenerate? |
|-------|---------|----------------------|
| `Invert bool` | Session upside-down after animation completes | **Yes** |
| `Hand agent.Handedness` | `RightHand` or `LeftHand` | **Yes** (tied to Invert) |
| `invertT float32` | Animation progress `0..1` during `Inverting` only | N/A (transient) |
| Player cell / facing | Reset to new Start + open passage | No (new maze) |
| Props / rocks / globes | Replaced by placement for new maze | No |
| Maze seed | Advances (see [Seed stream](#seed-stream)) | New value |

**Invariants:**

- `Invert == false` (and not mid-animation toward invert) ⇒ `Hand == RightHand`, settled camera `Up = (0, +1, 0)`.
- `Invert == true` ⇒ `Hand == LeftHand`, settled camera `Up = (0, -1, 0)`.
- **Visual “floor becomes ceiling”** is produced by the **camera `Up` flip alone** with textures remaining bound to their geometric planes (wood on `y=0` model, tile on `y=H` model). When upside-down, the ceiling plane appears underfoot and the floor plane overhead—no texture rebind.
- Hitting a rock toggles session `Invert` / `Hand` after the invert animation; completing the maze does **not** reset orientation.

**Required test:** force `Invert=true`, trigger exit → after next `Running`, assert still inverted and left-hand rule; render QA: asbestos/tile underfoot, wood overhead (camera-only).

### Maze generation

#### Data model

```go
// internal/maze/maze.go

type Dir int

const (
    North Dir = iota
    East
    South
    West
)

func (d Dir) Opposite() Dir { return (d + 2) % 4 }

// Wall bits on a cell: set means wall present on that edge.
type Walls uint8

const (
    WallN Walls = 1 << iota
    WallE
    WallS
    WallW
)

func WallBit(d Dir) Walls { return 1 << d }

type Cell struct {
    Walls Walls
}

type Grid struct {
    Width, Height int
    Cells         []Cell // row-major: index = y*Width + x
    Start         image.Point
    Exit          image.Point
    Seed          int64
}

func (g *Grid) At(x, y int) *Cell
func (g *Grid) InBounds(x, y int) bool
func (g *Grid) HasWall(x, y int, d Dir) bool
func (g *Grid) Passable(fromX, fromY int, d Dir) bool
func (g *Grid) Neighbors(x, y int) []image.Point // 4-connected in-bounds cells
```

#### Wall ownership (dual-cell bookkeeping)

Walls are stored **redundantly on both cells** sharing an edge. Every mutation and query must treat an edge as undirected:

```go
// RemoveWall clears the shared edge between (x,y) and neighbor in direction d.
// Updates BOTH cells. No-op / error if neighbor out of bounds (outer boundary walls stay).
func (g *Grid) RemoveWall(x, y int, d Dir) {
    nx, ny := x+dx[d], y+dy[d]
    g.At(x, y).Walls &^= WallBit(d)
    g.At(nx, ny).Walls &^= WallBit(d.Opposite())
}

// HasWall is true if this cell still has the bit set.
// For internal edges, both cells must agree after generation; tests assert symmetry.
func (g *Grid) HasWall(x, y int, d Dir) bool {
    return g.At(x, y).Walls&WallBit(d) != 0
}
```

**Mesh emission:** For each undirected internal edge, emit geometry **once** (e.g. only when `(x,y)` is the lexicographically smaller endpoint, or only North/East edges of each cell). Boundary walls always emit. Never draw the same wall twice.

**Walls vs Globes partition:** When a wall edge is listed in `globes []GlobeFace`, emit it **only** into the `Globes` model (globe texture)—**omit** it from the brick `Walls` model. Every undirected wall edge appears in **exactly one** of `Walls` or `Globes`. Drawing both would Z-fight.

**Perfect-maze invariants** (asserted in tests):

1. **Connectivity:** BFS/DFS from `Start` visits all `width*height` cells.
2. **Tree structure:** number of **open undirected passages** (internal edges with no wall) equals `width*height - 1`.
3. **No cycles:** equivalent to (1)+(2) for a planar grid graph; optionally assert `visited edges in spanning tree == n-1`.
4. **Symmetry:** for every internal edge, `HasWall(a, d) == HasWall(b, d.Opposite())`.
5. **Boundary:** outer perimeter walls remain present (or as designed for sealed maze).

Do **not** assert “bit count == n·m−1” on raw `Walls` bits (that counts wall segments, not passages).

#### Coordinate system (world)

- Grid cell `(cx, cy)` maps to world center `(float32(cx)*CellSize, 0, float32(cy)*CellSize)`
- +X = East, +Z = South, +Y = up (raylib default) when not inverted
- `CellSize = 2.0` world units (tweakable); full wall height = `CellSize`
- Wall thickness = `0.1`–`0.15` × CellSize

#### Primary algorithm: Recursive Backtracker (DFS)

Chosen for:

1. Produces **perfect mazes** (simply connected) — required for hand-rule solvability
2. Long winding corridors — matches the classic “endless hallway” feel
3. Simple, seedable with `math/rand/v2`
4. Matches common reimplementations (e.g. WebGL ports using recursive backtracking)

**Algorithm sketch:**

```
Create grid with all four wall bits set on every cell
Pick random cell via seed RNG, mark visited
Push onto stack
While stack non-empty:
  current = stack.top
  unvisited = in-bounds neighbors not visited
  if unvisited empty:
    pop stack
  else:
    pick random neighbor n
    RemoveWall(current, direction to n)   // dual-cell update
    mark n visited
    push n
Place Start and Exit (BFS diameter endpoints preferred)
```

**Start / exit placement:**

- Prefer maximum spanning-tree distance (BFS diameter endpoints) for longer solve times
- Fallback: opposite corners if needed
- Camera spawn: agent in `Start` cell facing an open passage; Start billboard in the cell ahead (if that cell exists and is open)

**Default size:** 16×16 cells (classic). Config allows 8–64. Hard cap 128 for safety.

#### Generator interface (v1)

```go
type Generator interface {
    Generate(width, height int, seed int64) (*Grid, error)
}

type RecursiveBacktracker struct{}

// v1 ships only RecursiveBacktracker.
// Kruskal / Prim are future work (see Alternatives); not exposed in config.
```

Config field `Generator` is **omitted in v1**. Call sites construct `RecursiveBacktracker{}` directly. The interface remains for tests and future extension.

### Auto-solve: wall-following agent

#### Hand-rule state machine (parameterized)

Prefer-hand and dead-end turn depend on `Hand`:

| Step | Right-hand (`Hand == RightHand`) | Left-hand (`Hand == LeftHand`) |
|------|----------------------------------|--------------------------------|
| Prefer side | right open → turn right | left open → turn left |
| Forward | forward open → go forward | same |
| Other side | left open → turn left | right open → turn right |
| Dead end | turn right | turn left |

```
On decision tick (when phase Idle and world phase Running):
  prefer, other := Right, Left   // if LeftHand: prefer, other = Left, Right
  1. If just finished a turn and forward is open → go forward
  2. Else if prefer is open → turn prefer
  3. Else if forward is open → go forward
  4. Else if other is open → turn other
  5. Else (dead end) → turn prefer
```

When inverted (after rock), `Hand == LeftHand` (mirror table above).

#### Motion model

Discrete cell graph + continuous interpolation:

| Parameter | Default | Notes |
|-----------|---------|-------|
| Move duration | 0.45 s | Ease-in-out along cell centers |
| Turn duration | 0.35 s | 90° yaw lerp |
| Rat speed multiplier | ~2× decision rate | Same logic, faster ticks |

```go
// internal/agent — no raylib imports

type Vec3 struct{ X, Y, Z float32 }

type Handedness int
const (
    RightHand Handedness = iota
    LeftHand
)

type MovePhase int
const (
    Idle MovePhase = iota
    Moving
    Turning
)

// Pose is kinematic only. Invert/Hand live on World (session), not here.
type Pose struct {
    CellX, CellY int
    Facing       maze.Dir
    WorldPos     Vec3    // continuous position (cell-center lerp in auto mode)
    Yaw          float32 // radians; 0 = North, increasing toward East (convention in code)
}

type Mover struct {
    Pose
    Phase            MovePhase
    Progress         float32 // 0..1
    JustFinishedTurn bool
    // FromCell/ToCell, FromYaw/ToYaw for interpolation
}

// Snapshot is a read-only view for render/HUD (built by World each frame or on demand).
type Snapshot struct {
    Pose
    // Session orientation copied from World at snapshot time (not owned by agent):
    Invert bool
    Hand   Handedness
}

// Wall-follow decisions: World passes Hand into wallfollow.Step(grid, pose, hand).
// render/camera.go:
//   Position from Snapshot.WorldPos; Target from Yaw;
//   Up from World.CameraUp() (animated during Inverting — not from Snapshot.Invert alone).
```

### Prop triggers (unified auto + play)

**Single model for both control modes:**

1. Each interactive prop (`Exit`, `Rock`) **occupies exactly one cell** `(CellX, CellY)`.
2. Trigger fires when the agent's **logical cell** equals the prop cell **and** world phase is `Running`.
3. **Logical cell:**
   - **Auto:** `Pose.CellX/Y` when a move **completes** into that cell, or when already `Idle` in that cell.
   - **Play:** nearest cell center: `round(worldX / CellSize)`, `round(worldZ / CellSize)` (document exact rounding in code; consistent with cell centers).
4. **Re-entry suppression:** after firing, mark prop consumed (`Alive=false` for rocks) or transition phase (exit) so it cannot double-fire.
5. Cosmetic props (logos, start) never trigger.

**On rock trigger:**

1. Cancel current move/turn lerp; **snap** agent to current logical cell center and discrete facing.
2. Enter `Inverting` phase (motion frozen for all agents); set `invertT = 0`.
3. Animate camera `Up` over `InvertSeconds` (see [Invert animation](#invert-animation-math)); textures stay on geometric planes the whole time.
4. When `invertT` reaches 1: toggle session `Invert` / `Hand`; clear transient anim state; remove rock (`Alive=false`); return to `Running`.

**On exit trigger:**

1. Cancel lerp; snap to cell center.
2. Enter `LoweringWalls` → advance seed → `Generating` (session `Invert`/`Hand` preserved) → `RaisingWalls` → `Running`.

### Player control & collision

**Modes** (`config.ControlMode`):

| Mode | Description |
|------|-------------|
| `Auto` | Screensaver: wall-follow only; quit-on-input may apply |
| `Play` | WASD / arrows + optional mouse look; no quit-on-mouse-move |
| `Hybrid` | Auto until movement/look keypress, then Play for the rest of the session |

**Play movement:**

- Continuous position on XZ plane; eye height mid-corridor
- Yaw from keys or mouse; pitch stays 0 (invert handled via `Up`, not pitch)
- Collision: cylinder/circle radius `r = 0.2 * CellSize`; slide X then Z
- Invert-aware: same collision in XZ; camera `Up` from `World.CameraUp()`; mouse X still yaws in maze plane

```go
// internal/collision — no raylib
type Vec2 struct{ X, Z float32 } // XZ plane (Y is up in world)

func MoveWithCollision(g *maze.Grid, pos Vec2, delta Vec2, radius float32) Vec2
```

Resolution strategy: try full move; on hit, slide along X then Z (classic FPS separation). Walls as axis-aligned segments at cell boundaries with thickness.

### Seed stream

| Event | Seed behavior |
|-------|----------------|
| Process start | `cfg.Seed`; if `0`, set to `time.Now().UnixNano()` once and store as `sessionBaseSeed` |
| First maze | `Generate(..., sessionBaseSeed)` |
| Each regenerate | `mazeIndex++`; `Generate(..., sessionBaseSeed + mazeIndex)` |

**Replayability:** `-seed 42` always yields the same first maze, second maze, prop layouts, etc. Document that “custom seed reproduces maze” means the **entire session stream**, not only the first grid.

Do **not** use `time.Now()` per regenerate.

### Prop placement (deterministic)

After maze generation and Start/Exit assignment:

```
rng := rand.New(rand.NewPCG(uint64(grid.Seed), uint64(grid.Seed)^0x9e3779b97f4a7c15))

candidates := all cells except:
  - Start
  - Exit
  - Start-facing billboard cell (if in bounds)
Shuffle candidates with rng

nRocks := max(1, width*height/40)   if RocksEnabled else 0
nLogos := clamp(width*height/80, 1, 3)  if LogosEnabled else 0
// Rat: one cell if RatEnabled

Assign first nRocks candidates → rocks (Alive=true, Kind=Rock, random polyhedron type from rng)
Next nLogos → logos
Next 1 → rat spawn cell (rat agent placed there; if no candidate left, disable rat)

Globe decals: iterate each **undirected** internal wall edge once
  (same convention as mesh emission: e.g. only North and East edges of each cell,
   or the lexicographically smaller endpoint). Boundary edges skipped for globes
  (or included if desired—pick one; default: internal only).
  For each such edge, with probability pGlobe=0.08 (8%):
    append exactly one GlobeFace{CellX, CellY, Dir} (canonical endpoint + dir)
    // never both sides of the same undirected wall
```

```go
// pure data on World — not on Grid
// At most one GlobeFace per undirected wall edge.
type GlobeFace struct {
    CellX, CellY int
    Dir          maze.Dir // wall of that cell (canonical orientation for the edge)
}

func (w *World) GlobeFaces() []GlobeFace
```

**Rules:**

- At most **one** prop kind per cell (rocks/logos/rat exclusive cells).
- Rocks **may** lie on the solution path (desired for gameplay).
- **Small mazes (8×8):** if `len(candidates) < needed`, reduce logos first, then rocks to `min(needed, len(candidates))`; always keep Exit/Start.
- **Same seed ⇒ same props and globe faces:** tested in `world` or `props` tests.
- **At most one globe per undirected wall** (no dual-cell double-marking).
- Mesh build uses `GlobeFaces()`; globe edges omitted from brick `Walls` (see mesh partition rule); regenerate rebuilds models when maze seed (and thus globe set) changes.

### 3D rendering approach (raylib)

#### Camera

```go
cam := rl.Camera3D{
    Position:   eye,
    Target:     eye.Add(forward),
    Up:         up, // (0,1,0) or (0,-1,0) when Invert
    Fovy:       60,
    Projection: rl.CameraPerspective,
}
```

#### Mesh construction and wall-height animation

Build **separate models** when a maze is generated (phase `Generating` → before raise):

| Model | Contents | Animated during raise/lower? |
|-------|----------|------------------------------|
| `Walls` | Brick wall boxes at **full** height for edges **not** in `globes` | Yes — **Y scale** from `WallHeight()` (0..1) |
| `Floor` | Floor plane(s) | No (always full) |
| `Ceiling` | Ceiling plane(s) | No (always full) |
| `Globes` | Globe-textured wall boxes for `GlobeFace` edges only (excluded from `Walls`) | Same Y scale as walls |

```go
type ModelSet struct {
    Walls   rl.Model
    Floor   rl.Model
    Ceiling rl.Model
    Globes  rl.Model // optional; may be empty
}

func (m *ModelSet) Unload() {
    rl.UnloadModel(m.Walls)
    rl.UnloadModel(m.Floor)
    rl.UnloadModel(m.Ceiling)
    if m.Globes.MeshCount > 0 {
        rl.UnloadModel(m.Globes)
    }
}
```

**Wall height animation — chosen approach: A (Y-scale wall-only model)**

| Approach | Use? | Notes |
|----------|------|-------|
| **A) Y-scale walls** | **Yes (v1)** | `DrawModelEx` / transform scale `(1, wallHeight, 1)` about floor; UVs stretch for ~1s — acceptable |
| B) Rebuild mesh every frame | **No** | Conflicts with &lt;50 ms mesh budget @ 60 FPS; hitch risk at 32–64² |
| C) Shader uniform | Future polish | Best quality; not required for v1 |

- Mesh **build** happens once per maze via `BuildMazeModels(grid, globeFaces, res)` so globe faces from World are available: budget **&lt; 50 ms for 32×32**.
- Raise/lower: **no rebuild**; only change scale factor each frame (microseconds).
- Floor and ceiling models are **never** Y-scaled (avoids stretching floors into walls).
- Floor/ceiling textures stay bound to their geometric planes for the whole session (including invert).

#### Invert: camera-only model (v1)

**Chosen model:** negate / animate camera `Up` only. **Do not** rebind floor/ceiling textures when inverted.

| Approach | Verdict |
|----------|---------|
| Camera `Up → -Up`, textures fixed on geometric planes | **v1 default** — ceiling tiles appear underfoot, wood overhead, without a material bind swap |
| Draw-time floor↔ceiling texture swap **plus** `Up` flip | **Rejected** — double-inverts roles (wood under feet again while upside-down) |
| Texture swap **instead of** `Up` flip | Not used; loses classic roll feel and hand-rule “upside down” camera |

**QA observation (single signal):** when inverted and settled, asbestos/tile appears **underfoot** and wood **overhead**. That is the visual meaning of “floor becomes ceiling,” produced by camera orientation.

#### Invert animation math

**Target orientation:** full upside-down — camera `Up` goes from `(0,+1,0)` to `(0,-1,0)` (or reverse on second rock). Equivalent: roll of **π radians** about the view-forward axis, preserving a right-handed basis.

**Relation to prior art:** The ibid-11962 WebGL port describes rotating the up vector **90°** about the view direction—that reads as a **quarter-roll step** or intermediate animation frame, not the final state. Wikipedia’s “floor into the ceiling” is the **visual result** of the camera invert, not a separate material API. This project implements:

- **Final session state:** `Invert` bool toggled when animation completes; settled `Up = (0,±1,0)`.
- **During `Inverting`:** World owns `invertT ∈ [0,1]` and exposes **`CameraUp() (x,y,z float32)`** as the eased intermediate up vector. Render **always** uses `CameraUp()`, never a boolean alone, so the roll is smooth with no texture pop at the end.
- **Animation:** over `InvertSeconds` default **0.6 s**. Not a single-frame snap.
- During `Inverting`, agents do not move; input ignored except Quit.
- Textures never change binding across the animation or settled invert.

#### Draw order and alpha

```
BeginMode3D(cam)
  // 1) Opaque pass
  Draw walls (Y-scaled), floor, ceiling, globe walls  // depth write ON
  Draw polyhedra rocks                                 // opaque grays
  // 2) Alpha / billboard pass
  rl.BeginBlendMode(rl.BlendAlpha)  // if not already default
  Draw billboards: start, logos, rat, exit (exit last if most transparent)
  // depth TEST on; prefer depth MASK off for translucent exit if square fringes appear
  rl.EndBlendMode()
EndMode3D
// 3) 2D overlay: map, HUD
```

Exit smiley: texture with alpha; tint may add translucency. Spike raylib billboard depth-write defaults during PR 8; document chosen flags in `billboard.go` comments.

#### Materials & textures

| Texture | File | Notes |
|---------|------|-------|
| Wall brick | `assets/textures/wall.png` | PoT 256²+; seamless preferred |
| Floor wood | `assets/textures/floor.png` | Tileable |
| Ceiling tile | `assets/textures/ceiling.png` | Tileable |
| Globe decal | `assets/textures/wall_globe.png` | ~8% of wall faces |
| Start / exit / rat / logo | corresponding PNGs | Alpha where needed |

#### Billboards & sprites under invert

| Prop | Billboard policy when `Invert==false` | When `Invert==true` |
|------|--------------------------------------|---------------------|
| Rat, start, exit, logos | Camera-facing billboard (`DrawBillboard`) | **Still camera-facing** so sprites stay readable (not double-flipped relative to view) |
| Vertical placement | y mid-corridor relative to geometric floor (`y≈H/2`) | Keep **world-space** mid-corridor height (`y≈H/2`); camera-facing billboards stay readable without mirroring floor/ceiling textures |

Do **not** apply an extra 180° texture flip when inverted if using camera-facing billboards. QA: “sprites readable and not double-flipped when inverted.”

#### Polyhedra (rocks)

Generate meshes once at process start (not per maze): tetra, octa, dodeca (triangulated), optional icosa. Face colors: successive gray shades. Continuous rotation via `DrawModelEx`.

Counts from [prop placement](#prop-placement-deterministic).

#### Map overlay (2D HUD)

After `EndMode3D`: top-right ~200px vector map — walls white; player blue; start red; exit green; rat orange; rocks/logos white. Scale `overlaySize / max(width,height)`.

### Screensaver quit policy

| Condition | Behavior |
|-----------|----------|
| `ControlMode == Play` | Never quit on mouse move; ESC / window close quits |
| `ControlMode == Hybrid` after takeover | Same as Play |
| `ControlMode == Auto` and `Fullscreen` | `QuitOnInput` default **true**: any mouse movement or non-modifier key quits (classic screensaver) |
| `ControlMode == Auto` and windowed | `QuitOnInput` default **false** (dev-friendly); can enable via config |
| Always | ESC and window close quit |

```go
QuitOnInput bool // default: (mode==auto && fullscreen)
```

Implemented in `cmd/maze` after `rlinput.Sample()`, not inside `world`.

### Visual fidelity targets

| Aspect | Target |
|--------|--------|
| Resolution | Default 1280×720 windowed; fullscreen flag |
| FPS | 60 or vsync |
| Maze default | 16×16 perfect maze |
| Textures | 256²+ tileable; classic palette |
| Walls | Thickness visible; single emission per edge |
| Animation | Smooth move/turn; ~1s wall raise/lower via Y-scale |
| Invert | π camera `Up` roll (textures fixed on planes); orientation persists across regenerate |
| Map | Classic color legend |
| Audio | **Minimal SFX shipped for 1.0** (footstep / turn / exit); `Sound=true` default; mute via config; stub/no-op fallback if files missing |

### Configuration / options

```go
type Config struct {
    Width, Height    int     // maze cells, default 16,16; clamp [8,128]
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
    TextureSet       string  // "classic" or directory path under validation
    MouseLook        bool
    InvertMouseY     bool
    Sound            bool    // default true; mute with -sound=false
    QuitOnInput      *bool   // nil → default from mode+fullscreen
    WallThickness    float32
    FOV              float32
    RatEnabled       bool    // default true
    RocksEnabled     bool    // default true
    LogosEnabled     bool    // default true
    // Generator intentionally omitted in v1 (always recursive backtracker)
}
```

**Sources (priority high → low):** CLI flags → config file (`./maze.toml` or OS config dir) → defaults.

**Example CLI:**

```
maze -width 24 -height 24 -seed 42 -mode play -map -fullscreen
```

### Application entry

```go
// cmd/maze/main.go (sketch)
func main() {
    cfg := config.Load()
    rl.SetConfigFlags(...)
    rl.InitWindow(cfg.WindowW, cfg.WindowH, "Maze")
    defer rl.CloseWindow()
    rl.SetTargetFPS(60)

    res := assets.Load(cfg)
    defer res.Unload()

    w := world.New(cfg) // pure simulation — no assets
    models := render.BuildMazeModels(w.Maze(), w.GlobeFaces(), res)
    defer models.Unload()

    for !rl.WindowShouldClose() {
        in := rlinput.Sample() // platform adapter → pure input.State
        if shouldQuit(cfg, in) {
            break
        }
        dt := rl.GetFrameTime()
        prevSeed := w.Maze().Seed
        w.Update(dt, in)
        if w.Maze().Seed != prevSeed {
            models.Unload()
            models = render.BuildMazeModels(w.Maze(), w.GlobeFaces(), res)
        }
        rl.BeginDrawing()
        rl.ClearBackground(rl.Black)
        render.Draw(w, res, models) // camera Up from w.CameraUp()
        ui.Draw(w, cfg)
        rl.EndDrawing()
    }
}
```

---

## API / Interface Changes

Greenfield — no existing public API. Proposed **internal** surfaces:

### `maze.Generator`

```go
Generate(width, height int, seed int64) (*Grid, error)
```

### `world.World`

```go
func New(cfg config.Config) *World
func (w *World) Update(dt float32, in input.State)
func (w *World) Maze() *maze.Grid
func (w *World) GlobeFaces() []GlobeFace // pure; for mesh build
func (w *World) Player() agent.Snapshot  // Pose + session Invert/Hand copy
func (w *World) Props() []Prop
func (w *World) Phase() Phase
func (w *World) WallHeight() float32     // 0..1 for wall Y-scale
func (w *World) Invert() bool            // settled session flag (true after anim completes when upside-down)
func (w *World) Hand() agent.Handedness  // session hand; wall-follow reads this
func (w *World) CameraUp() (x, y, z float32) // always use in render; animated during Inverting
func (w *World) InvertT() float32        // 0..1 during Inverting; else 0 or 1 matching settled state
```

`Invert()` / `Hand()` are the session source of truth. `Player().Invert` / `Player().Hand` are **denormalized copies** filled when building `Snapshot` for HUD convenience—agents never write them; wall-follow receives `w.Hand()` as an argument each decision tick.

### `Prop` and `GlobeFace` (pure data in `world`)

```go
type PropKind int

const (
    PropStart PropKind = iota
    PropExit
    PropRock
    PropLogo
    PropRatSpawn // initial cell only; living rat is an agent
)

type Prop struct {
    Kind         PropKind
    CellX, CellY int
    Yaw          float32
    Alive        bool // false after rock consumed; exit stays until phase change
    RockType     int  // polyhedron variant if Kind==PropRock
}

type GlobeFace struct {
    CellX, CellY int
    Dir          maze.Dir
}
```

### `render` package

```go
func BuildMazeModels(g *maze.Grid, globes []world.GlobeFace, res assets.Resources) ModelSet
func Draw(w *world.World, res assets.Resources, models ModelSet)
// Draw uses w.CameraUp() for Camera3D.Up; floor/ceiling materials never swapped for invert.

// ModelSet: Walls, Floor, Ceiling, Globes + Unload()
```

### `input` package (pure — no raylib)

```go
// internal/input/state.go only
type State struct {
    Forward, Back, Left, Right bool
    TurnLeft, TurnRight        bool
    MouseDX, MouseDY           float32
    MouseMoved                 bool // any nonzero mouse delta this frame
    AnyKey                     bool // for screensaver quit
    ToggleMap                  bool
    Quit                       bool // ESC
}
```

### `platform/rlinput` (CGO / raylib boundary)

```go
// internal/platform/rlinput/sample.go
func Sample() input.State // polls rl.IsKeyDown, GetMouseDelta, etc.
```

`world` imports `input` (pure) only. Tests inject synthetic `input.State` values. Raylib packages carry `//go:build raylib`, so `go test ./...` never compiles `platform/rlinput` or other graphics packages unless `-tags=raylib` is set.

No stable library API is promised in v1; `internal/` keeps packages private.

---

## Data Model Changes

No database. Persistent data:

| Data | Format | Location |
|------|--------|----------|
| User config | TOML | `./maze.toml` or OS config dir |
| Assets | PNG + minimal WAV/OGG SFX | `assets/` embedded or sidecar |

```toml
version = 1
width = 16
height = 16
mode = "auto"
show_map = false
sound = true
```

Unknown fields ignored; missing fields use defaults.

---

## Alternatives Considered

### 1. Maze generation algorithms

| Algorithm | Pros | Cons | Verdict |
|-----------|------|------|---------|
| **Recursive Backtracker (DFS)** | Long corridors, perfect maze, simple | Can feel “biased” to long dead ends | **Primary (v1 only)** |
| Kruskal (union-find) | Uniform randomness, easy walls-as-edges | More code | **Future work** |
| Prim | Organic look | Same | **Future work** |
| Recursive division | Fast, structured | Different aesthetic | Not default |
| Eller | Low memory | Complexity | Skip |

### 2. Rendering strategies

| Approach | Pros | Cons | Verdict |
|----------|------|------|---------|
| **Static mesh + Y-scale walls** | Fast; meets frame budget | UV stretch during raise | **Chosen** |
| Rebuild mesh every frame during raise | Correct UVs | Breaks &lt;50 ms budget @ 60 FPS | Rejected |
| Per-wall `DrawCube` each frame | Trivial code | CPU-bound at large sizes | Prototype only |
| Full custom shaders | Best height anim | Complexity | Later polish |
| Raycasting | Retro | No real polyhedra/invert | Reject |

### 3. Bindings / engine

| Stack | Pros | Cons | Verdict |
|-------|------|------|---------|
| **Go + raylib-go** | Matches brief; simple 3D | CGO | **Chosen** |
| Go + Ebitengine | Pure Go | Weak 3D | Reject |
| C/C++ raylib | Official examples | Not Go | Reject |
| WebGL/JS | Easy share | Wrong stack | Prior art only |

### 4. Auto-solve method

| Method | Pros | Cons | Verdict |
|--------|------|------|---------|
| **Wall-follow (hand rule)** | Authentic; O(1) | Perfect mazes only | **Chosen** |
| A\* / BFS path | Shortest; loops OK | Not classic | Optional later |
| Random mouse | Chaotic | May never finish | Easter egg only |

### 5. Asset strategy

| Strategy | Pros | Cons | Verdict |
|----------|------|------|---------|
| **Embed recreated + procedural fallback** | Legal; zero-config | Art effort | **Default** |
| Original extracted BMPs | Perfect look | License risk | Dev-only, not shipped |
| Fully procedural only | No art | Less authentic | Fallback path |

### 6. Auto camera motion

| Approach | Pros | Cons | Verdict |
|----------|------|------|---------|
| **Cell-graph + move/turn lerp** | Authentic; easy hand-rule; testable | Slightly robotic | **Chosen** |
| Continuous velocity + steering | Smoother | Hard to match hand-rule decisions; trigger ambiguity | Reject for auto |

### 7. Simulation architecture

| Approach | Pros | Cons | Verdict |
|----------|------|------|---------|
| **Monolithic `World` + small packages** | Clear ownership; few files | Can grow large | **Chosen for v1 scale** |
| ECS | Flexible | Overkill for &lt;10 entity types | Reject |

---

## Security & Privacy Considerations

| Topic | Assessment |
|-------|------------|
| Threat model | Local single-player; no network in v1 |
| Input | Keyboard/mouse only |
| Config parsing | Strict typed TOML; cap width/height ≤ 128 |
| Resource paths | Join custom texture paths under the configured root; reject `..` segments after `filepath.Clean`. Optional `EvalSymlinks` + prefix check if we want stronger guarantees—**not** claimed that Clean alone stops all symlink escapes |
| Privacy | No telemetry |
| Supply chain | Pin modules in `go.sum` |
| Secrets | None |

**Severity notes:**

- **Low:** Huge maze size → caps  
- **Low:** Path traversal on texture set → Clean + root prefix; document residual symlink risk  

---

## Observability

| Signal | Implementation |
|--------|----------------|
| FPS | `rl.DrawFPS` when `ShowFPS` or `-debug` |
| Frame time | Log if `MAZE_DEBUG=1` |
| Maze stats | seed, size, passage count, path length (debug) |
| Phase transitions | generate / raise / invert / lower / seed index |
| Errors | Asset failure → fallback; fatal if window init fails |

**Logging:** `log/slog` to stderr; `-verbose`.

---

## Rollout Plan

### Development milestones

1. Skeleton + **logic CI**  
2. Maze generation + tests  
3. World phases (+ optional 2D debug text)  
4. Mesh + textures  
5. Auto agent  
6. Props + invert + exit (with persistence)  
7. Map + play mode  
8. Polish + multi-OS release  

### Feature flags

- `mode=auto|play|hybrid`
- `show_map`, `rocks`, `rat`, `sound` (default on), `quit_on_input`

### Staged rollout

| Stage | Criteria |
|-------|----------|
| Dev | `go test ./...` green on CI; `go run -tags=raylib ./cmd/maze` on Linux |
| Alpha | 16×16 auto complete loop + invert persist |
| Beta | Play + hybrid + config + multi-OS |
| 1.0 | Fidelity checklist signed off |

### Rollback

Single binary; revert artifact. Config version forward-compatible.

---

## Testing Strategy

### Pure logic (no GPU)

| Package | Tests |
|---------|-------|
| `maze` | Deterministic seed; full connectivity; open passages == n·m−1; wall bit symmetry; start/exit bounds |
| `agent` | Wall-follow reaches exit; left-hand mirror; dead-end turns prefer-hand; lerp completion |
| `collision` | Slide; no tunneling |
| `config` | Defaults; invalid size; QuitOnInput default resolution |
| `world` | Phase machine; **exit while inverted → next Running still inverted**; prop placement determinism; seed stream `base, base+1, …`; cell triggers fire once; rock snap + invert; `CameraUp` eases during Inverting; Hand/Invert only on World |

### Integration / visual

| Type | Approach |
|------|----------|
| Smoke | Manual `go run ./cmd/maze -width 8 -seed 1` |
| CI | `go test ./...` on Ubuntu from first logic PR (Go **1.26**); pure by default via `//go:build raylib` on graphics packages; optional later job with CGO + `-tags=raylib` / xvfb for cmd smoke |
| Race | `go test -race ./...` (same default pure set) |
| Modernize | Periodic `go fix ./...` / optional CI step with modernize (golangci-lint or gopls) |

### Fidelity checklist (manual QA)

- [ ] Maze generates and walls raise (Y-scale, floor not stretched)  
- [ ] Auto mode solves via right-hand rule  
- [ ] Exit lowers walls and regenerates  
- [ ] **Exit while inverted → next maze still inverted / left-hand**  
- [ ] **When inverted: tile/asbestos underfoot, wood overhead (camera-only; no wrong texture double-swap)**  
- [ ] Rat moves independently  
- [ ] Rock animates camera invert smoothly (`CameraUp`), then settles; switches hand rule  
- [ ] Sprites readable when inverted (not double-flipped)  
- [ ] Map colors match legend  
- [ ] Play mode collides with walls; rocks/exit work in play  
- [ ] Hybrid: auto until keypress, then play  
- [ ] Custom seed reproduces full session stream (maze 0, 1, …)  
- [ ] Texture set directory override loads  
- [ ] Fullscreen auto: mouse move quits; play mode does not  
- [ ] ESC always quits  
- [ ] Minimal SFX play on move/turn/exit when Sound enabled; mute works  
- [ ] Translucent exit: no opaque square fringe; correct occlusion vs walls  

### Performance budgets

| Metric | Target |
|--------|--------|
| Generate 32×32 | &lt; 5 ms |
| Mesh **build** 32×32 (once per maze) | &lt; 50 ms |
| Raise/lower frame cost | &lt; 0.1 ms extra (scale only; **no** rebuild) |
| Frame CPU (update+draw setup) | &lt; 4 ms @ 1080p |
| RSS | &lt; 150 MB typical |

---

## Build, Packaging & Cross-Platform

### Dependencies

```
module maze

go 1.26

require github.com/gen2brain/raylib-go/raylib <pinned-version>
```

**Toolchain:** Pin the module to **Go 1.26** (latest at design time) so the codebase can use current language and standard-library APIs and the revamped `go fix` modernizer suite. Prefer `go 1.26` in `go.mod` rather than an older baseline that would force older idioms.

**System packages (CGO / OpenGL):** as in raylib-go docs (mesa/X11/Wayland on Linux; Xcode CLT on macOS; MinGW/MSVC on Windows). Required only for `-tags=raylib` builds, not for default `go test ./...`.

### Everyday commands (no Makefile)

Document these in `README.md`. Do **not** add a Makefile for wrapping them—the `go` tool is the interface.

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
golangci-lint run --enable-only=modernize ./...
```

### Tooling: modernize / `go fix`

Go **1.26** rewrites `go fix` around the analysis framework and ships **modernizers** that update code to newer language and library idioms (safe, applyable fixes). Use them proactively:

| Tool | Role |
|------|------|
| `go fix ./...` | Apply the standard modernizer suite project-wide |
| **modernize** (golangci-lint / gopls) | Surface the same class of suggestions as diagnostics in CI/editor without necessarily auto-applying |
| `go vet` | Correctness-oriented checks (keep separate from style modernizers) |

**Practice:** run `go fix ./...` periodically and before large refactors; optionally wire modernize into CI as a non-blocking or blocking check once packages exist. Prefer writing new code with 1.26-era APIs (`math/rand/v2`, `errors.AsType` where appropriate, `new(expr)` pointer sugar if used, etc.) so modernizers mostly stay quiet.

### CI (split)

| Workflow | When | What |
|----------|------|------|
| `test.yml` | From **PR 1** (skeleton) / required once `internal/maze` exists (**PR 3**) | `go test ./...` and optionally `go test -race ./...` with **Go 1.26**. Graphics packages are excluded by default via `//go:build raylib`—no package-path lists. Optional later job: install system deps, `go build -tags=raylib ./cmd/maze`, or modernize. |
| `release.yml` | Late (release PR) | `go build -tags=raylib` native matrix (windows/mac/linux); upload artifacts |

### Distribution

Single binary + embedded textures and minimal SFX preferred. Optional Linux desktop entry / fullscreen “screensaver-like” launch is fine; **Windows `.scr` packaging is never in scope.**

---

## Risks

| Risk | Severity | Mitigation |
|------|----------|------------|
| CGO/raylib setup blocks contributors | Medium | Docs; default `go test ./...` pure via build tags; CGO only for `-tags=raylib` |
| Copyright on original textures | Medium | Recreated assets only |
| Invert edge cases (billboards, play+invert) | Medium | Explicit policies; checklist; PR 12 depends on invert |
| Mesh Z-fighting | Low | Thickness; emit each edge once |
| Scope creep | Low | Non-goals; no multi-generator v1 |
| Hand-rule fails if loops | High | Perfect-maze tests |
| Accidental per-frame mesh rebuild | Medium | Y-scale only; code review; perf budget |

---

## Open Questions

**None remaining.** The following were closed by product owner decisions (final):

| Topic | Decision |
|-------|----------|
| Public module path | Keep **`module maze`** until a real hosted path exists; rename only at publish time |
| Sound / WAV for 1.0 | **Ship minimal SFX** (footstep, turn, exit—original-inspired recreations); mute via config; code stubs only as **fallback** if files missing |
| Windows `.scr` packaging | **Never** — permanently out of scope (not post-1.0) |

All other v1 defaults remain as in [Key Decisions](#key-decisions).

---

## Key Decisions

| Decision | Choice | Rationale |
|----------|--------|-----------|
| Language / graphics | Go + gen2brain/raylib-go | Matches brief; raylib 3D APIs fit the original OpenGL screensaver |
| Package boundaries | Pure `maze|agent|collision|world|config|input`; raylib only in render/ui/assets/`platform/rlinput`/cmd | Same-package raylib would CGO-link pure tests |
| `world.New` | `New(cfg)` only — **no assets** | Props are pure data; render binds textures |
| Maze algorithm | Recursive backtracker only in v1 | Perfect mazes for hand-rule; avoid dead config for Kruskal/Prim |
| Auto navigation | Cell-graph + lerp; parameterized hand-rule | Authentic and testable |
| Invert | π camera `Up` flip only; textures fixed on planes; **persists across regenerate** | Avoids double-invert from texture swap + Up; classic look |
| Invert animation API | `World.CameraUp()` / `InvertT()` owned by world | Render does not invent mid-anim state |
| Orientation ownership | Session `Invert`/`Hand` only on World; Pose is kinematic | Prevents dual-store drift |
| Invert vs WebGL port | Full invert final state; animate over ~0.6s; 90° mentions are intermediate/port-specific | Avoid implementer confusion |
| Globe mesh API | `BuildMazeModels(grid, globes, res)` + `World.GlobeFaces()`; edge in Walls **or** Globes | Avoid Z-fight; undirected placement |
| Wall height anim | Y-scale **wall-only** model; floor/ceiling separate; no per-frame rebuild | Meets mesh budget and frame time |
| Prop triggers | Cell occupancy; fire on logical cell match in Running; snap + freeze on rock | Consistent auto/play; no double-fire |
| Prop placement | Deterministic shuffle from maze seed; exclusive cells; scalable counts | Reproducible sessions |
| Seed stream | `base`, `base+1`, … per maze | Full-session replay from `-seed` |
| Control modes | Auto + Play + Hybrid | Screensaver + modern play |
| Quit-on-input | Default true iff auto && fullscreen | Classic UX without breaking play/dev |
| Assets (textures) | Recreated PNGs + procedural fallback | Legal + zero-config |
| Assets (audio) | **Minimal SFX for 1.0** (footstep, turn, exit); `Sound` default **true**; silent/stub fallback if missing | User decision; classic atmosphere without a full soundtrack |
| Module path | Keep **`module maze`** until hosted path exists | User decision; no rename until publish |
| Windows `.scr` | **Never** ship `.scr` packaging | User decision; permanent non-goal |
| Go version | **Go 1.26**; `math/rand/v2` and other current stdlib/language features | Latest stable; enables `go fix` modernizers and newer APIs |
| Build system | **No Makefile** — plain `go` commands; README documents them | Go is designed to work without project-specific build config when layout and tags are correct |
| Raylib build tag | `//go:build raylib` on all graphics/`cmd` packages | `go test ./...` stays pure without path lists or Make wrappers |
| Modernize tooling | `go fix` (1.26+) + optional **modernize** linter (golangci-lint / gopls) | Keep idioms current without ad-hoc style churn |
| Config surface | CLI + TOML; no in-app menu v1 | Scope control |
| Globe decals | ~8% of wall faces via seed RNG | Closed earlier |
| CI | Early `go test ./...` (pure via build tags); release builds use `-tags=raylib` | Structure + tags replace Makefile package lists |
| Delivery | Ordered PRs; optional combines for solo authors | Reviewable yet practical |

---

## References

- [3D Maze (Wikipedia)](https://en.wikipedia.org/wiki/3D_Maze) — right-hand rule, props, invert rocks, **invert persists across reset**, map colors, textures  
- [Screensaver Wiki: 3D Maze](https://screensaver.fandom.com/wiki/3D_Maze) — overlay legend  
- [ibid-11962/Windows-95-3D-Maze-Screensaver](https://github.com/ibid-11962/Windows-95-3D-Maze-Screensaver) — recursive backtracker, move state machine, polyhedra shading; note 90° up-vector wording differs from full invert target  
- [gen2brain/raylib-go](https://github.com/gen2brain/raylib-go) — bindings, platform requirements  
- [raylib examples](https://www.raylib.com/examples.html) — first-person camera/maze, mesh generation, billboards  
- [XScreenSaver Maze3D](https://www.jwz.org/xscreensaver/) — prior open recreation  
- Maze algorithms: Recursive Backtracker / DFS (Kruskal/Prim future)  
- [Go 1.26 Release Notes](https://go.dev/doc/go1.26) — toolchain, revamped `go fix` modernizers  
- [Using go fix to modernize Go code](https://go.dev/blog/gofix) — modernizer workflow  
- [golang.org/x/tools/go/analysis/passes/modernize](https://pkg.go.dev/golang.org/x/tools/go/analysis/passes/modernize) — modernize analyzers (also via gopls / golangci-lint)

---

## PR Plan

Incremental, independently reviewable pull requests. Each PR must leave `main` **building** (`go build ./cmd/maze`).

**Solo / pair flexibility:** Logical order is fixed; a solo author may **combine** adjacent PRs in one merge (suggested bundles: **2+13** config, **5+6** assets+mesh, **14+15** polish+release) as long as each merge remains reviewable and tests pass. Pair/team flow can keep the fine splits.

### PR 1: Repository skeleton, window bootstrap, and CI stub

- **Title:** `chore: initialize Go module, raylib window, layout, and test workflow`
- **Files/components:** `go.mod` (`module maze`, **go 1.26**), `cmd/maze/main.go` (`//go:build raylib`), `README.md` (document `go test ./...` and `go run -tags=raylib ./cmd/maze`), `LICENSE`, `.gitignore`, `.github/workflows/test.yml` (`go test ./...`, Go 1.26), package stubs including pure `internal/input` and empty `internal/platform/rlinput` (tagged `raylib`)
- **Dependencies:** None
- **Description:** Pin raylib-go; black window titled “Maze”; ESC quits. Document CGO system deps, Go 1.26, and the `raylib` build tag. **No Makefile.** CI runs `go test ./...` on Ubuntu (pure by default once graphics packages carry the tag). Document `go fix ./...` and optional modernize for idiom hygiene.

### PR 2: Configuration system (CLI)

- **Title:** `feat: add config defaults, CLI flags, and validation`
- **Files/components:** `internal/config/*` (flags; file loader can be stub), wire in main
- **Dependencies:** PR 1
- **Description:** `Config` defaults (16×16, auto, sound true, etc.), flags, bounds checks. No `Generator` enum. Unit tests. (TOML file loading may land here or in combined 2+13.)

### PR 3: Maze data model and recursive backtracker

- **Title:** `feat: implement perfect maze generation with dual-cell walls`
- **Files/components:** `internal/maze/*`
- **Dependencies:** PR 1
- **Description:** `RemoveWall` dual updates; symmetry + passages==n·m−1 + connectivity tests; start/exit placement. CI must run these tests.

### PR 4: World scaffolding and phase state machine

- **Title:** `feat: world container, phases, seed stream, session orientation fields`
- **Files/components:** `internal/world/world.go`, `animate.go`, tests
- **Dependencies:** PR 2, PR 3
- **Description:** `World.New(cfg)` only; wall height 0..1; seed `base+index`; invert/hand fields persist across fake regenerate. **Optional but recommended:** draw phase name + wall height as 2D text in `cmd`/`ui` so the binary is visibly alive before 3D (avoids long black-window gap).

### PR 5: Asset loading and default textures

- **Title:** `feat: load recreated textures with procedural fallback`
- **Files/components:** `internal/assets/*`, `assets/textures/*`
- **Dependencies:** PR 1
- **Description:** Embed/load PNGs; procedural fallback; unload on shutdown. Optional textured cube smoke test.

### PR 6: Maze mesh builder and first-person camera draw

- **Title:** `feat: ModelSet (walls/floor/ceiling), Y-scale raise/lower, Camera3D`
- **Files/components:** `internal/render/mesh.go`, `draw.go`, `camera.go`
- **Dependencies:** PR 3, PR 4, PR 5
- **Description:** `BuildMazeModels(grid, globes, res)` once per maze (globes may be empty until PR 9); each undirected edge in **exactly one** of Walls or Globes; **Y-scale walls+globes only** during raise/lower; no per-frame rebuild. Floor/ceiling textures fixed to geometric planes. Camera uses `World.CameraUp()` when available (else +Y). Document opaque draw pass.

### PR 7: Wall-following auto agent

- **Title:** `feat: parameterized hand-rule agent with smooth move/turn`
- **Files/components:** `internal/agent/*`, world integration, camera from pose
- **Dependencies:** PR 4, PR 6
- **Description:** Prefer/other/dead-end parameterized by hand; unit tests both hands; drive camera.

### PR 8: Exit cycle — smiley, wall lower, regenerate, seed stream

- **Title:** `feat: exit billboard, cell trigger, regenerate with orientation preserve`
- **Files/components:** `world/props.go`, `triggers.go`, `render/billboard.go`, alpha draw order
- **Dependencies:** PR 5, PR 7
- **Description:** Cell-based exit trigger; lower → `seed+1` generate → raise; **keep Invert/Hand**; alpha blending for smiley. Tests for seed stream and invert persistence (can stub invert true).

### PR 9: Rat, OpenGL logos, globe decals, placement algorithm

- **Title:** `feat: deterministic props placement, rat agent, logos, globes`
- **Files/components:** placement in `world/props.go`, billboards, globe wall mesh subset
- **Dependencies:** PR 7, PR 8
- **Description:** Full placement algorithm; undirected-edge globe rolls (≤1 per wall); same seed → same props + `GlobeFaces` tests; mesh rebuild with `BuildMazeModels(grid, w.GlobeFaces(), res)` where globe edges are **omitted** from brick `Walls` (no double emission / Z-fight).

### PR 10: Polyhedral rocks and camera invert

- **Title:** `feat: rocks, invert animation via CameraUp (camera-only)`
- **Files/components:** `render/polyhedra.go`, `world/animate.go` invertT/CameraUp, camera draw
- **Dependencies:** PR 7, PR 8
- **Description:** Rock cell trigger → snap, freeze, ease `CameraUp` over InvertSeconds, toggle session Invert/Hand, **no** floor/ceiling texture rebind; remove rock. QA: tile underfoot when inverted. Tests for CameraUp mid-anim + billboards.

### PR 11: Map overlay and optional compass HUD

- **Title:** `feat: 2D vector map overlay and compass`
- **Files/components:** `render/mapoverlay.go`, `ui/hud.go`
- **Dependencies:** PR 7, PR 9, PR 10
- **Description:** Classic colors; toggle key/config.

### PR 12: Playable mode, collision, hybrid, invert-in-play

- **Title:** `feat: play/hybrid modes with collision and invert-aware camera`
- **Files/components:** `agent/player.go`, `collision/*` (incl. `Vec2`), `platform/rlinput`, pure `input.State`, config modes
- **Dependencies:** PR 6, PR 8, **PR 10** (invert-in-play and rock triggers while walking)
- **Description:** Continuous move + slide collision; mouse look; hybrid takeover; same cell triggers as auto; quit-on-input **off** in play. Unit tests for collision; checklist hybrid row.

### PR 13: TOML config file and texture set directory

- **Title:** `feat: TOML config and validated texture set path`
- **Files/components:** `config/file.go`, example `maze.toml`, README
- **Dependencies:** PR 2, PR 5
- **Description:** Load optional file; path confinement (Clean + root); document options. May merge with PR 2 for solo.

### PR 14: Screensaver quit policy, minimal SFX, fidelity polish

- **Title:** `feat: quit-on-input policy, minimal SFX pack, polish`
- **Files/components:** `cmd` quit policy, `internal/audio/*`, `assets/sounds/*` (footstep, turn, exit), Z-fight fixes, README screenshots
- **Dependencies:** PR 8–12
- **Description:** Auto+fullscreen mouse quit; **ship** small original-inspired SFX set (embed preferred); wire play on move/turn/exit; `Sound` default on with config mute; no-op/stub fallback if a file is missing; fidelity checklist QA (invert-persist, hybrid, alpha exit, texture override). **No** Windows `.scr` work.

### PR 15: Multi-platform release packaging

- **Title:** `ci: multi-OS release builds and v0.1.0 artifacts`
- **Files/components:** `.github/workflows/release.yml` (`go build -tags=raylib` per OS)
- **Dependencies:** Feature-complete binary (after PR 12+); **test.yml already exists from PR 1/3**
- **Description:** Native build matrix via the `go` tool; checksums; tag `v0.1.0`. Logic CI is **not** deferred to this PR. No Makefile.

```mermaid
flowchart LR
  PR1[PR1 Skeleton+CI stub] --> PR2[PR2 Config CLI]
  PR1 --> PR3[PR3 Maze gen]
  PR1 --> PR5[PR5 Assets]
  PR3 --> CI[test.yml pure packages]
  PR2 --> PR4[PR4 World]
  PR3 --> PR4
  PR3 --> PR6[PR6 Mesh Y-scale]
  PR4 --> PR6
  PR5 --> PR6
  PR4 --> PR7[PR7 Auto agent]
  PR6 --> PR7
  PR5 --> PR8[PR8 Exit+seed+persist]
  PR7 --> PR8
  PR7 --> PR9[PR9 Placement/rat/logos]
  PR8 --> PR9
  PR7 --> PR10[PR10 Rocks/invert]
  PR8 --> PR10
  PR9 --> PR11[PR11 Map HUD]
  PR10 --> PR11
  PR6 --> PR12[PR12 Play/hybrid]
  PR8 --> PR12
  PR10 --> PR12
  PR2 --> PR13[PR13 TOML]
  PR5 --> PR13
  PR11 --> PR14[PR14 Quit+polish]
  PR12 --> PR14
  PR14 --> PR15[PR15 Release matrix]
```

---

*End of design document.*
