import { describe, expect, it } from "vitest"
import { channelFields } from "./channels"

// Keys of the daemon's ChannelConfig (pkg/types/types.go) per channel type.
const daemonKeys: Record<string, string[]> = {
  discord: ["webhook_url", "username", "avatar_url"],
  slack: ["slack_webhook_url", "slack_channel"],
  email: ["email", "digest"],
  webhook: ["url", "method", "headers", "secret"],
}

describe("channelFields", () => {
  it("only offers keys the daemon reads for that channel type", () => {
    for (const [type, fields] of Object.entries(channelFields)) {
      for (const field of fields) {
        expect(daemonKeys[type], `${type} is a daemon channel type`).toContain(field.key)
      }
    }
  })

  it("sends the Slack URL under the key the Slack sender reads", () => {
    expect(channelFields.slack.map((f) => f.key)).toEqual(["slack_webhook_url"])
  })
})
