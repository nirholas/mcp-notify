// Package handlers provides HTTP request handlers for the API.
package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/gorilla/feeds"
	"github.com/rs/zerolog/log"

	apimiddleware "github.com/nirholas/mcp-notify/internal/api/middleware"
	"github.com/nirholas/mcp-notify/internal/db"
	"github.com/nirholas/mcp-notify/internal/netguard"
	"github.com/nirholas/mcp-notify/internal/notifier"
	"github.com/nirholas/mcp-notify/internal/registry"
	"github.com/nirholas/mcp-notify/internal/subscription"
	"github.com/nirholas/mcp-notify/pkg/types"
)

// ChannelTester sends a test message through a notification channel's real
// sender and returns the sender's outcome.
type ChannelTester interface {
	TestChannel(ctx context.Context, channel *types.Channel) error
}

// ChannelChecker reports whether the server can deliver to a channel type. The
// error names the type and the setting that turns it on, and is shown to the
// subscriber as is.
type ChannelChecker interface {
	CheckChannel(channelType types.ChannelType) error
}

// maxChangesLimit is the largest page GET /changes will return.
const maxChangesLimit = 500

const (
	defaultFeedItems       = 100
	defaultFeedTitle       = "MCP Registry Changes"
	defaultFeedDescription = "Recent changes in the MCP Registry"
)

// FeedConfig controls the RSS, Atom and JSON feeds.
type FeedConfig struct {
	// Disabled turns the three feed routes into 404s.
	Disabled bool
	// ItemsPerFeed caps the items in a feed. Zero means 100.
	ItemsPerFeed int
	// Title and Description label the feed. Empty means the built-in text.
	Title       string
	Description string
	// BaseURL is the public address readers reach this deployment at. When
	// set it is the feed's link; otherwise the link is the registry's.
	BaseURL string
}

// Config holds handler dependencies.
type Config struct {
	ChannelTester   ChannelTester
	ChannelChecker  ChannelChecker
	Feed            FeedConfig
	Database        db.Database
	Cache           db.Cache
	SubscriptionMgr *subscription.Manager
	RegistryClient  *registry.Client
	Version         string
	OpenAPISpec     []byte
	// PollInterval is reported by GET /stats so a client can show how often
	// the registry is checked.
	PollInterval time.Duration
	// AllowPrivateTargets lets webhook tests and channel URLs point at
	// loopback, private and link-local addresses. Off by default.
	AllowPrivateTargets bool
}

// Handlers contains all HTTP handlers.
type Handlers struct {
	db              db.Database
	cache           db.Cache
	subscriptionMgr *subscription.Manager
	registryClient  *registry.Client
	channelTester   ChannelTester
	channelChecker  ChannelChecker
	feed            FeedConfig
	validate        *validator.Validate
	version         string
	openAPISpec     []byte
	pollInterval    time.Duration
	// webhookClient sends the webhook test and refuses blocked addresses.
	webhookClient       *http.Client
	allowPrivateTargets bool
}

// New creates a new Handlers instance.
func New(cfg Config) *Handlers {
	version := cfg.Version
	if version == "" {
		version = "dev"
	}
	return &Handlers{
		db:              cfg.Database,
		cache:           cfg.Cache,
		subscriptionMgr: cfg.SubscriptionMgr,
		registryClient:  cfg.RegistryClient,
		channelTester:   cfg.ChannelTester,
		channelChecker:  cfg.ChannelChecker,
		feed:            cfg.Feed,
		validate:        validator.New(),
		version:         version,
		openAPISpec:     cfg.OpenAPISpec,
		pollInterval:    cfg.PollInterval,

		webhookClient:       netguard.New(10*time.Second, cfg.AllowPrivateTargets),
		allowPrivateTargets: cfg.AllowPrivateTargets,
	}
}

// checkChannelTargets rejects channel URLs that point at the server's own
// network, so a subscriber learns at subscribe time why a channel can never
// deliver. The senders enforce the same rule again when they connect.
func (h *Handlers) checkChannelTargets(channels []types.ChannelRequest) error {
	if h.allowPrivateTargets {
		return nil
	}
	for _, ch := range channels {
		urls := map[string]string{
			"webhook_url":       ch.Config.DiscordWebhookURL,
			"slack_webhook_url": ch.Config.SlackWebhookURL,
			"url":               ch.Config.WebhookURL,
			"teams_webhook_url": ch.Config.TeamsWebhookURL,
		}
		for field, raw := range urls {
			if raw == "" {
				continue
			}
			if err := netguard.ValidateURL(raw); err != nil {
				return fmt.Errorf("%s: %w", field, err)
			}
		}
	}
	return nil
}

