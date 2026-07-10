package world

import (
	"testing"

	"maze/internal/config"
	"maze/internal/input"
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

func TestNewStartsRaisingThenRunning(t *testing.T) {
	w := New(testCfg(42))
	if w.Phase() != PhaseRaisingWalls {
		t.Fatalf("after New: phase=%s want RaisingWalls", w.Phase())
	}
	if w.WallHeight() != 0 {
		t.Fatalf("after New: wallHeight=%v want 0", w.WallHeight())
	}
	if w.Maze() == nil {
		t.Fatal("Maze is nil after New")
	}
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

func TestPhaseMachineExitCycle(t *testing.T) {
	w := New(testCfg(100))
	// Speed up wall anim for the test.
	w.wallAnimSeconds = 1
	advanceToRunning(t, w, 10)

	w.BeginExit()
	if w.Phase() != PhaseLoweringWalls {
		t.Fatalf("after BeginExit: phase=%s", w.Phase())
	}

	// Lower fully → Generating
	w.Update(1.0, input.State{})
	if w.Phase() != PhaseGenerating {
		t.Fatalf("after full lower: phase=%s want Generating", w.Phase())
	}
	if w.MazeIndex() != 1 {
		t.Fatalf("mazeIndex=%d want 1", w.MazeIndex())
	}

	// Generate → RaisingWalls
	w.Update(0, input.State{})
	if w.Phase() != PhaseRaisingWalls {
		t.Fatalf("after generate: phase=%s want RaisingWalls", w.Phase())
	}
	if w.WallHeight() != 0 {
		t.Fatalf("after generate wallHeight=%v want 0", w.WallHeight())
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
	if w.Maze().Seed != base {
		t.Fatalf("maze 0 seed=%d want %d", w.Maze().Seed, base)
	}
	if w.MazeIndex() != 0 {
		t.Fatalf("mazeIndex=%d want 0", w.MazeIndex())
	}

	advanceToRunning(t, w, 20)

	// Two regenerates: seeds base+1, base+2
	for i := int64(1); i <= 2; i++ {
		w.BeginExit()
		// lower
		w.Update(1.0, input.State{})
		if w.Phase() != PhaseGenerating {
			t.Fatalf("regenerate %d: expected Generating got %s", i, w.Phase())
		}
		// generate
		w.Update(0, input.State{})
		wantSeed := base + i
		if w.Maze().Seed != wantSeed {
			t.Fatalf("maze %d seed=%d want %d", i, w.Maze().Seed, wantSeed)
		}
		if w.MazeIndex() != i {
			t.Fatalf("mazeIndex=%d want %d", w.MazeIndex(), i)
		}
		advanceToRunning(t, w, 20)
	}

	// Deterministic first maze: new World with same seed matches first grid seed.
	w2 := New(testCfg(base))
	if w2.Maze().Seed != base {
		t.Fatalf("replay first seed=%d want %d", w2.Maze().Seed, base)
	}
}

func TestInvertPersistenceAcrossRegenerate(t *testing.T) {
	w := New(testCfg(7))
	w.wallAnimSeconds = 0.1
	advanceToRunning(t, w, 20)

	// Force inverted session (as if a rock was hit earlier).
	w.SetSessionOrientation(true)
	if !w.Invert() || w.Hand() != LeftHand {
		t.Fatalf("setup invert=%v hand=%v", w.Invert(), w.Hand())
	}
	_, uy, _ := w.CameraUp()
	if uy != -1 {
		t.Fatalf("CameraUp Y=%v want -1 when inverted", uy)
	}

	// Exit → regenerate → raise → running; orientation must remain.
	w.BeginExit()
	w.Update(1.0, input.State{}) // lower → Generating
	w.Update(0, input.State{})   // generate → RaisingWalls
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
	// New maze advanced seed, but orientation kept.
	if w.MazeIndex() != 1 {
		t.Fatalf("mazeIndex=%d want 1", w.MazeIndex())
	}
	_, uy, _ = w.CameraUp()
	if uy != -1 {
		t.Fatalf("CameraUp Y=%v want -1 after regenerate while inverted", uy)
	}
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

	// Mid animation: settled Invert still false; CameraUp Y in (-1, 1).
	w.Update(0.25, input.State{})
	if w.Phase() != PhaseInverting {
		t.Fatalf("mid-invert phase=%s", w.Phase())
	}
	if w.Invert() {
		t.Fatal("Invert must not toggle until anim completes")
	}
	_, uy, _ := w.CameraUp()
	if uy >= 1 || uy <= -1 {
		t.Fatalf("mid-invert CameraUp Y=%v want in (-1,1)", uy)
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
	_, uy, _ = w.CameraUp()
	if uy != -1 {
		t.Fatalf("settled CameraUp Y=%v want -1", uy)
	}

	// Second invert flips back.
	w.BeginInvert()
	w.Update(1.0, input.State{})
	if w.Invert() || w.Hand() != RightHand {
		t.Fatalf("second invert invert=%v hand=%v", w.Invert(), w.Hand())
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

func TestPhaseString(t *testing.T) {
	if PhaseRunning.String() != "Running" {
		t.Fatalf("String=%q", PhaseRunning.String())
	}
}
