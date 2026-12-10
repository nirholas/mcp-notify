// Pure helpers that turn daemon responses into what the dashboard shows.
// They hold no state and make no requests.

export interface CheckDescription {
  label: string
  ok: boolean
}

/** Reads one value of the daemon's /health `checks` map. */
export function describeCheck(value: string | undefined): CheckDescription {
  if (value === "healthy") return { label: "Healthy", ok: true }
  if (value === "unhealthy") return { label: "Unreachable", ok: false }
  return { label: "Unknown", ok: false }
}

/** Renders a poll interval such as 300 as "5 minutes". Null when unknown. */
export function formatInterval(seconds: number | undefined): string | null {
  if (!seconds || seconds <= 0) return null
  const units: [number, string][] = [
    [3600, "hour"],
    [60, "minute"],
  ]
  for (const [size, name] of units) {
    if (seconds % size === 0) {
      const n = seconds / size
      return `${n} ${name}${n === 1 ? "" : "s"}`
    }
  }
  return `${seconds} seconds`
}

export type PollDescription =
  | { state: "never" }
  | { state: "fresh" | "stale"; at: string }

// A daemon that has not polled reports Go's zero time.
const EARLIEST_REAL_POLL = Date.UTC(2000, 0, 1)

/**
 * Classifies the last poll. A poll older than three intervals means the
 * poller is not running or cannot reach the registry. With no known
 * interval the poll is never called stale.
 */
export function describePoll(
  lastPollTime: string | undefined,
  intervalSeconds: number | undefined,
  now: Date = new Date()
): PollDescription {
  if (!lastPollTime) return { state: "never" }
  const at = Date.parse(lastPollTime)
  if (Number.isNaN(at) || at < EARLIEST_REAL_POLL) return { state: "never" }
  if (!intervalSeconds || intervalSeconds <= 0) return { state: "fresh", at: lastPollTime }
  const ageSeconds = (now.getTime() - at) / 1000
  return { state: ageSeconds > intervalSeconds * 3 ? "stale" : "fresh", at: lastPollTime }
}

export interface TestResult {
  message: string
  success: boolean
  results: { channel_id: string; type: string; success: boolean; error?: string }[]
}

export interface TestSummary {
  ok: boolean
  title: string
  description: string
}

/**
 * The daemon answers 200 to a subscription test even when a channel refused
 * the message, so the outcome is in `success`, not in the status code.
 */
export function summarizeTest(result: TestResult): TestSummary {
  if (result.success) {
    return { ok: true, title: "Test notification delivered", description: "Check your notification channels." }
  }
  const failures = (result.results ?? [])
    .filter((r) => !r.success)
    .map((r) => `${r.type}: ${r.error || "failed"}`)
  return {
    ok: false,
    title: "Test notification failed",
    description: failures.length > 0 ? failures.join("; ") : result.message,
  }
}

export interface WebhookTestResult {
  status: "success" | "error"
  message: string
  status_code?: number
  error?: string
}

/**
 * POST /api/v1/webhooks/test answers status "success" whenever the daemon got
 * any HTTP answer back, so a receiver that replied 500 still reads "success".
 * Only a 2xx from the receiver counts as a pass.
 */
export function summarizeWebhookTest(result: WebhookTestResult): TestSummary {
  if (result.status !== "success") {
    return {
      ok: false,
      title: "Webhook test failed",
      description: result.error || result.message,
    }
  }
  const code = result.status_code ?? 0
  const description = `The endpoint answered with HTTP ${code}.`
  if (code >= 200 && code < 300) {
    return { ok: true, title: "Webhook test succeeded", description }
  }
  return { ok: false, title: "Webhook test failed", description }
}
