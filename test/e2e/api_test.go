// Package e2e drives the CLI binary and the HTTP API the way a user does,
// against the daemon's real router, subscription manager, dispatcher and
// Postgres store (see helpers.StartAPI).
package e2e

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/pkg/types"
	"github.com/nirholas/mcp-notify/test/helpers"
)

// startRegistryAPI starts the real API in front of a registry that serves a
// few servers, with channels allowed to point at loopback receivers.
func startRegistryAPI(t *testing.T) *helpers.APIEnv {
	t.Helper()
	registryURL := helpers.StartRegistry(t, []helpers.RegistryServer{
		{Name: "io.example/weather", Description: "Forecasts for any city.", Version: "1.1.0"},
		{Name: "io.example/maps", Description: "Routing and geocoding.", Version: "2.0.0"},
	})
	return helpers.StartAPIWith(t, helpers.APIOptions{RegistryURL: registryURL, AllowPrivateTargets: true})
}

// call sends one request to the API and returns the status and body.
func call(t *testing.T, method, target, apiKey string, body any) (int, []byte, http.Header) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, ok := body.([]byte)
		if !ok {
			var err error
			raw, err = json.Marshal(body)
			require.NoError(t, err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, target, reader)
	require.NoError(t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, out, resp.Header
}

func TestHealthReportsTheDatabaseAndTheRegistry(t *testing.T) {
	env := startRegistryAPI(t)

	status, body, headers := call(t, "GET", env.URL+"/health", "", nil)

	require.Equal(t, http.StatusOK, status, string(body))
	assert.Contains(t, headers.Get("Content-Type"), "application/json")
	var health types.HealthResponse
	require.NoError(t, json.Unmarshal(body, &health))
	assert.Equal(t, "healthy", health.Status)
	assert.Equal(t, "test", health.Version)
	assert.Equal(t, "healthy", health.Checks["database"])
	assert.Equal(t, "healthy", health.Checks["registry"])

	status, _, _ = call(t, "GET", env.URL+"/ready", "", nil)
	assert.Equal(t, http.StatusOK, status)
}

func TestSubscriptionLifecycleOverHTTP(t *testing.T) {
	env := helpers.StartAPI(t, true)
	sub, key := newSubscription(t, env, receiver(t).URL)
	base := env.URL + "/api/v1/subscriptions/" + sub.ID.String()

	// No key, no access.
	status, _, _ := call(t, "GET", base, "", nil)
	assert.Equal(t, http.StatusUnauthorized, status)

	// The owner reads it back, with the channel it was created with, and the
	// key is never echoed again.
	status, body, _ := call(t, "GET", base, key, nil)
	require.Equal(t, http.StatusOK, status, string(body))
	var got types.Subscription
	require.NoError(t, json.Unmarshal(body, &got))
	assert.Equal(t, sub.ID, got.ID)
	assert.Equal(t, types.SubscriptionStatusActive, got.Status)
	require.Len(t, got.Channels, 1)
	assert.Equal(t, types.ChannelWebhook, got.Channels[0].Type)
	assert.NotContains(t, string(body), key)

	// Rename.
	status, body, _ = call(t, "PUT", base, key, map[string]any{"name": "renamed"})
	require.Equal(t, http.StatusOK, status, string(body))
	assert.Equal(t, "renamed", getSubscription(t, env, sub.ID, key).Name)

	// Pause and resume change the stored status.
	status, _, _ = call(t, "POST", base+"/pause", key, nil)
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, types.SubscriptionStatusPaused, getSubscription(t, env, sub.ID, key).Status)
	status, _, _ = call(t, "POST", base+"/resume", key, nil)
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, types.SubscriptionStatusActive, getSubscription(t, env, sub.ID, key).Status)

	// A wrong key is refused exactly like a missing one.
	status, _, _ = call(t, "POST", base+"/pause", "mcp_not_the_key", nil)
	assert.Equal(t, http.StatusUnauthorized, status)

	// Delete, after which the key opens nothing.
	status, _, _ = call(t, "DELETE", base, key, nil)
	require.Equal(t, http.StatusNoContent, status)
	status, _, _ = call(t, "GET", base, key, nil)
	assert.Equal(t, http.StatusUnauthorized, status)
}

func TestCreatingASubscriptionRefusesBadInput(t *testing.T) {
	env := helpers.StartAPI(t, false)
	target := env.URL + "/api/v1/subscriptions"

	status, _, _ := call(t, "POST", target, "", []byte(`{"name": "broken`))
	assert.Equal(t, http.StatusBadRequest, status, "malformed JSON")

	status, _, _ = call(t, "POST", target, "", map[string]any{"channels": []map[string]any{{
		"type": "webhook", "config": map[string]any{"url": "https://example.com/hook"},
	}}})
	assert.Equal(t, http.StatusBadRequest, status, "a subscription needs a name")

	status, _, _ = call(t, "POST", target, "", map[string]any{"name": "pigeon", "channels": []map[string]any{{
		"type": "carrier-pigeon", "config": map[string]any{},
	}}})
	assert.Equal(t, http.StatusBadRequest, status, "unknown channel type")

	status, _, _ = call(t, "POST", target, "", map[string]any{"name": "internal", "channels": []map[string]any{{
		"type": "webhook", "config": map[string]any{"url": "http://169.254.169.254/latest/meta-data"},
	}}})
	assert.Equal(t, http.StatusBadRequest, status, "a target inside the server's network")
}

