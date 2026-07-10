package world

import (
	"reflect"
	"testing"

	"maze/internal/input"
	"maze/internal/maze"
)

func propsByKind(props []Prop) map[PropKind][]Prop {
	m := make(map[PropKind][]Prop)
	for _, p := range props {
		m[p.Kind] = append(m[p.Kind], p)
	}
	return m
}

func TestSameSeedSamePropsAndGlobeFaces(t *testing.T) {
	const seed int64 = 42
	cfg := testCfg(seed)
	w1 := New(cfg)
	w2 := New(cfg)

	if !reflect.DeepEqual(w1.Props(), w2.Props()) {
		t.Fatalf("same seed props differ:\n  w1=%v\n  w2=%v", w1.Props(), w2.Props())
	}
	if !reflect.DeepEqual(w1.GlobeFaces(), w2.GlobeFaces()) {
		t.Fatalf("same seed GlobeFaces differ:\n  w1=%v\n  w2=%v", w1.GlobeFaces(), w2.GlobeFaces())
	}

	// Stream: regenerate both with the same session seed → same second maze props.
	w1.wallAnimSeconds = 0.1
	w2.wallAnimSeconds = 0.1
	advanceToRunning(t, w1, 20)
	advanceToRunning(t, w2, 20)
	w1.BeginExit()
	w2.BeginExit()
	w1.Update(1.0, input.State{})
	w2.Update(1.0, input.State{})
	if !reflect.DeepEqual(w1.Props(), w2.Props()) {
		t.Fatalf("same seed props differ after regenerate")
	}
	if !reflect.DeepEqual(w1.GlobeFaces(), w2.GlobeFaces()) {
		t.Fatalf("same seed GlobeFaces differ after regenerate")
	}
}

func TestPropPlacementDeterminismDirect(t *testing.T) {
	cfg := testCfg(99)
	cfg.Width = 16
	cfg.Height = 16
	a := New(cfg)
	b := New(cfg)
	if !reflect.DeepEqual(a.Props(), b.Props()) {
		t.Fatal("16×16 same seed: Props differ")
	}
	if !reflect.DeepEqual(a.GlobeFaces(), b.GlobeFaces()) {
		t.Fatal("16×16 same seed: GlobeFaces differ")
	}
	// Different seed should almost always differ (props or globes).
	cfg2 := cfg
	cfg2.Seed = 100
	c := New(cfg2)
	sameProps := reflect.DeepEqual(a.Props(), c.Props())
	sameGlobes := reflect.DeepEqual(a.GlobeFaces(), c.GlobeFaces())
	if sameProps && sameGlobes {
		t.Fatal("different seeds produced identical props and GlobeFaces (unlikely)")
	}
}

func TestPropsExclusiveCellsAndExcludedZones(t *testing.T) {
	cfg := testCfg(7)
	cfg.Width = 12
	cfg.Height = 12
	w := New(cfg)
	g := w.Maze()
	props := w.Props()

	seen := make(map[[2]int]PropKind)
	var rocks, logos, rats int
	for _, p := range props {
		key := [2]int{p.CellX, p.CellY}
		if prev, ok := seen[key]; ok {
			t.Fatalf("cell %v has two props: %s and %s", key, prev, p.Kind)
		}
		seen[key] = p.Kind

		// Never on Start cell (Start billboard is the neighbor).
		if p.CellX == g.Start.X && p.CellY == g.Start.Y {
			t.Fatalf("%s placed on Start cell", p.Kind)
		}
		// Rocks/logos/rat must not be on Exit or Start billboard.
		switch p.Kind {
		case PropRock, PropLogo, PropRatSpawn:
			if p.CellX == g.Exit.X && p.CellY == g.Exit.Y {
				t.Fatalf("%s on Exit cell", p.Kind)
			}
			if sx, sy, ok := startBillboardCell(g); ok && p.CellX == sx && p.CellY == sy {
				t.Fatalf("%s on Start billboard cell", p.Kind)
			}
		}

		switch p.Kind {
		case PropRock:
			rocks++
			if p.RockType < 0 || p.RockType >= NumRockTypes {
				t.Fatalf("RockType=%d out of range", p.RockType)
			}
			if !p.Alive {
				t.Fatal("rock should be Alive at placement")
			}
		case PropLogo:
			logos++
		case PropRatSpawn:
			rats++
		}
	}

	wantRocks, wantLogos, wantRat := propCounts(g.Width, g.Height, true, true, true)
	if rocks != wantRocks {
		t.Fatalf("rocks=%d want %d", rocks, wantRocks)
	}
	if logos != wantLogos {
		t.Fatalf("logos=%d want %d", logos, wantLogos)
	}
	if rats != wantRat {
		t.Fatalf("rat spawns=%d want %d", rats, wantRat)
	}
	if !w.HasRat() {
		t.Fatal("HasRat false when PropRatSpawn present")
	}
	snap, ok := w.Rat()
	if !ok {
		t.Fatal("Rat() ok=false")
	}
	var spawn *Prop
	for i := range props {
		if props[i].Kind == PropRatSpawn {
			spawn = &props[i]
			break
		}
	}
	if spawn == nil {
		t.Fatal("missing PropRatSpawn")
	}
	if snap.CellX != spawn.CellX || snap.CellY != spawn.CellY {
		t.Fatalf("rat at %d,%d want spawn %d,%d", snap.CellX, snap.CellY, spawn.CellX, spawn.CellY)
	}
}

