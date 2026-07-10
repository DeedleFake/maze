package agent

import (
	"image"
	"math"
	"testing"

	"maze/internal/input"
	"maze/internal/maze"
)

func sealedGrid(w, h int) *maze.Grid {
	g := &maze.Grid{
		Width:  w,
		Height: h,
		Cells:  make([]maze.Cell, w*h),
	}
	for i := range g.Cells {
		g.Cells[i].Walls = maze.WallAll
	}
	return g
}

func TestNextActionPreferHand(t *testing.T) {
	// Crossroads: all four open from center of 3×3 (remove walls to neighbors).
	g := sealedGrid(3, 3)
	// Open N/E/S/W from (1,1).
	for _, d := range []maze.Dir{maze.North, maze.East, maze.South, maze.West} {
		g.RemoveWall(1, 1, d)
	}

	// Facing North, RightHand → prefer East open → turn East.
	act := NextAction(g, 1, 1, maze.North, RightHand, false)
	if act.Kind != ActionTurn || act.Dir != maze.East {
		t.Fatalf("RightHand prefer: got kind=%v dir=%v want Turn East", act.Kind, act.Dir)
	}

	// Facing North, LeftHand → prefer West open → turn West.
	act = NextAction(g, 1, 1, maze.North, LeftHand, false)
	if act.Kind != ActionTurn || act.Dir != maze.West {
		t.Fatalf("LeftHand prefer: got kind=%v dir=%v want Turn West", act.Kind, act.Dir)
	}
}

func TestNextActionAfterTurnGoesForward(t *testing.T) {
	g := sealedGrid(3, 3)
	g.RemoveWall(1, 1, maze.East)
	g.RemoveWall(1, 1, maze.North) // also open prefer for RH while facing East would be South

	// Just finished turn facing East with East open → move East even if prefer open.
	// Facing East, RH prefer = South — open South too so without justFinishedTurn would turn.
	g.RemoveWall(1, 1, maze.South)

	act := NextAction(g, 1, 1, maze.East, RightHand, true)
	if act.Kind != ActionMove || act.Dir != maze.East {
		t.Fatalf("after turn: got kind=%v dir=%v want Move East", act.Kind, act.Dir)
	}

	act = NextAction(g, 1, 1, maze.East, RightHand, false)
	if act.Kind != ActionTurn || act.Dir != maze.South {
		t.Fatalf("without justFinishedTurn: got kind=%v dir=%v want Turn South", act.Kind, act.Dir)
	}
}

func TestNextActionForwardWhenPreferBlocked(t *testing.T) {
	// Corridor north-south through (1,0)-(1,1)-(1,2); no east/west openings at (1,1).
	g := sealedGrid(3, 3)
	g.RemoveWall(1, 0, maze.South)
	g.RemoveWall(1, 1, maze.South)

	act := NextAction(g, 1, 1, maze.South, RightHand, false)
	if act.Kind != ActionMove || act.Dir != maze.South {
		t.Fatalf("corridor: got kind=%v dir=%v want Move South", act.Kind, act.Dir)
	}
}

func TestNextActionOtherSide(t *testing.T) {
	// Facing North: prefer (E) blocked, forward (N) blocked, other (W) open.
	g := sealedGrid(3, 3)
	g.RemoveWall(1, 1, maze.West)

	act := NextAction(g, 1, 1, maze.North, RightHand, false)
	if act.Kind != ActionTurn || act.Dir != maze.West {
		t.Fatalf("other side: got kind=%v dir=%v want Turn West", act.Kind, act.Dir)
	}
}

func TestNextActionDeadEndTurnsPrefer(t *testing.T) {
	// Dead-end cell: only South open; facing North into the wall.
	g := sealedGrid(1, 2)
	g.RemoveWall(0, 0, maze.South) // (0,0) connected to (0,1)

	// At (0,0) facing North: prefer E closed, N closed, W closed → dead-end turn prefer.
	act := NextAction(g, 0, 0, maze.North, RightHand, false)
	if act.Kind != ActionTurn || act.Dir != maze.East {
		t.Fatalf("RH dead-end: got kind=%v dir=%v want Turn East", act.Kind, act.Dir)
	}

	act = NextAction(g, 0, 0, maze.North, LeftHand, false)
	if act.Kind != ActionTurn || act.Dir != maze.West {
		t.Fatalf("LH dead-end: got kind=%v dir=%v want Turn West", act.Kind, act.Dir)
	}
}

