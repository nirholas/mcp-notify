package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/internal/config"
	"github.com/nirholas/mcp-notify/internal/notifier"
	"github.com/nirholas/mcp-notify/pkg/types"
)

// availabilityFixture serves the real router with the real dispatcher of a
// server where only webhooks are switched on, which is how email is left by
// default.
func availabilityFixture(t *testing.T) *routerFixture {
	t.Helper()
	f := newRouterFixture(t, false)
	dispatcher, err := notifier.NewDispatcher(config.NotificationsConfig{
		AllowPrivateTargets: true,
		Webhook:             config.WebhookConfig{Enabled: true, Timeout: 5 * time.Second, MaxBodySize: 1 << 16},
	}, nil)
	require.NoError(t, err)
	f.srv = NewServer(Config{
		Database:            f.srv.config.Database,
		Cache:               f.srv.config.Cache,
		SubscriptionMgr:     f.mgr,
		ChannelTester:       dispatcher,
		ChannelChecker:      dispatcher,
		AllowPrivateTargets: true,
	})
	return f
}

func (f *routerFixture) putJSON(path, apiKey, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-API-Key", apiKey)
	w := httptest.NewRecorder()
	f.srv.Router().ServeHTTP(w, r)
	return w
}

const (
	emailBody   = `{"name":"mail","channels":[{"type":"email","config":{"email":"a@example.com"}}]}`
	mixedBody   = `{"name":"mixed","channels":[{"type":"webhook","config":{"url":"http://127.0.0.1:9/hook"}},{"type":"discord","config":{"webhook_url":"http://127.0.0.1:9/d"}}]}`
	webhookBody = `{"name":"hook","channels":[{"type":"webhook","config":{"url":"http://127.0.0.1:9/hook"}}]}`
)

func TestSubscribingWithAChannelTheServerHasNotEnabledIsRejectedWithTheSetting(t *testing.T) {
	f := availabilityFixture(t)

	for body, wants := range map[string][]string{
		emailBody: {"email", "notifications.email.enabled", "MCP_WATCH_NOTIFICATIONS_EMAIL_ENABLED"},
		mixedBody: {"discord", "notifications.discord.enabled"},
	} {
		w := f.postJSON("/api/v1/subscriptions", "", body)
		require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
		for _, want := range wants {
			assert.Contains(t, w.Body.String(), want)
		}
		assert.Contains(t, w.Body.String(), "disabled on this server")
	}
}

func TestSubscribingWithAnEnabledChannelStillWorks(t *testing.T) {
	f := availabilityFixture(t)

	w := f.postJSON("/api/v1/subscriptions", "", webhookBody)
	assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())
}

func TestUpdatingASubscriptionToAChannelTheServerHasNotEnabledIsRejected(t *testing.T) {
	f := availabilityFixture(t)
	sub, key := f.createSub(t, "mine", webhookChannel())

	w := f.putJSON("/api/v1/subscriptions/"+sub.ID.String(), key, emailBody)

	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), "notifications.email.enabled")
	got, err := f.mgr.ValidateAPIKey(t.Context(), key)
	require.NoError(t, err)
	assert.Equal(t, types.ChannelWebhook, got.Channels[0].Type, "a rejected update changes nothing")
}

// A subscription made while email was on keeps its email channel. Renaming it
// must not be refused because of a channel the request did not touch.
func TestUpdatingOtherFieldsOfASubscriptionWithADisabledChannelIsAllowed(t *testing.T) {
	f := availabilityFixture(t)
	sub, key := f.createSub(t, "mine", types.ChannelRequest{
		Type:   types.ChannelEmail,
		Config: types.ChannelConfig{EmailAddress: "a@example.com"},
	})

	w := f.putJSON("/api/v1/subscriptions/"+sub.ID.String(), key, `{"name":"renamed"}`)

	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
}

func TestTestingASubscriptionWithADisabledChannelSaysTheChannelIsDisabled(t *testing.T) {
	f := availabilityFixture(t)
	sub, key := f.createSub(t, "mine", types.ChannelRequest{
		Type:   types.ChannelEmail,
		Config: types.ChannelConfig{EmailAddress: "a@example.com"},
	})

	w := f.do(http.MethodPost, "/api/v1/subscriptions/"+sub.ID.String()+"/test", key)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var body struct {
		Success bool `json:"success"`
		Results []struct {
			Type     string `json:"type"`
			Success  bool   `json:"success"`
			Disabled bool   `json:"disabled"`
			Error    string `json:"error"`
		} `json:"results"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	require.Len(t, body.Results, 1)
	assert.False(t, body.Success)
	assert.True(t, body.Results[0].Disabled)
	assert.Contains(t, body.Results[0].Error, "disabled on this server")
	assert.Contains(t, body.Results[0].Error, "notifications.email.enabled")
}
