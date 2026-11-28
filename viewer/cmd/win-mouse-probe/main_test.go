package main

import "testing"

func TestParseProbeArgsValidation(t *testing.T) {
	// Default with no flags -> GUI mode, stationary until user triggers.
	def, err := parseProbeArgs(nil)
	if err != nil {
		t.Fatalf("parseProbeArgs(nil) failed: %v", err)
	}
	if def.mode != modeGUI {
		t.Fatalf("default mode = %v, want modeGUI", def.mode)
	}

	// Valid horizontal and vertical CLI runs.
	horiz, err := parseProbeArgs([]string{"--run", "--dx", "-120", "--dy", "0", "--delay", "3", "--steps", "24", "--no-coalesce"})
	if err != nil {
		t.Fatalf("valid horizontal args failed: %v", err)
	}
	if horiz.mode != modeRun || horiz.dx != -120 || horiz.dy != 0 || !horiz.noCoalesce {
		t.Fatalf("unexpected parsed options: %+v", horiz)
	}

	vert, err := parseProbeArgs([]string{"--run", "--dx", "0", "--dy", "90", "--delay", "2"})
	if err != nil {
		t.Fatalf("valid vertical args failed: %v", err)
	}
	if vert.dy != 90 {
		t.Fatalf("unexpected dy: %+v", vert)
	}

	// Invalid cases: zero delta, out-of-range delta, countdown < 1s, conflicting modes.
	invalid := [][]string{
		{"--run", "--dx", "0", "--dy", "0", "--delay", "3"},
		{"--run", "--dx", "401", "--dy", "0", "--delay", "3"},
		{"--run", "--dx", "40", "--dy", "0", "--delay", "0.2"},
		{"--run", "--check"},
		{"--unknown-flag"},
	}
	for _, args := range invalid {
		if _, err := parseProbeArgs(args); err == nil {
			t.Fatalf("expected error for invalid args %v, got nil", args)
		}
	}
}

func TestProbeZeroInputSelfTest(t *testing.T) {
	if err := runSelfTest(); err != nil {
		t.Fatalf("runSelfTest failed: %v", err)
	}
}