func TestDeadEndMoverTurnsPreferHand(t *testing.T) {
	// 3×1 corridor; agent at east tip facing further east (dead end).
	g := sealedGrid(3, 1)
	g.RemoveWall(0, 0, maze.East)
	g.RemoveWall(1, 0, maze.East)
	g.Start = image.Pt(2, 0)
	g.Exit = image.Pt(0, 0)

	for _, tc := range []struct {
		hand Handedness
		want maze.Dir
	}{
		{RightHand, maze.South},
		{LeftHand, maze.North},
	} {
		m := Spawn(g, 2, 0.01, 0.01)
		m.CellX, m.CellY = 2, 0
		m.Facing = maze.East
		m.Yaw = DirYaw(maze.East)
		m.WorldPos = CellCenter(2, 0, 2)
		m.Phase = Idle
		m.JustFinishedTurn = false

		// First update starts the dead-end turn; finish it with large dt.
		m.Update(0, g, tc.hand) // decide with dt=0 still runs Idle decide... wait Update with 0 on Idle still decides
		// Actually Update on Idle always decides regardless of dt.
		if m.Phase != Turning {
			// re-call explicitly
			m.Update(1, g, tc.hand)
		}
		if m.Phase != Turning {
			t.Fatalf("%v: expected Turning after dead-end decide, phase=%v", tc.hand, m.Phase)
		}
		// Complete turn.
		m.Update(1, g, tc.hand)
		if m.Phase != Idle {
			m.Update(1, g, tc.hand)
		}
		if m.Facing != tc.want {
			t.Fatalf("%v dead-end turn: facing=%v want %v", tc.hand, m.Facing, tc.want)
		}
		if !m.JustFinishedTurn {
			t.Fatalf("%v: JustFinishedTurn should be true after turn", tc.hand)
		}
	}
}

func TestWallFollowReachesExitBothHands(t *testing.T) {
	const (
		w, h   = 16, 16
		seed   = int64(42)
		maxAct = 100000
	)
	gen := maze.RecursiveBacktracker{}
	g, err := gen.Generate(w, h, seed)
	if err != nil {
		t.Fatal(err)
	}
	if g.Start == g.Exit {
		t.Fatal("start equals exit; cannot test solve")
	}

	for _, hand := range []Handedness{RightHand, LeftHand} {
		m := Spawn(g, 2, 0.01, 0.01)
		reached := false
		for step := 0; step < maxAct; step++ {
			if m.AtCell(g.Exit.X, g.Exit.Y) && m.Phase == Idle {
				reached = true
				break
			}
			// Large dt completes one move or turn per call after decide.
			m.Update(1, g, hand)
		}
		if !reached {
			t.Fatalf("%v did not reach exit from %v to %v within %d steps (at %d,%d phase=%v)",
				hand, g.Start, g.Exit, maxAct, m.CellX, m.CellY, m.Phase)
		}
	}
}

func TestWallFollowReachesExitMultipleSeeds(t *testing.T) {
	gen := maze.RecursiveBacktracker{}
	for _, seed := range []int64{1, 7, 99, 12345} {
		g, err := gen.Generate(12, 12, seed)
		if err != nil {
			t.Fatal(err)
		}
		for _, hand := range []Handedness{RightHand, LeftHand} {
			m := Spawn(g, 2, 0.01, 0.01)
			ok := false
			for step := 0; step < 50000; step++ {
				if m.AtCell(g.Exit.X, g.Exit.Y) && m.Phase == Idle {
					ok = true
					break
				}
				m.Update(1, g, hand)
			}
			if !ok {
				t.Fatalf("seed=%d hand=%v failed to reach exit", seed, hand)
			}
		}
	}
}

func TestMoveLerpCompletesAtCellCenter(t *testing.T) {
	g := sealedGrid(2, 1)
	g.RemoveWall(0, 0, maze.East)
	g.Start = image.Pt(0, 0)
	g.Exit = image.Pt(1, 0)

	m := Spawn(g, 2, 0.5, 0.5)
	// Force facing east toward open passage.
	m.Facing = maze.East
	m.Yaw = DirYaw(maze.East)
	m.JustFinishedTurn = true // step 1: go forward

	m.Update(0, g, RightHand) // decide → start move
	if m.Phase != Moving {
		t.Fatalf("phase=%v want Moving", m.Phase)
	}
	// Half-way.
	m.Update(0.25, g, RightHand)
	if m.Phase != Moving {
		t.Fatalf("mid phase=%v", m.Phase)
	}
	if m.WorldPos.X <= 0 || m.WorldPos.X >= 2 {
		t.Fatalf("mid X=%v want in (0,2)", m.WorldPos.X)
	}
	// Finish.
	m.Update(1, g, RightHand)
	if m.Phase != Idle {
		t.Fatalf("after move phase=%v want Idle", m.Phase)
	}
	if m.CellX != 1 || m.CellY != 0 {
		t.Fatalf("cell=%d,%d want 1,0", m.CellX, m.CellY)
	}
	want := CellCenter(1, 0, 2)
	if m.WorldPos != want {
		t.Fatalf("WorldPos=%v want %v", m.WorldPos, want)
	}
}

