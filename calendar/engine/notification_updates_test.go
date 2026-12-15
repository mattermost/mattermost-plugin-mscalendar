// Copyright (c) 2019-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package engine

import (
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/mattermost/mattermost-plugin-mscalendar/calendar/config"
	"github.com/mattermost/mattermost-plugin-mscalendar/calendar/remote"
	"github.com/mattermost/mattermost-plugin-mscalendar/calendar/remote/mock_remote"
	"github.com/mattermost/mattermost-plugin-mscalendar/calendar/store"
	"github.com/mattermost/mattermost-plugin-mscalendar/calendar/store/mock_store"
	"github.com/mattermost/mattermost-plugin-mscalendar/calendar/utils/bot"
	"github.com/mattermost/mattermost-plugin-mscalendar/calendar/utils/bot/mock_bot"
)

const teamsBodyPreview = "________________________________________________________________________________ " +
	"Microsoft Teams meeting Join on your computer, mobile app or room device Click here to join the meeting " +
	"Meeting ID: 123 456 789 Passcode: abc123 ________________________________________________________________________________"

func TestCleanBodyPreview(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"teams dividers removed": {
			in:   teamsBodyPreview,
			want: "Microsoft Teams meeting Join on your computer, mobile app or room device Click here to join the meeting Meeting ID: 123 456 789 Passcode: abc123",
		},
		"only divider":       {in: "______________________", want: ""},
		"short underscores":  {in: "snake_case and __init__", want: "snake_case and __init__"},
		"whitespace":         {in: "  line one\r\n\r\nline   two ", want: "line one line two"},
		"dashes and equals":  {in: "Agenda\n-----\nItems\n=====", want: "Agenda Items"},
		"empty stays empty":  {in: "", want: ""},
		"plain text kept as": {in: "Weekly sync", want: "Weekly sync"},
		"embedded run kept":  {in: "Access code: abc-----def", want: "Access code: abc-----def"},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tc.want, cleanBodyPreview(tc.in))
		})
	}
}

func newTimedTestEvent(subject string) *remote.Event {
	e := newTestEvent("1", "Room 1", subject)
	start := time.Date(2026, 12, 14, 14, 0, 0, 0, time.UTC)
	e.Start = remote.NewDateTime(start, "UTC")
	e.End = remote.NewDateTime(start.Add(30*time.Minute), "UTC")
	e.BodyPreview = teamsBodyPreview
	return e
}

func TestNotificationFallbackIsPlainText(t *testing.T) {
	processor := &notificationProcessor{Env: Env{Config: &config.Config{}}}

	t.Run("new event", func(t *testing.T) {
		n := &remote.Notification{Event: newTimedTestEvent("Federal_Standup (daily)")}
		sa := processor.newEventSlackAttachment(n, "UTC")

		require.Equal(t, "New event: Federal_Standup (daily) · Monday, December 14 · 2:00 PM - 2:30 PM", sa.Fallback)
		require.NotContains(t, sa.Fallback, "&#")
		require.NotContains(t, sa.Text, "&#95;")
	})

	t.Run("updated event", func(t *testing.T) {
		prior := newTimedTestEvent("Old subject")
		n := &remote.Notification{Event: newTimedTestEvent("New subject")}
		changed, sa := processor.updatedEventSlackAttachment(n, prior, "UTC")

		require.True(t, changed)
		require.Equal(t, "Updated event: New subject · Monday, December 14 · 2:00 PM - 2:30 PM", sa.Fallback)
		require.NotContains(t, sa.Fallback, "&#")
	})
}

func TestProcessNotificationEventUpdates(t *testing.T) {
	for name, tc := range map[string]struct {
		receiveUpdates bool
		priorExists    bool
		priorSubject   string
		expectDM       bool
	}{
		"new event, updates off":     {receiveUpdates: false, priorExists: false, expectDM: true},
		"updated event, updates off": {receiveUpdates: false, priorExists: true, priorSubject: "Old subject", expectDM: false},
		"updated event, updates on":  {receiveUpdates: true, priorExists: true, priorSubject: "Old subject", expectDM: true},
		"new event, updates on":      {receiveUpdates: true, priorExists: false, expectDM: true},
		// e.g. only the recurrence or description changed: no DM, but the stored copy is refreshed.
		"unimportant change, updates on": {receiveUpdates: true, priorExists: true, priorSubject: "New subject", expectDM: false},
	} {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			mockStore := mock_store.NewMockStore(ctrl)
			mockPoster := mock_bot.NewMockPoster(ctrl)
			mockRemote := mock_remote.NewMockRemote(ctrl)
			mockClient := mock_remote.NewMockClient(ctrl)

			processor := &notificationProcessor{Env: Env{
				Config: &config.Config{PluginVersion: "x.x.x"},
				Dependencies: &Dependencies{
					Store:  mockStore,
					Logger: &bot.NilLogger{},
					Poster: mockPoster,
					Remote: mockRemote,
				},
			}}

			subscription := newTestSubscription()
			user := &store.User{
				MattermostUserID: "creator_mm_id",
				Remote:           &remote.User{ID: "remote_user_id"},
				OAuth2Token:      &oauth2.Token{AccessToken: "token"},
				Settings: store.Settings{
					EventSubscriptionID: subscription.Remote.ID,
					ReceiveEventUpdates: tc.receiveUpdates,
				},
			}
			n := &remote.Notification{
				SubscriptionID: subscription.Remote.ID,
				ClientState:    subscription.Remote.ClientState,
				Event:          newTimedTestEvent("New subject"),
			}

			mockStore.EXPECT().LoadSubscription(subscription.Remote.ID).Return(subscription, nil)
			mockStore.EXPECT().LoadUser("creator_mm_id").Return(user, nil)
			mockRemote.EXPECT().MakeUserClient(gomock.Any(), gomock.Any(), "creator_mm_id", gomock.Any(), gomock.Any()).Return(mockClient, nil)
			if tc.priorExists && !tc.receiveUpdates {
				// Silent updates don't need formatting settings.
				mockClient.EXPECT().GetMailboxSettings(gomock.Any()).Times(0)
			} else {
				mockClient.EXPECT().GetMailboxSettings(subscription.Remote.CreatorID).Return(&remote.MailboxSettings{TimeZone: "UTC"}, nil)
			}

			if tc.priorExists {
				mockStore.EXPECT().LoadUserEvent("creator_mm_id", n.Event.ICalUID).Return(&store.Event{Remote: newTimedTestEvent(tc.priorSubject)}, nil)
			} else {
				mockStore.EXPECT().LoadUserEvent("creator_mm_id", n.Event.ICalUID).Return(nil, store.ErrNotFound)
			}

			if tc.expectDM {
				mockPoster.EXPECT().DMWithAttachments("creator_mm_id", gomock.Any()).Return("post_id", nil)
			} else {
				mockPoster.EXPECT().DMWithAttachments(gomock.Any(), gomock.Any()).Times(0)
			}

			// The stored copy is always refreshed so later diffs use the latest version.
			mockStore.EXPECT().StoreUserEvent("creator_mm_id", gomock.Any()).DoAndReturn(func(_ string, e *store.Event) error {
				require.Equal(t, "New subject", e.Remote.Subject)
				return nil
			})

			require.NoError(t, processor.processNotification(n))
		})
	}
}
