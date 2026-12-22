package main

import (
	"strings"
	"testing"
)

// The old name still works for one release, and says it has changed.
func TestOldCommandNameStillWorksAndPointsToTheNewOne(t *testing.T) {
	h := newHarness(t)

	shown := h.command("/yacal help", moment(2026, 9, 24, 9, 0)).Text

	if !strings.HasPrefix(shown, legacyNotice) {
		t.Fatalf("expected the reply to open with the rename notice, got %q", shown)
	}
	if !strings.Contains(shown, "/ya360 connect") {
		t.Fatalf("expected the old name to run the same command, got %q", shown)
	}
}

func TestNewCommandNameCarriesNoRenameNotice(t *testing.T) {
	h := newHarness(t)

	shown := h.command("/ya360 help", moment(2026, 9, 24, 9, 0)).Text

	if strings.Contains(shown, "/yacal") {
		t.Fatalf("expected no mention of the old name, got %q", shown)
	}
}