func TestSnapCancelsLerp(t *testing.T) {
	g := sealedGrid(2, 1)
	g.RemoveWall(0, 0, maze.East)
	g.Start = image.Pt(0, 0)
	m := Spawn(g, 2, 1, 1)
	m.Facing = maze.East
	m.Yaw = DirYaw(maze.East)
	m.JustFinishedTurn = true
	m.Update(0, g, RightHand)
	m.Update(0.3, g, RightHand)
	if m.Phase != Moving {
		t.Fatal("expected mid-move")
	}
	m.Snap()
	if m.Phase != Idle {
		t.Fatalf("phase=%v", m.Phase)
	}
	// Snap keeps logical cell (still origin until move completes).
	if m.CellX != 0 {
		t.Fatalf("cellX=%d want 0", m.CellX)
	}
	if m.WorldPos != CellCenter(0, 0, 2) {
		t.Fatalf("pos=%v", m.WorldPos)
	}
}

func TestSpawnMatchesStart(t *testing.T) {
	gen := maze.RecursiveBacktracker{}
	g, err := gen.Generate(8, 8, 5)
	if err != nil {
		t.Fatal(err)
	}
	m := Spawn(g, 2, 0.5, 0.5)
	if m.CellX != g.Start.X || m.CellY != g.Start.Y {
		t.Fatalf("spawn cell=%d,%d want start %v", m.CellX, m.CellY, g.Start)
	}
	if !g.Passable(m.CellX, m.CellY, m.Facing) {
		t.Fatalf("spawn facing %v not passable", m.Facing)
	}
	if m.Yaw != DirYaw(m.Facing) {
		t.Fatalf("yaw=%v want %v", m.Yaw, DirYaw(m.Facing))
	}
}

