package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/internal/subscription"
)

func (f *routerFixture) postJSON(path, apiKey, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		r.Header.Set("X-API-Key", apiKey)
	}
	w := httptest.NewRecorder()
	f.srv.Router().ServeHTTP(w, r)
	return w
}

// countingReceiver is a loopback HTTP server that records every request it gets.
func countingReceiver(t *testing.T) (*httptest.Server, *int32) {
	t.Helper()
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestWebhookTestRequiresAnAPIKey(t *testing.T) {
	f := newRouterFixture(t, false)
	recv, hits := countingReceiver(t)

	w := f.postJSON("/api/v1/webhooks/test", "", `{"url":"`+recv.URL+`"}`)
	assert.Equal(t, http.StatusUnauthorized, w.Code, w.Body.String())
	assert.Zero(t, atomic.LoadInt32(hits), "an unauthenticated caller must not make the server send anything")
}

func TestWebhookTestRefusesTargetsOnTheServersOwnNetwork(t *testing.T) {
	f := newRouterFixture(t, false)
	_, key := f.createSub(t, "mine")
	recv, hits := countingReceiver(t)

	targets := map[string]string{
		"loopback server":        recv.URL,
		"localhost name":         strings.Replace(recv.URL, "127.0.0.1", "localhost", 1),
		"cloud metadata address": "http://169.254.169.254/latest/meta-data/",
		"private range":          "http://10.0.0.5/hook",
		"ipv6 loopback":          "http://[::1]:8080/hook",
		"file scheme":            "file:///etc/passwd",
		"ftp scheme":             "ftp://example.com/hook",
	}
	for name, target := range targets {
		w := f.postJSON("/api/v1/webhooks/test", key, `{"url":"`+target+`"}`)
		assert.Equal(t, http.StatusBadRequest, w.Code, "%s: %s", name, w.Body.String())
		assert.Contains(t, w.Body.String(), "not allowed", name)
	}
	assert.Zero(t, atomic.LoadInt32(hits), "no refused target may be contacted")
}

func TestSubscriptionRoutesAnswerTheSameForAnUnknownIDAndAWrongKey(t *testing.T) {
	f := newRouterFixture(t, false)
	sub, _ := f.createSub(t, "mine")
	_, otherKey := f.createSub(t, "theirs")

	wrongKey := f.do(http.MethodGet, "/api/v1/subscriptions/"+sub.ID.String(), otherKey)
	unknownID := f.do(http.MethodGet, "/api/v1/subscriptions/"+uuid.NewString(), otherKey)

	assert.Equal(t, http.StatusUnauthorized, wrongKey.Code)
	assert.Equal(t, wrongKey.Code, unknownID.Code, "an unknown id must not be distinguishable from a wrong key")
	assert.Equal(t, wrongKey.Body.String(), unknownID.Body.String())
	var body map[string]string
	require.NoError(t, json.Unmarshal(unknownID.Body.Bytes(), &body))
	assert.NotContains(t, strings.ToLower(body["error"]), "not found")
}

func TestWebhookTestReachesALoopbackReceiverOnlyWhenPrivateTargetsAreAllowed(t *testing.T) {
	db := NewMockDatabase()
	mgr := subscription.NewManager(db, NewMockCache())
	srv := NewServer(Config{Database: db, Cache: NewMockCache(), SubscriptionMgr: mgr, AllowPrivateTargets: true})
	f := &routerFixture{srv: srv, mgr: mgr}
	_, key := f.createSub(t, "mine")
	recv, hits := countingReceiver(t)

	w := f.postJSON("/api/v1/webhooks/test", key, `{"url":"`+recv.URL+`"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.JSONEq(t, `{"status":"success","message":"Test webhook sent","status_code":200}`, w.Body.String())
	assert.EqualValues(t, 1, atomic.LoadInt32(hits))
}

func TestSubscriptionsCannotBeCreatedOrUpdatedWithAnInternalChannelURL(t *testing.T) {
	f := newRouterFixture(t, false)
	sub, key := f.createSub(t, "target", webhookChannel())

	create := `{"name":"x","filters":{},"channels":[{"type":"webhook","config":{"url":"http://169.254.169.254/latest/meta-data/"}}]}`
	w := f.postJSON("/api/v1/subscriptions", "", create)
	assert.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), "not allowed")

	update := `{"channels":[{"type":"slack","config":{"slack_webhook_url":"http://localhost:9000/x"}}]}`
	r := httptest.NewRequest(http.MethodPut, "/api/v1/subscriptions/"+sub.ID.String(), strings.NewReader(update))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-API-Key", key)
	rec := httptest.NewRecorder()
	f.srv.Router().ServeHTTP(rec, r)
	assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())

	// A public URL is still accepted.
	ok := `{"name":"x","filters":{},"channels":[{"type":"webhook","config":{"url":"https://example.com/hook"}}]}`
	assert.Equal(t, http.StatusCreated, f.postJSON("/api/v1/subscriptions", "", ok).Code)
}
