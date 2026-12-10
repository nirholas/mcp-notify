// Package notifier provides notification dispatching to various channels.
package notifier

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/sync/semaphore"

	"github.com/nirholas/mcp-notify/internal/config"
	"github.com/nirholas/mcp-notify/internal/db"
	"github.com/nirholas/mcp-notify/internal/netguard"
	"github.com/nirholas/mcp-notify/internal/notifier/discord"
	"github.com/nirholas/mcp-notify/internal/notifier/email"
	"github.com/nirholas/mcp-notify/internal/notifier/slack"
	"github.com/nirholas/mcp-notify/internal/notifier/teams"
	"github.com/nirholas/mcp-notify/internal/notifier/telegram"
	"github.com/nirholas/mcp-notify/internal/notifier/webhook"
	"github.com/nirholas/mcp-notify/pkg/types"
)

var (
	tracer = otel.Tracer("notifier")
	meter  = otel.Meter("notifier")
)

// Common errors
var (
	ErrCircuitOpen = errors.New("circuit breaker is open")
	ErrNoSender    = errors.New("no sender registered for channel type")
)

// Notification states stored in the notifications table.
const (
	statusPending    = "pending"
	statusSent       = "sent"
	statusFailed     = "failed"
	statusDeadLetter = "dead_letter"
)

// Default delivery settings, applied when the configuration leaves a value at zero.
const (
	defaultMaxRetries       = 5
	defaultRetryBaseDelay   = 5 * time.Second
	defaultCircuitThreshold = 5
	defaultCircuitTimeout   = 5 * time.Minute
	maxRetryDelay           = time.Hour
	retryBatchSize          = 100
)

// Sender is the interface for notification senders.
type Sender interface {
	Send(ctx context.Context, channel *types.Channel, change *types.Change) error
	Type() types.ChannelType
}

// CircuitState represents the state of the circuit breaker.
type CircuitState int

const (
	CircuitClosed CircuitState = iota
	CircuitOpen
	CircuitHalfOpen
)

// CircuitBreaker pauses a channel that keeps failing so the daemon stops
// calling a dead endpoint. It opens after threshold consecutive failures,
// lets exactly one probe through once timeout has passed, closes when the
// probe succeeds and reopens when it fails.
type CircuitBreaker struct {
	mu        sync.Mutex
	state     CircuitState
	failures  int
	openedAt  time.Time
	probing   bool
	threshold int
	timeout   time.Duration
	now       func() time.Time
}

// NewCircuitBreaker creates a closed circuit breaker.
func NewCircuitBreaker(threshold int, timeout time.Duration) *CircuitBreaker {
	return &CircuitBreaker{threshold: threshold, timeout: timeout, now: time.Now}
}

// Allow reports whether a delivery may be attempted. A caller that gets true
// must report the outcome with RecordSuccess or RecordFailure, or give the
// permit back with Release.
func (cb *CircuitBreaker) Allow() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case CircuitClosed:
		return true
	case CircuitOpen:
		if cb.now().Sub(cb.openedAt) < cb.timeout {
			return false
		}
		cb.state = CircuitHalfOpen
		cb.probing = true
		return true
	default:
		if cb.probing {
			return false
		}
		cb.probing = true
		return true
	}
}

// RecordSuccess records a successful delivery and closes the circuit.
func (cb *CircuitBreaker) RecordSuccess() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if cb.state != CircuitClosed {
		log.Info().Msg("Circuit breaker closed")
	}
	cb.state = CircuitClosed
	cb.failures = 0
	cb.probing = false
}

// RecordFailure records a failed delivery.
func (cb *CircuitBreaker) RecordFailure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.failures++
	cb.probing = false

	switch {
	case cb.state == CircuitHalfOpen:
		cb.state = CircuitOpen
		cb.openedAt = cb.now()
		log.Warn().Msg("Circuit breaker reopened after a failed probe")
	case cb.state == CircuitClosed && cb.failures >= cb.threshold:
		cb.state = CircuitOpen
		cb.openedAt = cb.now()
		log.Warn().Int("failures", cb.failures).Msg("Circuit breaker opened")
	}
}

// Release gives back a permit from Allow when the delivery said nothing about
// the channel's health (for example a target the server refuses to contact).
func (cb *CircuitBreaker) Release() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.probing = false
}

// State returns the current state of the circuit breaker.
func (cb *CircuitBreaker) State() CircuitState {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.state
}

