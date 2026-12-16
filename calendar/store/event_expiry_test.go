// Copyright (c) 2019-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package store

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/mattermost/mattermost-plugin-mscalendar/calendar/remote"
)

func TestUserEventExpiry(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	longAgo := now.AddDate(0, -6, 0)
	firstOccurrenceEnd := remote.NewDateTime(longAgo, "UTC")

	t.Run("single event expires after its end", func(t *testing.T) {
		end := now.Add(time.Hour)
		got := userEventExpiry(&remote.Event{End: remote.NewDateTime(end, "UTC")}, now)
		require.Equal(t, end.Add(ttlAfterEventEnd).Unix(), got.Unix())
	})

	t.Run("old single event is already expired", func(t *testing.T) {
		got := userEventExpiry(&remote.Event{End: firstOccurrenceEnd}, now)
		require.True(t, got.Before(now))
	})

	t.Run("open-ended series is kept although first occurrence is old", func(t *testing.T) {
		got := userEventExpiry(&remote.Event{
			Type:       remote.EventTypeSeriesMaster,
			End:        firstOccurrenceEnd,
			Recurrence: &remote.PatternedRecurrence{Range: &remote.RecurrenceRange{Type: "noEnd"}},
		}, now)
		require.Equal(t, now.Add(seriesMasterTTL), got)
	})

	t.Run("series with end date is kept until after it ends", func(t *testing.T) {
		got := userEventExpiry(&remote.Event{
			Type: remote.EventTypeSeriesMaster,
			End:  firstOccurrenceEnd,
			Recurrence: &remote.PatternedRecurrence{Range: &remote.RecurrenceRange{
				Type:    remote.RecurrenceRangeTypeEndDate,
				EndDate: "2027-03-31",
			}},
		}, now)
		require.Equal(t, time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC).Add(ttlAfterEventEnd), got)
	})

	t.Run("event without end uses default TTL", func(t *testing.T) {
		require.Equal(t, now.Add(defaultEventTTL), userEventExpiry(&remote.Event{}, now))
	})
}
