package main

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// Ticket 08: the Daily Summary, and the settings that govern it.

func TestADailySummaryArrivesAtEightInTheMorning(t *testing.T) {
	earlier := moment(2026, 9, 24, 7, 30)
	h := connectedHarness(t, earlier)
	calendar := h.calendar("events-1000001")
	calendar.Put("a", timedEvent("a", "Standup", moment(2026, 9, 24, 10, 0), moment(2026, 9, 24, 10, 30)))
	calendar.Put("b", timedEvent("b", "Review", moment(2026, 9, 24, 15, 0), moment(2026, 9, 24, 16, 0)))
	h.plugin.RunPoll(earlier)

	h.plugin.RunDelivery(moment(2026, 9, 24, 7, 55))
	if summaries := h.summaries(); len(summaries) != 0 {
		t.Fatalf("a summary arrived before the chosen time:\n%s", allText(summaries))
	}

	h.plugin.RunDelivery(moment(2026, 9, 24, 8, 0))

	summaries := h.summaries()
	if len(summaries) != 1 {
		t.Fatalf("got %d summaries at 08:00, want one:\n%s", len(summaries), allText(summaries))
	}
	shown := summaries[0].Message
	for _, want := range []string{"Thursday, 24 September", "Standup", "10:00", "Review", "15:00"} {
		if !strings.Contains(shown, want) {
			t.Errorf("the summary does not mention %q:\n%s", want, shown)
		}
	}
}

func TestTheDailySummaryIsInStartOrder(t *testing.T) {
	earlier := moment(2026, 9, 24, 7, 30)
	h := connectedHarness(t, earlier)
	calendar := h.calendar("events-1000001")
	calendar.Put("late", timedEvent("late", "Afternoon thing", moment(2026, 9, 24, 16, 0), moment(2026, 9, 24, 17, 0)))
	calendar.Put("early", timedEvent("early", "Morning thing", moment(2026, 9, 24, 9, 0), moment(2026, 9, 24, 10, 0)))
	h.plugin.RunPoll(earlier)

	h.plugin.RunDelivery(moment(2026, 9, 24, 8, 0))

	shown := h.summaries()[0].Message
	if strings.Index(shown, "Morning thing") > strings.Index(shown, "Afternoon thing") {
		t.Errorf("the summary is not in start order:\n%s", shown)
	}
}

func TestAClearDayGetsNoMessage(t *testing.T) {
	earlier := moment(2026, 9, 24, 7, 30)
	h := connectedHarness(t, earlier)
	calendar := h.calendar("events-1000001")
	h.plugin.RunPoll(earlier)

	h.plugin.RunDelivery(moment(2026, 9, 24, 8, 0))
	if summaries := h.summaries(); len(summaries) != 0 {
		t.Fatalf("got %d summaries for an empty day, want none:\n%s", len(summaries), allText(summaries))
	}

	// An Event added later that day does not bring a late summary.
	calendar.Put("a", timedEvent("a", "Late add", moment(2026, 9, 24, 16, 0), moment(2026, 9, 24, 17, 0)))
	h.plugin.RunPoll(moment(2026, 9, 24, 12, 0))
	h.plugin.RunDelivery(moment(2026, 9, 24, 12, 0))
	if summaries := h.summaries(); len(summaries) != 0 {
		t.Fatalf("an Event added after an empty morning brought a summary:\n%s", allText(summaries))
	}
}

func TestAllDayEventsAppearInTheDailySummary(t *testing.T) {
	earlier := moment(2026, 9, 24, 7, 30)
	h := connectedHarness(t, earlier)
	calendar := h.calendar("events-1000001")
	calendar.Put("holiday", allDayEvent("holiday", "Public holiday", moment(2026, 9, 24, 0, 0)))
	h.plugin.RunPoll(earlier)

	h.plugin.RunDelivery(moment(2026, 9, 24, 8, 0))

	if shown := h.summaries()[0].Message; !strings.Contains(shown, "Public holiday") {
		t.Errorf("an all-day event was left out of the summary:\n%s", shown)
	}
}

func TestExactlyOneDailySummaryPerDay(t *testing.T) {
	earlier := moment(2026, 9, 24, 7, 30)
	h := connectedHarness(t, earlier)
	calendar := h.calendar("events-1000001")
	calendar.Put("a", timedEvent("a", "Standup", moment(2026, 9, 24, 10, 0), moment(2026, 9, 24, 10, 30)))
	h.plugin.RunPoll(earlier)

	for hour := 8; hour < 18; hour++ {
		h.plugin.RunDelivery(moment(2026, 9, 24, hour, 0))
	}

	if summaries := h.summaries(); len(summaries) != 1 {
		t.Errorf("got %d summaries in one day:\n%s", len(summaries), allText(summaries))
	}
}

