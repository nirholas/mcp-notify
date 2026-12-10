package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/internal/api/handlers"
	"github.com/nirholas/mcp-notify/internal/subscription"
	"github.com/nirholas/mcp-notify/pkg/types"
)

// These tests drive the real chi router, so the middleware, the route table
// and the handlers are exercised together the way the daemon serves them.

type fakeTester struct {
	errs  map[types.ChannelType]error
	calls []types.ChannelType
}

func (f *fakeTester) TestChannel(_ context.Context, ch *types.Channel) error {
	f.calls = append(f.calls, ch.Type)
	return f.errs[ch.Type]
}

type routerFixture struct {
	srv    *Server
	mgr    *subscription.Manager
	tester *fakeTester
}

func newRouterFixture(t *testing.T, withTester bool) *routerFixture {
	t.Helper()
	db := NewMockDatabase()
	mgr := subscription.NewManager(db, NewMockCache())
	f := &routerFixture{mgr: mgr, tester: &fakeTester{errs: map[types.ChannelType]error{}}}
	cfg := Config{Database: db, Cache: NewMockCache(), SubscriptionMgr: mgr}
	if withTester {
		cfg.ChannelTester = f.tester
	}
	f.srv = NewServer(cfg)
	return f
}

func (f *routerFixture) createSub(t *testing.T, name string, channels ...types.ChannelRequest) (*types.Subscription, string) {
	t.Helper()
	sub, key, err := f.mgr.Create(context.Background(), types.CreateSubscriptionRequest{Name: name, Channels: channels})
	require.NoError(t, err)
	return sub, key
}

func (f *routerFixture) do(method, path, apiKey string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	if apiKey != "" {
		r.Header.Set("X-API-Key", apiKey)
	}
	w := httptest.NewRecorder()
	f.srv.Router().ServeHTTP(w, r)
	return w
}

func webhookChannel() types.ChannelRequest {
	return types.ChannelRequest{Type: types.ChannelWebhook, Config: types.ChannelConfig{WebhookURL: "https://example.com/hook"}}
}

func slackChannel() types.ChannelRequest {
	return types.ChannelRequest{Type: types.ChannelSlack, Config: types.ChannelConfig{SlackWebhookURL: "https://hooks.slack.test/x"}}
}

func TestKeyedSubscriptionRoutesServeTheAuthenticatedSubscription(t *testing.T) {
	f := newRouterFixture(t, false)
	sub, key := f.createSub(t, "mine", webhookChannel())

	w := f.do(http.MethodGet, "/api/v1/subscriptions/"+sub.ID.String(), key)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var got types.Subscription
	require.NoError(t, json.NewDecoder(w.Body).Decode(&got))
	assert.Equal(t, sub.ID, got.ID)

	w = f.do(http.MethodPost, "/api/v1/subscriptions/"+sub.ID.String()+"/pause", key)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.JSONEq(t, `{"status":"paused"}`, w.Body.String())

	w = f.do(http.MethodGet, "/api/v1/subscriptions/"+sub.ID.String()+"/notifications", key)
	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
}

func TestKeyedSubscriptionRoutesRejectAnotherSubscriptionsKey(t *testing.T) {
	f := newRouterFixture(t, false)
	sub, _ := f.createSub(t, "mine")
	_, otherKey := f.createSub(t, "theirs")

	assert.Equal(t, http.StatusUnauthorized, f.do(http.MethodGet, "/api/v1/subscriptions/"+sub.ID.String(), "").Code)
	assert.Equal(t, http.StatusUnauthorized, f.do(http.MethodGet, "/api/v1/subscriptions/"+sub.ID.String(), otherKey).Code)
}

