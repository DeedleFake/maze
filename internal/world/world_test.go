package world

import (
	"testing"

	"maze/internal/agent"
	"maze/internal/config"
	"maze/internal/input"
	"maze/internal/maze"
)

func testCfg(seed int64) config.Config {
	cfg := config.Defaults()
	cfg.Width = 8
	cfg.Height = 8
	cfg.Seed = seed
	cfg.InvertSeconds = 0.5
	return cfg
}

// advanceToRunning steps Update until Running or maxSteps.
func advanceToRunning(t *testing.T, w *World, maxSteps int) {
	t.Helper()
	in := input.State{}
	for i := 0; i < maxSteps; i++ {
		if w.Phase() == PhaseRunning {
			return
		}
		w.Update(1.0, in) // large dt so animations finish quickly
	}
	t.Fatalf("did not reach Running after %d steps; phase=%s wall=%.2f", maxSteps, w.Phase(), w.WallHeight())
}

// assertSeedConsistent checks Maze().Seed matches the seed stream.
func assertSeedConsistent(t *testing.T, w *World) {
	t.Helper()
	want := w.SessionBaseSeed() + w.MazeIndex()
	if w.Maze() == nil {
		t.Fatal("Maze is nil")
	}
	if w.Maze().Seed != want {
		t.Fatalf("Maze().Seed=%d want SessionBaseSeed+MazeIndex=%d (base=%d index=%d)",
			w.Maze().Seed, want, w.SessionBaseSeed(), w.MazeIndex())
	}
}

func TestNewStartsRaisingThenRunning(t *testing.T) {
	w := New(testCfg(42))
	if w.Phase() != PhaseRaisingWalls {
		t.Fatalf("after New: phase=%s want RaisingWalls", w.Phase())
	}
	if w.WallHeight() != 0 {
		t.Fatalf("after New: wallHeight=%v want 0", w.WallHeight())
	}
	assertSeedConsistent(t, w)
	if w.Maze().Seed != 42 {
		t.Fatalf("first maze seed=%d want 42", w.Maze().Seed)
	}
	if w.Invert() || w.Hand() != RightHand {
		t.Fatalf("session orient invert=%v hand=%v", w.Invert(), w.Hand())
	}

	// Partial raise
	w.Update(defaultWallAnimSeconds/2, input.State{})
	if w.Phase() != PhaseRaisingWalls {
		t.Fatalf("mid-raise phase=%s", w.Phase())
	}
	if w.WallHeight() <= 0 || w.WallHeight() >= 1 {
		t.Fatalf("mid-raise wallHeight=%v want in (0,1)", w.WallHeight())
	}

	advanceToRunning(t, w, 10)
	if w.WallHeight() != 1 {
		t.Fatalf("Running wallHeight=%v want 1", w.WallHeight())
	}
}

func TestNewSeedZeroResolvesOnce(t *testing.T) {
	cfg := testCfg(0)
	w := New(cfg)
	base := w.SessionBaseSeed()
	if base == 0 {
		t.Fatal("Seed 0 must resolve to non-zero sessionBaseSeed")
	}
	if w.Maze().Seed != base {
		t.Fatalf("first Maze().Seed=%d want SessionBaseSeed=%d", w.Maze().Seed, base)
	}
	assertSeedConsistent(t, w)
	// cfg.Seed left 0; stream uses resolved base, not re-reading time on regenerate.
	w.wallAnimSeconds = 0.1
	advanceToRunning(t, w, 20)
	w.BeginExit()
	w.Update(1.0, input.State{})
	if w.SessionBaseSeed() != base {
		t.Fatalf("sessionBaseSeed changed after regenerate: %d want %d", w.SessionBaseSeed(), base)
	}
	if w.Maze().Seed != base+1 {
		t.Fatalf("second maze seed=%d want %d", w.Maze().Seed, base+1)
	}
}

func TestPhaseMachineExitCycle(t *testing.T) {
	w := New(testCfg(100))
	// Speed up wall anim for the test.
	w.wallAnimSeconds = 1
	advanceToRunning(t, w, 10)

	w.BeginExit()
	if w.Phase() != PhaseLoweringWalls {
		t.Fatalf("after BeginExit: phase=%s", w.Phase())
	}

	// Lower fully → generate + RaisingWalls in the same step (no seed/grid lag).
	w.Update(1.0, input.State{})
	if w.Phase() != PhaseRaisingWalls {
		t.Fatalf("after full lower: phase=%s want RaisingWalls", w.Phase())
	}
	if w.MazeIndex() != 1 {
		t.Fatalf("mazeIndex=%d want 1", w.MazeIndex())
	}
	if w.WallHeight() != 0 {
		t.Fatalf("after regenerate wallHeight=%v want 0", w.WallHeight())
	}
	assertSeedConsistent(t, w)
	if w.Maze().Seed != 101 {
		t.Fatalf("after regenerate seed=%d want 101", w.Maze().Seed)
	}

	advanceToRunning(t, w, 10)
	if w.Phase() != PhaseRunning {
		t.Fatalf("final phase=%s", w.Phase())
	}
}

