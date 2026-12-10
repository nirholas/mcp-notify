package notifier

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/internal/config"
	"github.com/nirholas/mcp-notify/pkg/types"
)

func webhookOnlyConfig() config.NotificationsConfig {
	return config.NotificationsConfig{
		Webhook: config.WebhookConfig{Enabled: true, Timeout: 5 * time.Second, MaxBodySize: 1 << 16},
	}
}

// TestChannel must deliver through the real sender and report its outcome.
// It must not need a database: a test message is not a registry change, so it
// has no change row to attach a notification record to.
func TestTestChannelDeliversThroughTheSenderWithoutPersisting(t *testing.T) {
	var body []byte
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(receiver.Close)

	d, err := NewDispatcher(webhookOnlyConfig(), nil)
	require.NoError(t, err)

	err = d.TestChannel(context.Background(), &types.Channel{
		Type:   types.ChannelWebhook,
		Config: types.ChannelConfig{WebhookURL: receiver.URL},
	})
	require.NoError(t, err)
	assert.Contains(t, string(body), "test/mcp-server")
}

func TestTestChannelReturnsTheReceiversError(t *testing.T) {
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	t.Cleanup(receiver.Close)

	d, err := NewDispatcher(webhookOnlyConfig(), nil)
	require.NoError(t, err)

	err = d.TestChannel(context.Background(), &types.Channel{
		Type:   types.ChannelWebhook,
		Config: types.ChannelConfig{WebhookURL: receiver.URL},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "500")
}

func TestTestChannelReportsAChannelTypeWithNoSender(t *testing.T) {
	d, err := NewDispatcher(webhookOnlyConfig(), nil)
	require.NoError(t, err)

	err = d.TestChannel(context.Background(), &types.Channel{Type: types.ChannelDiscord})
	require.ErrorIs(t, err, ErrNoSender)
}
