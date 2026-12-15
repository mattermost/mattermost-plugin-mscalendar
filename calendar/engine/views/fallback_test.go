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