// TestTurnYawLerpDirection checks mid-turn yaw moves toward DirYaw(target)
// along the short arc (South=0 convention: right decreases yaw, left increases).
func TestTurnYawLerpDirection(t *testing.T) {
	g := sealedGrid(1, 1)

	// North → East is a right turn: yaw π → π/2 (decreasing).
	m := Spawn(g, 2, 1, 1)
	m.CellX, m.CellY = 0, 0
	m.Facing = maze.North
	m.Yaw = DirYaw(maze.North)
	m.WorldPos = CellCenter(0, 0, 2)
	m.Phase = Idle
	m.JustFinishedTurn = false
	m.startTurn(maze.East)
	if m.JustFinishedTurn {
		t.Fatal("startTurn should clear JustFinishedTurn")
	}
	from := m.FromYaw
	to := m.ToYaw
	if to >= from {
		t.Fatalf("right North→East: ToYaw=%v should be < FromYaw=%v", to, from)
	}
	// Mid-turn (half of TurnSeconds=1).
	m.Update(0.5, g, RightHand)
	if m.Phase != Turning {
		t.Fatalf("mid phase=%v want Turning", m.Phase)
	}
	// Mid yaw should lie strictly between FromYaw and ToYaw (decreasing).
	if !(m.Yaw < from && m.Yaw > to) {
		t.Fatalf("right mid yaw=%v not in (%v, %v)", m.Yaw, to, from)
	}
	// Closer to target East than the wrong-way North+π/2 would be.
	target := DirYaw(maze.East) // π/2
	if abs32(m.Yaw-target) >= abs32(m.Yaw-(from+float32(math.Pi/2))) {
		t.Fatalf("right mid yaw=%v not progressing toward East %v", m.Yaw, target)
	}
	// Complete: snap to canonical East yaw.
	m.Update(1, g, RightHand)
	if m.Facing != maze.East || m.Yaw != DirYaw(maze.East) {
		t.Fatalf("after right turn facing=%v yaw=%v", m.Facing, m.Yaw)
	}
	if !m.JustFinishedTurn {
		t.Fatal("expected JustFinishedTurn after turn complete")
	}

	// North → West is a left turn: yaw π → 3π/2 continuous (= ToYaw), then snap to −π/2.
	m.Facing = maze.North
	m.Yaw = DirYaw(maze.North)
	m.Phase = Idle
	m.JustFinishedTurn = false
	m.startTurn(maze.West)
	from = m.FromYaw
	to = m.ToYaw
	if to <= from {
		t.Fatalf("left North→West: ToYaw=%v should be > FromYaw=%v", to, from)
	}
	m.Update(0.5, g, LeftHand)
	if m.Phase != Turning {
		t.Fatalf("left mid phase=%v", m.Phase)
	}
	if !(m.Yaw > from && m.Yaw < to) {
		t.Fatalf("left mid yaw=%v not in (%v, %v)", m.Yaw, from, to)
	}
	// Continuous target is FromYaw+π/2; wrong way would be FromYaw−π/2.
	if abs32(m.Yaw-(from+float32(math.Pi/2))) >= abs32(m.Yaw-(from-float32(math.Pi/2))) {
		t.Fatalf("left mid yaw=%v not progressing toward +π/2 from North", m.Yaw)
	}
	m.Update(1, g, LeftHand)
	if m.Facing != maze.West || m.Yaw != DirYaw(maze.West) {
		t.Fatalf("after left turn facing=%v yaw=%v", m.Facing, m.Yaw)
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func TestWorldToCellNearest(t *testing.T) {
	// Centers at 0,2,4 for cellSize=2.
	cx, cy := WorldToCell(0, 0, 2)
	if cx != 0 || cy != 0 {
		t.Fatalf("got %d,%d want 0,0", cx, cy)
	}
	cx, cy = WorldToCell(1.1, 0.9, 2)
	if cx != 1 || cy != 0 {
		t.Fatalf("got %d,%d want 1,0 (nearest to center 2,0 from 1.1? wait 1.1/2=0.55→1)", cx, cy)
	}
	cx, cy = WorldToCell(2, 2, 2)
	if cx != 1 || cy != 1 {
		t.Fatalf("got %d,%d want 1,1", cx, cy)
	}
	// Half-way: Round half away from zero / banker's? Go Round is half away from zero.
	cx, cy = WorldToCell(1.0, 1.0, 2) // 0.5 → 1
	if cx != 1 || cy != 1 {
		t.Fatalf("half-cell Round: got %d,%d want 1,1", cx, cy)
	}
}

func TestYawToDirCardinals(t *testing.T) {
	cases := []struct {
		yaw  float32
		want maze.Dir
	}{
		{0, maze.South},
		{DirYaw(maze.East), maze.East},
		{DirYaw(maze.West), maze.West},
		{DirYaw(maze.North), maze.North},
		{float32(math.Pi / 4 / 2), maze.South}, // small east of south still south
	}
	for _, tc := range cases {
		got := YawToDir(tc.yaw)
		if got != tc.want {
			t.Errorf("YawToDir(%v)=%v want %v", tc.yaw, got, tc.want)
		}
	}
}

func TestIsPlayControl(t *testing.T) {
	if IsPlayControl(input.State{}, false) {
		t.Fatal("empty")
	}
	if !IsPlayControl(input.State{Forward: true}, false) {
		t.Fatal("forward")
	}
	if IsPlayControl(input.State{MouseMoved: true}, false) {
		t.Fatal("mouse without mouseLook must not count")
	}
	if !IsPlayControl(input.State{MouseMoved: true}, true) {
		t.Fatal("mouse with mouseLook")
	}
	if IsPlayControl(input.State{Quit: true, ToggleMap: true}, true) {
		t.Fatal("quit/map alone must not count")
	}
}

func TestUpdatePlayCollisionStops(t *testing.T) {
	// Single sealed cell: walk forward into wall.
	g := sealedGrid(1, 1)
	g.Start = image.Pt(0, 0)
	m := Spawn(g, 2, 0.5, 0.5)
	m.Yaw = DirYaw(maze.East) // face east wall
	m.Facing = maze.East
	// Many frames of forward.
	for i := 0; i < 60; i++ {
		m.UpdatePlay(1.0/60, g, input.State{Forward: true}, false, false)
	}
	// East wall midplane at x=1; radius 0.4 → max X ≈ 0.6
	if m.WorldPos.X > 0.65 {
		t.Fatalf("play penetrated wall: X=%v", m.WorldPos.X)
	}
	if m.Phase != Idle {
		t.Fatalf("phase=%v want Idle", m.Phase)
	}
}
