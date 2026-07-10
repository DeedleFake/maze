package world

// stepRaise advances wall height 0→1 then enters Running.
func (w *World) stepRaise(dt float32) {
	sec := w.wallAnimSeconds
	if sec <= 0 {
		sec = defaultWallAnimSeconds
	}
	w.wallHeight += dt / sec
	if w.wallHeight >= 1 {
		w.wallHeight = 1
		w.phase = PhaseRunning
	}
}

// stepLower advances wall height 1→0, then advances the seed stream, generates
// the next maze, and enters RaisingWalls (mirrors New). MazeIndex and Maze().Seed
// stay consistent — no one-frame lag with a stale grid.
// Session Invert/Hand are intentionally left unchanged; agent respawns at Start.
func (w *World) stepLower(dt float32) {
	sec := w.wallAnimSeconds
	if sec <= 0 {
		sec = defaultWallAnimSeconds
	}
	w.wallHeight -= dt / sec
	if w.wallHeight <= 0 {
		w.wallHeight = 0
		w.mazeIndex++
		w.doGenerate()
		w.respawnPlayer()
		w.respawnRat()
		w.phase = PhaseRaisingWalls
	}
}

// stepInvert advances invertT 0→1, then toggles session Invert/Hand and returns to Running.
func (w *World) stepInvert(dt float32) {
	sec := w.cfg.InvertSeconds
	if sec <= 0 {
		sec = 0.6
	}
	w.invertT += dt / sec
	if w.invertT >= 1 {
		w.invert = !w.invert
		if w.invert {
			w.hand = LeftHand
			w.invertT = 1
		} else {
			w.hand = RightHand
			w.invertT = 0
		}
		w.phase = PhaseRunning
	}
}
