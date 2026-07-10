package agent

import "maze/internal/maze"

// ActionKind is a wall-follow decision.
type ActionKind int

const (
	// ActionNone means no open passage (sealed cell).
	ActionNone ActionKind = iota
	// ActionMove means advance one cell in Dir (absolute).
	ActionMove
	// ActionTurn means rotate in place so Facing becomes Dir.
	ActionTurn
)

// Action is the next discrete move or turn for an idle agent.
type Action struct {
	Kind ActionKind
	Dir  maze.Dir
}

// rightOf returns the direction 90° clockwise of d (prefer side for RightHand).
func rightOf(d maze.Dir) maze.Dir { return maze.Dir((int(d) + 1) % 4) }

// leftOf returns the direction 90° counter-clockwise of d (prefer side for LeftHand).
func leftOf(d maze.Dir) maze.Dir { return maze.Dir((int(d) + 3) % 4) }

// NextAction implements the parameterized hand-rule state machine.
//
// Prefer-hand and dead-end turn depend on hand:
//
//	prefer, other := Right, Left   // if LeftHand: prefer, other = Left, Right
//	1. If just finished a turn and forward is open → go forward
//	2. Else if prefer is open → turn prefer
//	3. Else if forward is open → go forward
//	4. Else if other is open → turn other
//	5. Else (dead end) → turn prefer
//
// Caller must only invoke this when the mover is Idle.
func NextAction(g *maze.Grid, x, y int, facing maze.Dir, hand Handedness, justFinishedTurn bool) Action {
	var prefer, other maze.Dir
	if hand == LeftHand {
		prefer = leftOf(facing)
		other = rightOf(facing)
	} else {
		prefer = rightOf(facing)
		other = leftOf(facing)
	}
	forward := facing

	// 1. After a turn, commit to forward if open (avoids spinning at junctions).
	if justFinishedTurn && g.Passable(x, y, forward) {
		return Action{Kind: ActionMove, Dir: forward}
	}
	// 2. Prefer-hand open → turn prefer.
	if g.Passable(x, y, prefer) {
		return Action{Kind: ActionTurn, Dir: prefer}
	}
	// 3. Forward open → go forward.
	if g.Passable(x, y, forward) {
		return Action{Kind: ActionMove, Dir: forward}
	}
	// 4. Other side open → turn other.
	if g.Passable(x, y, other) {
		return Action{Kind: ActionTurn, Dir: other}
	}
	// 5. Dead end → turn prefer (in place; may still face a wall).
	// If prefer equals forward (impossible) or cell is fully sealed, still turn.
	if prefer != facing {
		return Action{Kind: ActionTurn, Dir: prefer}
	}
	return Action{Kind: ActionNone}
}
