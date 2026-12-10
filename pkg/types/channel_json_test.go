package types

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const longHook = "https://discord.com/api/webhooks/123456789012345678/abcdefghijklmnopqrstuvwxyz"

// The channel config is what the CLI and the Go client send, and what the
// database stores and the senders read back. Marshalling it must not lose
// anything, or every delivery goes to a mangled URL.
func TestChannelConfigMarshalsFaithfully(t *testing.T) {
	in := ChannelConfig{
		DiscordWebhookURL: longHook,
		SlackWebhookURL:   "https://hooks.slack.com/services/T000/B000/XXXXXXXXXXXXXXXX",
		WebhookURL:        "https://example.com/hooks/mcp-notify",
		WebhookSecret:     "s3cret-value",
		TelegramChatID:    "-100123",
		TelegramBotToken:  "123456:ABC-token",
		TeamsWebhookURL:   "https://example.webhook.office.com/webhookb2/aaaa/IncomingWebhook/bbbb",
	}
	data, err := json.Marshal(in)
	require.NoError(t, err)

	var out ChannelConfig
	require.NoError(t, json.Unmarshal(data, &out))
	assert.Equal(t, in, out)
}

// API responses are different: they show a channel without its secrets.
func TestChannelIsRedactedWhenServedToAClient(t *testing.T) {
	ch := Channel{
		Type: ChannelWebhook,
		Config: ChannelConfig{
			DiscordWebhookURL: longHook,
			WebhookURL:        "https://example.com/hooks/mcp-notify",
			WebhookSecret:     "s3cret-value",
			TelegramBotToken:  "123456:ABC-token",
		},
	}
	data, err := json.Marshal(ch)
	require.NoError(t, err)

	var shown struct {
		Config ChannelConfig `json:"config"`
	}
	require.NoError(t, json.Unmarshal(data, &shown))
	assert.NotEqual(t, ch.Config.DiscordWebhookURL, shown.Config.DiscordWebhookURL)
	assert.Contains(t, shown.Config.DiscordWebhookURL, "...")
	assert.NotEqual(t, ch.Config.WebhookURL, shown.Config.WebhookURL)
	assert.Equal(t, "***", shown.Config.WebhookSecret)
	assert.Equal(t, "***", shown.Config.TelegramBotToken)
	assert.NotContains(t, string(data), "s3cret-value")
	assert.NotContains(t, string(data), "ABC-token")
}
