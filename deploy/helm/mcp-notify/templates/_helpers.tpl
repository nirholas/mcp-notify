{{/*
Expand the name of the chart.
*/}}
{{- define "mcp-notify.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
We truncate at 63 chars because some Kubernetes name fields are limited to this (by the DNS naming spec).
If release name contains chart name it will be used as a full name.
*/}}
{{- define "mcp-notify.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "mcp-notify.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels
*/}}
{{- define "mcp-notify.labels" -}}
helm.sh/chart: {{ include "mcp-notify.chart" . }}
{{ include "mcp-notify.selectorLabels" . }}
{{- if .Chart.AppVersion }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{/*
Selector labels
*/}}
{{- define "mcp-notify.selectorLabels" -}}
app.kubernetes.io/name: {{ include "mcp-notify.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{/*
Create the name of the service account to use
*/}}
{{- define "mcp-notify.serviceAccountName" -}}
{{- if .Values.serviceAccount.create }}
{{- default (include "mcp-notify.fullname" .) .Values.serviceAccount.name }}
{{- else }}
{{- default "default" .Values.serviceAccount.name }}
{{- end }}
{{- end }}

{{/*
Full name of the bundled PostgreSQL subchart. Bitnami names it after the
release (not after this chart) unless postgresql.fullnameOverride is set.
*/}}
{{- define "mcp-notify.postgresqlFullname" -}}
{{- if .Values.postgresql.fullnameOverride }}
{{- .Values.postgresql.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default "postgresql" .Values.postgresql.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Full name of the bundled Redis subchart, named the same way.
*/}}
{{- define "mcp-notify.redisFullname" -}}
{{- if .Values.redis.fullnameOverride }}
{{- .Values.redis.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default "redis" .Values.redis.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Secret that holds the database password, as "name key" on one line, or
nothing when the database takes no password. The password is never written
into a ConfigMap or into the URL: the Deployment reads it from this secret
into DATABASE_PASSWORD and the URL refers to it as $(DATABASE_PASSWORD).
*/}}
{{- define "mcp-notify.databasePasswordSecret" -}}
{{- if .Values.postgresql.enabled }}
{{- $auth := .Values.postgresql.auth }}
{{- $keys := default dict $auth.secretKeys }}
{{- $key := default "password" $keys.userPasswordKey }}
{{- if eq $auth.username "postgres" }}
{{- $key = default "postgres-password" $keys.adminPasswordKey }}
{{- end }}
{{- printf "%s %s" (default (include "mcp-notify.postgresqlFullname" .) $auth.existingSecret) $key }}
{{- else if .Values.externalDatabase.existingSecret }}
{{- printf "%s %s" .Values.externalDatabase.existingSecret (default "database-password" .Values.externalDatabase.existingSecretKey) }}
{{- end }}
{{- end }}

{{/*
Get the database URL. It carries a reference to DATABASE_PASSWORD in place of
the password itself; see mcp-notify.databasePasswordSecret.
*/}}
{{- define "mcp-notify.databaseUrl" -}}
{{- $withPassword := ne (include "mcp-notify.databasePasswordSecret" .) "" }}
{{- if .Values.postgresql.enabled }}
{{- $login := .Values.postgresql.auth.username }}
{{- if $withPassword }}{{ $login = printf "%s:$(DATABASE_PASSWORD)" $login }}{{ end }}
{{- printf "postgres://%s@%s:5432/%s?sslmode=disable" $login (include "mcp-notify.postgresqlFullname" .) .Values.postgresql.auth.database }}
{{- else if .Values.externalDatabase.host }}
{{- $login := .Values.externalDatabase.username }}
{{- if $withPassword }}{{ $login = printf "%s:$(DATABASE_PASSWORD)" $login }}{{ end }}
{{- $url := printf "postgres://%s@%s:%d/%s" $login .Values.externalDatabase.host (.Values.externalDatabase.port | int) .Values.externalDatabase.database }}
{{- if .Values.externalDatabase.sslmode }}{{ $url = printf "%s?sslmode=%s" $url .Values.externalDatabase.sslmode }}{{ end }}
{{- $url }}
{{- else }}
{{- fail "No database is configured: set postgresql.enabled=true for the bundled PostgreSQL, externalDatabase.host for your own server, or existingSecret for a secret that holds database-url" }}
{{- end }}
{{- end }}

{{/*
Secret that holds the Redis password, as "name key" on one line, or nothing
when Redis takes no password.
*/}}
{{- define "mcp-notify.redisPasswordSecret" -}}
{{- if .Values.redis.enabled }}
{{- if .Values.redis.auth.enabled }}
{{- printf "%s %s" (default (include "mcp-notify.redisFullname" .) .Values.redis.auth.existingSecret) (default "redis-password" .Values.redis.auth.existingSecretPasswordKey) }}
{{- end }}
{{- else if .Values.externalRedis.existingSecret }}
{{- printf "%s %s" .Values.externalRedis.existingSecret (default "redis-password" .Values.externalRedis.existingSecretKey) }}
{{- end }}
{{- end }}

{{/*
Get the Redis URL, or nothing when Redis is not configured (the daemon then
runs without a cache). The password is referenced as $(REDIS_PASSWORD).
*/}}
{{- define "mcp-notify.redisUrl" -}}
{{- if .Values.externalRedis.password }}
{{- fail "externalRedis.password is not supported because it would be stored in the release. Put the password in a secret and set externalRedis.existingSecret" }}
{{- end }}
{{- $auth := "" }}
{{- if include "mcp-notify.redisPasswordSecret" . }}
{{- $auth = ":$(REDIS_PASSWORD)@" }}
{{- end }}
{{- if .Values.redis.enabled }}
{{- printf "redis://%s%s-master:6379/0" $auth (include "mcp-notify.redisFullname" .) }}
{{- else if .Values.externalRedis.host }}
{{- printf "redis://%s%s:%d/0" $auth .Values.externalRedis.host (.Values.externalRedis.port | int) }}
{{- end }}
{{- end }}
