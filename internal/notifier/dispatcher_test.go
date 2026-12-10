package notifier

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/internal/config"
	"github.com/nirholas/mcp-notify/internal/netguard"
	"github.com/nirholas/mcp-notify/pkg/types"
)

// webhookOnlyConfig allows private targets because the tests deliver to
// httptest servers on loopback.
func webhookOnlyConfig() config.NotificationsConfig {
	return config.NotificationsConfig{
		AllowPrivateTargets: true,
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

// By default every sender that posts to a subscriber-supplied URL must refuse
// addresses on the server's own network.
func TestSendersRefuseLoopbackTargetsByDefault(t *testing.T) {
	var hits int32
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(receiver.Close)

	cfg := config.NotificationsConfig{
		Discord: config.DiscordConfig{Enabled: true},
		Slack:   config.SlackConfig{Enabled: true},
		Webhook: config.WebhookConfig{Enabled: true, Timeout: 5 * time.Second, MaxBodySize: 1 << 16},
	}
	d, err := NewDispatcher(cfg, nil)
	require.NoError(t, err)

	channels := []*types.Channel{
		{Type: types.ChannelWebhook, Config: types.ChannelConfig{WebhookURL: receiver.URL}},
		{Type: types.ChannelSlack, Config: types.ChannelConfig{SlackWebhookURL: receiver.URL}},
		{Type: types.ChannelDiscord, Config: types.ChannelConfig{DiscordWebhookURL: receiver.URL}},
		{Type: types.ChannelTeams, Config: types.ChannelConfig{TeamsWebhookURL: receiver.URL}},
	}
	for _, ch := range channels {
		err := d.TestChannel(context.Background(), ch)
		require.Error(t, err, string(ch.Type))
		assert.ErrorIs(t, err, netguard.ErrBlockedTarget, string(ch.Type))
	}
	assert.Zero(t, atomic.LoadInt32(&hits), "no sender may reach a loopback server")
}
