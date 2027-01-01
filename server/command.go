package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

const commandTrigger = "ya360"

// legacyTrigger is the command's old name, kept working for one release so
// that people with the habit, and bot messages already sent that name it, are
// not left at a dead end. Remove it in the release after the rename.
const legacyTrigger = "yacal"

const legacyNotice = "`/" + legacyTrigger + "` is now `/" + commandTrigger + "`, and the old name will stop working in a future release."

// legacyCommandDefinition registers the old name without autocomplete, so it
// answers but is not advertised.
func legacyCommandDefinition() *model.Command {
	return &model.Command{
		Trigger:     legacyTrigger,
		DisplayName: "Yandex Calendar (old name)",
		Description: "The old name of /" + commandTrigger + ".",
	}
}

// commandDefinition registers the command and the autocomplete data that lets
// somebody discover the subcommands without memorising them.
func commandDefinition() *model.Command {
	summaryTimes := []model.AutocompleteListItem{
		{Item: "07:00"}, {Item: "08:00"}, {Item: "09:00"},
	}
	onOff := []model.AutocompleteListItem{
		{Item: "on", HelpText: "Start sending these again"},
		{Item: "off", HelpText: "Stop sending these"},
	}

	root := model.NewAutocompleteData(commandTrigger, "[command]", "Your Yandex Calendar, in Mattermost")

	root.AddCommand(model.NewAutocompleteData("connect", "", "Connect your Yandex Calendar"))
	root.AddCommand(model.NewAutocompleteData("disconnect", "", "Disconnect it and stop all messages"))
	root.AddCommand(model.NewAutocompleteData("today", "", "List today's events"))
	root.AddCommand(model.NewAutocompleteData("settings", "", "Show your current choices"))

	leadTimes := []model.AutocompleteListItem{
		{Item: "0", HelpText: "In the last minute before it starts"},
		{Item: "1"}, {Item: "5"}, {Item: "10"}, {Item: "15"}, {Item: "30"},
		{Item: "default", HelpText: "Follow the server's default"},
	}
	reminders := model.NewAutocompleteData("reminders", "[on|off|minutes|default]",
		"Turn reminders on or off, or choose how many minutes before each event they arrive")
	reminders.AddStaticListArgument("on, off, minutes from 0 to 60, or default", true,
		append(append([]model.AutocompleteListItem{}, onOff...), leadTimes...))
	root.AddCommand(reminders)

	summary := model.NewAutocompleteData("summary", "[on|off|HH:MM]", "Turn the daily summary on or off, or choose when it arrives")
	summary.AddStaticListArgument("on, off, or a time of day", true,
		append(append([]model.AutocompleteListItem{}, onOff...), summaryTimes...))
	root.AddCommand(summary)

	root.AddCommand(model.NewAutocompleteData("help", "", "List what this plugin can do"))

	return &model.Command{
		Trigger:              commandTrigger,
		AutoComplete:         true,
		AutoCompleteDesc:     "Your Yandex Calendar, in Mattermost",
		AutoCompleteHint:     "[connect|today|settings|help]",
		AutocompleteData:     root,
		AutocompleteIconData: "",
		DisplayName:          "Yandex Calendar",
		Description:          "Reminders and a daily summary from your Yandex Calendar. Read-only.",
	}
}

// ExecuteCommand is the hook Mattermost calls. It does nothing but supply the
// clock: everything below takes the current time as a value, so that a test
// can run the same code at any moment it likes.
func (p *Plugin) ExecuteCommand(_ *plugin.Context, args *model.CommandArgs) (*model.CommandResponse, *model.AppError) {
	response := p.executeCommand(context.Background(), args, time.Now())
	return response, nil
}

func (p *Plugin) executeCommand(ctx context.Context, args *model.CommandArgs, now time.Time) *model.CommandResponse {
	response := p.runCommand(ctx, args, now)
	if !isLegacyCommand(args.Command) {
		return response
	}
	if response.Text == "" {
		response.ResponseType = model.CommandResponseTypeEphemeral
		response.Text = legacyNotice
	} else {
		response.Text = legacyNotice + "\n\n" + response.Text
	}
	return response
}