func TestARestartDoesNotResendTheDailySummary(t *testing.T) {
	earlier := moment(2026, 9, 24, 7, 30)
	h := connectedHarness(t, earlier)
	calendar := h.calendar("events-1000001")
	calendar.Put("d24", timedEvent("d24", "Standup", moment(2026, 9, 24, 10, 0), moment(2026, 9, 24, 10, 30)))
	h.plugin.RunPoll(earlier)
	h.plugin.RunDelivery(moment(2026, 9, 24, 8, 0))
	h.clearPosts()

	if err := h.plugin.OnDeactivate(); err != nil {
		t.Fatalf("OnDeactivate: %v", err)
	}
	if err := h.plugin.OnActivate(); err != nil {
		t.Fatalf("OnActivate: %v", err)
	}
	h.plugin.RunDelivery(moment(2026, 9, 24, 8, 5))

	if summaries := h.summaries(); len(summaries) != 0 {
		t.Errorf("a restart resent the summary:\n%s", allText(summaries))
	}
}

func TestTheNextDayGetsItsOwnSummary(t *testing.T) {
	earlier := moment(2026, 9, 24, 7, 30)
	h := connectedHarness(t, earlier)
	calendar := h.calendar("events-1000001")
	calendar.Put("d24", timedEvent("d24", "Standup", moment(2026, 9, 24, 10, 0), moment(2026, 9, 24, 10, 30)))
	calendar.Put("d25", timedEvent("d25", "Standup", moment(2026, 9, 25, 10, 0), moment(2026, 9, 25, 10, 30)))
	h.plugin.RunPoll(earlier)

	h.plugin.RunDelivery(moment(2026, 9, 24, 8, 0))
	h.plugin.RunPoll(moment(2026, 9, 25, 7, 0))
	h.plugin.RunDelivery(moment(2026, 9, 25, 8, 0))

	if summaries := h.summaries(); len(summaries) != 2 {
		t.Errorf("got %d summaries across two days, want one each:\n%s", len(summaries), allText(summaries))
	}
}

func TestTheDeliveryTimeCanBeChanged(t *testing.T) {
	earlier := moment(2026, 9, 24, 5, 30)
	h := connectedHarness(t, earlier)
	calendar := h.calendar("events-1000001")
	calendar.Put("d24", timedEvent("d24", "Standup", moment(2026, 9, 24, 10, 0), moment(2026, 9, 24, 10, 30)))

	response := h.command("/ya360 summary 06:30", earlier)
	if !strings.Contains(response.Text, "06:30") {
		t.Fatalf("changing the time was not confirmed: %s", response.Text)
	}
	h.plugin.RunPoll(earlier)
	h.clearPosts()

	h.plugin.RunDelivery(moment(2026, 9, 24, 6, 0))
	if summaries := h.summaries(); len(summaries) != 0 {
		t.Fatalf("a summary arrived before the chosen time:\n%s", allText(summaries))
	}

	h.plugin.RunDelivery(moment(2026, 9, 24, 6, 30))
	if summaries := h.summaries(); len(summaries) != 1 {
		t.Errorf("got %d summaries at the chosen time, want one", len(summaries))
	}
}

func TestARubbishDeliveryTimeIsRefusedWithoutChangingAnything(t *testing.T) {
	now := moment(2026, 9, 23, 20, 0)
	h := connectedHarness(t, now)

	response := h.command("/ya360 summary half past six", now)

	if !strings.Contains(response.Text, "08:00") && !strings.Contains(response.Text, "not") {
		t.Errorf("a rubbish time was not explained: %s", response.Text)
	}
	settings, _ := h.plugin.store.Settings(testUserID)
	if settings.SummaryTimeText() != "08:00" {
		t.Errorf("the stored time changed to %q", settings.SummaryTimeText())
	}
}

