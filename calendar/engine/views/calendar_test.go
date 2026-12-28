// Copyright (c) 2019-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package views

import (
	"testing"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost-plugin-mscalendar/calendar/remote"
)

func TestEscapeMarkdown(t *testing.T) {
	for _, tc := range []struct {
		description string
		input       string
		expected    string
	}{
		// Common punctuation stays readable in push notifications.
		{"plain", "normal string", "normal string"},
		{"hyphen and slash", "Crimson One Pre-Standup / Software/Tool Request", "Crimson One Pre-Standup / Software/Tool Request"},
		{"punctuation", "Q&A: Sync (weekly)! #42 + more, 50% off?", "Q&A: Sync (weekly)! #42 + more, 50% off?"},
		{"snake case", "Federal_Standup", "Federal_Standup"},
		{"sentence period", "Done. Next up", "Done. Next up"},
		{"balanced brackets", "[EXTERNAL] Weekly sync", "[EXTERNAL] Weekly sync"},

		// Markdown syntax is neutralised.
		{"bold", "**bold text**", `\*\*bold text\*\*`},
		{"emphasis underscores", "_em_ and __strong__", `\_em\_ and \_\_strong\_\_`},
		{"link", "[square](round)", `\[square\](round)`},
		{"image", "![alt](src)", `!\[alt\](src)`},
		{"reference link", "[a][b]", `\[a\]\[b\]`},
		{"unbalanced bracket", "a ] b", `a \] b`},
		{"nested brackets", "[[x]]", `\[\[x\]\]`},
		{"code", "`test`", "\\`test\\`"},
		{"angle brackets are not escapable", "a <test> b <3", "a <test> b <3"},
		{"blockquote", "> quoted", `\> quoted`},
		{"backslash before punctuation", `a\*b and \ c`, `a\\\*b and \\ c`},
		{"backslash before a letter", `C:\Users\me`, `C:\Users\me`},
		{"equals is not escapable", "= x", "= x"},
		{"strike through", "~~strike~~", "\\~\\~\u200Bstrike\\~\\~"},
		{"channel link", "~town-square sync", "\\~\u200Btown-square sync"},
		{"table pipe", "a | b", `a \| b`},
		{"heading", "# Title", `\# Title`},
		{"list item", "- item", `\- item`},
		{"plus list item", "+ item", `\+ item`},
		{"ordered list", "1. First", `1\. First`},
		{"ordered list paren", "12) First", `12\) First`},
		{"not a list", "Version 1.0 and 2) things", "Version 1.0 and 2) things"},
		{"emoticon-like text untouched", "Sync :/ ok", "Sync :/ ok"},

		// URLs are left intact so they stay usable, and never gain an escape
		// that Mattermost could turn into an emoticon (e.g. "https\://").
		{"www URL", "www.example.com", "www.example.com"},
		{"scheme URL", "https://meet.google.com/urj-syrq-ehn", "https://meet.google.com/urj-syrq-ehn"},
		{"URL with markdown characters", "https://contoso.sharepoint.com/_layouts/15/x~y*z.aspx", "https://contoso.sharepoint.com/_layouts/15/x~y*z.aspx"},
		{"URL in text", "Join *now* at https://zoom.us/j/1?pwd=a_b", `Join \*now\* at https://zoom.us/j/1?pwd=a_b`},
		{"pipe in URL", "https://x.test/a|b", `https://x.test/a\|b`},
		{"hidden link still escaped", "[click](https://evil.test)", `\[click\](https://evil.test)`},
	} {
		t.Run(tc.description, func(t *testing.T) {
			require.Equal(t, tc.expected, EscapeMarkdown(tc.input))
		})
	}
}

func TestRenderCalendarView(t *testing.T) {
	start := time.Date(2026, 10, 11, 14, 30, 0, 0, time.UTC)
	end := time.Date(2026, 10, 11, 16, 0, 0, 0, time.UTC)
	events := []*remote.Event{
		{
			ID:      "event-1",
			Subject: "Sprint Planning",
			Start:   remote.NewDateTime(start, "UTC"),
			End:     remote.NewDateTime(end, "UTC"),
		},
	}

	t.Run("empty events", func(t *testing.T) {
		res, err := RenderCalendarView(nil, "UTC")
		require.NoError(t, err)
		require.Equal(t, "You have no upcoming events.", res)
	})

	t.Run("default 12-hour time format", func(t *testing.T) {
		res, err := RenderCalendarView(events, "UTC")
		require.NoError(t, err)
		require.Contains(t, res, "Sprint Planning")
		require.Contains(t, res, "2:30 PM - 4:00 PM")
	})

	t.Run("explicit 24-hour military time format", func(t *testing.T) {
		res, err := RenderCalendarView(events, "UTC", TimeFormat24Hour)
		require.NoError(t, err)
		require.Contains(t, res, "Sprint Planning")
		require.Contains(t, res, "14:30 - 16:00")
	})

	t.Run("all day event", func(t *testing.T) {
		allDayEvents := []*remote.Event{
			{
				ID:       "event-2",
				Subject:  "Hackathon Day",
				IsAllDay: true,
				Start:    remote.NewDateTime(start, "UTC"),
				End:      remote.NewDateTime(end, "UTC"),
			},
		}
		res, err := RenderCalendarView(allDayEvents, "UTC", TimeFormat24Hour)
		require.NoError(t, err)
		require.Contains(t, res, "All day event")
		require.Contains(t, res, "Hackathon Day")
	})
}

