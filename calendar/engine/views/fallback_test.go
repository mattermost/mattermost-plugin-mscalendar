// Copyright (c) 2019-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package views

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost-plugin-mscalendar/calendar/remote"
)

// Fallback text is shown verbatim in push notifications, so it must not
// contain the HTML entities used to escape markdown in the rendered post.
func TestEventAttachmentFallbackIsPlainText(t *testing.T) {
	start := time.Date(2026, 12, 15, 15, 0, 0, 0, time.UTC)
	event := &remote.Event{
		Subject: "Crimson One Pre-Standup (team_a)",
		Weblink: "https://outlook.office.com/event",
		Start:   remote.NewDateTime(start, "UTC"),
		End:     remote.NewDateTime(start.Add(30*time.Minute), "UTC"),
	}

	for name, opts := range map[string][]Option{
		"no options":     nil,
		"time format":    {TimeFormatOption(TimeFormat12Hour, "UTC")},
		"timezone shown": {ShowTimezoneOption("UTC")},
	} {
		t.Run(name, func(t *testing.T) {
			_, attachment, err := RenderUpcomingEventAsAttachment(event, "UTC", opts...)
			require.NoError(t, err)
			require.Contains(t, attachment.Fallback, "Crimson One Pre-Standup (team_a)\n3:00 PM - 3:30 PM")
			require.NotContains(t, attachment.Fallback, "&#")
		})
	}
}

// The daily summary is sent as message text, which push notifications show
// verbatim, so subjects must stay readable there.
func TestCalendarViewSubjectsAreReadable(t *testing.T) {
	start := time.Date(2026, 12, 16, 16, 0, 0, 0, time.UTC)
	newEvent := func(subject string, offset time.Duration) *remote.Event {
		return &remote.Event{
			Subject: subject,
			Weblink: "https://outlook.office.com/event",
			Start:   remote.NewDateTime(start.Add(offset), "UTC"),
			End:     remote.NewDateTime(start.Add(offset+30*time.Minute), "UTC"),
		}
	}

	out, err := RenderCalendarView([]*remote.Event{
		newEvent("Crimson One Pre-Standup", 0),
		newEvent("Software/Tool Request Weekly Discussion", time.Hour),
		newEvent("[EXTERNAL] Q&A: Roadmap (FY27)", 2*time.Hour),
	}, "UTC")
	require.NoError(t, err)

	require.NotContains(t, out, "&#")
	require.Contains(t, out, "[Crimson One Pre-Standup](https://outlook.office.com/event)")
	require.Contains(t, out, "[Software/Tool Request Weekly Discussion](https://outlook.office.com/event)")
	require.Contains(t, out, "[[EXTERNAL] Q&A: Roadmap (FY27)](https://outlook.office.com/event)")
}

// A linked attachment title is rendered as plain text, so it must not be
// escaped; an unlinked title is rendered as markdown, so it must be.
func TestEventAttachmentTitleEscaping(t *testing.T) {
	start := time.Date(2026, 12, 15, 15, 0, 0, 0, time.UTC)
	newEvent := func() *remote.Event {
		return &remote.Event{
			Subject: "*Urgent* sync",
			Start:   remote.NewDateTime(start, "UTC"),
			End:     remote.NewDateTime(start.Add(30*time.Minute), "UTC"),
		}
	}

	unlinked, err := RenderEventAsAttachment(newEvent(), "UTC")
	require.NoError(t, err)
	require.Equal(t, `\*Urgent\* sync`, unlinked.Title)

	event := newEvent()
	event.Conference = &remote.Conference{Application: "Teams", URL: "https://teams.example/join"}
	linked, err := RenderEventAsAttachment(event, "UTC")
	require.NoError(t, err)
	require.Equal(t, "https://teams.example/join", linked.TitleLink)
	require.Equal(t, "*Urgent* sync", linked.Title)
}

func TestDaySummaryTitleEscaping(t *testing.T) {
	start := time.Date(2026, 12, 15, 15, 0, 0, 0, time.UTC)
	_, attachments, err := RenderDaySummary([]*remote.Event{{
		Subject: "[x](https://evil.test) *Design*",
		Start:   remote.NewDateTime(start, "UTC"),
		End:     remote.NewDateTime(start.Add(30*time.Minute), "UTC"),
	}}, "UTC")
	require.NoError(t, err)
	require.Len(t, attachments, 1)
	require.Equal(t, `\[x\](https://evil.test) \*Design\*`+"\u200B", attachments[0].Title)
}