func TestSeedStream(t *testing.T) {
	const base int64 = 42
	w := New(testCfg(base))
	w.wallAnimSeconds = 0.1

	if got := w.SessionBaseSeed(); got != base {
		t.Fatalf("SessionBaseSeed=%d want %d", got, base)
	}
	assertSeedConsistent(t, w)
	if w.MazeIndex() != 0 {
		t.Fatalf("mazeIndex=%d want 0", w.MazeIndex())
	}

	advanceToRunning(t, w, 20)

	// Two regenerates: seeds base+1, base+2 — consistent immediately after lower.
	for i := int64(1); i <= 2; i++ {
		w.BeginExit()
		w.Update(1.0, input.State{}) // lower → generate → RaisingWalls
		if w.Phase() != PhaseRaisingWalls {
			t.Fatalf("regenerate %d: expected RaisingWalls got %s", i, w.Phase())
		}
		wantSeed := base + i
		if w.Maze().Seed != wantSeed {
			t.Fatalf("maze %d seed=%d want %d", i, w.Maze().Seed, wantSeed)
		}
		if w.MazeIndex() != i {
			t.Fatalf("mazeIndex=%d want %d", w.MazeIndex(), i)
		}
		assertSeedConsistent(t, w)
		advanceToRunning(t, w, 20)
	}

	// Deterministic first maze: new World with same seed matches first grid seed.
	w2 := New(testCfg(base))
	if w2.Maze().Seed != base {
		t.Fatalf("replay first seed=%d want %d", w2.Maze().Seed, base)
	}
}

func TestInvertPersistenceAcrossRegenerate(t *testing.T) {
	t.Run("inverted", func(t *testing.T) {
		w := New(testCfg(7))
		w.wallAnimSeconds = 0.1
		advanceToRunning(t, w, 20)

		w.SetSessionOrientation(true)
		if !w.Invert() || w.Hand() != LeftHand {
			t.Fatalf("setup invert=%v hand=%v", w.Invert(), w.Hand())
		}
		_, uy, _ := w.CameraUp()
		if uy != -1 {
			t.Fatalf("CameraUp Y=%v want -1 when inverted", uy)
		}

		w.BeginExit()
		w.Update(1.0, input.State{}) // lower → generate → RaisingWalls
		assertSeedConsistent(t, w)
		advanceToRunning(t, w, 20)

		if w.Phase() != PhaseRunning {
			t.Fatalf("phase=%s want Running", w.Phase())
		}
		if !w.Invert() {
			t.Fatal("Invert must persist across regenerate")
		}
		if w.Hand() != LeftHand {
			t.Fatalf("Hand=%v want LeftHand after regenerate while inverted", w.Hand())
		}
		if w.MazeIndex() != 1 {
			t.Fatalf("mazeIndex=%d want 1", w.MazeIndex())
		}
		_, uy, _ = w.CameraUp()
		if uy != -1 {
			t.Fatalf("CameraUp Y=%v want -1 after regenerate while inverted", uy)
		}
	})

	t.Run("upright", func(t *testing.T) {
		w := New(testCfg(8))
		w.wallAnimSeconds = 0.1
		advanceToRunning(t, w, 20)
		if w.Invert() || w.Hand() != RightHand {
			t.Fatalf("setup invert=%v hand=%v", w.Invert(), w.Hand())
		}

		w.BeginExit()
		w.Update(1.0, input.State{})
		advanceToRunning(t, w, 20)

		if w.Invert() {
			t.Fatal("upright Invert must stay false across regenerate")
		}
		if w.Hand() != RightHand {
			t.Fatalf("Hand=%v want RightHand after upright regenerate", w.Hand())
		}
		if w.MazeIndex() != 1 {
			t.Fatalf("mazeIndex=%d want 1", w.MazeIndex())
		}
	})
}

