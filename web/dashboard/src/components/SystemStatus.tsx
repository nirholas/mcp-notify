import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { useHealth, useStats } from "@/lib/hooks"
import { describeCheck, describePoll, formatInterval } from "@/lib/status"
import { formatRelativeTime } from "@/lib/utils"
import { AlertTriangle, CheckCircle } from "lucide-react"

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex items-center justify-between gap-4">
      <span className="text-sm text-muted-foreground">{label}</span>
      <span className="text-sm text-right">{children}</span>
    </div>
  )
}

function Dot({ ok }: { ok: boolean }) {
  return (
    <span
      aria-hidden="true"
      className={`inline-block w-2 h-2 rounded-full mr-2 ${ok ? "bg-success" : "bg-destructive"}`}
    />
  )
}

function Status({ ok, children }: { ok: boolean; children: React.ReactNode }) {
  return (
    <span className={ok ? "text-success" : "text-destructive"}>
      <Dot ok={ok} />
      {children}
    </span>
  )
}

/** Live daemon status. Every value comes from GET /health and GET /api/v1/stats. */
export function SystemStatus() {
  const health = useHealth()
  const stats = useStats()

  const loading = health.isLoading || (stats.isLoading && !health.data)
  const unreachable = health.isError
  const daemonOk = health.data?.status === "healthy"
  const database = describeCheck(health.data?.checks?.database)
  const registry = describeCheck(health.data?.checks?.registry)
  const poll = describePoll(stats.data?.last_poll_time, stats.data?.poll_interval_seconds)
  const interval = formatInterval(stats.data?.poll_interval_seconds)
  const healthy = !unreachable && daemonOk && database.ok && registry.ok && poll.state !== "stale"

  return (
    <Card>
      <CardHeader className="pb-3">
        <CardTitle className="text-base flex items-center gap-2">
          {loading || healthy ? (
            <CheckCircle className="h-4 w-4 text-success" />
          ) : (
            <AlertTriangle className="h-4 w-4 text-destructive" />
          )}
          System Status
        </CardTitle>
      </CardHeader>
      <CardContent className="space-y-3">
        {loading ? (
          <div className="space-y-3" aria-busy="true" aria-label="Loading system status">
            {[...Array(4)].map((_, i) => (
              <div key={i} className="flex items-center justify-between">
                <Skeleton className="h-4 w-28" />
                <Skeleton className="h-4 w-20" />
              </div>
            ))}
          </div>
        ) : unreachable ? (
          <div className="space-y-3" role="alert">
            <p className="text-sm text-destructive">
              The daemon did not answer on /health, so its state is unknown.
            </p>
            <p className="text-sm text-muted-foreground">
              Check that mcp-notify is running and that the dashboard proxies /health to it.
            </p>
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                health.refetch()
                stats.refetch()
              }}
            >
              Retry
            </Button>
          </div>
        ) : (
          <>
            <Row label="Daemon">
              <Status ok={daemonOk}>
                {daemonOk ? "Running" : "Degraded"}
                {health.data?.version ? ` (${health.data.version})` : ""}
              </Status>
            </Row>
            <Row label="Database">
              <Status ok={database.ok}>{database.label}</Status>
            </Row>
            <Row label="Registry Connection">
              <Status ok={registry.ok}>{registry.label}</Status>
            </Row>
            <Row label="Last Poll">
              {stats.isError ? (
                <span className="text-destructive">Unavailable</span>
              ) : poll.state === "never" ? (
                <span className="text-muted-foreground">Not polled yet</span>
              ) : (
                <Status ok={poll.state === "fresh"}>
                  {formatRelativeTime(poll.at)}
                  {poll.state === "stale" ? " (overdue)" : ""}
                </Status>
              )}
            </Row>
            <Row label="Poll Interval">
              {interval ?? <span className="text-muted-foreground">Unknown</span>}
            </Row>
          </>
        )}
      </CardContent>
    </Card>
  )
}
