// Copyright (c) 2019-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package msgraph

import (
	"context"
	"net/http"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/mattermost/mattermost-plugin-mscalendar/calendar/config"
	"github.com/mattermost/mattermost-plugin-mscalendar/calendar/remote"
	"github.com/mattermost/mattermost-plugin-mscalendar/calendar/utils/bot"
)

func TestFindMeetingTimesEmptySuggestionReason(t *testing.T) {
	httpmock.Activate()
	defer httpmock.DeactivateAndReset()

	httpmock.RegisterResponder(http.MethodPost, "https://graph.microsoft.com/v1.0/me/findMeetingTimes",
		func(req *http.Request) (*http.Response, error) {
			assert.Equal(t, "Bearer token", req.Header.Get("Authorization"))
			return httpmock.NewJsonResponse(http.StatusOK, map[string]any{
				"emptySuggestionReason":  "attendeesUnavailable",
				"meetingTimeSuggestions": []any{},
			})
		})

	r := &impl{conf: &config.Config{}, logger: &bot.NilLogger{}}
	client := r.makeClient(context.Background(), &oauth2.Token{AccessToken: "token"}, "mattermost-user-id", nil, noopUserTokenHelpers{})

	results, err := client.FindMeetingTimes(&remote.FindMeetingTimesParameters{})
	require.Error(t, err)
	assert.Nil(t, results)
	assert.Contains(t, err.Error(), "attendeesUnavailable")
}
