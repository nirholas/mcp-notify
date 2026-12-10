package scheduler

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/internal/config"
	"github.com/nirholas/mcp-notify/internal/notifier"
	"github.com/nirholas/mcp-notify/pkg/types"
	"github.com/nirholas/mcp-notify/test/helpers"
)

// digestEnv is the real store and dispatcher with the email sender pointed at
// a recording SMTP listener.
func digestEnv(t *testing.T) (*helpers.APIEnv, *helpers.SMTPServer, *DigestScheduler) {
	t.Helper()
	env := helpers.StartAPI(t, false)
	smtp := helpers.StartSMTP(t)

	dispatcher, err := notifier.NewDispatcher(config.NotificationsConfig{
		Email: config.EmailConfig{
			Enabled: true,
			SMTP:    config.SMTPConfig{Host: smtp.Host, Port: smtp.Port, From: "notify@example.com"},
		},
	}, env.DB)
	require.NoError(t, err)

	return env, smtp, NewDigestScheduler(Config{Database: env.DB, Dispatcher: dispatcher})
}

func emailSubscription(t *testing.T, env *helpers.APIEnv, address string, digest types.DigestFrequency, filters types.SubscriptionFilter) {
	t.Helper()
	_, _, err := env.Manager.Create(context.Background(), types.CreateSubscriptionRequest{
		Name:    "digest " + address,
		Filters: filters,
		Channels: []types.ChannelRequest{{
			Type:   types.ChannelEmail,
			Config: types.ChannelConfig{EmailAddress: address, EmailDigest: digest},
		}},
	})
	require.NoError(t, err)
}

func TestHourlyDigestEmailsTheMatchingChangesOnce(t *testing.T) {
	env, smtp, sched := digestEnv(t)
	now := time.Now()
	env.SeedChange(t, "io.example/alpha", "Alpha server", types.ChangeTypeNew, now.Add(-10*time.Minute))
	env.SeedChange(t, "io.example/beta", "Beta server", types.ChangeTypeNew, now.Add(-20*time.Minute))
	env.SeedChange(t, "io.example/ancient", "Too old for an hourly digest", types.ChangeTypeNew, now.Add(-3*time.Hour))

	emailSubscription(t, env, "hourly@example.com", types.DigestHourly, types.SubscriptionFilter{})
	emailSubscription(t, env, "daily@example.com", types.DigestDaily, types.SubscriptionFilter{})

	sched.sendDigests(context.Background(), types.DigestHourly)

	msgs := smtp.Messages()
	require.Len(t, msgs, 1, "one digest to the hourly subscriber, none to the daily one")
	assert.Equal(t, []string{"hourly@example.com"}, msgs[0].To)
	assert.Contains(t, msgs[0].Data, "MCP Registry Digest: 2 changes")
	assert.Contains(t, msgs[0].Data, "io.example/alpha")
	assert.Contains(t, msgs[0].Data, "io.example/beta")
	assert.NotContains(t, msgs[0].Data, "io.example/ancient")
}

func TestDigestAppliesTheSubscriptionsFilters(t *testing.T) {
	env, smtp, sched := digestEnv(t)
	now := time.Now()
	env.SeedChange(t, "io.example/alpha", "Alpha server", types.ChangeTypeNew, now.Add(-5*time.Minute))
	env.SeedChange(t, "io.other/gamma", "Gamma server", types.ChangeTypeNew, now.Add(-5*time.Minute))

	emailSubscription(t, env, "filtered@example.com", types.DigestHourly, types.SubscriptionFilter{Namespaces: []string{"io.other/*"}})
	emailSubscription(t, env, "nothing@example.com", types.DigestHourly, types.SubscriptionFilter{Servers: []string{"io.nobody/none"}})

	sched.sendDigests(context.Background(), types.DigestHourly)

	msgs := smtp.Messages()
	require.Len(t, msgs, 1, "a subscription with no matching change gets no email")
	assert.Equal(t, []string{"filtered@example.com"}, msgs[0].To)
	assert.Contains(t, msgs[0].Data, "io.other/gamma")
	assert.NotContains(t, msgs[0].Data, "io.example/alpha")
}

func TestDigestSendsNothingWhenThereAreNoChanges(t *testing.T) {
	env, smtp, sched := digestEnv(t)
	emailSubscription(t, env, "quiet@example.com", types.DigestHourly, types.SubscriptionFilter{})

	sched.sendDigests(context.Background(), types.DigestHourly)

	assert.Empty(t, smtp.Messages())
}

func TestDigestFailureIsNotSwallowed(t *testing.T) {
	env, smtp, sched := digestEnv(t)
	env.SeedChange(t, "io.example/alpha", "Alpha server", types.ChangeTypeNew, time.Now().Add(-time.Minute))
	emailSubscription(t, env, "someone@example.com", types.DigestHourly, types.SubscriptionFilter{})

	// Point the dispatcher at a closed port: the digest cannot be delivered.
	dispatcher, err := notifier.NewDispatcher(config.NotificationsConfig{
		Email: config.EmailConfig{Enabled: true, SMTP: config.SMTPConfig{Host: "127.0.0.1", Port: 1, From: "notify@example.com"}},
	}, env.DB)
	require.NoError(t, err)
	sched.dispatcher = dispatcher

	err = sched.sendDigestsTo(context.Background(), types.DigestHourly)

	require.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "someone@example.com"), "the error names the recipient that failed: %v", err)
	assert.Empty(t, smtp.Messages())
}