// checkChannelTypes rejects channel types the server cannot deliver, so a
// subscriber learns at subscribe time which setting is off instead of finding
// out from a failed delivery.
func (h *Handlers) checkChannelTypes(channels []types.ChannelRequest) error {
	if h.channelChecker == nil {
		return nil
	}
	for _, ch := range channels {
		if err := h.channelChecker.CheckChannel(ch.Type); err != nil {
			return err
		}
	}
	return nil
}

// Health returns the health status.
func (h *Handlers) Health(w http.ResponseWriter, r *http.Request) {
	response := types.HealthResponse{
		Status:    "healthy",
		Version:   h.version,
		Timestamp: time.Now().UTC(),
		Checks:    make(map[string]string),
	}

	// Check database
	if err := h.db.Ping(r.Context()); err != nil {
		response.Checks["database"] = "unhealthy"
		response.Status = "degraded"
	} else {
		response.Checks["database"] = "healthy"
	}

	// Check registry
	if err := h.registryClient.HealthCheck(r.Context()); err != nil {
		response.Checks["registry"] = "unhealthy"
	} else {
		response.Checks["registry"] = "healthy"
	}

	status := http.StatusOK
	if response.Status != "healthy" {
		status = http.StatusServiceUnavailable
	}

	writeJSON(w, status, response)
}

// Ready returns readiness status.
func (h *Handlers) Ready(w http.ResponseWriter, r *http.Request) {
	if err := h.db.Ping(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "Database not ready", "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

// GetStats returns service statistics.
func (h *Handlers) GetStats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.db.GetStats(r.Context())
	if err != nil {
		log.Error().Err(err).Msg("Failed to get stats")
		writeError(w, http.StatusInternalServerError, "Failed to get stats", "")
		return
	}
	stats.PollIntervalSeconds = int(h.pollInterval / time.Second)
	writeJSON(w, http.StatusOK, stats)
}

// CreateSubscription creates a new subscription.
func (h *Handlers) CreateSubscription(w http.ResponseWriter, r *http.Request) {
	var req types.CreateSubscriptionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body", "")
		return
	}

	if err := h.validate.Struct(req); err != nil {
		writeError(w, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}

	if err := h.checkChannelTypes(req.Channels); err != nil {
		writeError(w, http.StatusBadRequest, "Channel type not enabled", err.Error())
		return
	}

	if err := h.checkChannelTargets(req.Channels); err != nil {
		writeError(w, http.StatusBadRequest, "Channel target not allowed", err.Error())
		return
	}

	// Create subscription
	sub, apiKey, err := h.subscriptionMgr.Create(r.Context(), req)
	if err != nil {
		log.Error().Err(err).Msg("Failed to create subscription")
		writeError(w, http.StatusInternalServerError, "Failed to create subscription", "")
		return
	}

	// Return subscription with API key (only shown once)
	response := types.SubscriptionResponse{
		Subscription: *sub,
		APIKey:       apiKey,
	}

	writeJSON(w, http.StatusCreated, response)
}

// ListSubscriptions returns the subscription that the request's API key
// belongs to. Subscriptions are owned by their key, so a caller can never list
// anyone else's. The route is wrapped in AuthenticateAPIKey.
func (h *Handlers) ListSubscriptions(w http.ResponseWriter, r *http.Request) {
	sub, ok := subscriptionFromRequest(w, r)
	if !ok {
		return
	}

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if offset < 0 {
		offset = 0
	}

	subscriptions := []types.Subscription{*sub}
	if offset > 0 {
		subscriptions = []types.Subscription{}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"subscriptions": subscriptions,
		"total":         1,
		"limit":         limit,
		"offset":        offset,
	})
}

// GetSubscription returns a single subscription.
func (h *Handlers) GetSubscription(w http.ResponseWriter, r *http.Request) {
	sub, ok := subscriptionFromRequest(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, sub)
}

