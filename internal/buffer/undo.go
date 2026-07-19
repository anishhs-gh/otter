package buffer

// Change is a single reversible edit: the text in [Start, EndOf(Start,
// OldText)) was replaced by NewText.
type Change struct {
	Start        Position
	OldText      string
	NewText      string
	CursorBefore Position
	CursorAfter  Position
}

// Group is a set of changes undone and redone as one unit.
type Group struct {
	Changes []Change
}

// Stack is a linear undo history with a saved-state marker.
type Stack struct {
	groups []Group
	// index is the number of groups currently applied to the buffer.
	index int
	// savedIndex is the value of index at the last save; -1 means the saved
	// state was lost to history truncation.
	savedIndex int
}

// Push records a change. When coalesce is true it is merged into the current
// group; otherwise it starts a new group. Any redo history is discarded.
func (s *Stack) Push(c Change, coalesce bool) {
	if s.index < len(s.groups) {
		if s.savedIndex > s.index {
			s.savedIndex = -1
		}
		s.groups = s.groups[:s.index]
	}
	// Never merge into the group that represents the saved state: doing so
	// would change buffer content while Modified() still reported false.
	if coalesce && len(s.groups) > 0 && s.savedIndex != s.index {
		last := &s.groups[len(s.groups)-1]
		last.Changes = append(last.Changes, c)
		return
	}
	s.groups = append(s.groups, Group{Changes: []Change{c}})
	s.index = len(s.groups)
}

// Undo steps back one group, returning it for the caller to revert.
func (s *Stack) Undo() (Group, bool) {
	if s.index == 0 {
		return Group{}, false
	}
	s.index--
	return s.groups[s.index], true
}

// Redo steps forward one group, returning it for the caller to re-apply.
func (s *Stack) Redo() (Group, bool) {
	if s.index >= len(s.groups) {
		return Group{}, false
	}
	g := s.groups[s.index]
	s.index++
	return g, true
}

// MarkSaved records the current position as the on-disk state.
func (s *Stack) MarkSaved() { s.savedIndex = s.index }

// Modified reports whether the buffer differs from the saved state.
func (s *Stack) Modified() bool { return s.index != s.savedIndex }

// CanUndo and CanRedo report movement availability.
func (s *Stack) CanUndo() bool { return s.index > 0 }
func (s *Stack) CanRedo() bool { return s.index < len(s.groups) }