func isLegacyCommand(command string) bool {
	fields := strings.Fields(command)
	return len(fields) > 0 && strings.EqualFold(fields[0], "/"+legacyTrigger)
}

func (p *Plugin) runCommand(ctx context.Context, args *model.CommandArgs, now time.Time) *model.CommandResponse {
	fields := strings.Fields(args.Command)
	var subcommand string
	if len(fields) > 1 {
		subcommand = strings.ToLower(fields[1])
	}
	rest := fields[min(len(fields), 2):]

	// Until an administrator has supplied the Yandex application's
	// credentials the plugin can do nothing, and says so rather than failing
	// in some way the person has to interpret.
	if !p.getConfiguration().IsConfigured() && subcommand != "help" {
		return ephemeral(fmt.Sprintf(
			"%s. An administrator needs to supply %s in the System Console, under Plugins → Yandex Calendar.",
			capitalise(errNotConfigured.Error()), englishList(p.getConfiguration().Missing())))
	}

	switch subcommand {
	case "", "help":
		return ephemeral(p.helpText())
	case "connect":
		return p.commandConnect(args)
	case "disconnect":
		return p.commandDisconnect(args)
	case "today":
		return p.commandToday(ctx, args, now)
	case "settings":
		return p.commandSettings(args)
	case "reminders":
		return p.commandReminders(args, rest)
	case "summary":
		return p.commandSummary(args, rest)
	case "stats":
		if p.client.User.HasPermissionTo(args.UserId, model.PermissionManageSystem) {
			return p.commandStats(now)
		}
		return p.unknownCommand(subcommand)
	default:
		return p.unknownCommand(subcommand)
	}
}

func (p *Plugin) unknownCommand(subcommand string) *model.CommandResponse {
	return ephemeral(fmt.Sprintf("I do not know `%s`.\n\n%s", sanitise(subcommand), p.helpText()))
}

// commandStats answers `stats`, which only a system administrator can run:
// how many people use the plugin and how, as counts worked out from what is
// already stored. It names nobody.
func (p *Plugin) commandStats(now time.Time) *model.CommandResponse {
	userIDs, err := p.store.ConnectedUserIDs()
	if err != nil {
		p.client.Log.Error("Could not read the connected users", "error", err.Error())
		return ephemeral("Something went wrong reading who is connected. Please try again in a moment.")
	}

	var inactive, reminders, ownLead, summary, readRecently, failing, unreadable int
	for _, userID := range userIDs {
		connection, err := p.store.Connection(userID)
		if err != nil {
			p.client.Log.Warn("Could not read a connection for stats", "user_id", userID, "error", err.Error())
			unreadable++
			continue
		}
		settings, err := p.store.Settings(userID)
		if err != nil {
			p.client.Log.Warn("Could not read settings for stats", "user_id", userID, "error", err.Error())
			unreadable++
			continue
		}
		state, err := p.store.SyncState(userID)
		if err != nil {
			p.client.Log.Warn("Could not read the sync state for stats", "user_id", userID, "error", err.Error())
			unreadable++
			continue
		}

		if !connection.Active {
			inactive++
		}
		if settings.RemindersEnabled() {
			reminders++
		}
		if settings.LeadMinutes != nil {
			ownLead++
		}
		if settings.DailySummaryEnabled() {
			summary++
		}
		if !state.LastSuccessAt.IsZero() && now.Sub(state.LastSuccessAt) <= 24*time.Hour {
			readRecently++
		}
		if !state.FailingSince.IsZero() {
			failing++
		}
	}

	var b strings.Builder
	b.WriteString("### Yandex Calendar usage\n")
	b.WriteString(fmt.Sprintf("| Connected users | %d |\n|---|---|\n", len(userIDs)))
	b.WriteString(fmt.Sprintf("| …of whom need to reconnect | %d |\n", inactive))
	b.WriteString(fmt.Sprintf("| Reminders on | %d |\n", reminders))
	b.WriteString(fmt.Sprintf("| …with their own lead time | %d |\n", ownLead))
	b.WriteString(fmt.Sprintf("| Daily summary on | %d |\n", summary))
	b.WriteString(fmt.Sprintf("| Calendar read in the last 24 hours | %d |\n", readRecently))
	b.WriteString(fmt.Sprintf("| Calendar failing to read | %d |\n", failing))
	if unreadable > 0 {
		b.WriteString(fmt.Sprintf("\nI could not read the details of %d connected users, so they are counted only as connected. The plugin's log says why.\n", unreadable))
	}
	return ephemeral(b.String())
}