// UpdateSubscription updates a subscription.
func (h *Handlers) UpdateSubscription(w http.ResponseWriter, r *http.Request) {
	sub, ok := subscriptionFromRequest(w, r)
	if !ok {
		return
	}

	var req types.UpdateSubscriptionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body", "")
		return
	}

	if err := h.validate.Struct(req); err != nil {
		writeError(w, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}

	if err := h.checkChannelTypes(req.Channels); err != nil {
		writeError(w, http.StatusBadRequest, "Channel type not enabled", err.Error())
		return
	}

	if err := h.checkChannelTargets(req.Channels); err != nil {
		writeError(w, http.StatusBadRequest, "Channel target not allowed", err.Error())
		return
	}

	updated, err := h.subscriptionMgr.Update(r.Context(), sub.ID, req)
	if err != nil {
		log.Error().Err(err).Msg("Failed to update subscription")
		writeError(w, http.StatusInternalServerError, "Failed to update subscription", "")
		return
	}

	writeJSON(w, http.StatusOK, updated)
}

// DeleteSubscription deletes a subscription.
func (h *Handlers) DeleteSubscription(w http.ResponseWriter, r *http.Request) {
	sub, ok := subscriptionFromRequest(w, r)
	if !ok {
		return
	}

	if err := h.subscriptionMgr.Delete(r.Context(), sub.ID); err != nil {
		log.Error().Err(err).Msg("Failed to delete subscription")
		writeError(w, http.StatusInternalServerError, "Failed to delete subscription", "")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// PauseSubscription pauses a subscription.
func (h *Handlers) PauseSubscription(w http.ResponseWriter, r *http.Request) {
	sub, ok := subscriptionFromRequest(w, r)
	if !ok {
		return
	}

	if err := h.subscriptionMgr.Pause(r.Context(), sub.ID); err != nil {
		log.Error().Err(err).Msg("Failed to pause subscription")
		writeError(w, http.StatusInternalServerError, "Failed to pause subscription", "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "paused"})
}

// ResumeSubscription resumes a paused subscription.
func (h *Handlers) ResumeSubscription(w http.ResponseWriter, r *http.Request) {
	sub, ok := subscriptionFromRequest(w, r)
	if !ok {
		return
	}

	if err := h.subscriptionMgr.Resume(r.Context(), sub.ID); err != nil {
		log.Error().Err(err).Msg("Failed to resume subscription")
		writeError(w, http.StatusInternalServerError, "Failed to resume subscription", "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "active"})
}

// channelTestResult is the outcome of one channel's test message.
type channelTestResult struct {
	ChannelID uuid.UUID         `json:"channel_id"`
	Type      types.ChannelType `json:"type"`
	Success   bool              `json:"success"`
	// Disabled is true when the server has this channel type switched off,
	// as opposed to the channel's own target failing.
	Disabled bool   `json:"disabled,omitempty"`
	Error    string `json:"error,omitempty"`
}

// channelTestTimeout bounds how long one channel may take to accept a test
// message, so a hung receiver cannot hold the request open.
const channelTestTimeout = 15 * time.Second

// TestSubscription sends a real test notification through every channel of the
// subscription and reports each channel's outcome.
func (h *Handlers) TestSubscription(w http.ResponseWriter, r *http.Request) {
	sub, ok := subscriptionFromRequest(w, r)
	if !ok {
		return
	}

	if h.channelTester == nil {
		writeError(w, http.StatusServiceUnavailable, "Notification dispatcher is not available", "")
		return
	}

	results := make([]channelTestResult, 0, len(sub.Channels))
	allOK := true
	for i := range sub.Channels {
		channel := &sub.Channels[i]
		result := channelTestResult{ChannelID: channel.ID, Type: channel.Type, Success: true}

		ctx, cancel := context.WithTimeout(r.Context(), channelTestTimeout)
		err := h.channelTester.TestChannel(ctx, channel)
		cancel()
		if err != nil {
			result.Success = false
			result.Disabled = errors.Is(err, notifier.ErrChannelDisabled)
			result.Error = err.Error()
			allOK = false
		}
		results = append(results, result)
	}

	message := "Test notification delivered to every channel"
	switch {
	case len(results) == 0:
		message = "Subscription has no channels to test"
	case !allOK:
		message = "One or more channels failed the test notification"
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message": message,
		"success": allOK,
		"results": results,
	})
}

// GetSubscriptionNotifications returns notifications for a subscription.
func (h *Handlers) GetSubscriptionNotifications(w http.ResponseWriter, r *http.Request) {
	sub, ok := subscriptionFromRequest(w, r)
	if !ok {
		return
	}

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	notifications, err := h.db.GetNotificationsForSubscription(r.Context(), sub.ID, limit)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get notifications")
		writeError(w, http.StatusInternalServerError, "Failed to get notifications", "")
		return
	}

	writeJSON(w, http.StatusOK, notifications)
}

// ListChanges returns recent changes.
func (h *Handlers) ListChanges(w http.ResponseWriter, r *http.Request) {
	// Parse query parameters
	sinceStr := r.URL.Query().Get("since")
	var since time.Time
	if sinceStr != "" {
		var err error
		since, err = time.Parse(time.RFC3339, sinceStr)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Invalid 'since' parameter", "Expected RFC3339 format")
			return
		}
	} else if r.URL.Query().Get("server") == "" {
		since = time.Now().Add(-24 * time.Hour) // Default to last 24 hours
	}
	// With a server filter and no `since`, the zero time keeps the whole
	// history: asking for one server's changes is a history request, not a
	// feed of the last day.

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > maxChangesLimit {
		limit = 100
	}

	serverFilter := r.URL.Query().Get("server")
	typeFilter := types.ChangeType(r.URL.Query().Get("type"))
	switch typeFilter {
	case "", types.ChangeTypeNew, types.ChangeTypeUpdated, types.ChangeTypeRemoved:
	default:
		writeError(w, http.StatusBadRequest, "Invalid 'type' parameter", "Expected one of: new, updated, removed")
		return
	}

	namespace := strings.TrimSpace(r.URL.Query().Get("namespace"))
	keywords := types.SplitKeywords(r.URL.Query().Get("keywords"))

	// The store applies the limit before the type, namespace and keyword
	// filters, so any of them reads the maximum page and trims to the
	// requested limit afterwards.
	fetch := limit
	if typeFilter != "" || namespace != "" || len(keywords) > 0 {
		fetch = maxChangesLimit
	}

	var changes []types.Change
	var err error
	if serverFilter != "" {
		changes, err = h.db.GetChangesForServer(r.Context(), serverFilter, fetch)
	} else {
		changes, err = h.db.GetChangesSince(r.Context(), since, fetch)
	}
	if err != nil {
		log.Error().Err(err).Msg("Failed to get changes")
		writeError(w, http.StatusInternalServerError, "Failed to get changes", "")
		return
	}

	filtered := make([]types.Change, 0, len(changes))
	for _, c := range changes {
		if c.DetectedAt.Before(since) {
			continue
		}
		if typeFilter != "" && c.ChangeType != typeFilter {
			continue
		}
		if namespace != "" && !types.MatchNamespace(c.ServerName, namespace) {
			continue
		}
		if len(keywords) > 0 && !types.MatchKeywords(c.ServerName, serverDescription(&c), keywords) {
			continue
		}
		filtered = append(filtered, c)
		if len(filtered) == limit {
			break
		}
	}
	changes = filtered

	writeJSON(w, http.StatusOK, types.ChangesResponse{
		Changes:    changes,
		TotalCount: len(changes),
	})
}

func serverDescription(c *types.Change) string {
	if c.Server == nil {
		return ""
	}
	return c.Server.Description
}

// GetChange returns a single change.
func (h *Handlers) GetChange(w http.ResponseWriter, r *http.Request) {
	changeID := chi.URLParam(r, "changeID")
	id, err := uuid.Parse(changeID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid change ID", "")
		return
	}

	change, err := h.db.GetChangeByID(r.Context(), id)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get change")
		writeError(w, http.StatusInternalServerError, "Failed to get change", "")
		return
	}

	if change == nil {
		writeError(w, http.StatusNotFound, "Change not found", "")
		return
	}

	writeJSON(w, http.StatusOK, change)
}

// Search result bounds for GET /servers?search=. A search with no limit
// returns up to defaultServerSearchLimit matches; no request may ask for more
// than maxServerSearchLimit.
const (
	defaultServerSearchLimit = 100
	maxServerSearchLimit     = 500
)

// ListServers lists servers from the registry. With ?search=<text> it returns
// the servers whose name contains the text (the registry does the matching),
// at most ?limit= of them. Without search it lists every server, or the first
// ?limit= when a limit is given.
func (h *Handlers) ListServers(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("search"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 0 {
		limit = 0
	}
	if limit > maxServerSearchLimit {
		limit = maxServerSearchLimit
	}

	var (
		servers []types.Server
		err     error
	)
	switch {
	case query != "":
		if limit == 0 {
			limit = defaultServerSearchLimit
		}
		servers, err = h.registryClient.SearchServers(r.Context(), query, limit)
	case limit > 0:
		servers, err = h.registryClient.ListServersUpTo(r.Context(), limit)
	default:
		servers, err = h.registryClient.ListServers(r.Context())
	}
	if err != nil {
		log.Error().Err(err).Msg("Failed to list servers")
		writeError(w, http.StatusInternalServerError, "Failed to list servers", "")
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"servers": servers,
		"count":   len(servers),
	})
}

// serverNameParam returns the {serverName} path parameter decoded. Registry
// names always contain a slash ("io.example/weather"), so clients send it as
// %2F and the router hands it over still escaped.
func serverNameParam(r *http.Request) string {
	raw := chi.URLParam(r, "serverName")
	if name, err := url.PathUnescape(raw); err == nil {
		return name
	}
	return raw
}

// GetServer returns a single server from the registry.
func (h *Handlers) GetServer(w http.ResponseWriter, r *http.Request) {
	serverName := serverNameParam(r)

	server, err := h.registryClient.GetServer(r.Context(), serverName)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get server")
		writeError(w, http.StatusInternalServerError, "Failed to get server", "")
		return
	}

	if server == nil {
		writeError(w, http.StatusNotFound, "Server not found", "")
		return
	}

	writeJSON(w, http.StatusOK, server)
}

// GetServerChanges returns changes for a specific server.
func (h *Handlers) GetServerChanges(w http.ResponseWriter, r *http.Request) {
	serverName := serverNameParam(r)

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	changes, err := h.db.GetChangesForServer(r.Context(), serverName, limit)
	if err != nil {
		log.Error().Err(err).Msg("Failed to get server changes")
		writeError(w, http.StatusInternalServerError, "Failed to get server changes", "")
		return
	}

	writeJSON(w, http.StatusOK, changes)
}

// RSSFeed returns an RSS feed of recent changes.
func (h *Handlers) RSSFeed(w http.ResponseWriter, r *http.Request) {
	if h.feed.Disabled {
		writeError(w, http.StatusNotFound, "Feeds are disabled", "")
		return
	}

	feed, err := h.buildFeed(r)
	if err != nil {
		log.Error().Err(err).Msg("Failed to build feed")
		writeError(w, http.StatusInternalServerError, "Failed to build feed", "")
		return
	}

	rss, err := feed.ToRss()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to generate RSS", "")
		return
	}

	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.Write([]byte(rss))
}