func TestListSubscriptionsRequiresAKey(t *testing.T) {
	f := newRouterFixture(t, false)
	f.createSub(t, "mine")

	w := f.do(http.MethodGet, "/api/v1/subscriptions", "")
	assert.Equal(t, http.StatusUnauthorized, w.Code, "an anonymous caller must not enumerate subscriptions: %s", w.Body.String())

	w = f.do(http.MethodGet, "/api/v1/subscriptions", "mcpw_not_a_real_key")
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestListSubscriptionsReturnsOnlyTheCallersSubscription(t *testing.T) {
	f := newRouterFixture(t, false)
	mine, myKey := f.createSub(t, "mine")
	f.createSub(t, "theirs")
	f.createSub(t, "another")

	w := f.do(http.MethodGet, "/api/v1/subscriptions", myKey)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var body struct {
		Subscriptions []types.Subscription `json:"subscriptions"`
		Total         int                  `json:"total"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	require.Len(t, body.Subscriptions, 1)
	assert.Equal(t, mine.ID, body.Subscriptions[0].ID)
	assert.Equal(t, 1, body.Total)
}

func TestListSubscriptionsLetsAPausedSubscriptionSeeItself(t *testing.T) {
	f := newRouterFixture(t, false)
	sub, key := f.createSub(t, "mine")
	require.NoError(t, f.mgr.Pause(context.Background(), sub.ID))

	w := f.do(http.MethodGet, "/api/v1/subscriptions", key)
	assert.Equal(t, http.StatusOK, w.Code, "a paused subscription needs to list itself to find the id it resumes: %s", w.Body.String())
}

type testResult struct {
	ChannelID uuid.UUID         `json:"channel_id"`
	Type      types.ChannelType `json:"type"`
	Success   bool              `json:"success"`
	Error     string            `json:"error"`
}

type testResponse struct {
	Success bool         `json:"success"`
	Results []testResult `json:"results"`
}

func TestTestSubscriptionReportsEachChannelsOutcome(t *testing.T) {
	f := newRouterFixture(t, true)
	f.tester.errs[types.ChannelSlack] = errors.New("unexpected status code 404: no_service")
	sub, key := f.createSub(t, "mine", webhookChannel(), slackChannel())

	w := f.do(http.MethodPost, "/api/v1/subscriptions/"+sub.ID.String()+"/test", key)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var got testResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&got))
	require.Len(t, got.Results, 2)
	assert.False(t, got.Success, "one channel failed, so the run as a whole did not succeed")

	byType := map[types.ChannelType]testResult{}
	for _, r := range got.Results {
		byType[r.Type] = r
	}
	assert.True(t, byType[types.ChannelWebhook].Success)
	assert.Empty(t, byType[types.ChannelWebhook].Error)
	assert.False(t, byType[types.ChannelSlack].Success)
	assert.Equal(t, "unexpected status code 404: no_service", byType[types.ChannelSlack].Error)
	assert.ElementsMatch(t, []types.ChannelType{types.ChannelWebhook, types.ChannelSlack}, f.tester.calls)
}

func TestTestSubscriptionWithoutADispatcherSaysSo(t *testing.T) {
	f := newRouterFixture(t, false)
	sub, key := f.createSub(t, "mine", webhookChannel())

	w := f.do(http.MethodPost, "/api/v1/subscriptions/"+sub.ID.String()+"/test", key)
	assert.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())
}

func TestListSubscriptionsPaginationParameters(t *testing.T) {
	f := newRouterFixture(t, false)
	_, key := f.createSub(t, "mine")

	tests := []struct {
		query         string
		expectedCount int
		expectedLimit int
		expectedOff   int
	}{
		{"", 1, 20, 0},
		{"?limit=5", 1, 5, 0},
		{"?limit=1000", 1, 20, 0},
		{"?limit=10&offset=1", 0, 10, 1},
		{"?offset=-3", 1, 20, 0},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			w := f.do(http.MethodGet, "/api/v1/subscriptions"+tt.query, key)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())

			var body struct {
				Subscriptions []types.Subscription `json:"subscriptions"`
				Total         int                  `json:"total"`
				Limit         int                  `json:"limit"`
				Offset        int                  `json:"offset"`
			}
			require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
			assert.Len(t, body.Subscriptions, tt.expectedCount)
			assert.Equal(t, 1, body.Total)
			assert.Equal(t, tt.expectedLimit, body.Limit)
			assert.Equal(t, tt.expectedOff, body.Offset)
		})
	}
}

func newFeedServer(t *testing.T, feed handlers.FeedConfig, changes int) *Server {
	t.Helper()
	db := NewMockDatabase()
	for i := 0; i < changes; i++ {
		require.NoError(t, db.SaveChange(context.Background(), &types.Change{
			ID:         uuid.New(),
			ServerName: fmt.Sprintf("io.example/server-%d", i),
			ChangeType: types.ChangeTypeNew,
			DetectedAt: time.Now().UTC(),
		}))
	}
	return NewServer(Config{
		Database:        db,
		Cache:           NewMockCache(),
		SubscriptionMgr: subscription.NewManager(db, NewMockCache()),
		Feed:            feed,
	})
}

func getFeed(srv *Server, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	srv.Router().ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestFeedsUseTheConfiguredTitleDescriptionLinkAndItemLimit(t *testing.T) {
	srv := newFeedServer(t, handlers.FeedConfig{
		ItemsPerFeed: 3,
		Title:        "Acme registry watch",
		Description:  "What changed at Acme",
		BaseURL:      "https://notify.acme.test",
	}, 5)

	w := getFeed(srv, "/api/v1/feeds/rss")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	body := w.Body.String()
	assert.Contains(t, body, "<title>Acme registry watch</title>")
	assert.Contains(t, body, "What changed at Acme")
	assert.Contains(t, body, "https://notify.acme.test")
	assert.Equal(t, 3, strings.Count(body, "<item>"), "items_per_feed caps the feed")

	var jf struct {
		Title string `json:"title"`
		Items []any  `json:"items"`
	}
	w = getFeed(srv, "/api/v1/feeds/json")
	require.NoError(t, json.NewDecoder(w.Body).Decode(&jf))
	assert.Equal(t, "Acme registry watch", jf.Title)
	assert.Len(t, jf.Items, 3)
}

func TestFeedsFallBackToTheBuiltInDefaultsWhenUnconfigured(t *testing.T) {
	srv := newFeedServer(t, handlers.FeedConfig{}, 2)

	w := getFeed(srv, "/api/v1/feeds/atom")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), "<title>MCP Registry Changes</title>")
	assert.Equal(t, 2, strings.Count(w.Body.String(), "<entry>"))
}

func TestFeedsAnswer404WhenDisabled(t *testing.T) {
	srv := newFeedServer(t, handlers.FeedConfig{Disabled: true}, 1)

	for _, kind := range []string{"rss", "atom", "json"} {
		w := getFeed(srv, "/api/v1/feeds/"+kind)
		assert.Equal(t, http.StatusNotFound, w.Code, kind)
	}
}

func changesFixture(t *testing.T) *Server {
	t.Helper()
	db := NewMockDatabase()
	now := time.Now().UTC()
	seed := []struct {
		server string
		kind   types.ChangeType
	}{
		{"io.example/weather", types.ChangeTypeNew},
		{"io.example/weather", types.ChangeTypeUpdated},
		{"io.example/maps", types.ChangeTypeUpdated},
		{"io.example/maps", types.ChangeTypeRemoved},
	}
	for i, c := range seed {
		require.NoError(t, db.SaveChange(context.Background(), &types.Change{
			ID:         uuid.New(),
			ServerName: c.server,
			ChangeType: c.kind,
			DetectedAt: now.Add(-time.Duration(i) * time.Minute),
		}))
	}
	return NewServer(Config{Database: db, Cache: NewMockCache(), SubscriptionMgr: subscription.NewManager(db, NewMockCache())})
}

func listChanges(t *testing.T, srv *Server, query string) (int, types.ChangesResponse) {
	t.Helper()
	w := getFeed(srv, "/api/v1/changes"+query)
	var body types.ChangesResponse
	if w.Code == http.StatusOK {
		require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	}
	return w.Code, body
}

func TestListChangesFiltersByServer(t *testing.T) {
	code, body := listChanges(t, changesFixture(t), "?server=io.example/maps")
	require.Equal(t, http.StatusOK, code)
	require.Len(t, body.Changes, 2)
	for _, c := range body.Changes {
		assert.Equal(t, "io.example/maps", c.ServerName)
	}
	assert.Equal(t, 2, body.TotalCount)
}

func TestListChangesFiltersByType(t *testing.T) {
	code, body := listChanges(t, changesFixture(t), "?type=updated")
	require.Equal(t, http.StatusOK, code)
	require.Len(t, body.Changes, 2)
	for _, c := range body.Changes {
		assert.Equal(t, types.ChangeTypeUpdated, c.ChangeType)
	}
}

func TestListChangesCombinesServerTypeAndLimit(t *testing.T) {
	srv := changesFixture(t)

	_, body := listChanges(t, srv, "?server=io.example/weather&type=updated")
	assert.Len(t, body.Changes, 1)

	_, body = listChanges(t, srv, "?type=updated&limit=1")
	assert.Len(t, body.Changes, 1, "the limit applies after filtering")
}

func TestListChangesRejectsAnUnknownType(t *testing.T) {
	code, _ := listChanges(t, changesFixture(t), "?type=exploded")
	assert.Equal(t, http.StatusBadRequest, code)
}

// A server's history is not a 24 hour window: without `since`, the server
// filter returns every change on record, while the unfiltered feed keeps its
// default of the last 24 hours.
func TestListChangesForAServerWithoutSinceReturnsItsWholeHistory(t *testing.T) {
	db := NewMockDatabase()
	old := time.Now().UTC().Add(-10 * 24 * time.Hour)
	for _, c := range []types.Change{
		{ID: uuid.New(), ServerName: "io.example/maps", ChangeType: types.ChangeTypeNew, DetectedAt: old},
		{ID: uuid.New(), ServerName: "io.example/other", ChangeType: types.ChangeTypeNew, DetectedAt: old},
	} {
		c := c
		require.NoError(t, db.SaveChange(context.Background(), &c))
	}
	srv := NewServer(Config{Database: db, Cache: NewMockCache(), SubscriptionMgr: subscription.NewManager(db, NewMockCache())})

	code, body := listChanges(t, srv, "?server=io.example/maps")
	require.Equal(t, http.StatusOK, code)
	require.Len(t, body.Changes, 1)
	assert.Equal(t, "io.example/maps", body.Changes[0].ServerName)

	_, unfiltered := listChanges(t, srv, "")
	assert.Empty(t, unfiltered.Changes, "the unfiltered list keeps its 24 hour default window")

	_, windowed := listChanges(t, srv, "?server=io.example/maps&since="+time.Now().UTC().Add(-time.Hour).Format(time.RFC3339))
	assert.Empty(t, windowed.Changes, "an explicit since still narrows a server's history")
}

func namespaceFixture(t *testing.T) *Server {
	t.Helper()
	db := NewMockDatabase()
	now := time.Now().UTC()
	seed := []struct {
		server, description string
	}{
		{"io.github.acme/swap-tool", "Token swap and DeFi routing"},
		{"io.github.acme/notes", "A note taking server"},
		{"io.github.other/swap", "Another swap server"},
		{"com.example/files", "File access with DeFi extras"},
		{"com.example/nodescription", ""},
	}
	for i, c := range seed {
		change := &types.Change{
			ID:         uuid.New(),
			ServerName: c.server,
			ChangeType: types.ChangeTypeNew,
			DetectedAt: now.Add(-time.Duration(i) * time.Minute),
			Server:     &types.Server{Name: c.server, Description: c.description},
		}
		require.NoError(t, db.SaveChange(context.Background(), change))
	}
	return NewServer(Config{Database: db, Cache: NewMockCache(), SubscriptionMgr: subscription.NewManager(db, NewMockCache())})
}

func changeNames(body types.ChangesResponse) []string {
	names := make([]string, 0, len(body.Changes))
	for _, c := range body.Changes {
		names = append(names, c.ServerName)
	}
	return names
}

func TestListChangesFiltersByNamespace(t *testing.T) {
	srv := namespaceFixture(t)

	_, body := listChanges(t, srv, "?namespace=io.github.acme")
	assert.ElementsMatch(t, []string{"io.github.acme/swap-tool", "io.github.acme/notes"}, changeNames(body),
		"a plain namespace matches the servers published under it and nothing else")

	_, body = listChanges(t, srv, "?namespace=io.github.*")
	assert.Len(t, body.Changes, 3, "a trailing * matches every namespace with that prefix")

	_, body = listChanges(t, srv, "?namespace=io.github.ac")
	assert.Empty(t, body.Changes, "a namespace is not a name prefix")

	_, body = listChanges(t, srv, "?namespace=io.github.acme/notes")
	assert.Equal(t, []string{"io.github.acme/notes"}, changeNames(body), "a full server name matches that server")
}

func TestListChangesFiltersByKeywords(t *testing.T) {
	srv := namespaceFixture(t)

	_, body := listChanges(t, srv, "?keywords=defi")
	assert.ElementsMatch(t, []string{"io.github.acme/swap-tool", "com.example/files"}, changeNames(body),
		"keywords match the description, ignoring case")

	_, body = listChanges(t, srv, "?keywords=notes,files")
	assert.ElementsMatch(t, []string{"io.github.acme/notes", "com.example/files"}, changeNames(body),
		"keywords match the name too, and any one keyword is enough")

	_, body = listChanges(t, srv, "?keywords=swap&namespace=io.github.other")
	assert.Equal(t, []string{"io.github.other/swap"}, changeNames(body), "filters combine")
}

func TestListChangesFilterIsAppliedBeforeTheLimit(t *testing.T) {
	_, body := listChanges(t, namespaceFixture(t), "?namespace=com.example&limit=1")
	require.Len(t, body.Changes, 1)
	assert.Equal(t, "com.example/files", body.Changes[0].ServerName,
		"the limit counts matches, not rows read before filtering")
}

func TestStatsReportsThePollIntervalTheDaemonRunsWith(t *testing.T) {
	db := NewMockDatabase()
	srv := NewServer(Config{
		Database:        db,
		Cache:           NewMockCache(),
		SubscriptionMgr: subscription.NewManager(db, NewMockCache()),
		PollInterval:    90 * time.Second,
	})

	w := httptest.NewRecorder()
	srv.Router().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/stats", nil))

	require.Equal(t, http.StatusOK, w.Code)
	var body map[string]any
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	assert.EqualValues(t, 90, body["poll_interval_seconds"])
}