func TestRenderDaySummary(t *testing.T) {
	start := time.Date(2026, 10, 11, 9, 15, 0, 0, time.UTC)
	end := time.Date(2026, 10, 11, 10, 45, 0, 0, time.UTC)
	events := []*remote.Event{
		{
			ID:      "event-summary",
			Subject: "Design Review",
			Start:   remote.NewDateTime(start, "UTC"),
			End:     remote.NewDateTime(end, "UTC"),
		},
	}

	t.Run("empty events", func(t *testing.T) {
		msg, atts, err := RenderDaySummary(nil, "UTC")
		require.NoError(t, err)
		require.Equal(t, "You have no events for that day", msg)
		require.Nil(t, atts)
	})

	t.Run("default 12-hour format", func(t *testing.T) {
		_, atts, err := RenderDaySummary(events, "UTC")
		require.NoError(t, err)
		require.Len(t, atts, 1)
		require.Contains(t, atts[0].Text, "9:15 AM - 10:45 AM")
	})

	t.Run("24-hour military format", func(t *testing.T) {
		_, atts, err := RenderDaySummary(events, "UTC", TimeFormat24Hour)
		require.NoError(t, err)
		require.Len(t, atts, 1)
		require.Contains(t, atts[0].Text, "09:15 - 10:45")
	})
}

func TestRenderUpcomingEvent(t *testing.T) {
	start := time.Date(2026, 10, 11, 17, 0, 0, 0, time.UTC)
	end := time.Date(2026, 10, 11, 18, 0, 0, 0, time.UTC)
	event := &remote.Event{
		ID:      "event-up",
		Subject: "Architecture Sync",
		Start:   remote.NewDateTime(start, "UTC"),
		End:     remote.NewDateTime(end, "UTC"),
	}

	t.Run("default 12-hour format", func(t *testing.T) {
		res, err := RenderUpcomingEvent(event, "UTC")
		require.NoError(t, err)
		require.Contains(t, res, "5:00 PM - 6:00 PM")
	})

	t.Run("24-hour military format", func(t *testing.T) {
		res, err := RenderUpcomingEvent(event, "UTC", TimeFormat24Hour)
		require.NoError(t, err)
		require.Contains(t, res, "17:00 - 18:00")
	})
}

func TestAttachmentOptions(t *testing.T) {
	start := time.Date(2026, 10, 11, 13, 0, 0, 0, time.UTC)
	end := time.Date(2026, 10, 11, 14, 0, 0, 0, time.UTC)
	event := &remote.Event{
		ID:      "event-opts",
		Subject: "Product Demo",
		Start:   remote.NewDateTime(start, "UTC"),
		End:     remote.NewDateTime(end, "UTC"),
	}

	t.Run("TimeFormatOption with 24-hour format", func(t *testing.T) {
		att, err := RenderEventAsAttachment(event, "UTC", TimeFormatOption(TimeFormat24Hour, "UTC"))
		require.NoError(t, err)
		require.Equal(t, "13:00 - 14:00", att.Text)
		require.Contains(t, att.Fallback, "13:00 - 14:00")
	})

	t.Run("ShowTimezoneOption with 24-hour format", func(t *testing.T) {
		att, err := RenderEventAsAttachment(event, "UTC", ShowTimezoneOption("UTC", TimeFormat24Hour))
		require.NoError(t, err)
		require.Equal(t, "13:00 - 14:00 (UTC)", att.Text)
		require.Equal(t, "Product Demo\n13:00 - 14:00 (UTC)", att.Fallback)
	})

	t.Run("ShowTimezoneOption with 12-hour default", func(t *testing.T) {
		att, err := RenderEventAsAttachment(event, "UTC", ShowTimezoneOption("UTC"))
		require.NoError(t, err)
		require.Equal(t, "1:00 PM - 2:00 PM (UTC)", att.Text)
		require.Equal(t, "Product Demo\n1:00 PM - 2:00 PM (UTC)", att.Fallback)
	})
}

func TestEventTimeFormat(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Madrid")
	require.NoError(t, err)

	startTime := time.Date(2023, 8, 9, 18, 0, 0, 0, loc)
	endTime := time.Date(2023, 8, 9, 18, 15, 0, 0, loc)

	event := &remote.Event{
		Subject: "Team Sync",
		Start:   remote.NewDateTime(startTime, "Europe/Madrid"),
		End:     remote.NewDateTime(endTime, "Europe/Madrid"),
	}

	opt := ShowTimezoneOption("Europe/Madrid")
	attachment := &model.MessageAttachment{}
	opt.Apply(*event, attachment)

	require.Equal(t, "6:00 PM - 6:15 PM (Europe/Madrid)", attachment.Text)
}
