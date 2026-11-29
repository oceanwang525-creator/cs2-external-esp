package main

// Poll physical state on every tick, including while editing settings or when
// mapping is inactive. This consumes held keys without synthesizing a new press
// when the panel closes, a binding changes or modifiers are released.
type lockToggleState struct {
	binding string
	down    bool
}

func (s *lockToggleState) pressed(binding string, held, active bool) bool {
	changed := binding != s.binding
	pressed := !changed && active && binding != "none" && held && !s.down
	s.binding, s.down = binding, held
	return pressed
}
