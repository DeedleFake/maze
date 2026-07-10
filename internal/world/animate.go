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

// stepLower advances wall height 1→0 then enters Generating (seed advanced).
// Session Invert/Hand are intentionally left unchanged.
func (w *World) stepLower(dt float32) {
	sec := w.wallAnimSeconds
	if sec <= 0 {
		sec = defaultWallAnimSeconds
	}
	w.wallHeight -= dt / sec
	if w.wallHeight <= 0 {
		w.wallHeight = 0
		w.mazeIndex++
		w.phase = PhaseGenerating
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
		w.invertT = 1
		w.invert = !w.invert
		if w.invert {
			w.hand = LeftHand
		} else {
			w.hand = RightHand
		}
		w.phase = PhaseRunning
	}
}
