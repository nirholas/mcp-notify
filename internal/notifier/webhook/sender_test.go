package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/pkg/types"
)

func newChange() *types.Change {
	return &types.Change{
		ID:         uuid.New(),
		ServerName: "io.example/weather",
		ChangeType: types.ChangeTypeNew,
		NewVersion: "1.1.0",
		DetectedAt: time.Date(2026, 12, 8, 7, 0, 0, 0, time.UTC),
		Server: &types.Server{
			Name:        "io.example/weather",
			Description: "Forecasts for any city.",
		},
	}
}

func TestSendDeliversSignedPayloadWithResolvableRegistryURL(t *testing.T) {
	const secret = "s3cret"

	var body []byte
	var header http.Header
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header = r.Header.Clone()
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(receiver.Close)

	sender := NewSender(Config{Timeout: 5 * time.Second, MaxBodySize: 1 << 16, AllowPrivateTargets: true})
	err := sender.Send(context.Background(), &types.Channel{
		Type:   types.ChannelWebhook,
		Config: types.ChannelConfig{WebhookURL: receiver.URL, WebhookSecret: secret},
	}, newChange())
	require.NoError(t, err)

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	assert.Equal(t, "sha256="+hex.EncodeToString(mac.Sum(nil)), header.Get("X-Signature-256"))

	var payload WebhookPayload
	require.NoError(t, json.Unmarshal(body, &payload))
	assert.Equal(t, "server.new", payload.EventType)
	assert.Equal(t, "io.example/weather", payload.Server.Name)
	assert.Equal(t,
		"https://registry.modelcontextprotocol.io/v0/servers/io.example%2Fweather/versions/latest",
		payload.RegistryURL,
		"the registry serves one server at /v0/servers/{url-escaped name}/versions/latest; the bare name 404s")
}
