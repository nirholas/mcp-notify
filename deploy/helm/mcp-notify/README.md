# mcp-notify Helm chart

Installs the MCP Notify daemon (HTTP API, registry poller, notifier) on Kubernetes. The chart is not published to a Helm repository: install it from a clone of this repository.

```bash
cd deploy/helm
helm dependency build ./mcp-notify   # fetches the Bitnami PostgreSQL and Redis subcharts
helm install mcp-notify ./mcp-notify --namespace mcp-notify --create-namespace
```

`helm dependency build` is only needed while `postgresql.enabled` or `redis.enabled` is true. All keys are documented in `values.yaml`.

## Connecting the database

There are three ways to tell the daemon where PostgreSQL is. In every one the password stays in a Kubernetes Secret: the chart never writes it into a ConfigMap or into the release values.

### 1. Bundled PostgreSQL (default)

`postgresql.enabled: true` installs the Bitnami subchart. The Deployment reads the password from the secret that subchart creates (`<release>-postgresql`, key `password`) into the `DATABASE_PASSWORD` variable, so an auto-generated password works without any setting. To use a secret you manage yourself, set `postgresql.auth.existingSecret` (and `postgresql.auth.secretKeys.userPasswordKey` if the key is not `password`).

### 2. Your own server

Turn the bundled database off, describe the server in values and point the chart at a secret that holds the password:

```bash
kubectl create secret generic db-credentials \
  --from-literal=database-password='s3cret'

helm install mcp-notify ./mcp-notify \
  --set postgresql.enabled=false \
  --set externalDatabase.host=db.example.internal \
  --set externalDatabase.username=notify \
  --set externalDatabase.database=registry \
  --set externalDatabase.sslmode=verify-full \
  --set externalDatabase.existingSecret=db-credentials
```

The chart builds `postgres://notify:$(DATABASE_PASSWORD)@db.example.internal:5432/registry?sslmode=verify-full`. `DATABASE_PASSWORD` is filled from the secret (`externalDatabase.existingSecretKey`, default `database-password`) and Kubernetes expands the reference when the container starts. The password sits inside a URL, so it must be URL-safe: percent-encode characters such as `@`, `:`, `/`, `?`, `#` and `%`. Leave `externalDatabase.existingSecret` empty only for a server that accepts connections without a password.

### 3. A complete URL in a secret

Set `existingSecret` to a secret with a `database-url` key (and optionally `redis-url`). The chart passes both through and ignores every other database and Redis setting. Use this when the URL needs options the chart does not expose.

```bash
kubectl create secret generic mcp-notify-secrets \
  --from-literal=database-url='postgres://user:pass@host:5432/db?sslmode=require' \
  --from-literal=redis-url='redis://:pass@host:6379/0'

helm install mcp-notify ./mcp-notify --set existingSecret=mcp-notify-secrets
```

If none of the three is configured, `helm template` and `helm install` stop with a message naming the settings, instead of rendering an empty `DATABASE_URL`.

## Connecting Redis

Redis is optional. The bundled subchart (`redis.enabled: true`) needs no setting; with `redis.auth.enabled: true` the password is read from the subchart secret the same way. For your own server set `redis.enabled=false`, `externalRedis.host` and, when it has a password, `externalRedis.existingSecret` (key `externalRedis.existingSecretKey`, default `redis-password`). A plain `externalRedis.password` is refused because it would be stored in the release.

## Replicas

`replicaCount` and the autoscaler can run any number of pods. All of them serve the API; one, elected with a PostgreSQL advisory lock, polls the registry, sends the digest emails and retries failed notifications, and another pod takes over within seconds if it stops. Each pod opens one extra database connection for the election, so connect it to PostgreSQL directly and not through a transaction-mode pooler.

## Checking the chart

`go test ./test/consistency -run TestChart` renders the chart with `helm template` for each of the cases above and checks the environment of the Deployment and that no ConfigMap carries a password or a URL. The tests skip when `helm` is not installed. They remove the subchart dependencies from a temporary copy of the chart, so they need no network.