// AtomFeed returns an Atom feed of recent changes.
func (h *Handlers) AtomFeed(w http.ResponseWriter, r *http.Request) {
	if h.feed.Disabled {
		writeError(w, http.StatusNotFound, "Feeds are disabled", "")
		return
	}

	feed, err := h.buildFeed(r)
	if err != nil {
		log.Error().Err(err).Msg("Failed to build feed")
		writeError(w, http.StatusInternalServerError, "Failed to build feed", "")
		return
	}

	atom, err := feed.ToAtom()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to generate Atom", "")
		return
	}

	w.Header().Set("Content-Type", "application/atom+xml; charset=utf-8")
	w.Write([]byte(atom))
}

// JSONFeed returns a JSON feed of recent changes.
func (h *Handlers) JSONFeed(w http.ResponseWriter, r *http.Request) {
	if h.feed.Disabled {
		writeError(w, http.StatusNotFound, "Feeds are disabled", "")
		return
	}

	feed, err := h.buildFeed(r)
	if err != nil {
		log.Error().Err(err).Msg("Failed to build feed")
		writeError(w, http.StatusInternalServerError, "Failed to build feed", "")
		return
	}

	jsonFeed, err := feed.ToJSON()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to generate JSON feed", "")
		return
	}

	w.Header().Set("Content-Type", "application/feed+json; charset=utf-8")
	w.Write([]byte(jsonFeed))
}

