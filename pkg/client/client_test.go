package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTestSubscriptionReturnsAnErrorWhenAChannelFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/v1/subscriptions/abc/test", r.URL.Path)
		assert.Equal(t, "mcpw_key", r.Header.Get("X-API-Key"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":"One or more channels failed the test notification","success":false,"results":[` +
			`{"channel_id":"c1","type":"discord","success":true},` +
			`{"channel_id":"c2","type":"slack","success":false,"error":"slack webhook returned status 404"}]}`))
	}))
	defer srv.Close()

	c := New(srv.URL, WithAPIKey("mcpw_key"))
	err := c.TestSubscription(context.Background(), "abc")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "slack")
	assert.Contains(t, err.Error(), "slack webhook returned status 404")
	assert.NotContains(t, err.Error(), "discord", "a channel that succeeded is not part of the error")
}

func TestTestSubscriptionSucceedsWhenEveryChannelAcceptsTheMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":"Test notification delivered to every channel","success":true,` +
			`"results":[{"channel_id":"c1","type":"discord","success":true}]}`))
	}))
	defer srv.Close()

	require.NoError(t, New(srv.URL).TestSubscription(context.Background(), "abc"))
}

func TestListSubscriptionsReadsTheTotalTheDaemonSends(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"subscriptions":[{"id":"abc","name":"mine"}],"total":1,"limit":20,"offset":0}`))
	}))
	defer srv.Close()

	resp, err := New(srv.URL, WithAPIKey("mcpw_key")).ListSubscriptions(context.Background())

	require.NoError(t, err)
	require.Len(t, resp.Subscriptions, 1)
	assert.Equal(t, 1, resp.TotalCount)
}

func TestListChangesSendsTheServerAndTypeFilters(t *testing.T) {
	var query map[string][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"changes":[],"total_count":0}`))
	}))
	defer srv.Close()

	_, err := New(srv.URL).ListChanges(context.Background(), &ListChangesParams{Server: "io.example/x", Type: "new", Limit: 5})

	require.NoError(t, err)
	assert.Equal(t, []string{"io.example/x"}, query["server"])
	assert.Equal(t, []string{"new"}, query["type"])
	assert.Equal(t, []string{"5"}, query["limit"])
}