func TestTheSummaryArrivesInTheReadersOwnTimezone(t *testing.T) {
	earlier := moment(2026, 9, 24, 7, 30)
	h := connectedHarness(t, earlier)
	calendar := h.calendar("events-1000001")
	calendar.Put("d24", timedEvent("d24", "Standup", moment(2026, 9, 24, 10, 0), moment(2026, 9, 24, 10, 30)))
	h.api.setTimezone("Europe/Berlin")
	h.plugin.RunPoll(earlier)

	// 08:00 in Moscow is 07:00 in Berlin, so a Berlin reader is not due yet.
	h.plugin.RunDelivery(moment(2026, 9, 24, 8, 0))
	if summaries := h.summaries(); len(summaries) != 0 {
		t.Fatalf("the summary arrived at Moscow's eight o'clock:\n%s", allText(summaries))
	}

	h.plugin.RunDelivery(moment(2026, 9, 24, 9, 0)) // 08:00 in Berlin
	if summaries := h.summaries(); len(summaries) != 1 {
		t.Errorf("got %d summaries at the reader's own eight o'clock", len(summaries))
	}
}

func TestChangingTimezoneMovesTheNextSummary(t *testing.T) {
	h := connectedHarness(t, moment(2026, 9, 24, 7, 30))
	calendar := h.calendar("events-1000001")
	calendar.Put("d24", timedEvent("d24", "Standup", moment(2026, 9, 24, 10, 0), moment(2026, 9, 24, 10, 30)))
	calendar.Put("d25", timedEvent("d25", "Standup", moment(2026, 9, 25, 10, 0), moment(2026, 9, 25, 10, 30)))
	h.plugin.RunPoll(moment(2026, 9, 24, 7, 30))
	h.plugin.RunDelivery(moment(2026, 9, 24, 8, 0)) // Moscow's eight
	h.clearPosts()

	h.api.setTimezone("Europe/Berlin")
	h.plugin.RunPoll(moment(2026, 9, 25, 7, 30))

	h.plugin.RunDelivery(moment(2026, 9, 25, 8, 0))
	if summaries := h.summaries(); len(summaries) != 0 {
		t.Fatalf("the summary still arrived at the old local time:\n%s", allText(summaries))
	}
	h.plugin.RunDelivery(moment(2026, 9, 25, 9, 0))
	if summaries := h.summaries(); len(summaries) != 1 {
		t.Errorf("got %d summaries at the new local time", len(summaries))
	}
}

func TestTheSummaryCanBeTurnedOffAndOnWithoutTouchingReminders(t *testing.T) {
	earlier := moment(2026, 9, 24, 7, 30)
	h := connectedHarness(t, earlier)
	calendar := h.calendar("events-1000001")
	calendar.Put("a", timedEvent("a", "Standup", moment(2026, 9, 24, 10, 0), moment(2026, 9, 24, 10, 30)))
	calendar.Put("d25", timedEvent("d25", "Standup", moment(2026, 9, 25, 10, 0), moment(2026, 9, 25, 10, 30)))

	h.command("/ya360 summary off", earlier)
	h.clearPosts()
	h.plugin.RunPoll(earlier)
	h.plugin.RunDelivery(moment(2026, 9, 24, 8, 0))
	h.plugin.RunDelivery(moment(2026, 9, 24, 9, 50))

	if summaries := h.summaries(); len(summaries) != 0 {
		t.Errorf("the summary was turned off but %d arrived:\n%s", len(summaries), allText(summaries))
	}
	if reminders := h.reminders(); len(reminders) != 1 {
		t.Errorf("turning the summary off also stopped reminders: got %d", len(reminders))
	}

	h.command("/ya360 summary on", moment(2026, 9, 24, 20, 0))
	h.clearPosts()
	h.plugin.RunPoll(moment(2026, 9, 25, 7, 0))
	h.plugin.RunDelivery(moment(2026, 9, 25, 8, 0))

	if summaries := h.summaries(); len(summaries) != 1 {
		t.Errorf("the summary did not come back on: got %d", len(summaries))
	}
}

