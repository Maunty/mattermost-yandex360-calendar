package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// statsRow is the number a stats table gives for one line.
func statsRow(t *testing.T, shown, label string) string {
	t.Helper()
	for _, line := range strings.Split(shown, "\n") {
		if strings.HasPrefix(line, "| "+label+" |") {
			return strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "| "+label+" |"), "|"))
		}
	}
	t.Fatalf("no %q line in %q", label, shown)
	return ""
}

// storePerson stores a connected person directly, as many people as a test
// needs, without going through the consent flow one at a time.
func (h *harness) storePerson(userID string, active bool, settings Settings, state *SyncState) {
	h.t.Helper()
	if err := h.plugin.store.SaveConnection(&Connection{
		MattermostUserID: userID,
		YandexLogin:      "login-of-" + userID,
		Active:           active,
	}); err != nil {
		h.t.Fatalf("storing a connection: %v", err)
	}
	if err := h.plugin.store.SaveSettings(userID, settings); err != nil {
		h.t.Fatalf("storing settings: %v", err)
	}
	if state != nil {
		if err := h.plugin.store.SaveSyncState(userID, state); err != nil {
			h.t.Fatalf("storing a sync state: %v", err)
		}
	}
}

func TestAnAdministratorSeesHowThePluginIsUsed(t *testing.T) {
	h := newHarness(t)
	h.api.admins[testUserID] = true
	now := moment(2026, 9, 24, 9, 0)
	five := 5

	h.storePerson("reading-well", true, Settings{}, &SyncState{LastSuccessAt: now.Add(-time.Hour)})
	h.storePerson("needs-to-reconnect", false, Settings{}, &SyncState{
		LastSuccessAt: now.Add(-72 * time.Hour), FailingSince: now.Add(-48 * time.Hour)})
	h.storePerson("no-reminders", true, Settings{RemindersDisabled: true}, nil)
	h.storePerson("own-lead-time", true, Settings{LeadMinutes: &five}, &SyncState{LastSuccessAt: now.Add(-23 * time.Hour)})
	h.storePerson("no-summary", true, Settings{DailySummaryDisabled: true}, nil)

	shown := h.command("/ya360 stats", now).Text

	for label, want := range map[string]int{
		"Connected users":                    5,
		"…of whom need to reconnect":         1,
		"Reminders on":                       4,
		"…with their own lead time":          1,
		"Daily summary on":                   4,
		"Calendar read in the last 24 hours": 2,
		"Calendar failing to read":           1,
	} {
		if got := statsRow(t, shown, label); got != fmt.Sprint(want) {
			t.Errorf("%s: got %s, want %d", label, got, want)
		}
	}
	if strings.Contains(shown, "login-of-") || strings.Contains(shown, "reading-well") {
		t.Fatalf("expected counts only, with nobody named, got %q", shown)
	}
}

func TestStatsWithNobodyConnectedAreAllZero(t *testing.T) {
	h := newHarness(t)
	h.api.admins[testUserID] = true

	shown := h.command("/ya360 stats", moment(2026, 9, 24, 9, 0)).Text

	if got := statsRow(t, shown, "Connected users"); got != "0" {
		t.Fatalf("expected nobody connected, got %s in %q", got, shown)
	}
}

// To anyone but an administrator, stats is a command that does not exist.
func TestStatsAreHiddenFromSomebodyWhoIsNotAnAdministrator(t *testing.T) {
	h := newHarness(t)
	h.storePerson("someone", true, Settings{}, nil)

	shown := h.command("/ya360 stats", moment(2026, 9, 24, 9, 0)).Text

	if !strings.Contains(shown, "I do not know `stats`") || strings.Contains(shown, "Connected users") {
		t.Fatalf("expected stats to be refused as unknown, got %q", shown)
	}
}

func TestStatsAreNotListedInHelp(t *testing.T) {
	h := newHarness(t)
	h.api.admins[testUserID] = true

	if shown := h.command("/ya360 help", moment(2026, 9, 24, 9, 0)).Text; strings.Contains(shown, "stats") {
		t.Fatalf("expected help not to mention stats, got %q", shown)
	}
}
