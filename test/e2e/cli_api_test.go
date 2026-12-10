package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/pkg/types"
	"github.com/nirholas/mcp-notify/test/helpers"
)

// cliSession is the CLI binary pointed at a real in-process API.
type cliSession struct {
	t      *testing.T
	env    *helpers.APIEnv
	config string
}

// newCLISession starts the real API and writes a CLI config that targets it.
func newCLISession(t *testing.T, apiKey string, env *helpers.APIEnv) *cliSession {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := fmt.Sprintf("api_endpoint: %s\napi_key: %s\nregistry_url: http://127.0.0.1:9\n", env.URL, apiKey)
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	return &cliSession{t: t, env: env, config: path}
}

func (s *cliSession) run(args ...string) (string, string, error) {
	s.t.Helper()
	cmd := exec.Command(cliPath, append([]string{"--config", s.config}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

// newSubscription creates a subscription through the real API with a webhook
// channel and returns it with its key.
func newSubscription(t *testing.T, env *helpers.APIEnv, receiverURL string) (types.Subscription, string) {
	t.Helper()
	req := types.CreateSubscriptionRequest{
		Name: "e2e " + uuid.NewString()[:6],
		Channels: []types.ChannelRequest{{
			Type:   types.ChannelWebhook,
			Config: types.ChannelConfig{WebhookURL: receiverURL, WebhookMethod: "POST"},
		}},
	}
	body, err := json.Marshal(req)
	require.NoError(t, err)
	resp, err := http.Post(env.URL+"/api/v1/subscriptions", "application/json", bytes.NewReader(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var out types.SubscriptionResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
	require.NotEmpty(t, out.APIKey)
	return out.Subscription, out.APIKey
}

func getSubscription(t *testing.T, env *helpers.APIEnv, id uuid.UUID, key string) types.Subscription {
	t.Helper()
	req, err := http.NewRequest("GET", fmt.Sprintf("%s/api/v1/subscriptions/%s", env.URL, id), nil)
	require.NoError(t, err)
	req.Header.Set("X-API-Key", key)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var sub types.Subscription
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&sub))
	return sub
}

func receiver(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	t.Cleanup(srv.Close)
	return srv
}

func TestCLIPauseAndResumeChangeTheRealSubscription(t *testing.T) {
	env := helpers.StartAPI(t, true)
	sub, key := newSubscription(t, env, receiver(t).URL)
	cli := newCLISession(t, key, env)

	stdout, stderr, err := cli.run("subscriptions", "pause", sub.ID.String())
	require.NoError(t, err, stderr)
	assert.Contains(t, stdout, "paused")
	assert.Equal(t, types.SubscriptionStatus("paused"), getSubscription(t, env, sub.ID, key).Status)

	stdout, stderr, err = cli.run("subscriptions", "resume", sub.ID.String())
	require.NoError(t, err, stderr)
	assert.Contains(t, stdout, "resumed")
	assert.Equal(t, types.SubscriptionStatus("active"), getSubscription(t, env, sub.ID, key).Status)
}

func TestCLILogsShowTheSubscriptionsDeliveries(t *testing.T) {
	env := helpers.StartAPI(t, true)
	sub, key := newSubscription(t, env, receiver(t).URL)
	cli := newCLISession(t, key, env)

	stdout, stderr, err := cli.run("subscriptions", "logs", sub.ID.String())
	require.NoError(t, err, stderr)
	assert.Contains(t, stdout, "No notification logs found")

	full := getSubscription(t, env, sub.ID, key)
	require.NotEmpty(t, full.Channels)
	change := env.SeedChange(t, "io.example/logged", "d", types.ChangeTypeNew, time.Now())
	require.NoError(t, env.DB.SaveNotification(context.Background(), &types.Notification{
		ID: uuid.New(), SubscriptionID: sub.ID, ChannelID: full.Channels[0].ID, ChangeID: change.ID,
		Status: "failed", Attempts: 3, Error: "receiver returned 500", CreatedAt: time.Now(),
	}))

	stdout, stderr, err = cli.run("subscriptions", "logs", sub.ID.String())
	require.NoError(t, err, stderr)
	assert.Contains(t, stdout, "failed")
	assert.Contains(t, stdout, "receiver returned 500")
}

func TestCLIChangesFiltersAreAppliedByTheServer(t *testing.T) {
	env := helpers.StartAPI(t, true)
	now := time.Now().UTC()
	env.SeedChange(t, "io.github.acme/swap-tool", "Token swap and DeFi routing", types.ChangeTypeNew, now)
	env.SeedChange(t, "io.github.acme/notes", "A note taking server", types.ChangeTypeNew, now.Add(-time.Minute))
	env.SeedChange(t, "com.example/files", "File access with DeFi extras", types.ChangeTypeNew, now.Add(-2*time.Minute))
	cli := newCLISession(t, "", env)

	names := func(args ...string) []string {
		stdout, stderr, err := cli.run(append([]string{"changes", "--output", "json"}, args...)...)
		require.NoError(t, err, stderr)
		var changes []types.Change
		require.NoError(t, json.Unmarshal([]byte(stdout), &changes), stdout)
		var out []string
		for _, c := range changes {
			out = append(out, c.ServerName)
		}
		return out
	}

	assert.ElementsMatch(t, []string{"io.github.acme/swap-tool", "io.github.acme/notes"}, names("--namespace", "io.github.acme"))
	assert.ElementsMatch(t, []string{"io.github.acme/swap-tool", "com.example/files"}, names("--keywords", "defi"))
	assert.Equal(t, []string{"io.github.acme/swap-tool"}, names("--namespace", "io.github.*", "--keywords", "defi"))
}

func TestCLISubscribeTelegramNeedsABotToken(t *testing.T) {
	env := helpers.StartAPI(t, false)
	cli := newCLISession(t, "", env)

	_, stderr, err := cli.run("subscribe", "--telegram", "12345")
	require.Error(t, err)
	assert.Contains(t, stderr, "--telegram-bot-token")

	stdout, stderr, err := cli.run("subscribe", "--telegram", "12345", "--telegram-bot-token", "123456:ABC-secret")
	require.NoError(t, err, stderr)
	assert.Contains(t, stdout, "Subscription created")
}

// receiverCounting is a webhook receiver that counts the requests it gets.
func receiverCounting(t *testing.T, hits *atomic.Int32) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}
