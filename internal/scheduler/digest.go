// Package scheduler provides scheduled task execution.
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/robfig/cron/v3"
	"github.com/rs/zerolog/log"

	"github.com/nirholas/mcp-notify/internal/db"
	"github.com/nirholas/mcp-notify/internal/diff"
	"github.com/nirholas/mcp-notify/internal/notifier"
	"github.com/nirholas/mcp-notify/pkg/types"
)

// Config holds scheduler configuration.
type Config struct {
	Database   db.Database
	Dispatcher *notifier.Dispatcher
}

// DigestScheduler handles scheduled digest email delivery.
type DigestScheduler struct {
	db         db.Database
	dispatcher *notifier.Dispatcher
}

// NewDigestScheduler creates a new digest scheduler.
func NewDigestScheduler(cfg Config) *DigestScheduler {
	return &DigestScheduler{
		db:         cfg.Database,
		dispatcher: cfg.Dispatcher,
	}
}

// Run starts the scheduler and blocks until ctx ends. Each call builds its own
// schedule, so a replica that stops and later leads again does not end up with
// every job twice.
func (s *DigestScheduler) Run(ctx context.Context) error {
	log.Info().Msg("Starting digest scheduler")
	c := cron.New(cron.WithSeconds())

	// Schedule hourly digest (at minute 0)
	_, err := c.AddFunc("0 0 * * * *", func() {
		s.sendDigests(context.Background(), types.DigestHourly)
	})
	if err != nil {
		return err
	}

	// Schedule daily digest (at 9:00 AM UTC)
	_, err = c.AddFunc("0 0 9 * * *", func() {
		s.sendDigests(context.Background(), types.DigestDaily)
	})
	if err != nil {
		return err
	}

	// Schedule weekly digest (Sunday at 9:00 AM UTC)
	_, err = c.AddFunc("0 0 9 * * 0", func() {
		s.sendDigests(context.Background(), types.DigestWeekly)
	})
	if err != nil {
		return err
	}

	// Schedule cleanup (daily at 3:00 AM UTC)
	_, err = c.AddFunc("0 0 3 * * *", func() {
		s.cleanup(context.Background())
	})
	if err != nil {
		return err
	}

	c.Start()

	// Wait for context cancellation
	<-ctx.Done()

	log.Info().Msg("Stopping digest scheduler")
	cronCtx := c.Stop()
	<-cronCtx.Done()

	return ctx.Err()
}

// digestChangeLimit caps how many changes one digest run reads. A run that hits
// the cap logs a warning, because the oldest changes of the window are cut.
const digestChangeLimit = 5000

// digestWindow is how far back a digest of the given frequency looks. Each
// frequency runs on a fixed cron schedule and covers the period ending now, so
// a window that passes while the daemon is down is not sent afterwards.
func digestWindow(frequency types.DigestFrequency) (time.Duration, bool) {
	switch frequency {
	case types.DigestHourly:
		return time.Hour, true
	case types.DigestDaily:
		return 24 * time.Hour, true
	case types.DigestWeekly:
		return 7 * 24 * time.Hour, true
	}
	return 0, false
}

// sendDigests sends the digest emails for one frequency and logs the outcome.
func (s *DigestScheduler) sendDigests(ctx context.Context, frequency types.DigestFrequency) {
	if err := s.sendDigestsTo(ctx, frequency); err != nil {
		log.Error().Err(err).Str("frequency", string(frequency)).Msg("Digest run finished with failures")
	}
}

// sendDigestsTo emails every enabled email channel set to this frequency the
// changes of the window that match its subscription's filters. A channel with
// no matching change is skipped. It tries every channel and returns the
// failures together, each naming the address it could not reach.
func (s *DigestScheduler) sendDigestsTo(ctx context.Context, frequency types.DigestFrequency) error {
	window, ok := digestWindow(frequency)
	if !ok {
		return fmt.Errorf("unknown digest frequency %q", frequency)
	}
	log.Info().Str("frequency", string(frequency)).Msg("Sending digests")

	changes, err := s.db.GetChangesSince(ctx, time.Now().UTC().Add(-window), digestChangeLimit)
	if err != nil {
		return fmt.Errorf("failed to get changes for digest: %w", err)
	}
	if len(changes) == 0 {
		log.Debug().Str("frequency", string(frequency)).Msg("No changes for digest")
		return nil
	}
	if len(changes) >= digestChangeLimit {
		log.Warn().Int("limit", digestChangeLimit).Msg("Digest window has more changes than one run reads; the oldest are left out")
	}

	subscriptions, err := s.db.GetActiveSubscriptions(ctx)
	if err != nil {
		return fmt.Errorf("failed to get subscriptions for digest: %w", err)
	}

	var failures []error
	for _, sub := range subscriptions {
		channels, err := s.db.GetChannelsForSubscription(ctx, sub.ID)
		if err != nil {
			failures = append(failures, fmt.Errorf("subscription %s: failed to get channels: %w", sub.ID, err))
			continue
		}

		for i := range channels {
			channel := &channels[i]
			if channel.Type != types.ChannelEmail || !channel.Enabled || channel.Config.EmailDigest != frequency {
				continue
			}

			matching := filterChangesForSubscription(changes, sub.Filters)
			if len(matching) == 0 {
				continue
			}

			if err := s.dispatcher.SendDigest(ctx, channel, matching, frequency); err != nil {
				failures = append(failures, fmt.Errorf("digest to %s (subscription %s): %w", channel.Config.EmailAddress, sub.ID, err))
				continue
			}
			log.Info().
				Str("subscription", sub.ID.String()).
				Str("email", channel.Config.EmailAddress).
				Int("changes", len(matching)).
				Msg("Sent digest email")
		}
	}

	return errors.Join(failures...)
}

// filterChangesForSubscription keeps the changes a subscription's filters match.
func filterChangesForSubscription(changes []types.Change, filter types.SubscriptionFilter) []types.Change {
	var matching []types.Change
	for _, change := range changes {
		if diff.MatchesFilter(change, filter) {
			matching = append(matching, change)
		}
	}
	return matching
}

// cleanup performs scheduled cleanup tasks.
func (s *DigestScheduler) cleanup(ctx context.Context) {
	log.Info().Msg("Running scheduled cleanup")

	// Delete snapshots older than 30 days
	cutoff := time.Now().Add(-30 * 24 * time.Hour)
	if err := s.db.DeleteOldSnapshots(ctx, cutoff); err != nil {
		log.Error().Err(err).Msg("Failed to delete old snapshots")
	}

	// Notification cleanup and rate limit reset handled by database TTLs
	// PostgreSQL: handled via scheduled VACUUM
	// Redis: handled via key TTLs
}