func (p *Plugin) helpText() string {
	var b strings.Builder
	b.WriteString("### Yandex Calendar\n")
	b.WriteString("I send you a reminder shortly before each of your events, and a summary of your day each morning.\n")
	b.WriteString("I only ever read your calendar: I never create, change or delete anything in it.\n\n")
	b.WriteString("| Command | What it does |\n|---|---|\n")
	b.WriteString("| `/ya360 connect` | Connect your Yandex Calendar |\n")
	b.WriteString("| `/ya360 disconnect` | Disconnect it and stop all messages |\n")
	b.WriteString("| `/ya360 today` | List today's events |\n")
	b.WriteString("| `/ya360 settings` | Show your current choices |\n")
	b.WriteString("| `/ya360 reminders on\\|off` | Turn reminders before each event on or off |\n")
	b.WriteString("| `/ya360 reminders <minutes>` | Choose how many minutes before each event reminders arrive, from 0 to 60 |\n")
	b.WriteString("| `/ya360 reminders default` | Follow the server's default again |\n")
	b.WriteString("| `/ya360 summary on\\|off` | Turn the daily summary on or off |\n")
	b.WriteString("| `/ya360 summary HH:MM` | Choose when the daily summary arrives |\n")
	b.WriteString("| `/ya360 help` | Show this |\n")

	if !p.getConfiguration().IsConfigured() {
		b.WriteString(fmt.Sprintf("\nI am not set up yet: an administrator needs to supply %s in the System Console.",
			englishList(p.getConfiguration().Missing())))
	}
	return b.String()
}

func (p *Plugin) commandConnect(args *model.CommandArgs) *model.CommandResponse {
	// A working Connection is not quietly replaced by a second flow. A
	// retired one is exactly what this command is for: every message about a
	// broken Connection tells the person to run it.
	if connection, err := p.store.Connection(args.UserId); err == nil && connection.Active {
		return ephemeral(fmt.Sprintf(
			"Your Yandex Calendar is already connected as **%s**. Run `/ya360 disconnect` first if you want to connect a different account.",
			sanitise(connection.YandexLogin)))
	} else if err != nil && !isNotConnected(err) {
		p.client.Log.Warn("Could not read a Connection before connecting", "error", err.Error())
	}

	link, err := p.connectLink(args.UserId)
	if err != nil {
		p.client.Log.Error("Could not start a consent flow", "error", err.Error())
		return ephemeral("Something went wrong starting the connection. Please try again in a moment.")
	}

	return ephemeral(fmt.Sprintf(
		"[Connect your Yandex Calendar](%s)\n\n"+
			"Yandex will ask you to approve read-only access to your calendar's events. "+
			"This plugin never changes anything in your calendar. "+
			"If the window does not open, copy the link above into your browser.", link))
}

func (p *Plugin) commandDisconnect(args *model.CommandArgs) *model.CommandResponse {
	if _, err := p.store.Connection(args.UserId); err != nil {
		if isNotConnected(err) {
			return ephemeral(notConnectedMessage)
		}
		// The stored Connection is unreadable — for instance because the
		// encryption key was regenerated. Disconnecting must still work.
		p.client.Log.Warn("Unreadable Connection during disconnect", "error", err.Error())
	}

	if err := p.store.DeleteConnection(args.UserId); err != nil {
		p.client.Log.Error("Could not delete a Connection", "error", err.Error())
		return ephemeral("Something went wrong disconnecting. Please try again in a moment.")
	}
	// Settings are kept. They are choices about Mattermost, not about the
	// Yandex account, and the usual reason to disconnect is to reconnect with
	// a different account.

	return ephemeral("Your Yandex Calendar is disconnected. I have forgotten your tokens and will send you nothing further.")
}