func TestInvertAnimationTogglesSession(t *testing.T) {
	w := New(testCfg(3))
	w.wallAnimSeconds = 0.1
	w.cfg.InvertSeconds = 0.5
	advanceToRunning(t, w, 20)

	if w.Invert() || w.Hand() != RightHand {
		t.Fatal("expected start upright / RightHand")
	}

	w.BeginInvert()
	if w.Phase() != PhaseInverting {
		t.Fatalf("phase=%s want Inverting", w.Phase())
	}
	if w.InvertT() != 0 {
		t.Fatalf("InvertT=%v want 0 at start", w.InvertT())
	}

	// Mid animation: settled Invert still false; Up is unit length (no zero snap).
	w.Update(0.25, input.State{})
	if w.Phase() != PhaseInverting {
		t.Fatalf("mid-invert phase=%s", w.Phase())
	}
	if w.Invert() {
		t.Fatal("Invert must not toggle until anim completes")
	}
	// invertT is linear progress; CameraUp eases via smoothstep.
	if w.InvertT() < 0.49 || w.InvertT() > 0.51 {
		t.Fatalf("mid InvertT=%v want ~0.5 (linear)", w.InvertT())
	}
	ux, uy, uz := w.CameraUp()
	if uy >= 1 || uy <= -1 {
		t.Fatalf("mid-invert CameraUp Y=%v want in (-1,1)", uy)
	}
	mag := ux*ux + uy*uy + uz*uz
	if mag < 0.99 || mag > 1.01 {
		t.Fatalf("mid-invert CameraUp not unit: (%v,%v,%v) |u|²=%v", ux, uy, uz, mag)
	}
	// smoothstep(0.5)=0.5 → θ=π/2 → uy≈0 (startY=+1).
	if uy < -0.05 || uy > 0.05 {
		t.Fatalf("mid-invert CameraUp Y=%v want ~0 at smoothstep(0.5)", uy)
	}
	// At θ=π/2 (smoothstep 0.5): ux = −startY = −1.
	if ux > -0.95 || ux < -1.05 {
		t.Fatalf("mid-invert CameraUp X=%v want ~-1", ux)
	}

	// Early frame: smoothstep(t) < t for t in (0,0.5), so uy stays closer to +1
	// than a linear θ=πt path would (ease-in).
	w2 := New(testCfg(3))
	w2.wallAnimSeconds = 0.1
	w2.cfg.InvertSeconds = 1.0
	advanceToRunning(t, w2, 20)
	w2.BeginInvert()
	w2.Update(0.25, input.State{}) // invertT=0.25
	_, uyEarly, _ := w2.CameraUp()
	// smoothstep(0.25)=0.15625 → cos(π*0.15625) ≈ 0.88; linear would be cos(π/4)≈0.707
	if uyEarly < 0.85 {
		t.Fatalf("early CameraUp Y=%v want eased >0.85 (smoothstep)", uyEarly)
	}

	// Finish
	w.Update(1.0, input.State{})
	if w.Phase() != PhaseRunning {
		t.Fatalf("after invert phase=%s want Running", w.Phase())
	}
	if !w.Invert() || w.Hand() != LeftHand {
		t.Fatalf("after invert invert=%v hand=%v", w.Invert(), w.Hand())
	}
	if w.InvertT() != 1 {
		t.Fatalf("settled InvertT=%v want 1", w.InvertT())
	}
	if w.invertT != 1 {
		t.Fatalf("internal invertT=%v want 1 when settled inverted", w.invertT)
	}
	_, uy, _ = w.CameraUp()
	if uy != -1 {
		t.Fatalf("settled CameraUp Y=%v want -1", uy)
	}

	// Second invert flips back; internal invertT matches upright.
	w.BeginInvert()
	w.Update(1.0, input.State{})
	if w.Invert() || w.Hand() != RightHand {
		t.Fatalf("second invert invert=%v hand=%v", w.Invert(), w.Hand())
	}
	if w.InvertT() != 0 {
		t.Fatalf("settled upright InvertT=%v want 0", w.InvertT())
	}
	if w.invertT != 0 {
		t.Fatalf("internal invertT=%v want 0 when settled upright", w.invertT)
	}
}

func TestBeginExitNoopOutsideRunning(t *testing.T) {
	w := New(testCfg(1))
	// Still RaisingWalls
	w.BeginExit()
	if w.Phase() != PhaseRaisingWalls {
		t.Fatalf("BeginExit during raise changed phase to %s", w.Phase())
	}
}

func TestBeginInvertNoopOutsideRunning(t *testing.T) {
	w := New(testCfg(2))
	// Still RaisingWalls
	w.BeginInvert()
	if w.Phase() != PhaseRaisingWalls {
		t.Fatalf("BeginInvert during raise changed phase to %s", w.Phase())
	}
	if w.invertT != 0 {
		t.Fatalf("BeginInvert outside Running set invertT=%v", w.invertT)
	}

	// During LoweringWalls
	w.wallAnimSeconds = 0.1
	advanceToRunning(t, w, 20)
	w.BeginExit()
	if w.Phase() != PhaseLoweringWalls {
		t.Fatalf("setup phase=%s want LoweringWalls", w.Phase())
	}
	w.BeginInvert()
	if w.Phase() != PhaseLoweringWalls {
		t.Fatalf("BeginInvert during lower changed phase to %s", w.Phase())
	}
}

func TestPhaseString(t *testing.T) {
	if PhaseRunning.String() != "Running" {
		t.Fatalf("String=%q", PhaseRunning.String())
	}
}

