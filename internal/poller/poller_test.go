package poller

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/internal/config"
	"github.com/nirholas/mcp-notify/internal/notifier"
	"github.com/nirholas/mcp-notify/pkg/types"
	"github.com/nirholas/mcp-notify/test/helpers"
)

// A change must reach an email channel at once unless the channel is set to a
// digest. A digest channel is served by the scheduler, so the poller sending to
// it as well would mail every change twice.
func TestPollerEmailsImmediateChannelsAndLeavesDigestChannelsToTheScheduler(t *testing.T) {
	env := helpers.StartAPI(t, false)
	smtp := helpers.StartSMTP(t)
	dispatcher, err := notifier.NewDispatcher(config.NotificationsConfig{
		Email: config.EmailConfig{
			Enabled: true,
			SMTP:    config.SMTPConfig{Host: smtp.Host, Port: smtp.Port, From: "notify@example.com"},
		},
	}, env.DB)
	require.NoError(t, err)

	for address, digest := range map[string]types.DigestFrequency{
		"now@example.com":     types.DigestImmediate,
		"default@example.com": "",
		"daily@example.com":   types.DigestDaily,
		"hourly@example.com":  types.DigestHourly,
		"weekly@example.com":  types.DigestWeekly,
	} {
		_, _, err := env.Manager.Create(context.Background(), types.CreateSubscriptionRequest{
			Name: address,
			Channels: []types.ChannelRequest{{
				Type:   types.ChannelEmail,
				Config: types.ChannelConfig{EmailAddress: address, EmailDigest: digest},
			}},
		})
		require.NoError(t, err)
	}

	change := env.SeedChange(t, "io.example/alpha", "Alpha server", types.ChangeTypeNew, time.Now())
	change.Server = &types.Server{Name: "io.example/alpha", Description: "Alpha server"}
	p := New(Config{Database: env.DB, Dispatcher: dispatcher, SubscriptionMgr: env.Manager})

	require.NoError(t, p.dispatchNotifications(context.Background(), &types.DiffResult{
		NewServers:   []types.Change{change},
		TotalChanges: 1,
	}))

	var recipients []string
	for _, m := range smtp.Messages() {
		recipients = append(recipients, m.To...)
	}
	assert.ElementsMatch(t, []string{"now@example.com", "default@example.com"}, recipients)
}