func TestRemindersCanBeTurnedOffAndOnWithoutTouchingTheSummary(t *testing.T) {
	earlier := moment(2026, 9, 24, 7, 30)
	h := connectedHarness(t, earlier)
	calendar := h.calendar("events-1000001")
	calendar.Put("a", timedEvent("a", "Standup", moment(2026, 9, 24, 10, 0), moment(2026, 9, 24, 10, 30)))

	h.command("/ya360 reminders off", earlier)
	h.clearPosts()
	h.plugin.RunPoll(earlier)
	h.plugin.RunDelivery(moment(2026, 9, 24, 8, 0))
	h.plugin.RunDelivery(moment(2026, 9, 24, 9, 50))

	if reminders := h.reminders(); len(reminders) != 0 {
		t.Errorf("reminders were turned off but %d arrived", len(reminders))
	}
	if summaries := h.summaries(); len(summaries) != 1 {
		t.Errorf("turning reminders off also stopped the summary: got %d", len(summaries))
	}

	h.command("/ya360 reminders on", moment(2026, 9, 24, 20, 0))
	h.clearPosts()
	h.plugin.RunPoll(moment(2026, 9, 25, 8, 0))
	calendar.Put("b", timedEvent("b", "Standup", moment(2026, 9, 25, 10, 0), moment(2026, 9, 25, 10, 30)))
	h.plugin.RunPoll(moment(2026, 9, 25, 9, 0))
	h.plugin.RunDelivery(moment(2026, 9, 25, 9, 50))

	if reminders := h.reminders(); len(reminders) != 1 {
		t.Errorf("reminders did not come back on: got %d", len(reminders))
	}
}

func TestSettingsShowsWhatThePluginThinksYouWant(t *testing.T) {
	now := moment(2026, 9, 24, 9, 0)
	h := connectedHarness(t, now)
	h.calendar("events-1000001")
	h.command("/ya360 summary 07:15", now)
	h.command("/ya360 reminders off", now)

	shown := h.command("/ya360 settings", now).Text

	for _, want := range []string{"sam@yandex.ru", "07:15", "Europe/Moscow", "10 minutes"} {
		if !strings.Contains(shown, want) {
			t.Errorf("settings does not show %q:\n%s", want, shown)
		}
	}
	if !strings.Contains(shown, "| Reminders | off") {
		t.Errorf("settings does not show reminders as off:\n%s", shown)
	}
}

func TestSettingsShowsWhenTheCalendarWasLastRead(t *testing.T) {
	now := moment(2026, 9, 24, 9, 0)
	h := connectedHarness(t, now)
	h.calendar("events-1000001")

	before := h.command("/ya360 settings", now).Text
	if !strings.Contains(before, "not yet") {
		t.Errorf("before any read, settings should say so:\n%s", before)
	}

	h.plugin.RunPoll(now)
	after := h.command("/ya360 settings", now).Text
	if !strings.Contains(after, "24 Sep, 09:00") {
		t.Errorf("settings does not show when the calendar was last read:\n%s", after)
	}
}

func TestSettingsSurviveDeactivationAndReactivation(t *testing.T) {
	now := moment(2026, 9, 24, 9, 0)
	h := connectedHarness(t, now)
	h.command("/ya360 summary 06:45", now)

	if err := h.plugin.OnDeactivate(); err != nil {
		t.Fatalf("OnDeactivate: %v", err)
	}
	if err := h.plugin.OnActivate(); err != nil {
		t.Fatalf("OnActivate: %v", err)
	}

	settings, err := h.plugin.store.Settings(testUserID)
	if err != nil {
		t.Fatalf("Settings: %v", err)
	}
	if settings.SummaryTimeText() != "06:45" {
		t.Errorf("the chosen time did not survive: %q", settings.SummaryTimeText())
	}
}

func TestTheSummaryIsADirectMessage(t *testing.T) {
	earlier := moment(2026, 9, 24, 7, 30)
	h := connectedHarness(t, earlier)
	calendar := h.calendar("events-1000001")
	calendar.Put("d24", timedEvent("d24", "Standup", moment(2026, 9, 24, 10, 0), moment(2026, 9, 24, 10, 30)))
	h.plugin.RunPoll(earlier)

	h.plugin.RunDelivery(moment(2026, 9, 24, 8, 0))

	summaries := h.summaries()
	if len(summaries) != 1 {
		t.Fatalf("got %d summaries", len(summaries))
	}
	if !strings.HasPrefix(summaries[0].ChannelId, "dm_") || !strings.Contains(summaries[0].ChannelId, testUserID) {
		t.Errorf("the summary was not a direct message to the person: %q", summaries[0].ChannelId)
	}
}

func TestTheSummaryCarriesNoEventDescriptions(t *testing.T) {
	earlier := moment(2026, 9, 24, 7, 30)
	h := connectedHarness(t, earlier)
	calendar := h.calendar("events-1000001")
	calendar.Put("private", timedEvent("private", "One to one",
		moment(2026, 9, 24, 10, 0), moment(2026, 9, 24, 11, 0),
		"DESCRIPTION:Salary discussion"))
	h.plugin.RunPoll(earlier)

	h.plugin.RunDelivery(moment(2026, 9, 24, 8, 0))

	if shown := allText(h.summaries()); strings.Contains(shown, "Salary") {
		t.Errorf("a description reached the summary:\n%s", shown)
	}
}

