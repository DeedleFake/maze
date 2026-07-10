package world

import "maze/internal/agent"

// checkTriggers fires cell-based prop triggers while phase is Running.
//
// Single model (design): interactive props occupy one cell; fire when the
// agent's logical cell matches and the agent is Idle (move completed into
// that cell, or already sitting there). Phase change / Alive=false prevents
// double-fire.
//
// Callers must invoke this both before wall-follow decide (already Idle on a
// prop) and after Update (became Idle this tick). See stepRunning.
//
// PR 8: Exit only. Rocks land in PR 10.
func (w *World) checkTriggers() {
	if w.phase != PhaseRunning || w.grid == nil {
		return
	}
	// Only fire when Idle so we do not interrupt mid-lerp before Snap.
	if w.player.Phase != agent.Idle {
		return
	}
	for i := range w.props {
		p := &w.props[i]
		if !p.Alive {
			continue
		}
		if !w.player.AtCell(p.CellX, p.CellY) {
			continue
		}
		switch p.Kind {
		case PropExit:
			w.fireExit()
			return
		case PropRock:
			// PR 10: snap + BeginInvert + consume rock.
		}
	}
}

// fireExit snaps the agent and starts the exit cycle (LoweringWalls → regen → raise).
// Session Invert/Hand are preserved across regenerate (see stepLower).
func (w *World) fireExit() {
	w.player.Snap()
	w.BeginExit()
}