func TestChangesComeBackFromTheStoreNewestFirstAndFilterable(t *testing.T) {
	env := helpers.StartAPI(t, false)
	now := time.Now()
	oldest := env.SeedChange(t, "io.example/weather", "Forecasts.", types.ChangeTypeNew, now.Add(-3*time.Hour))
	env.SeedChange(t, "io.example/weather", "Forecasts, now faster.", types.ChangeTypeUpdated, now.Add(-2*time.Hour))
	newest := env.SeedChange(t, "io.example/maps", "Routing.", types.ChangeTypeNew, now.Add(-1*time.Hour))

	status, body, _ := call(t, "GET", env.URL+"/api/v1/changes", "", nil)
	require.Equal(t, http.StatusOK, status, string(body))
	var all types.ChangesResponse
	require.NoError(t, json.Unmarshal(body, &all))
	require.Equal(t, 3, all.TotalCount)
	assert.Equal(t, newest.ID, all.Changes[0].ID, "newest change first")
	assert.Equal(t, oldest.ID, all.Changes[2].ID)

	_, body, _ = call(t, "GET", env.URL+"/api/v1/changes?type=new", "", nil)
	var onlyNew types.ChangesResponse
	require.NoError(t, json.Unmarshal(body, &onlyNew))
	assert.Equal(t, 2, onlyNew.TotalCount)

	_, body, _ = call(t, "GET", env.URL+"/api/v1/changes?server="+url.QueryEscape("io.example/weather"), "", nil)
	var weather types.ChangesResponse
	require.NoError(t, json.Unmarshal(body, &weather))
	assert.Equal(t, 2, weather.TotalCount)

	status, _, _ = call(t, "GET", env.URL+"/api/v1/changes?type=exploded", "", nil)
	assert.Equal(t, http.StatusBadRequest, status)
	status, _, _ = call(t, "GET", env.URL+"/api/v1/changes?since=yesterday", "", nil)
	assert.Equal(t, http.StatusBadRequest, status)

	status, body, _ = call(t, "GET", env.URL+"/api/v1/changes/"+newest.ID.String(), "", nil)
	require.Equal(t, http.StatusOK, status, string(body))
	var one types.Change
	require.NoError(t, json.Unmarshal(body, &one))
	assert.Equal(t, "io.example/maps", one.ServerName)

	status, _, _ = call(t, "GET", env.URL+"/api/v1/changes/"+uuid.NewString(), "", nil)
	assert.Equal(t, http.StatusNotFound, status)
	status, _, _ = call(t, "GET", env.URL+"/api/v1/changes/not-a-uuid", "", nil)
	assert.Equal(t, http.StatusBadRequest, status)
}

func TestServersAreReadFromTheRegistryAndHistoryFromTheStore(t *testing.T) {
	env := startRegistryAPI(t)
	env.SeedChange(t, "io.example/weather", "Forecasts.", types.ChangeTypeNew, time.Now().Add(-time.Hour))

	status, body, _ := call(t, "GET", env.URL+"/api/v1/servers/"+url.PathEscape("io.example/weather"), "", nil)
	require.Equal(t, http.StatusOK, status, string(body))
	var server types.Server
	require.NoError(t, json.Unmarshal(body, &server))
	assert.Equal(t, "io.example/weather", server.Name)
	require.NotNil(t, server.VersionDetail)
	assert.Equal(t, "1.1.0", server.VersionDetail.Version)

	status, _, _ = call(t, "GET", env.URL+"/api/v1/servers/"+url.PathEscape("io.example/missing"), "", nil)
	assert.Equal(t, http.StatusNotFound, status)

	status, body, _ = call(t, "GET", env.URL+"/api/v1/servers/"+url.PathEscape("io.example/weather")+"/changes", "", nil)
	require.Equal(t, http.StatusOK, status, string(body))
	var history []types.Change
	require.NoError(t, json.Unmarshal(body, &history))
	require.Len(t, history, 1)
	assert.Equal(t, types.ChangeTypeNew, history[0].ChangeType)
}

// The subscription test endpoint delivers a real request to the channel.
func TestTestingASubscriptionDeliversToItsWebhook(t *testing.T) {
	env := helpers.StartAPI(t, true)
	var hits atomic.Int32
	hook := receiverCounting(t, &hits)
	sub, key := newSubscription(t, env, hook)

	status, body, _ := call(t, "POST", env.URL+"/api/v1/subscriptions/"+sub.ID.String()+"/test", key, nil)

	require.Equal(t, http.StatusOK, status, string(body))
	var result struct {
		Success bool `json:"success"`
		Results []struct {
			Success bool `json:"success"`
		} `json:"results"`
	}
	require.NoError(t, json.Unmarshal(body, &result))
	assert.True(t, result.Success, string(body))
	require.Len(t, result.Results, 1)
	assert.EqualValues(t, 1, hits.Load(), "the webhook receiver must see exactly one request")
}

func TestManyClientsReadChangesAtOnce(t *testing.T) {
	env := helpers.StartAPI(t, false)
	env.SeedChange(t, "io.example/weather", "Forecasts.", types.ChangeTypeNew, time.Now().Add(-time.Minute))

	var wg sync.WaitGroup
	var failures atomic.Int32
	for i := 0; i < 25; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := http.Get(env.URL + "/api/v1/changes")
			if err != nil {
				failures.Add(1)
				return
			}
			defer resp.Body.Close()
			var out types.ChangesResponse
			if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&out) != nil || out.TotalCount != 1 {
				failures.Add(1)
			}
		}()
	}
	wg.Wait()
	assert.Zero(t, failures.Load())
}