func TestTodayOnDemandMatchesWhatTheSummaryWouldSay(t *testing.T) {
	// Somebody who does not want to wait until tomorrow morning should not
	// have to learn a second format.
	now := moment(2026, 9, 24, 9, 0)
	h := connectedHarness(t, now)
	calendar := h.calendar("events-1000001")
	calendar.Put("a", timedEvent("a", "Standup", moment(2026, 9, 24, 10, 0), moment(2026, 9, 24, 10, 30)))

	onDemand := h.todayText(now)
	h.plugin.RunPoll(now)
	h.plugin.RunDelivery(moment(2026, 9, 24, 9, 30))

	summaries := h.summaries()
	if len(summaries) != 1 {
		t.Fatalf("got %d summaries", len(summaries))
	}
	if strings.TrimSpace(onDemand) != strings.TrimSpace(summaries[0].Message) {
		t.Errorf("on demand and the daily summary disagree:\n%s\n---\n%s", onDemand, summaries[0].Message)
	}
}

func TestTheDailySummaryWaitsUntilItsTimeEvenWhenLate(t *testing.T) {
	// The plugin was down all morning. The person still gets their day, once,
	// when it comes back, rather than never. Both jobs start together on the
	// way back, and the summary must not go out from the morning's stale
	// read, nor give up, before the fresh read lands.
	earlier := moment(2026, 9, 24, 7, 0)
	h := connectedHarness(t, earlier)
	calendar := h.calendar("events-1000001")
	h.plugin.RunPoll(earlier)
	calendar.Put("a", timedEvent("a", "Afternoon review", moment(2026, 9, 24, 15, 0), moment(2026, 9, 24, 16, 0)))

	back := moment(2026, 9, 24, 11, 30)
	h.plugin.RunDelivery(back)
	if summaries := h.summaries(); len(summaries) != 0 {
		t.Fatalf("a summary went out before the calendar was read again:\n%s", allText(summaries))
	}

	h.plugin.RunPoll(back)
	h.plugin.RunDelivery(back.Add(time.Minute))

	summaries := h.summaries()
	if len(summaries) != 1 {
		t.Fatalf("got %d summaries after a late start, want one", len(summaries))
	}
	if !strings.Contains(summaries[0].Message, "Afternoon review") {
		t.Errorf("the late summary does not list the day:\n%s", summaries[0].Message)
	}
}

func TestDefaultsApplyToSomebodyWhoNeverTouchedTheirSettings(t *testing.T) {
	var settings Settings

	if !settings.RemindersEnabled() || !settings.DailySummaryEnabled() {
		t.Error("a person who has changed nothing should get both message types")
	}
	if settings.SummaryTimeText() != "08:00" {
		t.Errorf("the default delivery time is %q, want 08:00", settings.SummaryTimeText())
	}
	if hour, minute := settings.SummaryTime(); hour != 8 || minute != 0 {
		t.Errorf("the default delivery time parsed to %02d:%02d", hour, minute)
	}
}

func TestADeclinedEventIsLeftOutOfTheDailySummary(t *testing.T) {
	now := moment(2026, 9, 24, 7, 0)
	h := connectedHarness(t, now)
	calendar := h.calendar("events-1000001")
	calendar.PutDeclined("declined", timedEvent("declined", "Meeting I said no to",
		moment(2026, 9, 24, 11, 0), moment(2026, 9, 24, 12, 0)))
	calendar.Put("kept", timedEvent("kept", "Planning", moment(2026, 9, 24, 14, 0), moment(2026, 9, 24, 15, 0)))

	shown := h.todayText(now)

	if strings.Contains(shown, "Meeting I said no to") {
		t.Errorf("a declined Event was listed:\n%s", shown)
	}
	if !strings.Contains(shown, "Planning") {
		t.Errorf("the rest of the day was not listed:\n%s", shown)
	}
}