func TestAutoAgentReachesExitAndBeginsCycle(t *testing.T) {
	cfg := testCfg(42)
	cfg.Width = 8
	cfg.Height = 8
	cfg.MoveSeconds = 0.01
	cfg.TurnSeconds = 0.01
	w := New(cfg)
	w.wallAnimSeconds = 0.1
	advanceToRunning(t, w, 20)

	startSnap := w.Player()
	if startSnap.CellX != w.Maze().Start.X || startSnap.CellY != w.Maze().Start.Y {
		t.Fatalf("player at %d,%d want Start %v", startSnap.CellX, startSnap.CellY, w.Maze().Start)
	}

	// Wall-follow until exit trigger lowers walls (or timeout).
	// Rocks may fire Inverting mid-solve; large dt completes the flip in one step.
	in := input.State{}
	for i := 0; i < 100000; i++ {
		w.Update(1.0, in)
		if w.Phase() == PhaseLoweringWalls || w.Phase() == PhaseRaisingWalls {
			if w.MazeIndex() < 1 && w.Phase() == PhaseRaisingWalls {
				// Full lower with large dt may already have regenerated.
			}
			break
		}
		switch w.Phase() {
		case PhaseRunning, PhaseInverting:
			// OK: rock invert freezes motion then returns to Running.
		default:
			t.Fatalf("unexpected phase %s during solve", w.Phase())
		}
	}
	// After enough steps the exit cycle must have started (seed advanced or lowering).
	if w.MazeIndex() == 0 && w.Phase() == PhaseRunning {
		t.Fatal("auto agent never triggered exit cycle")
	}
	// Orientation may be inverted if the agent hit a rock (session hand flips).
	// Only assert the session fields stay consistent with each other.
	if w.Invert() && w.Hand() != LeftHand {
		t.Fatalf("inverted but Hand=%v want LeftHand", w.Hand())
	}
	if !w.Invert() && w.Hand() != RightHand {
		t.Fatalf("upright but Hand=%v want RightHand", w.Hand())
	}
}

func TestPlayerSnapshotHandMatchesSession(t *testing.T) {
	w := New(testCfg(1))
	w.wallAnimSeconds = 0.1
	advanceToRunning(t, w, 20)
	snap := w.Player()
	if snap.Invert || snap.Hand != RightHand {
		t.Fatalf("snapshot invert=%v hand=%v", snap.Invert, snap.Hand)
	}
	w.SetSessionOrientation(true)
	snap = w.Player()
	if !snap.Invert || snap.Hand != LeftHand {
		t.Fatalf("inverted snapshot invert=%v hand=%v", snap.Invert, snap.Hand)
	}
}

func TestPropsStartAndExit(t *testing.T) {
	w := New(testCfg(42))
	props := w.Props()
	if len(props) < 1 {
		t.Fatal("expected at least Exit prop")
	}

	var exit *Prop
	var start *Prop
	for i := range props {
		switch props[i].Kind {
		case PropExit:
			exit = &props[i]
		case PropStart:
			start = &props[i]
		}
	}
	if exit == nil {
		t.Fatal("missing PropExit")
	}
	if !exit.Alive {
		t.Fatal("exit should be Alive")
	}
	g := w.Maze()
	if exit.CellX != g.Exit.X || exit.CellY != g.Exit.Y {
		t.Fatalf("exit prop at %d,%d want maze Exit %v", exit.CellX, exit.CellY, g.Exit)
	}

	// Start billboard is the open neighbor of Start (when passable).
	sx, sy, ok := startBillboardCell(g)
	if ok {
		if start == nil {
			t.Fatal("missing PropStart for open spawn facing")
		}
		if start.CellX != sx || start.CellY != sy {
			t.Fatalf("start prop at %d,%d want billboard cell %d,%d",
				start.CellX, start.CellY, sx, sy)
		}
		// Start cell itself must not hold the start billboard.
		if start.CellX == g.Start.X && start.CellY == g.Start.Y {
			t.Fatal("start billboard must be in the cell ahead, not on Start")
		}
	}

	// Props slice is a copy — mutating it must not affect world.
	props[0].Alive = false
	if !w.Props()[0].Alive {
		t.Fatal("Props() must return a defensive copy")
	}
}

func TestPropsRebuildOnRegenerate(t *testing.T) {
	w := New(testCfg(99))
	w.wallAnimSeconds = 0.1
	advanceToRunning(t, w, 20)

	firstExit := w.Maze().Exit
	w.BeginExit()
	w.Update(1.0, input.State{})
	assertSeedConsistent(t, w)

	// New maze: exit prop tracks the new Exit cell.
	props := w.Props()
	var exit *Prop
	for i := range props {
		if props[i].Kind == PropExit {
			exit = &props[i]
			break
		}
	}
	if exit == nil {
		t.Fatal("missing PropExit after regenerate")
	}
	if exit.CellX != w.Maze().Exit.X || exit.CellY != w.Maze().Exit.Y {
		t.Fatalf("exit prop %d,%d != new Exit %v", exit.CellX, exit.CellY, w.Maze().Exit)
	}
	// Seed advanced so exit cell may change; at minimum props were rebuilt.
	_ = firstExit
}