func (p *Plugin) commandToday(ctx context.Context, args *model.CommandArgs, now time.Time) *model.CommandResponse {
	connection, err := p.store.Connection(args.UserId)
	if err != nil {
		return ephemeral(p.connectionProblemMessage(err))
	}
	if !connection.Active {
		return ephemeral(reconnectMessage)
	}

	loc := p.userLocation(args.UserId)
	from, to := dayBounds(now, loc)

	occurrences, err := p.readCalendars(ctx, connection, from, to, now)
	if err != nil {
		p.recordFailure(connection, err)
		p.client.Log.Warn("Could not read a calendar for /ya360 today",
			"user_id", args.UserId, "error", err.Error())
		return ephemeral(p.readFailureMessage(err))
	}
	p.recordSuccess(connection)
	p.noteCalendarRead(args.UserId, now)

	post := todayPost(now, occurrences, loc)
	post.ChannelId = args.ChannelId
	p.client.Post.SendEphemeralPost(args.UserId, post)
	return &model.CommandResponse{}
}

func (p *Plugin) commandSettings(args *model.CommandArgs) *model.CommandResponse {
	connection, err := p.store.Connection(args.UserId)
	if err != nil {
		return ephemeral(p.connectionProblemMessage(err))
	}

	settings, err := p.store.Settings(args.UserId)
	if err != nil {
		p.client.Log.Error("Could not read settings", "error", err.Error())
		return ephemeral("Something went wrong reading your settings. Please try again in a moment.")
	}

	loc := p.userLocation(args.UserId)
	lead, chosen := p.getConfiguration().LeadTime(settings)

	var b strings.Builder
	b.WriteString("### Your Yandex Calendar settings\n")
	b.WriteString(fmt.Sprintf("| Connected account | %s |\n|---|---|\n", sanitise(connection.YandexLogin)))
	b.WriteString(fmt.Sprintf("| Reminders | %s, %s (%s) |\n",
		onOffText(settings.RemindersEnabled()), leadText(lead), leadSource(chosen)))
	b.WriteString(fmt.Sprintf("| Daily summary | %s, at %s |\n", onOffText(settings.DailySummaryEnabled()), settings.SummaryTimeText()))
	b.WriteString(fmt.Sprintf("| Your timezone | %s |\n", loc.String()))
	b.WriteString(fmt.Sprintf("| Calendar last read | %s |\n", p.lastReadText(args.UserId, loc)))

	if !connection.Active {
		b.WriteString("\n" + reconnectMessage)
	}
	return ephemeral(b.String())
}

func (p *Plugin) lastReadText(userID string, loc *time.Location) string {
	state, err := p.store.SyncState(userID)
	if err != nil || state.LastSuccessAt.IsZero() {
		return "not yet"
	}
	return state.LastSuccessAt.In(loc).Format("Mon 2 Jan, 15:04")
}

func leadSource(chosen bool) string {
	if chosen {
		return "your choice"
	}
	return "server default"
}

