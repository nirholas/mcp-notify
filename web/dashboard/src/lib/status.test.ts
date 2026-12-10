import { describe, expect, it } from "vitest"
import {
  describeCheck,
  describePoll,
  formatInterval,
  summarizeTest,
  summarizeWebhookTest,
} from "./status"

// The inputs below have the shapes the daemon sends: /health from
// handlers.Health, the test result from handlers.TestSubscription, and
// last_poll_time from GET /api/v1/stats.

describe("describeCheck", () => {
  it("reads the daemon's check values", () => {
    expect(describeCheck("healthy")).toEqual({ label: "Healthy", ok: true })
    expect(describeCheck("unhealthy")).toEqual({ label: "Unreachable", ok: false })
  })

  it("does not claim a check passed when the daemon did not report it", () => {
    expect(describeCheck(undefined)).toEqual({ label: "Unknown", ok: false })
  })
})

describe("formatInterval", () => {
  it("uses the largest whole unit", () => {
    expect(formatInterval(300)).toBe("5 minutes")
    expect(formatInterval(60)).toBe("1 minute")
    expect(formatInterval(90)).toBe("90 seconds")
    expect(formatInterval(7200)).toBe("2 hours")
  })

  it("returns null when the daemon did not report an interval", () => {
    expect(formatInterval(0)).toBeNull()
    expect(formatInterval(undefined)).toBeNull()
  })
})

describe("describePoll", () => {
  const now = new Date("2026-12-10T12:00:00Z")

  it("says never when the daemon has not polled yet", () => {
    expect(describePoll("0001-01-01T00:00:00Z", 300, now)).toEqual({ state: "never" })
    expect(describePoll(undefined, 300, now)).toEqual({ state: "never" })
  })

  it("is fresh within three intervals", () => {
    expect(describePoll("2026-12-10T11:50:00Z", 300, now).state).toBe("fresh")
  })

  it("is stale after three missed intervals", () => {
    expect(describePoll("2026-12-10T11:40:00Z", 300, now).state).toBe("stale")
  })

  it("never calls a poll stale when the interval is unknown", () => {
    expect(describePoll("2026-12-01T00:00:00Z", 0, now).state).toBe("fresh")
  })
})

describe("summarizeTest", () => {
  it("reports success only when the daemon says every channel accepted the message", () => {
    const out = summarizeTest({
      message: "Test notification delivered to every channel",
      success: true,
      results: [{ channel_id: "c1", type: "discord", success: true }],
    })
    expect(out.ok).toBe(true)
    expect(out.title).toBe("Test notification delivered")
  })

  it("names each failing channel and its error", () => {
    const out = summarizeTest({
      message: "One or more channels failed the test notification",
      success: false,
      results: [
        { channel_id: "c1", type: "discord", success: true },
        { channel_id: "c2", type: "slack", success: false, error: "slack webhook returned status 404" },
      ],
    })
    expect(out.ok).toBe(false)
    expect(out.description).toBe("slack: slack webhook returned status 404")
  })

  it("falls back to the daemon's message when no channel is listed", () => {
    const out = summarizeTest({ message: "No channels to test", success: false, results: [] })
    expect(out.ok).toBe(false)
    expect(out.description).toBe("No channels to test")
  })
})

describe("summarizeWebhookTest", () => {
  it("is a pass only when the receiver answered 2xx", () => {
    const out = summarizeWebhookTest({ status: "success", message: "Test webhook sent", status_code: 204 })
    expect(out.ok).toBe(true)
    expect(out.description).toBe("The endpoint answered with HTTP 204.")
  })

  it("is a failure when the daemon reached the receiver and it answered 500", () => {
    const out = summarizeWebhookTest({ status: "success", message: "Test webhook sent", status_code: 500 })
    expect(out.ok).toBe(false)
    expect(out.description).toBe("The endpoint answered with HTTP 500.")
  })

  it("is a failure when the daemon could not deliver, and carries the error", () => {
    const out = summarizeWebhookTest({
      status: "error",
      message: "Failed to send webhook",
      error: "dial tcp: lookup nope.invalid: no such host",
    })
    expect(out.ok).toBe(false)
    expect(out.description).toBe("dial tcp: lookup nope.invalid: no such host")
  })
})
