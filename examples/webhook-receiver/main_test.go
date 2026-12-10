package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/internal/notifier/webhook"
	"github.com/nirholas/mcp-notify/pkg/types"
)

func change() *types.Change {
	return &types.Change{
		ID:         uuid.New(),
		ServerName: "io.example/weather",
		ChangeType: types.ChangeTypeUpdated,
		NewVersion: "1.2.0",
		DetectedAt: time.Date(2026, 12, 8, 7, 0, 0, 0, time.UTC),
		Server:     &types.Server{Name: "io.example/weather"},
	}
}

func send(t *testing.T, url, secret string) error {
	t.Helper()
	sender := webhook.NewSender(webhook.Config{Timeout: 5 * time.Second, MaxBodySize: 1 << 16, AllowPrivateTargets: true})
	return sender.Send(context.Background(), &types.Channel{
		Type:   types.ChannelWebhook,
		Config: types.ChannelConfig{WebhookURL: url, WebhookSecret: secret},
	}, change())
}

// The sender is mcp-notify's real webhook sender, so this proves the receiver
// accepts exactly what the daemon sends.
func TestReceiverAcceptsRealSenderOutput(t *testing.T) {
	var out bytes.Buffer
	srv := httptest.NewServer(handler("shared-secret", &out))
	t.Cleanup(srv.Close)

	require.NoError(t, send(t, srv.URL, "shared-secret"))

	assert.Equal(t, "2026-12-08T07:00:00Z server.updated io.example/weather 1.2.0\n", out.String())
}

func TestReceiverRejectsWrongSecret(t *testing.T) {
	var out bytes.Buffer
	srv := httptest.NewServer(handler("shared-secret", &out))
	t.Cleanup(srv.Close)

	err := send(t, srv.URL, "another-secret")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "401")
	assert.Empty(t, out.String())
}

func TestReceiverRejectsUnsignedAndNonPostRequests(t *testing.T) {
	srv := httptest.NewServer(handler("shared-secret", &bytes.Buffer{}))
	t.Cleanup(srv.Close)

	resp, err := http.Post(srv.URL, "application/json", strings.NewReader(`{}`))
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	resp, err = http.Get(srv.URL)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
}