func (p *Plugin) commandReminders(args *model.CommandArgs, rest []string) *model.CommandResponse {
	return p.updateSettings(args, func(settings *Settings) (string, error) {
		if len(rest) == 0 {
			return "", errors.New(capitalise(leadTimeUsage))
		}
		value := strings.ToLower(rest[0])

		if on, err := parseOnOff(rest); err == nil {
			settings.RemindersDisabled = !on
			return fmt.Sprintf("Reminders are now **%s**. Your daily summary is unchanged.", onOffText(on)), nil
		}

		if value == "default" {
			settings.LeadMinutes = nil
			lead, _ := p.getConfiguration().LeadTime(*settings)
			return fmt.Sprintf("Reminders will follow the server default: **%s**.", leadText(lead)), nil
		}

		minutes, err := strconv.Atoi(value)
		if err != nil || minutes < 0 || minutes > maxLeadMinutes {
			return "", fmt.Errorf("`%s` is not accepted. %s", sanitise(value), capitalise(leadTimeUsage))
		}
		settings.LeadMinutes = &minutes
		settings.RemindersDisabled = false
		lead, _ := p.getConfiguration().LeadTime(*settings)
		return fmt.Sprintf("Reminders are **on**, and will arrive **%s**.", leadText(lead)), nil
	})
}

// leadTimeUsage says everything `/ya360 reminders` accepts.
var leadTimeUsage = fmt.Sprintf(
	"say `on`, `off`, `default`, or a whole number of minutes from 0 to %d, such as `/ya360 reminders 5`", maxLeadMinutes)

func (p *Plugin) commandSummary(args *model.CommandArgs, rest []string) *model.CommandResponse {
	return p.updateSettings(args, func(settings *Settings) (string, error) {
		if len(rest) == 0 {
			return "", fmt.Errorf("say `/ya360 summary on`, `/ya360 summary off`, or a time such as `/ya360 summary 08:00`")
		}
		value := strings.ToLower(rest[0])

		if on, err := parseOnOff(rest); err == nil {
			settings.DailySummaryDisabled = !on
			return fmt.Sprintf("Your daily summary is now **%s**. Reminders are unchanged.", onOffText(on)), nil
		}

		if _, _, err := parseClockTime(value); err != nil {
			return "", fmt.Errorf("`%s` is not `on`, `off`, or a time of day such as `08:00`", sanitise(value))
		}
		settings.DailySummaryTime = value
		settings.DailySummaryDisabled = false
		return fmt.Sprintf("Your daily summary will arrive at **%s** in your own timezone.", value), nil
	})
}

func (p *Plugin) updateSettings(args *model.CommandArgs, change func(*Settings) (string, error)) *model.CommandResponse {
	if _, err := p.store.Connection(args.UserId); err != nil {
		return ephemeral(p.connectionProblemMessage(err))
	}

	settings, err := p.store.Settings(args.UserId)
	if err != nil {
		p.client.Log.Error("Could not read settings", "error", err.Error())
		return ephemeral("Something went wrong reading your settings. Please try again in a moment.")
	}

	message, err := change(&settings)
	if err != nil {
		return ephemeral(err.Error())
	}
	if err := p.store.SaveSettings(args.UserId, settings); err != nil {
		p.client.Log.Error("Could not save settings", "error", err.Error())
		return ephemeral("Something went wrong saving your settings. Please try again in a moment.")
	}
	return ephemeral(message)
}

func parseOnOff(rest []string) (bool, error) {
	if len(rest) == 0 {
		return false, fmt.Errorf("say `on` or `off`")
	}
	switch strings.ToLower(rest[0]) {
	case "on", "enable", "enabled", "yes":
		return true, nil
	case "off", "disable", "disabled", "no":
		return false, nil
	default:
		return false, fmt.Errorf("`%s` is not `on` or `off`", sanitise(rest[0]))
	}
}

func onOffText(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func ephemeral(message string) *model.CommandResponse {
	return &model.CommandResponse{
		ResponseType: model.CommandResponseTypeEphemeral,
		Text:         message,
	}
}

// dayBounds is the person's own day, in their own timezone.
func dayBounds(now time.Time, loc *time.Location) (time.Time, time.Time) {
	local := now.In(loc)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	return start, start.AddDate(0, 0, 1)
}

func capitalise(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// englishList joins items the way a sentence does, because this text is read
// by an administrator deciding what to go and do.
func englishList(items []string) string {
	switch len(items) {
	case 0:
		return "nothing"
	case 1:
		return items[0]
	case 2:
		return items[0] + " and " + items[1]
	default:
		return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
	}
}