// RetryAt returns when an open circuit will let a probe through.
func (cb *CircuitBreaker) RetryAt() time.Time {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	return cb.openedAt.Add(cb.timeout)
}

// Dispatcher routes notifications to the appropriate sender, records every
// delivery in the notifications table, retries failures from that table with
// exponential backoff, and pauses channels that keep failing.
type Dispatcher struct {
	senders         map[types.ChannelType]Sender
	emailSender     *email.Sender
	circuitBreakers map[string]*CircuitBreaker // Per-channel circuit breakers
	database        db.Database
	sem             *semaphore.Weighted
	mu              sync.RWMutex

	// Configuration
	maxRetries       int
	baseRetryDelay   time.Duration
	circuitThreshold int
	circuitTimeout   time.Duration

	// Metrics
	notificationsSent   metric.Int64Counter
	notificationsFailed metric.Int64Counter
	notificationLatency metric.Float64Histogram
}

// NewDispatcher creates a new notification dispatcher.
func NewDispatcher(cfg config.NotificationsConfig, database db.Database) (*Dispatcher, error) {
	d := &Dispatcher{
		senders:          make(map[types.ChannelType]Sender),
		circuitBreakers:  make(map[string]*CircuitBreaker),
		database:         database,
		sem:              semaphore.NewWeighted(100), // Max 100 concurrent notifications
		maxRetries:       defaultMaxRetries,
		baseRetryDelay:   defaultRetryBaseDelay,
		circuitThreshold: defaultCircuitThreshold,
		circuitTimeout:   defaultCircuitTimeout,
	}
	if cfg.Delivery.MaxRetries > 0 {
		d.maxRetries = cfg.Delivery.MaxRetries
	}
	if cfg.Delivery.RetryBaseDelay > 0 {
		d.baseRetryDelay = cfg.Delivery.RetryBaseDelay
	}
	if cfg.Delivery.CircuitThreshold > 0 {
		d.circuitThreshold = cfg.Delivery.CircuitThreshold
	}
	if cfg.Delivery.CircuitTimeout > 0 {
		d.circuitTimeout = cfg.Delivery.CircuitTimeout
	}

	// Initialize senders based on config
	if cfg.Discord.Enabled {
		d.senders[types.ChannelDiscord] = discord.NewSender(discord.Config{
			AllowPrivateTargets: cfg.AllowPrivateTargets,
			RateLimit:           cfg.Discord.RateLimit,
			RetryAttempts:       cfg.Discord.RetryAttempts,
			RetryDelay:          cfg.Discord.RetryDelay,
		})
	}

	if cfg.Slack.Enabled {
		d.senders[types.ChannelSlack] = slack.NewSender(slack.Config{
			AllowPrivateTargets: cfg.AllowPrivateTargets,
			RateLimit:           cfg.Slack.RateLimit,
			RetryAttempts:       cfg.Slack.RetryAttempts,
			RetryDelay:          cfg.Slack.RetryDelay,
		})
	}

	if cfg.Email.Enabled {
		emailSender, err := email.NewSender(email.Config{
			SMTPHost:      cfg.Email.SMTP.Host,
			SMTPPort:      cfg.Email.SMTP.Port,
			SMTPUsername:  cfg.Email.SMTP.Username,
			SMTPPassword:  cfg.Email.SMTP.Password,
			FromAddress:   cfg.Email.SMTP.From,
			TLS:           cfg.Email.SMTP.TLS,
			RetryAttempts: cfg.Email.RetryAttempts,
			RetryDelay:    cfg.Email.RetryDelay,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to create email sender: %w", err)
		}
		d.senders[types.ChannelEmail] = emailSender
		d.emailSender = emailSender
	}

	if cfg.Webhook.Enabled {
		d.senders[types.ChannelWebhook] = webhook.NewSender(webhook.Config{
			AllowPrivateTargets: cfg.AllowPrivateTargets,
			Timeout:             cfg.Webhook.Timeout,
			RetryAttempts:       cfg.Webhook.RetryAttempts,
			RetryDelay:          cfg.Webhook.RetryDelay,
			MaxBodySize:         cfg.Webhook.MaxBodySize,
		})
	}

	// Initialize Telegram sender (always enabled, requires config per channel)
	d.senders[types.ChannelTelegram] = telegram.NewSender(telegram.Config{
		RetryAttempts: 3,
		RetryDelay:    time.Second * 2,
	})

	// Initialize Teams sender (always enabled, requires config per channel)
	d.senders[types.ChannelTeams] = teams.NewSender(teams.Config{
		AllowPrivateTargets: cfg.AllowPrivateTargets,
		RetryAttempts:       3,
		RetryDelay:          time.Second * 2,
	})

	// Initialize metrics
	d.initMetrics()

	log.Info().
		Int("sender_count", len(d.senders)).
		Msg("Notification dispatcher initialized")

	return d, nil
}

func (d *Dispatcher) initMetrics() {
	var err error

	d.notificationsSent, err = meter.Int64Counter("notifications.sent.total",
		metric.WithDescription("Total notifications sent successfully"),
	)
	if err != nil {
		log.Warn().Err(err).Msg("Failed to create notifications sent metric")
	}

	d.notificationsFailed, err = meter.Int64Counter("notifications.failed.total",
		metric.WithDescription("Total notifications that failed to send"),
	)
	if err != nil {
		log.Warn().Err(err).Msg("Failed to create notifications failed metric")
	}

	d.notificationLatency, err = meter.Float64Histogram("notifications.latency_seconds",
		metric.WithDescription("Notification sending latency in seconds"),
	)
	if err != nil {
		log.Warn().Err(err).Msg("Failed to create notification latency metric")
	}
}

// updateChannelStats updates the channel's delivery statistics.
func (d *Dispatcher) updateChannelStats(ctx context.Context, channel *types.Channel, success bool) error {
	now := time.Now().UTC()
	if success {
		channel.SuccessCount++
		channel.LastSuccess = &now
	} else {
		channel.FailureCount++
		channel.LastFailure = &now
	}

	return d.database.UpdateChannel(ctx, channel)
}

// GetSupportedChannels returns the list of enabled channel types.
func (d *Dispatcher) GetSupportedChannels() []types.ChannelType {
	d.mu.RLock()
	defer d.mu.RUnlock()

	channels := make([]types.ChannelType, 0, len(d.senders))
	for ct := range d.senders {
		channels = append(channels, ct)
	}
	return channels
}

// TestChannel sends a test notification through the channel's real sender and
// returns the sender's outcome. A test message is not a registry change, so it
// is not persisted as a notification and does not touch the channel's delivery
// counters or circuit breaker.
func (d *Dispatcher) TestChannel(ctx context.Context, channel *types.Channel) error {
	d.mu.RLock()
	sender, ok := d.senders[channel.Type]
	d.mu.RUnlock()
	if !ok {
		return d.CheckChannel(channel.Type)
	}

	testChange := &types.Change{
		ID:         uuid.New(),
		ServerName: "test/mcp-server",
		ChangeType: types.ChangeTypeNew,
		NewVersion: "1.0.0",
		Server: &types.Server{
			Name:        "test/mcp-server",
			Description: "This is a test notification from MCP Notify",
		},
		DetectedAt: time.Now().UTC(),
	}

	return sender.Send(ctx, channel, testChange)
}

// retriable reports whether sending the same notification again could succeed.
// A channel type with no sender and a target the server refuses to contact will
// fail identically every time.
func retriable(err error) bool {
	return !errors.Is(err, ErrNoSender) && !errors.Is(err, netguard.ErrBlockedTarget)
}

// backoff is the wait after the given number of failed sends: the base delay
// doubled for each earlier failure, capped at one hour.
func (d *Dispatcher) backoff(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	delay := d.baseRetryDelay
	for i := 1; i < attempts; i++ {
		delay *= 2
		if delay >= maxRetryDelay {
			return maxRetryDelay
		}
	}
	if delay > maxRetryDelay {
		return maxRetryDelay
	}
	return delay
}

func (d *Dispatcher) senderFor(channelType types.ChannelType) (Sender, error) {
	d.mu.RLock()
	sender, ok := d.senders[channelType]
	d.mu.RUnlock()
	if !ok {
		return nil, d.CheckChannel(channelType)
	}
	return sender, nil
}

// Dispatch sends a notification for a change through a channel and records the
// outcome. A failed send that can be retried is stored as pending with the time
// of its next attempt; RunRetryLoop sends it again from the database. The
// returned error describes this attempt only.
func (d *Dispatcher) Dispatch(ctx context.Context, channel *types.Channel, change *types.Change) error {
	ctx, span := tracer.Start(ctx, "Dispatch",
		trace.WithAttributes(
			attribute.String("channel_type", string(channel.Type)),
			attribute.String("server_name", change.ServerName),
		),
	)
	defer span.End()

	notification := &types.Notification{
		ID:             uuid.New(),
		SubscriptionID: channel.SubscriptionID,
		ChannelID:      channel.ID,
		ChangeID:       change.ID,
		Status:         statusPending,
		CreatedAt:      time.Now().UTC(),
	}

	sender, err := d.senderFor(channel.Type)
	if err != nil {
		// Nothing can deliver this, now or on a retry. The delivery log says
		// why, so the subscriber is not left guessing why nothing arrived.
		notification.Status = statusFailed
		notification.Error = err.Error()
		d.persist(ctx, notification, true)
		span.RecordError(err)
		return err
	}
	err = d.attempt(ctx, sender, channel, change, notification, true)
	if err != nil {
		span.RecordError(err)
	}
	return err
}

// attempt makes one delivery attempt for a notification and stores the result:
// inserted when it is new, updated when it is a retry. An open circuit skips
// the send, uses no attempt, and parks the notification until the circuit
// would let a probe through.
func (d *Dispatcher) attempt(ctx context.Context, sender Sender, channel *types.Channel, change *types.Change, n *types.Notification, isNew bool) error {
	if err := d.sem.Acquire(ctx, 1); err != nil {
		return fmt.Errorf("failed to acquire semaphore: %w", err)
	}
	defer d.sem.Release(1)

	start := time.Now()
	defer func() {
		if d.notificationLatency != nil {
			d.notificationLatency.Record(ctx, time.Since(start).Seconds(),
				metric.WithAttributes(attribute.String("channel_type", string(channel.Type))),
			)
		}
	}()

	cb := d.getCircuitBreaker(channel.ID.String())
	if !cb.Allow() {
		retryAt := cb.RetryAt()
		n.Status = statusPending
		n.NextRetry = &retryAt
		n.Error = ErrCircuitOpen.Error()
		d.persist(ctx, n, isNew)
		log.Warn().
			Str("channel_id", channel.ID.String()).
			Time("retry_at", retryAt).
			Msg("Channel paused by circuit breaker, notification waits")
		return ErrCircuitOpen
	}

	sendErr := sender.Send(ctx, channel, change)
	n.Attempts++

	switch {
	case sendErr == nil:
		cb.RecordSuccess()
		now := time.Now().UTC()
		n.Status = statusSent
		n.SentAt = &now
		n.NextRetry = nil
		n.Error = ""
		if d.notificationsSent != nil {
			d.notificationsSent.Add(ctx, 1,
				metric.WithAttributes(attribute.String("channel_type", string(channel.Type))),
			)
		}
		log.Debug().
			Str("channel_type", string(channel.Type)).
			Str("server_name", change.ServerName).
			Msg("Notification sent successfully")

	case !retriable(sendErr):
		cb.Release()
		n.Status = statusFailed
		n.NextRetry = nil
		n.Error = sendErr.Error()

	case n.Attempts > d.maxRetries:
		cb.RecordFailure()
		n.Status = statusDeadLetter
		n.NextRetry = nil
		n.Error = sendErr.Error()
		log.Error().
			Err(sendErr).
			Str("channel_id", channel.ID.String()).
			Int("attempts", n.Attempts).
			Msg("Notification gave up after the last retry")

	default:
		cb.RecordFailure()
		next := time.Now().UTC().Add(d.backoff(n.Attempts))
		n.Status = statusPending
		n.NextRetry = &next
		n.Error = sendErr.Error()
	}

	if sendErr != nil {
		if d.notificationsFailed != nil {
			d.notificationsFailed.Add(ctx, 1,
				metric.WithAttributes(attribute.String("channel_type", string(channel.Type))),
			)
		}
		log.Error().
			Err(sendErr).
			Str("channel_type", string(channel.Type)).
			Str("server_name", change.ServerName).
			Str("status", n.Status).
			Msg("Failed to send notification")
	}

	d.persist(ctx, n, isNew)

	if err := d.updateChannelStats(ctx, channel, sendErr == nil); err != nil {
		log.Error().Err(err).Msg("Failed to update channel stats")
	}

	return sendErr
}

// persist writes a notification record, logging rather than failing the
// delivery when the database is unavailable.
func (d *Dispatcher) persist(ctx context.Context, n *types.Notification, isNew bool) {
	var err error
	if isNew {
		err = d.database.SaveNotification(ctx, n)
	} else {
		err = d.database.UpdateNotification(ctx, n)
	}
	if err != nil {
		log.Error().Err(err).Str("notification_id", n.ID.String()).Msg("Failed to record notification")
	}
}

// ProcessRetryQueue sends every pending notification whose retry time has
// arrived. The queue is the notifications table, so it survives restarts.
func (d *Dispatcher) ProcessRetryQueue(ctx context.Context) error {
	pending, err := d.database.GetPendingNotifications(ctx, retryBatchSize)
	if err != nil {
		return fmt.Errorf("failed to load pending notifications: %w", err)
	}

	for i := range pending {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		d.retry(ctx, &pending[i])
	}
	return nil
}

// retry sends one pending notification again, or marks it failed when what it
// was for no longer exists.
func (d *Dispatcher) retry(ctx context.Context, n *types.Notification) {
	giveUp := func(reason string) {
		n.Status = statusFailed
		n.NextRetry = nil
		n.Error = reason
		d.persist(ctx, n, false)
	}

	channel, err := d.database.GetChannelByID(ctx, n.ChannelID)
	if err != nil {
		log.Error().Err(err).Str("notification_id", n.ID.String()).Msg("Failed to load channel for retry")
		return
	}
	if channel == nil || !channel.Enabled {
		giveUp("channel no longer exists or was disabled")
		return
	}
	change, err := d.database.GetChangeByID(ctx, n.ChangeID)
	if err != nil {
		log.Error().Err(err).Str("notification_id", n.ID.String()).Msg("Failed to load change for retry")
		return
	}
	if change == nil {
		giveUp("change no longer exists")
		return
	}
	sender, err := d.senderFor(channel.Type)
	if err != nil {
		giveUp(err.Error())
		return
	}

	_ = d.attempt(ctx, sender, channel, change, n, false)
}

// RunRetryLoop calls ProcessRetryQueue every interval until ctx is cancelled.
func (d *Dispatcher) RunRetryLoop(ctx context.Context, interval time.Duration) error {
	log.Info().Dur("interval", interval).Msg("Starting notification retry loop")
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := d.ProcessRetryQueue(ctx); err != nil && ctx.Err() == nil {
				log.Error().Err(err).Msg("Retry loop failed to process the queue")
			}
		}
	}
}

