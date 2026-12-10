package client_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/pkg/client"
	"github.com/nirholas/mcp-notify/pkg/types"
	"github.com/nirholas/mcp-notify/test/helpers"
)

// These tests run the SDK against the daemon's real router and Postgres store,
// so every response the client decodes is a response the daemon really sends.

func startAPI(t *testing.T) (*helpers.APIEnv, *client.Client) {
	t.Helper()
	registryURL := helpers.StartRegistry(t, []helpers.RegistryServer{
		{Name: "io.example/weather", Description: "Forecasts for any city.", Version: "1.1.0"},
		{Name: "io.example/maps", Description: "Routing and geocoding.", Version: "2.0.0"},
		{Name: "org.other/weather-radar", Description: "Radar tiles.", Version: "0.3.0"},
	})
	env := helpers.StartAPIWith(t, helpers.APIOptions{RegistryURL: registryURL, AllowPrivateTargets: true})
	return env, client.New(env.URL)
}

func newSubscription(t *testing.T, c *client.Client) *client.CreateSubscriptionResponse {
	t.Helper()
	created, err := c.CreateSubscription(context.Background(), &client.CreateSubscriptionRequest{
		Name: "sdk test",
		Filters: client.SubscriptionFilter{
			Namespaces:   []string{"io.example.*"},
			Servers:      []string{"io.example/weather"},
			PackageTypes: []string{"npm"},
			ChangeTypes:  []string{"new", "updated"},
		},
		Channels: []client.Channel{{Type: "webhook", Config: map[string]interface{}{"url": "http://127.0.0.1:9/hook"}}},
	})
	require.NoError(t, err)
	require.NotEmpty(t, created.APIKey)
	return created
}

func TestSearchServersReturnsTheMatchesTheDaemonFinds(t *testing.T) {
	_, c := startAPI(t)

	resp, err := c.SearchServers(context.Background(), "weather")

	require.NoError(t, err)
	names := make([]string, 0, len(resp.Servers))
	for _, s := range resp.Servers {
		names = append(names, s.Name)
	}
	assert.ElementsMatch(t, []string{"io.example/weather", "org.other/weather-radar"}, names)
	assert.Equal(t, 2, resp.TotalCount)
}

func TestListServersReadsTheCountTheDaemonSends(t *testing.T) {
	_, c := startAPI(t)

	resp, err := c.ListServers(context.Background())

	require.NoError(t, err)
	assert.Len(t, resp.Servers, 3)
	assert.Equal(t, 3, resp.TotalCount)
}

func TestGetServerDecodesTheVersionAndTimestamps(t *testing.T) {
	_, c := startAPI(t)

	s, err := c.GetServer(context.Background(), "io.example/weather")

	require.NoError(t, err)
	assert.Equal(t, "io.example/weather", s.Name)
	assert.Equal(t, "Forecasts for any city.", s.Description)
	require.NotNil(t, s.VersionDetail)
	assert.Equal(t, "1.1.0", s.VersionDetail.Version)
	assert.True(t, s.VersionDetail.IsLatest)
	assert.False(t, s.UpdatedAt.IsZero())
}

func TestGetStatsReadsTheFieldsTheDaemonSends(t *testing.T) {
	env, c := startAPI(t)
	now := time.Now().UTC()
	env.SeedChange(t, "io.example/weather", "Forecasts", types.ChangeTypeNew, now.Add(-time.Hour))
	env.SeedChange(t, "io.example/maps", "Routing", types.ChangeTypeUpdated, now.Add(-72*time.Hour))
	newSubscription(t, c)

	stats, err := c.GetStats(context.Background())

	require.NoError(t, err)
	assert.Equal(t, 2, stats.TotalChanges)
	assert.Equal(t, 1, stats.ChangesLast24h)
	assert.Equal(t, 1, stats.TotalSubscriptions)
	assert.Equal(t, 1, stats.ActiveSubscriptions)
}

func TestListChangesDecodesTheChangeAndItsServer(t *testing.T) {
	env, c := startAPI(t)
	seeded := env.SeedChange(t, "io.example/weather", "Forecasts for any city.", types.ChangeTypeNew, time.Now().UTC())

	resp, err := c.ListChanges(context.Background(), &client.ListChangesParams{Limit: 10})

	require.NoError(t, err)
	require.Len(t, resp.Changes, 1)
	assert.Equal(t, seeded.ID.String(), resp.Changes[0].ID)
	assert.Equal(t, "new", resp.Changes[0].ChangeType)
	require.NotNil(t, resp.Changes[0].Server)
	assert.Equal(t, "Forecasts for any city.", resp.Changes[0].Server.Description)

	one, err := c.GetChange(context.Background(), seeded.ID.String())
	require.NoError(t, err)
	assert.Equal(t, seeded.ID.String(), one.ID)
}

func TestGetServerChangesFindsAServerNamedWithASlash(t *testing.T) {
	env, c := startAPI(t)
	env.SeedChange(t, "io.example/weather", "Forecasts", types.ChangeTypeNew, time.Now().UTC())
	env.SeedChange(t, "io.example/maps", "Routing", types.ChangeTypeNew, time.Now().UTC())

	changes, err := c.GetServerChanges(context.Background(), "io.example/weather", 0)

	require.NoError(t, err)
	require.Len(t, changes, 1)
	assert.Equal(t, "io.example/weather", changes[0].ServerName)
}

func TestListServersSearchLimitIsAppliedByTheDaemon(t *testing.T) {
	env, _ := startAPI(t)

	resp, err := http.Get(env.URL + "/api/v1/servers?search=weather&limit=1")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var body struct {
		Servers []client.Server `json:"servers"`
		Count   int             `json:"count"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))

	assert.Len(t, body.Servers, 1)
	assert.Equal(t, 1, body.Count)
}

func TestSubscriptionFiltersRoundTripEveryField(t *testing.T) {
	env, c := startAPI(t)
	created := newSubscription(t, c)

	authed := client.New(env.URL, client.WithAPIKey(created.APIKey))
	got, err := authed.GetSubscription(context.Background(), created.ID)

	require.NoError(t, err)
	assert.Equal(t, []string{"io.example.*"}, got.Filters.Namespaces)
	assert.Equal(t, []string{"io.example/weather"}, got.Filters.Servers)
	assert.Equal(t, []string{"npm"}, got.Filters.PackageTypes)
	assert.Equal(t, []string{"new", "updated"}, got.Filters.ChangeTypes)
	require.Len(t, got.Channels, 1)
	assert.Equal(t, "webhook", got.Channels[0].Type)
	assert.NotEmpty(t, got.Channels[0].ID)
	assert.True(t, got.Channels[0].Enabled)
}

func TestPauseAndResumeReturnTheSubscriptionInItsNewState(t *testing.T) {
	env, c := startAPI(t)
	created := newSubscription(t, c)
	authed := client.New(env.URL, client.WithAPIKey(created.APIKey))

	paused, err := authed.PauseSubscription(context.Background(), created.ID)
	require.NoError(t, err)
	assert.Equal(t, created.ID, paused.ID)
	assert.Equal(t, "paused", paused.Status)

	resumed, err := authed.ResumeSubscription(context.Background(), created.ID)
	require.NoError(t, err)
	assert.Equal(t, created.ID, resumed.ID)
	assert.Equal(t, "active", resumed.Status)
}