func TestNoSummaryIsSentBeforeTheCalendarHasBeenRead(t *testing.T) {
	// Somebody connects after their summary time. Delivery and the poll are
	// separate jobs, and delivery can run first.
	now := moment(2026, 9, 24, 10, 0)
	h := connectedHarness(t, now)
	calendar := h.calendar("events-1000001")
	calendar.Put("a", timedEvent("a", "Review", moment(2026, 9, 24, 15, 0), moment(2026, 9, 24, 16, 0)))

	h.plugin.RunDelivery(now)
	if summaries := h.summaries(); len(summaries) != 0 {
		t.Fatalf("a summary was sent before the calendar was ever read:\n%s", allText(summaries))
	}

	h.plugin.RunPoll(now)
	h.plugin.RunDelivery(now.Add(time.Minute))

	summaries := h.summaries()
	if len(summaries) != 1 {
		t.Fatalf("got %d summaries once the calendar was read, want one", len(summaries))
	}
	if !strings.Contains(summaries[0].Message, "Review") {
		t.Errorf("the summary left out the day's event:\n%s", summaries[0].Message)
	}
}

func TestAnUnreadableCalendarIsNotReportedAsAClearDay(t *testing.T) {
	now := moment(2026, 9, 24, 7, 0)
	h := connectedHarness(t, now)
	calendar := h.calendar("events-1000001")
	calendar.Put("a", timedEvent("a", "Review", moment(2026, 9, 24, 15, 0), moment(2026, 9, 24, 16, 0)))
	h.provider.Fail(http.StatusServiceUnavailable, 0)

	h.plugin.RunPoll(now)
	h.plugin.RunDelivery(moment(2026, 9, 24, 8, 0))
	if summaries := h.summaries(); len(summaries) != 0 {
		t.Fatalf("a summary went out at its time although the calendar could not be read:\n%s", allText(summaries))
	}

	// An hour past the summary time, with reads failing all along, the person
	// is told rather than left wondering.
	h.plugin.RunDelivery(moment(2026, 9, 24, 9, 0))
	summaries := h.summaries()
	if len(summaries) != 1 {
		t.Fatalf("got %d messages an hour after the summary time, want one notice", len(summaries))
	}
	shown := strings.ToLower(summaries[0].Message)
	if strings.Contains(shown, "clear") || !strings.Contains(shown, "could not read") {
		t.Errorf("the notice does not say the calendar could not be read:\n%s", summaries[0].Message)
	}

	h.plugin.RunDelivery(moment(2026, 9, 24, 9, 30))
	if summaries := h.summaries(); len(summaries) != 1 {
		t.Errorf("the notice was sent %d times, want once", len(summaries))
	}
}

func TestAStaleReadIsNotUsedForTheSummary(t *testing.T) {
	// The last good read was at five. Reads have failed since, and Events
	// added after five would be missing from a summary built on it.
	early := moment(2026, 9, 24, 5, 0)
	h := connectedHarness(t, early)
	calendar := h.calendar("events-1000001")
	h.plugin.RunPoll(early)
	calendar.Put("a", timedEvent("a", "Review", moment(2026, 9, 24, 15, 0), moment(2026, 9, 24, 16, 0)))
	h.provider.Fail(http.StatusServiceUnavailable, 0)
	h.pollAgain(early)

	h.plugin.RunDelivery(moment(2026, 9, 24, 8, 0))
	for _, summary := range h.summaries() {
		if strings.Contains(strings.ToLower(summary.Message), "clear") {
			t.Errorf("a three-hour-old read was passed off as today's summary:\n%s", summary.Message)
		}
	}
}

func TestOneFailedReadAfterConnectingDoesNotGiveUpOnTheSummary(t *testing.T) {
	// Connected well after the summary time, and the first read happened to
	// fail. The next one works, and the person gets their day.
	now := moment(2026, 9, 24, 10, 0)
	h := connectedHarness(t, now)
	calendar := h.calendar("events-1000001")
	calendar.Put("a", timedEvent("a", "Review", moment(2026, 9, 24, 15, 0), moment(2026, 9, 24, 16, 0)))
	h.provider.Fail(http.StatusServiceUnavailable, 1)

	h.plugin.RunPoll(now)
	h.plugin.RunDelivery(now.Add(time.Minute))
	if summaries := h.summaries(); len(summaries) != 0 {
		t.Fatalf("one failed read was enough to give up:\n%s", allText(summaries))
	}

	next := h.pollAgain(now)
	h.plugin.RunDelivery(next.Add(time.Minute))
	summaries := h.summaries()
	if len(summaries) != 1 || !strings.Contains(summaries[0].Message, "Review") {
		t.Errorf("the summary did not follow the successful read:\n%s", allText(summaries))
	}
}