func TestPropsDisabledFlags(t *testing.T) {
	cfg := testCfg(5)
	cfg.RocksEnabled = false
	cfg.LogosEnabled = false
	cfg.RatEnabled = false
	w := New(cfg)
	by := propsByKind(w.Props())
	if len(by[PropRock]) != 0 || len(by[PropLogo]) != 0 || len(by[PropRatSpawn]) != 0 {
		t.Fatalf("disabled flags still placed: rocks=%d logos=%d rat=%d",
			len(by[PropRock]), len(by[PropLogo]), len(by[PropRatSpawn]))
	}
	if w.HasRat() {
		t.Fatal("HasRat true when RatEnabled=false")
	}
	if len(by[PropExit]) != 1 {
		t.Fatalf("exit count=%d", len(by[PropExit]))
	}
}

func TestGlobeFacesInternalWallsOnly(t *testing.T) {
	cfg := testCfg(123)
	cfg.Width = 16
	cfg.Height = 16
	w := New(cfg)
	g := w.Maze()
	faces := w.GlobeFaces()

	type edgeKey struct {
		x, y int
		d    maze.Dir
	}
	canon := func(x, y int, d maze.Dir) edgeKey {
		dx, dy := d.Delta()
		nx, ny := x+dx, y+dy
		if ny < y || (ny == y && nx < x) {
			return edgeKey{nx, ny, d.Opposite()}
		}
		return edgeKey{x, y, d}
	}

	seen := make(map[edgeKey]struct{})
	for _, f := range faces {
		if !g.InBounds(f.CellX, f.CellY) {
			t.Fatalf("globe out of bounds %d,%d", f.CellX, f.CellY)
		}
		if !g.HasWall(f.CellX, f.CellY, f.Dir) {
			t.Fatalf("globe on non-wall %d,%d dir=%v", f.CellX, f.CellY, f.Dir)
		}
		dx, dy := f.Dir.Delta()
		nx, ny := f.CellX+dx, f.CellY+dy
		if !g.InBounds(nx, ny) {
			t.Fatalf("globe on boundary wall %d,%d dir=%v", f.CellX, f.CellY, f.Dir)
		}
		k := canon(f.CellX, f.CellY, f.Dir)
		if _, dup := seen[k]; dup {
			t.Fatalf("duplicate GlobeFace for undirected edge %v", k)
		}
		seen[k] = struct{}{}
	}

	if len(faces) > 0 {
		faces[0].CellX = -99
		if w.GlobeFaces()[0].CellX == -99 {
			t.Fatal("GlobeFaces must return a defensive copy")
		}
	}
}

func TestFitPropCounts(t *testing.T) {
	r, l, rat := fitPropCounts(6, 3, 1, 100)
	if r != 6 || l != 3 || rat != 1 {
		t.Fatalf("got %d,%d,%d", r, l, rat)
	}
	// Reduce logos first.
	r, l, rat = fitPropCounts(3, 3, 1, 5) // need 7, have 5 → cut 2 logos
	if r != 3 || l != 1 || rat != 1 {
		t.Fatalf("reduce logos: got rocks=%d logos=%d rat=%d", r, l, rat)
	}
	// Then rocks.
	r, l, rat = fitPropCounts(3, 3, 1, 2) // need 7, have 2 → logos 0, rocks 1, rat 1
	if r != 1 || l != 0 || rat != 1 {
		t.Fatalf("reduce rocks: got rocks=%d logos=%d rat=%d", r, l, rat)
	}
	// Then drop rat.
	r, l, rat = fitPropCounts(3, 3, 1, 0)
	if r != 0 || l != 0 || rat != 0 {
		t.Fatalf("zero available: got rocks=%d logos=%d rat=%d", r, l, rat)
	}
}

func TestPropCountsFormula(t *testing.T) {
	r, l, rat := propCounts(8, 8, true, true, true)
	// area=64: rocks max(1,1)=1; logos clamp(0,1,3)=1; rat=1
	if r != 1 || l != 1 || rat != 1 {
		t.Fatalf("8×8: rocks=%d logos=%d rat=%d", r, l, rat)
	}
	r, l, rat = propCounts(16, 16, true, true, true)
	// area=256: rocks max(1,6)=6; logos clamp(3,1,3)=3; rat=1
	if r != 6 || l != 3 || rat != 1 {
		t.Fatalf("16×16: rocks=%d logos=%d rat=%d", r, l, rat)
	}
	r, l, rat = propCounts(16, 16, false, false, false)
	if r != 0 || l != 0 || rat != 0 {
		t.Fatalf("disabled: rocks=%d logos=%d rat=%d", r, l, rat)
	}
}

func TestRatRespawnOnRegenerate(t *testing.T) {
	cfg := testCfg(11)
	w := New(cfg)
	w.wallAnimSeconds = 0.1
	if !w.HasRat() {
		t.Fatal("expected rat on first maze")
	}

	advanceToRunning(t, w, 20)
	w.player.CellX, w.player.CellY = w.Maze().Exit.X, w.Maze().Exit.Y
	w.player.Snap()
	w.Update(0.016, input.State{})
	w.Update(1.0, input.State{}) // lower → regen
	if w.MazeIndex() != 1 {
		t.Fatalf("mazeIndex=%d", w.MazeIndex())
	}
	if !w.HasRat() {
		t.Fatal("expected rat after regenerate")
	}
	if w.rat.MoveSeconds >= w.player.MoveSeconds {
		t.Fatalf("rat MoveSeconds=%v should be < player %v", w.rat.MoveSeconds, w.player.MoveSeconds)
	}
}