func (h *Handlers) buildFeed(r *http.Request) (*feeds.Feed, error) {
	// Get recent changes
	limit := h.feed.ItemsPerFeed
	if limit <= 0 {
		limit = defaultFeedItems
	}
	title := h.feed.Title
	if title == "" {
		title = defaultFeedTitle
	}
	description := h.feed.Description
	if description == "" {
		description = defaultFeedDescription
	}
	link := h.feed.BaseURL
	if link == "" {
		link = "https://registry.modelcontextprotocol.io"
	}

	since := time.Now().Add(-7 * 24 * time.Hour) // Last 7 days
	changes, err := h.db.GetChangesSince(r.Context(), since, limit)
	if err != nil {
		return nil, err
	}
	if len(changes) > limit {
		changes = changes[:limit]
	}

	feed := &feeds.Feed{
		Title:       title,
		Link:        &feeds.Link{Href: link},
		Description: description,
		Author:      &feeds.Author{Name: "MCP Notify"},
		Created:     time.Now(),
	}

	for _, change := range changes {
		var title, description string
		switch change.ChangeType {
		case types.ChangeTypeNew:
			title = "New: " + change.ServerName
			description = "New MCP server added to the registry"
		case types.ChangeTypeUpdated:
			title = "Updated: " + change.ServerName
			if change.PreviousVersion != "" && change.NewVersion != "" {
				description = fmt.Sprintf("Updated from %s to %s", change.PreviousVersion, change.NewVersion)
			} else {
				description = "Server updated"
			}
		case types.ChangeTypeRemoved:
			title = "Removed: " + change.ServerName
			description = "Server removed from the registry"
		}

		if change.Server != nil && change.Server.Description != "" {
			description += "\n\n" + change.Server.Description
		}

		feed.Items = append(feed.Items, &feeds.Item{
			Title:       title,
			Link:        &feeds.Link{Href: types.RegistryServerURL(change.ServerName)},
			Description: description,
			Id:          change.ID.String(),
			Created:     change.DetectedAt,
		})
	}

	return feed, nil
}