func TestExitTriggerViaIdleOnExitCell(t *testing.T) {
	// Already-Idle on Exit must fire through production Update (not only bare
	// checkTriggers). Pre-Update trigger check prevents wall-follow decide from
	// walking off the exit cell before the prop fires.
	w := New(testCfg(11))
	w.wallAnimSeconds = 0.1
	advanceToRunning(t, w, 20)

	ex, ey := w.Maze().Exit.X, w.Maze().Exit.Y
	w.player.CellX, w.player.CellY = ex, ey
	w.player.Snap()
	if w.player.Phase != agent.Idle {
		t.Fatalf("setup phase=%v want Idle", w.player.Phase)
	}

	w.Update(0.016, input.State{})
	if w.Phase() != PhaseLoweringWalls {
		t.Fatalf("phase=%s want LoweringWalls after Idle-on-Exit Update (got player phase=%v)",
			w.Phase(), w.player.Phase)
	}
}

func TestExitTriggerOnMoveCompleteIntoExit(t *testing.T) {
	// Move-complete path: arrive Idle on Exit mid-Update → post-Update trigger.
	w := New(testCfg(17))
	w.wallAnimSeconds = 0.1
	cfgMove := w.cfg.MoveSeconds
	if cfgMove <= 0 {
		cfgMove = 0.5
	}
	advanceToRunning(t, w, 20)

	g := w.Maze()
	ex, ey := g.Exit.X, g.Exit.Y
	// Find an open neighbor of Exit to move from.
	fromX, fromY := -1, -1
	var face maze.Dir
	for _, d := range []maze.Dir{maze.North, maze.East, maze.South, maze.West} {
		dx, dy := d.Delta()
		nx, ny := ex-dx, ey-dy // neighbor such that facing d reaches Exit
		if g.InBounds(nx, ny) && g.Passable(nx, ny, d) {
			fromX, fromY, face = nx, ny, d
			break
		}
	}
	if fromX < 0 {
		t.Fatal("Exit has no open neighbor — cannot set up move-complete")
	}

	w.player.CellX, w.player.CellY = fromX, fromY
	w.player.Facing = face
	w.player.Snap()
	// Start a move toward Exit without going through decide.
	w.player.Phase = agent.Moving
	w.player.Progress = 0.99 // almost done; next Update completes
	w.player.FromX, w.player.FromY = fromX, fromY
	w.player.ToX, w.player.ToY = ex, ey
	w.player.MoveSeconds = cfgMove

	// Large enough dt to finish the remaining progress.
	w.Update(cfgMove, input.State{})
	if w.Phase() != PhaseLoweringWalls {
		t.Fatalf("phase=%s want LoweringWalls after move-complete into Exit (player=%v cell=%d,%d)",
			w.Phase(), w.player.Phase, w.player.CellX, w.player.CellY)
	}
}

func TestRockPlacementDeterministic(t *testing.T) {
	cfg := testCfg(42)
	if !cfg.RocksEnabled {
		t.Fatal("Defaults RocksEnabled should be true")
	}
	w1 := New(cfg)
	w2 := New(cfg)
	p1, p2 := w1.Props(), w2.Props()
	if len(p1) != len(p2) {
		t.Fatalf("prop count %d vs %d", len(p1), len(p2))
	}
	var rocks1, rocks2 []Prop
	for _, p := range p1 {
		if p.Kind == PropRock {
			rocks1 = append(rocks1, p)
		}
	}
	for _, p := range p2 {
		if p.Kind == PropRock {
			rocks2 = append(rocks2, p)
		}
	}
	if len(rocks1) == 0 {
		t.Fatal("expected at least one rock on 8×8 with RocksEnabled")
	}
	// 8×8 → max(1, 64/40)=1 rock.
	if len(rocks1) != 1 {
		t.Fatalf("nRocks=%d want 1 for 8×8", len(rocks1))
	}
	if rocks1[0].CellX != rocks2[0].CellX || rocks1[0].CellY != rocks2[0].CellY ||
		rocks1[0].RockType != rocks2[0].RockType {
		t.Fatalf("rocks not deterministic: %+v vs %+v", rocks1[0], rocks2[0])
	}
	// Must not sit on Start, Exit, or start billboard cell.
	g := w1.Maze()
	r := rocks1[0]
	if r.CellX == g.Start.X && r.CellY == g.Start.Y {
		t.Fatal("rock on Start")
	}
	if r.CellX == g.Exit.X && r.CellY == g.Exit.Y {
		t.Fatal("rock on Exit")
	}
	if sx, sy, ok := startBillboardCell(g); ok && r.CellX == sx && r.CellY == sy {
		t.Fatal("rock on Start billboard cell")
	}
	if r.RockType < 0 || r.RockType >= NumRockTypes {
		t.Fatalf("RockType=%d out of range", r.RockType)
	}
	if !r.Alive {
		t.Fatal("fresh rock should be Alive")
	}
}

func TestRockPlacementDisabled(t *testing.T) {
	cfg := testCfg(42)
	cfg.RocksEnabled = false
	w := New(cfg)
	for _, p := range w.Props() {
		if p.Kind == PropRock {
			t.Fatalf("unexpected rock with RocksEnabled=false: %+v", p)
		}
	}
}

