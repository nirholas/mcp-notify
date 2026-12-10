package notifier_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/internal/config"
	"github.com/nirholas/mcp-notify/internal/netguard"
	"github.com/nirholas/mcp-notify/internal/notifier"
	"github.com/nirholas/mcp-notify/pkg/types"
	"github.com/nirholas/mcp-notify/test/helpers"
)

// deliveryEnv is a real database with one webhook subscription and one change.
type deliveryEnv struct {
	env     *helpers.APIEnv
	channel *types.Channel
	change  types.Change
}

func newDeliveryEnv(t *testing.T, webhookURL string) *deliveryEnv {
	t.Helper()
	env := helpers.StartAPIWith(t, helpers.APIOptions{AllowPrivateTargets: true})
	sub, _, err := env.Manager.Create(context.Background(), types.CreateSubscriptionRequest{
		Name: "delivery",
		Channels: []types.ChannelRequest{{
			Type:   types.ChannelWebhook,
			Config: types.ChannelConfig{WebhookURL: webhookURL},
		}},
	})
	require.NoError(t, err)
	channels, err := env.DB.GetChannelsForSubscription(context.Background(), sub.ID)
	require.NoError(t, err)
	require.Len(t, channels, 1)
	change := env.SeedChange(t, "io.example/alpha", "Alpha", types.ChangeTypeNew, time.Now())
	return &deliveryEnv{env: env, channel: &channels[0], change: change}
}

func (e *deliveryEnv) notifications(t *testing.T) []types.Notification {
	t.Helper()
	list, err := e.env.DB.GetNotificationsForSubscription(context.Background(), e.channel.SubscriptionID, 100)
	require.NoError(t, err)
	return list
}

func webhookConfig() config.NotificationsConfig {
	return config.NotificationsConfig{
		AllowPrivateTargets: true,
		Webhook:             config.WebhookConfig{Enabled: true, Timeout: 5 * time.Second, MaxBodySize: 1 << 16},
		Delivery: config.DeliveryConfig{
			MaxRetries:       2,
			RetryBaseDelay:   20 * time.Millisecond,
			CircuitThreshold: 100,
			CircuitTimeout:   time.Minute,
		},
	}
}