// SendDigest emails one digest of changes to an email channel. It shares the
// channel's circuit breaker and delivery counters with immediate sends.
func (d *Dispatcher) SendDigest(ctx context.Context, channel *types.Channel, changes []types.Change, frequency types.DigestFrequency) error {
	if d.emailSender == nil {
		return d.CheckChannel(types.ChannelEmail)
	}

	cb := d.getCircuitBreaker(channel.ID.String())
	if !cb.Allow() {
		return ErrCircuitOpen
	}

	err := d.emailSender.SendDigestToChannel(ctx, channel, changes, frequency)
	if err != nil {
		cb.RecordFailure()
	} else {
		cb.RecordSuccess()
	}
	if statsErr := d.updateChannelStats(ctx, channel, err == nil); statsErr != nil {
		log.Error().Err(statsErr).Msg("Failed to update channel stats")
	}
	return err
}

// IsDigestChannel reports whether a channel collects changes into a periodic
// digest instead of notifying on every change.
func IsDigestChannel(channel *types.Channel) bool {
	if channel.Type != types.ChannelEmail {
		return false
	}
	switch channel.Config.EmailDigest {
	case types.DigestHourly, types.DigestDaily, types.DigestWeekly:
		return true
	}
	return false
}

// getCircuitBreaker gets or creates a circuit breaker for a channel.
func (d *Dispatcher) getCircuitBreaker(channelID string) *CircuitBreaker {
	d.mu.Lock()
	defer d.mu.Unlock()

	if cb, exists := d.circuitBreakers[channelID]; exists {
		return cb
	}

	cb := NewCircuitBreaker(d.circuitThreshold, d.circuitTimeout)
	d.circuitBreakers[channelID] = cb
	return cb
}

// GetCircuitBreakerState returns the state of a channel's circuit breaker.
func (d *Dispatcher) GetCircuitBreakerState(channelID string) CircuitState {
	return d.getCircuitBreaker(channelID).State()
}