func TestRockTriggerSnapsFreezesAndInverts(t *testing.T) {
	// Idle on rock → snap, consume, Inverting; finish → Invert/Hand toggle, rock gone.
	w := New(testCfg(42))
	w.wallAnimSeconds = 0.1
	w.cfg.InvertSeconds = 0.5
	advanceToRunning(t, w, 20)

	var rock *Prop
	props := w.Props()
	for i := range props {
		if props[i].Kind == PropRock && props[i].Alive {
			// Need mutable world prop; re-find index in w.props.
			rock = &props[i]
			break
		}
	}
	if rock == nil {
		t.Fatal("no alive rock to test")
	}
	rx, ry := rock.CellX, rock.CellY

	// Place agent Idle on rock cell (may have been mid-move elsewhere).
	w.player.CellX, w.player.CellY = rx, ry
	w.player.Phase = agent.Moving // not Idle yet — trigger must not fire mid-lerp
	w.player.Progress = 0.5
	w.Update(0, input.State{}) // dt=0: still Moving if we don't advance; force Idle via Snap path
	// Direct setup: Idle on rock.
	w.player.CellX, w.player.CellY = rx, ry
	w.player.Snap()
	if w.player.Phase != agent.Idle {
		t.Fatalf("setup phase=%v want Idle", w.player.Phase)
	}

	w.Update(0.016, input.State{})
	if w.Phase() != PhaseInverting {
		t.Fatalf("phase=%s want Inverting after Idle-on-Rock", w.Phase())
	}
	// Rock consumed at fire time.
	alive := false
	for _, p := range w.Props() {
		if p.Kind == PropRock && p.CellX == rx && p.CellY == ry && p.Alive {
			alive = true
		}
	}
	if alive {
		t.Fatal("rock should be Alive=false after trigger")
	}
	// Motion frozen during invert: player stays snapped on rock cell.
	if w.player.CellX != rx || w.player.CellY != ry {
		t.Fatalf("player moved during invert to %d,%d", w.player.CellX, w.player.CellY)
	}
	if w.player.Phase != agent.Idle {
		t.Fatalf("player phase=%v want Idle (frozen)", w.player.Phase)
	}
	if w.Invert() {
		t.Fatal("Invert must stay false mid-anim")
	}

	// Mid-anim CameraUp unit + eased.
	w.Update(0.25, input.State{})
	ux, uy, uz := w.CameraUp()
	mag := ux*ux + uy*uy + uz*uz
	if mag < 0.99 || mag > 1.01 {
		t.Fatalf("mid CameraUp not unit: (%v,%v,%v)", ux, uy, uz)
	}

	// Complete invert.
	w.Update(1.0, input.State{})
	if w.Phase() != PhaseRunning {
		t.Fatalf("after invert phase=%s want Running", w.Phase())
	}
	if !w.Invert() || w.Hand() != LeftHand {
		t.Fatalf("after rock invert=%v hand=%v", w.Invert(), w.Hand())
	}
	_, uy, _ = w.CameraUp()
	if uy != -1 {
		t.Fatalf("settled CameraUp Y=%v want -1", uy)
	}

	// Same cell again must not re-fire (rock consumed).
	w.player.CellX, w.player.CellY = rx, ry
	w.player.Snap()
	w.Update(0.016, input.State{})
	if w.Phase() != PhaseRunning {
		t.Fatalf("re-entry phase=%s want Running (no second invert)", w.Phase())
	}
	if !w.Invert() {
		t.Fatal("orientation should stay inverted after dead rock re-entry")
	}
}

