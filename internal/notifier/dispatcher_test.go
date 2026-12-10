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
	require.ErrorIs(t, err, ErrChannelDisabled)
}

// A channel a subscriber can create but the server cannot deliver must be
// refused with the type and the setting that turns it on.
func TestCheckChannelNamesTheSettingThatTurnsAChannelTypeOn(t *testing.T) {
	d, err := NewDispatcher(webhookOnlyConfig(), nil)
	require.NoError(t, err)

	cases := map[types.ChannelType][]string{
		types.ChannelEmail:   {"email", "notifications.email.enabled", "MCP_WATCH_NOTIFICATIONS_EMAIL_ENABLED", "smtp"},
		types.ChannelDiscord: {"discord", "notifications.discord.enabled", "MCP_WATCH_NOTIFICATIONS_DISCORD_ENABLED"},
		types.ChannelSlack:   {"slack", "notifications.slack.enabled", "MCP_WATCH_NOTIFICATIONS_SLACK_ENABLED"},
	}
	for channelType, wants := range cases {
		err := d.CheckChannel(channelType)
		require.ErrorIs(t, err, ErrChannelDisabled, string(channelType))
		for _, want := range wants {
			assert.Contains(t, err.Error(), want, string(channelType))
		}
		assert.Contains(t, err.Error(), "disabled on this server", string(channelType))
	}
}

func TestCheckChannelAcceptsEveryTypeTheServerCanDeliver(t *testing.T) {
	d, err := NewDispatcher(webhookOnlyConfig(), nil)
	require.NoError(t, err)

	// Webhook is enabled here; Telegram and Teams have no switch.
	for _, channelType := range []types.ChannelType{types.ChannelWebhook, types.ChannelTelegram, types.ChannelTeams} {
		assert.NoError(t, d.CheckChannel(channelType), string(channelType))
	}

	all := webhookOnlyConfig()
	all.Discord.Enabled = true
	all.Slack.Enabled = true
	all.Email = config.EmailConfig{Enabled: true, SMTP: config.SMTPConfig{Host: "smtp.example.com", Port: 587, From: "a@example.com"}}
	d, err = NewDispatcher(all, nil)
	require.NoError(t, err)
	for _, channelType := range []types.ChannelType{types.ChannelEmail, types.ChannelDiscord, types.ChannelSlack, types.ChannelWebhook} {
		assert.NoError(t, d.CheckChannel(channelType), string(channelType))
	}
}

func TestCheckChannelRefusesATypeThatIsNotADeliveryChannel(t *testing.T) {
	d, err := NewDispatcher(webhookOnlyConfig(), nil)
	require.NoError(t, err)

	err = d.CheckChannel(types.ChannelRSS)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "rss")
	assert.NotErrorIs(t, err, ErrChannelDisabled, "no setting turns rss on as a channel")
	assert.Error(t, d.CheckChannel("carrier-pigeon"))
}

// The setting an error tells the operator to change must exist.
func TestTheSettingsChannelErrorsNameAreRealConfigKeys(t *testing.T) {
	known := map[string]bool{}
	for _, name := range config.EnvVars() {
		known[name] = true
	}
	for _, channelType := range []types.ChannelType{types.ChannelEmail, types.ChannelDiscord, types.ChannelSlack, types.ChannelWebhook} {
		key := channelSetting(channelType)
		require.NotEmpty(t, key, string(channelType))
		assert.True(t, known[envNameFor(key)], "%s: %s is not an environment variable the daemon reads", channelType, envNameFor(key))
	}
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
