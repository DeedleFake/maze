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
	ux, uy, uz := w.CameraUp()
	if uy >= 1 || uy <= -1 {
		t.Fatalf("mid-invert CameraUp Y=%v want in (-1,1)", uy)
	}
	mag := ux*ux + uy*uy + uz*uz
	if mag < 0.99 || mag > 1.01 {
		t.Fatalf("mid-invert CameraUp not unit: (%v,%v,%v) |u|²=%v", ux, uy, uz, mag)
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
	in := input.State{}
	for i := 0; i < 100000; i++ {
		w.Update(1.0, in)
		if w.Phase() == PhaseLoweringWalls || w.Phase() == PhaseRaisingWalls {
			if w.MazeIndex() < 1 && w.Phase() == PhaseRaisingWalls {
				// Full lower with large dt may already have regenerated.
			}
			break
		}
		if w.Phase() != PhaseRunning {
			t.Fatalf("unexpected phase %s during solve", w.Phase())
		}
	}
	// After enough steps the exit cycle must have started (seed advanced or lowering).
	if w.MazeIndex() == 0 && w.Phase() == PhaseRunning {
		t.Fatal("auto agent never triggered exit cycle")
	}
	// Orientation still upright for this seed stream.
	if w.Invert() || w.Hand() != RightHand {
		t.Fatalf("orient invert=%v hand=%v", w.Invert(), w.Hand())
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