func TestRockTriggerOnMoveComplete(t *testing.T) {
	w := New(testCfg(42))
	w.wallAnimSeconds = 0.1
	w.cfg.InvertSeconds = 0.5
	advanceToRunning(t, w, 20)

	var rx, ry int
	found := false
	for _, p := range w.Props() {
		if p.Kind == PropRock && p.Alive {
			rx, ry = p.CellX, p.CellY
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no rock")
	}
	g := w.Maze()
	fromX, fromY := -1, -1
	var face maze.Dir
	for _, d := range []maze.Dir{maze.North, maze.East, maze.South, maze.West} {
		dx, dy := d.Delta()
		nx, ny := rx-dx, ry-dy
		if g.InBounds(nx, ny) && g.Passable(nx, ny, d) {
			fromX, fromY, face = nx, ny, d
			break
		}
	}
	if fromX < 0 {
		// Isolated cell — place Idle test already covers fire; skip move path.
		t.Skip("rock has no open neighbor")
	}
	cfgMove := w.cfg.MoveSeconds
	w.player.CellX, w.player.CellY = fromX, fromY
	w.player.Facing = face
	w.player.Snap()
	w.player.Phase = agent.Moving
	w.player.Progress = 0.99
	w.player.FromX, w.player.FromY = fromX, fromY
	w.player.ToX, w.player.ToY = rx, ry
	w.player.MoveSeconds = cfgMove

	w.Update(cfgMove, input.State{})
	if w.Phase() != PhaseInverting {
		t.Fatalf("phase=%s want Inverting after move-complete into rock", w.Phase())
	}
}

func TestExitWhileInvertedPreservesOrientation(t *testing.T) {
	// Design required test: force Invert=true, trigger exit → next Running still inverted.
	w := New(testCfg(13))
	w.wallAnimSeconds = 0.1
	advanceToRunning(t, w, 20)

	w.SetSessionOrientation(true)
	if !w.Invert() || w.Hand() != LeftHand {
		t.Fatalf("setup invert=%v hand=%v", w.Invert(), w.Hand())
	}

	// Already-Idle on Exit through production Update (pre-decide trigger path).
	w.player.CellX, w.player.CellY = w.Maze().Exit.X, w.Maze().Exit.Y
	w.player.Snap()
	w.Update(0.016, input.State{})
	if w.Phase() != PhaseLoweringWalls {
		t.Fatalf("phase=%s want LoweringWalls", w.Phase())
	}

	w.Update(1.0, input.State{}) // lower → generate → RaisingWalls
	if w.MazeIndex() != 1 {
		t.Fatalf("mazeIndex=%d want 1", w.MazeIndex())
	}
	assertSeedConsistent(t, w)
	if w.Maze().Seed != w.SessionBaseSeed()+1 {
		t.Fatalf("seed stream: Maze().Seed=%d want base+1=%d",
			w.Maze().Seed, w.SessionBaseSeed()+1)
	}

	advanceToRunning(t, w, 20)
	if !w.Invert() {
		t.Fatal("Invert must persist across exit regenerate")
	}
	if w.Hand() != LeftHand {
		t.Fatalf("Hand=%v want LeftHand after inverted exit cycle", w.Hand())
	}
	// Wall-follow hand used for agent must match session.
	if w.Player().Hand != LeftHand {
		t.Fatalf("Player snapshot Hand=%v want LeftHand", w.Player().Hand)
	}
}

func TestPlayModeStartsPlaying(t *testing.T) {
	cfg := testCfg(42)
	cfg.ControlMode = config.ModePlay
	w := New(cfg)
	if !w.Playing() {
		t.Fatal("play mode should start with Playing() true")
	}
	w.wallAnimSeconds = 0.1
	advanceToRunning(t, w, 20)

	// Forward input moves world position (continuous, not cell-step only).
	before := w.Player().WorldPos
	in := input.State{Forward: true}
	// Several frames so speed * dt is visible.
	for i := 0; i < 10; i++ {
		w.Update(0.05, in)
	}
	after := w.Player().WorldPos
	dx := after.X - before.X
	dz := after.Z - before.Z
	if dx*dx+dz*dz < 1e-6 {
		t.Fatalf("play forward did not move: before=%v after=%v", before, after)
	}
	if w.player.Phase != agent.Idle {
		t.Fatalf("play phase=%v want Idle (continuous)", w.player.Phase)
	}
}

func TestHybridTakeoverThenStaysPlay(t *testing.T) {
	cfg := testCfg(42)
	cfg.ControlMode = config.ModeHybrid
	w := New(cfg)
	if w.Playing() {
		t.Fatal("hybrid must start auto (Playing false)")
	}
	w.wallAnimSeconds = 0.1
	advanceToRunning(t, w, 20)

	// Auto steps without input: still not playing.
	w.Update(0.016, input.State{})
	if w.Playing() {
		t.Fatal("empty input must not take over hybrid")
	}

	// Movement key → play for rest of session.
	w.Update(0.016, input.State{Forward: true})
	if !w.Playing() {
		t.Fatal("hybrid should take over on Forward")
	}

	// Survive regenerate.
	w.BeginExit()
	w.Update(1.0, input.State{})
	advanceToRunning(t, w, 20)
	if !w.Playing() {
		t.Fatal("playing must survive maze regenerate")
	}
}

func TestPlayModeExitTriggerOnOccupancy(t *testing.T) {
	cfg := testCfg(11)
	cfg.ControlMode = config.ModePlay
	w := New(cfg)
	w.wallAnimSeconds = 0.1
	advanceToRunning(t, w, 20)

	ex, ey := w.Maze().Exit.X, w.Maze().Exit.Y
	// Place continuous player on exit cell center.
	cs := w.CellSize()
	w.player.WorldPos = agent.CellCenter(ex, ey, cs)
	w.player.CellX, w.player.CellY = ex, ey
	w.player.Phase = agent.Idle

	w.Update(0.016, input.State{})
	if w.Phase() != PhaseLoweringWalls {
		t.Fatalf("phase=%s want LoweringWalls after play occupancy of Exit", w.Phase())
	}
}

func TestPlayModeRockTriggerInverts(t *testing.T) {
	cfg := testCfg(42)
	cfg.ControlMode = config.ModePlay
	cfg.InvertSeconds = 0.5
	w := New(cfg)
	w.wallAnimSeconds = 0.1
	advanceToRunning(t, w, 20)

	var rx, ry int
	found := false
	for _, p := range w.Props() {
		if p.Kind == PropRock && p.Alive {
			rx, ry = p.CellX, p.CellY
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no rock")
	}
	cs := w.CellSize()
	w.player.WorldPos = agent.CellCenter(rx, ry, cs)
	w.player.CellX, w.player.CellY = rx, ry
	w.player.Snap()

	w.Update(0.016, input.State{})
	if w.Phase() != PhaseInverting {
		t.Fatalf("phase=%s want Inverting after play rock occupancy", w.Phase())
	}
	// Motion frozen during invert.
	w.Update(0.1, input.State{Forward: true})
	if w.Phase() != PhaseInverting {
		t.Fatalf("mid phase=%s", w.Phase())
	}
	if w.player.CellX != rx || w.player.CellY != ry {
		t.Fatal("player moved during invert")
	}
	// Finish: camera invert settled.
	w.Update(1.0, input.State{})
	if !w.Invert() || w.Hand() != LeftHand {
		t.Fatalf("after rock invert=%v hand=%v", w.Invert(), w.Hand())
	}
	_, uy, _ := w.CameraUp()
	if uy != -1 {
		t.Fatalf("CameraUp Y=%v want -1", uy)
	}
}

func TestAutoModeIgnoresPlayKeys(t *testing.T) {
	cfg := testCfg(42)
	cfg.ControlMode = config.ModeAuto
	w := New(cfg)
	if w.Playing() {
		t.Fatal("auto must not be Playing")
	}
	w.wallAnimSeconds = 0.1
	advanceToRunning(t, w, 20)
	w.Update(0.016, input.State{Forward: true, TurnLeft: true})
	if w.Playing() {
		t.Fatal("auto must ignore play keys for takeover")
	}
}

func TestPlayMouseLookYaws(t *testing.T) {
	cfg := testCfg(42)
	cfg.ControlMode = config.ModePlay
	cfg.MouseLook = true
	w := New(cfg)
	w.wallAnimSeconds = 0.1
	advanceToRunning(t, w, 20)

	yaw0 := w.Player().Yaw
	// Positive MouseDX → look right → yaw decreases.
	w.Update(0.016, input.State{MouseDX: 100, MouseMoved: true})
	yaw1 := w.Player().Yaw
	if yaw1 >= yaw0 {
		t.Fatalf("mouse look right should decrease yaw: %v → %v", yaw0, yaw1)
	}
}

func TestFrameEventsMoveAndTurn(t *testing.T) {
	w := New(testCfg(42))
	w.wallAnimSeconds = 0.1
	advanceToRunning(t, w, 20)

	// Force Idle then let wall-follow decide a move or turn.
	w.player.Snap()
	// Drain any prior events.
	_ = w.Events()

	// Step with tiny dt so we start an action without completing it.
	w.Update(1e-4, input.State{})
	ev := w.Events()
	if !ev.MoveStarted && !ev.TurnStarted {
		t.Fatalf("expected MoveStarted or TurnStarted from wall-follow decide; phase=%v ev=%+v",
			w.player.Phase, ev)
	}
	if ev.ExitReached {
		t.Fatal("unexpected ExitReached")
	}

	// Next Update clears previous one-shot flags unless a new action starts.
	// Complete any in-progress action without starting the next decide path mid-frame:
	// large dt finishes move/turn; if still Idle after, may start another.
	for i := 0; i < 5 && (w.player.Phase == agent.Moving || w.player.Phase == agent.Turning); i++ {
		w.Update(1.0, input.State{})
	}
}

func TestFrameEventsExitReached(t *testing.T) {
	w := New(testCfg(17))
	w.wallAnimSeconds = 0.1
	advanceToRunning(t, w, 20)

	g := w.Maze()
	w.player.CellX, w.player.CellY = g.Exit.X, g.Exit.Y
	w.player.Snap()
	w.Update(0, input.State{})
	ev := w.Events()
	if !ev.ExitReached {
		t.Fatalf("want ExitReached when Idle on Exit; phase=%s ev=%+v", w.Phase(), ev)
	}
	if w.Phase() != PhaseLoweringWalls {
		t.Fatalf("phase=%s want LoweringWalls", w.Phase())
	}
}

func TestFrameEventsPlayCellChange(t *testing.T) {
	cfg := testCfg(42)
	cfg.ControlMode = config.ModePlay
	cfg.MoveSeconds = 0.05 // fast so we cross a cell quickly
	w := New(cfg)
	w.wallAnimSeconds = 0.1
	advanceToRunning(t, w, 20)

	// Move forward for a while; at least one cell change should fire MoveStarted.
	sawMove := false
	for i := 0; i < 120; i++ {
		w.Update(0.016, input.State{Forward: true})
		if w.Events().MoveStarted {
			sawMove = true
			break
		}
		if w.Phase() != PhaseRunning {
			break
		}
	}
	if !sawMove {
		t.Fatal("play forward should emit MoveStarted on cell change")
	}
}