// receiver answers with the next status in the list, then repeats the last one.
func receiver(t *testing.T, statuses ...int) (*httptest.Server, *int32) {
	t.Helper()
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := int(atomic.AddInt32(&hits, 1)) - 1
		if i >= len(statuses) {
			i = len(statuses) - 1
		}
		w.WriteHeader(statuses[i])
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

// processUntil runs the retry queue until the single notification reaches status.
func processUntil(t *testing.T, d *notifier.Dispatcher, e *deliveryEnv, status types.NotificationStatus) types.Notification {
	t.Helper()
	var last types.Notification
	require.Eventually(t, func() bool {
		require.NoError(t, d.ProcessRetryQueue(context.Background()))
		list := e.notifications(t)
		require.Len(t, list, 1)
		last = list[0]
		return last.Status == status
	}, 5*time.Second, 10*time.Millisecond, "notification never reached %q", status)
	return last
}

func TestEveryDeliveryGetsItsOwnNotificationRecord(t *testing.T) {
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(receiver.Close)
	e := newDeliveryEnv(t, receiver.URL)
	second := e.env.SeedChange(t, "io.example/beta", "Beta", types.ChangeTypeNew, time.Now())

	d, err := notifier.NewDispatcher(webhookConfig(), e.env.DB)
	require.NoError(t, err)

	require.NoError(t, d.Dispatch(context.Background(), e.channel, &e.change))
	require.NoError(t, d.Dispatch(context.Background(), e.channel, &second))

	list := e.notifications(t)
	require.Len(t, list, 2, "each delivery is one history row")
	for _, n := range list {
		assert.Equal(t, types.NotificationStatusSent, n.Status)
		assert.NotNil(t, n.SentAt)
	}
	assert.NotEqual(t, list[0].ID, list[1].ID)
}

func TestAFailedDeliveryIsRetriedFromTheDatabaseAndSucceeds(t *testing.T) {
	srv, hits := receiver(t, http.StatusInternalServerError, http.StatusOK)
	e := newDeliveryEnv(t, srv.URL)
	d, err := notifier.NewDispatcher(webhookConfig(), e.env.DB)
	require.NoError(t, err)

	require.Error(t, d.Dispatch(context.Background(), e.channel, &e.change))

	list := e.notifications(t)
	require.Len(t, list, 1)
	assert.Equal(t, types.NotificationStatusPending, list[0].Status, "a retriable failure waits for its next attempt")
	assert.Equal(t, 1, list[0].Attempts)
	require.NotNil(t, list[0].NextRetry)
	assert.Contains(t, list[0].Error, "500")

	// A new dispatcher stands in for a daemon restart: the queue is the database.
	restarted, err := notifier.NewDispatcher(webhookConfig(), e.env.DB)
	require.NoError(t, err)
	done := processUntil(t, restarted, e, "sent")

	assert.Equal(t, 2, done.Attempts)
	assert.NotNil(t, done.SentAt)
	assert.EqualValues(t, 2, atomic.LoadInt32(hits))
}

func TestARetriableFailureEndsInTheDeadLetterStateAfterTheLastRetry(t *testing.T) {
	srv, hits := receiver(t, http.StatusInternalServerError)
	e := newDeliveryEnv(t, srv.URL)
	d, err := notifier.NewDispatcher(webhookConfig(), e.env.DB) // MaxRetries 2
	require.NoError(t, err)

	require.Error(t, d.Dispatch(context.Background(), e.channel, &e.change))
	dead := processUntil(t, d, e, "dead_letter")

	assert.Equal(t, 3, dead.Attempts, "the first send plus two retries")
	assert.EqualValues(t, 3, atomic.LoadInt32(hits))
	assert.Nil(t, e.notifications(t)[0].SentAt)

	// Nothing more is sent once the notification is dead.
	require.NoError(t, d.ProcessRetryQueue(context.Background()))
	assert.EqualValues(t, 3, atomic.LoadInt32(hits))
}

func TestAnUnreachableTargetFailsOnceAndIsNotRetried(t *testing.T) {
	srv, hits := receiver(t, http.StatusOK)
	e := newDeliveryEnv(t, srv.URL)
	cfg := webhookConfig()
	cfg.AllowPrivateTargets = false // the receiver is on loopback
	d, err := notifier.NewDispatcher(cfg, e.env.DB)
	require.NoError(t, err)

	err = d.Dispatch(context.Background(), e.channel, &e.change)

	require.ErrorIs(t, err, netguard.ErrBlockedTarget)
	list := e.notifications(t)
	require.Len(t, list, 1)
	assert.Equal(t, types.NotificationStatusFailed, list[0].Status, "retrying cannot make a blocked target allowed")
	assert.Nil(t, list[0].NextRetry)
	assert.Zero(t, atomic.LoadInt32(hits))
}

func TestDispatchToADisabledChannelTypeIsLoggedAsDisabledOnThisServer(t *testing.T) {
	e := newDeliveryEnv(t, "http://unused.invalid")
	d, err := notifier.NewDispatcher(config.NotificationsConfig{}, e.env.DB)
	require.NoError(t, err)

	err = d.Dispatch(context.Background(), e.channel, &e.change)

	require.ErrorIs(t, err, notifier.ErrChannelDisabled)
	require.ErrorIs(t, err, notifier.ErrNoSender)
	list := e.notifications(t)
	require.Len(t, list, 1, "the delivery log shows why nothing was sent")
	assert.Equal(t, types.NotificationStatusFailed, list[0].Status)
	assert.Nil(t, list[0].NextRetry, "no retry can make a disabled channel deliver")
	assert.Contains(t, list[0].Error, "disabled on this server")
	assert.Contains(t, list[0].Error, "notifications.webhook.enabled")
}

func TestARetryForAChannelTheOwnerDisabledIsMarkedFailedNotSent(t *testing.T) {
	srv, hits := receiver(t, http.StatusInternalServerError)
	e := newDeliveryEnv(t, srv.URL)
	d, err := notifier.NewDispatcher(webhookConfig(), e.env.DB)
	require.NoError(t, err)
	require.Error(t, d.Dispatch(context.Background(), e.channel, &e.change))

	disabled := *e.channel
	disabled.Enabled = false
	require.NoError(t, e.env.DB.UpdateChannel(context.Background(), &disabled))
	failed := processUntil(t, d, e, "failed")

	assert.Contains(t, failed.Error, "disabled")
	assert.EqualValues(t, 1, atomic.LoadInt32(hits), "a disabled channel is not called again")
}

func TestTheRetryLoopDeliversWithoutBeingCalledByHand(t *testing.T) {
	srv, _ := receiver(t, http.StatusServiceUnavailable, http.StatusOK)
	e := newDeliveryEnv(t, srv.URL)
	d, err := notifier.NewDispatcher(webhookConfig(), e.env.DB)
	require.NoError(t, err)
	require.Error(t, d.Dispatch(context.Background(), e.channel, &e.change))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- d.RunRetryLoop(ctx, 10*time.Millisecond) }()
	t.Cleanup(func() { cancel(); <-done })

	require.Eventually(t, func() bool {
		list := e.notifications(t)
		return len(list) == 1 && list[0].Status == "sent"
	}, 5*time.Second, 10*time.Millisecond)
}

func TestAFailingChannelStopsBeingCalledAndItsNotificationsWait(t *testing.T) {
	srv, hits := receiver(t, http.StatusInternalServerError)
	e := newDeliveryEnv(t, srv.URL)
	cfg := webhookConfig()
	cfg.Delivery.CircuitThreshold = 2
	cfg.Delivery.CircuitTimeout = time.Hour
	d, err := notifier.NewDispatcher(cfg, e.env.DB)
	require.NoError(t, err)

	changes := []types.Change{e.change}
	for _, name := range []string{"io.example/b", "io.example/c"} {
		changes = append(changes, e.env.SeedChange(t, name, name, types.ChangeTypeNew, time.Now()))
	}
	for i := range changes[:2] {
		require.Error(t, d.Dispatch(context.Background(), e.channel, &changes[i]))
	}
	require.EqualValues(t, 2, atomic.LoadInt32(hits))

	err = d.Dispatch(context.Background(), e.channel, &changes[2])

	require.ErrorIs(t, err, notifier.ErrCircuitOpen)
	assert.EqualValues(t, 2, atomic.LoadInt32(hits), "an open circuit must not call the receiver")
	pending := 0
	for _, n := range e.notifications(t) {
		assert.Equal(t, types.NotificationStatusPending, n.Status)
		require.NotNil(t, n.NextRetry)
		if n.Attempts == 0 {
			pending++
			assert.True(t, n.NextRetry.After(time.Now().Add(30*time.Minute)), "waits for the circuit to close, not for a backoff")
		}
	}
	assert.Equal(t, 1, pending, "the skipped notification used no attempt")
}
