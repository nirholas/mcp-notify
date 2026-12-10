// The config fields the subscription form offers for each channel type. The
// keys are the daemon's channel config keys (see ChannelConfig in
// pkg/types), so a field named here is stored and delivered as typed.

export interface ChannelField {
  key: string
  label: string
  placeholder: string
}

export const channelFields: Record<string, ChannelField[]> = {
  discord: [
    { key: "webhook_url", label: "Webhook URL", placeholder: "https://discord.com/api/webhooks/..." },
    { key: "username", label: "Bot Username (optional)", placeholder: "MCP Watch" },
  ],
  slack: [
    { key: "slack_webhook_url", label: "Webhook URL", placeholder: "https://hooks.slack.com/services/..." },
  ],
  email: [
    { key: "email", label: "Email Address", placeholder: "you@example.com" },
    { key: "digest", label: "Digest Frequency", placeholder: "immediate" },
  ],
  webhook: [
    { key: "url", label: "Webhook URL", placeholder: "https://your-server.com/webhook" },
    { key: "secret", label: "HMAC Secret (optional)", placeholder: "your-secret-key" },
  ],
}