// TestWebhook tests a webhook URL without creating a subscription.
func (h *Handlers) TestWebhook(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL     string            `json:"url" validate:"required,url"`
		Secret  string            `json:"secret,omitempty"`
		Headers map[string]string `json:"headers,omitempty"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body", "")
		return
	}

	if err := h.validate.Struct(req); err != nil {
		writeError(w, http.StatusBadRequest, "Validation failed", err.Error())
		return
	}

	if !h.allowPrivateTargets {
		if err := netguard.ValidateURL(req.URL); err != nil {
			writeError(w, http.StatusBadRequest, "Webhook target not allowed", err.Error())
			return
		}
	}

	// Send test webhook
	testPayload := map[string]interface{}{
		"type":      "test",
		"message":   "This is a test webhook from MCP Notify",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	}

	body, _ := json.Marshal(testPayload)
	httpReq, err := http.NewRequestWithContext(r.Context(), "POST", req.URL, bytes.NewReader(body))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid webhook URL", err.Error())
		return
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("User-Agent", "MCP-Notify/1.0")
	for k, v := range req.Headers {
		httpReq.Header.Set(k, v)
	}

	resp, err := h.webhookClient.Do(httpReq)
	if err != nil {
		if errors.Is(err, netguard.ErrBlockedTarget) {
			writeError(w, http.StatusBadRequest, "Webhook target not allowed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status":  "error",
			"message": "Failed to send webhook",
			"error":   err.Error(),
		})
		return
	}
	defer resp.Body.Close()

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":      "success",
		"message":     "Test webhook sent",
		"status_code": resp.StatusCode,
	})
}

// ServeOpenAPISpec serves the OpenAPI documentation UI.
func (h *Handlers) ServeOpenAPISpec(w http.ResponseWriter, r *http.Request) {
	// Serve Swagger UI or Redoc
	html := `<!DOCTYPE html>
<html>
<head>
    <title>MCP Notify API</title>
    <link rel="stylesheet" type="text/css" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
</head>
<body>
    <div id="swagger-ui"></div>
    <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
    <script>
        SwaggerUIBundle({
            url: "/api/openapi.yaml",
            dom_id: '#swagger-ui',
        });
    </script>
</body>
</html>`
	w.Header().Set("Content-Type", "text/html")
	w.Write([]byte(html))
}

// ServeOpenAPIYAML serves the OpenAPI specification file.
func (h *Handlers) ServeOpenAPIYAML(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/yaml")
	if len(h.openAPISpec) > 0 {
		w.Write(h.openAPISpec)
	} else {
		http.Error(w, "OpenAPI spec not available", http.StatusNotFound)
	}
}

// Helper functions

// subscriptionFromRequest returns the subscription the auth middleware stored
// on the request, or answers 401 when none is there.
func subscriptionFromRequest(w http.ResponseWriter, r *http.Request) (*types.Subscription, bool) {
	sub := apimiddleware.GetSubscriptionFromContext(r.Context())
	if sub == nil {
		writeError(w, http.StatusUnauthorized, "API key required", "")
		return nil, false
	}
	return sub, true
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, message, details string) {
	response := types.ErrorResponse{
		Error: message,
	}
	if details != "" {
		response.Details = map[string]string{"info": details}
	}
	writeJSON(w, status, response)
}
