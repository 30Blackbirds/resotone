#!/usr/bin/env bash
# The stack the browser tests run against, the same way on a laptop and in CI.
#
#   scripts/e2e-stack.sh up       build, start, wait until healthy, return
#   scripts/e2e-stack.sh down     stop everything and delete its data
#   scripts/e2e-stack.sh run      up, then stay in the foreground; Ctrl-C or
#                                 SIGTERM takes it down (Playwright's webServer)
#   scripts/e2e-stack.sh status   what is running
#
# What runs:
#   Postgres         in Docker (scripts/e2e-compose.yml) when `docker info`
#                    works, otherwise initdb + pg_ctl from PATH (16 or newer).
#                    E2E_STACK_MODE=docker|process forces one.
#   resotone-e2efake mail sink, OpenID Connect provider and link ageing
#                    (internal/e2efake).
#   API x3, Studio x4  "full" sends mail and offers single sign-on; "bare" does
#                    neither; "strict" does both and requires a second
#                    sign-in step; "down" is a Studio of "full" whose provider
#                    does not answer. The API instances are one `go build`
#                    binary, the Studios run one `nuxt build`, so all compiling
#                    is done before a browser starts.
#
# Ports: scripts/e2e-stack.env. State, logs and the database: $E2E_STATE_DIR
# (default .e2e/ in the repository, which git ignores). Nothing listens on
# anything but loopback, and every secret here is generated per run.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
STATE="${E2E_STATE_DIR:-$ROOT/.e2e}"
COMPOSE=(docker compose -f "$ROOT/scripts/e2e-compose.yml" -p resotone-e2e)

# Ports: the environment wins over the file.
while IFS='=' read -r key value; do
  case "$key" in ''|\#*) continue ;; esac
  if [ -z "${!key:-}" ]; then export "$key=$value"; fi
done < "$ROOT/scripts/e2e-stack.env"

log() { printf '[e2e-stack] %s\n' "$*" >&2; }
die() { log "$*"; exit 1; }

mode() {
  case "${E2E_STACK_MODE:-auto}" in
    docker|process) echo "${E2E_STACK_MODE}" ;;
    auto) if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then echo docker; else echo process; fi ;;
    *) die "E2E_STACK_MODE must be auto, docker or process" ;;
  esac
}

# wait_for <name> <url> [seconds]: poll until the URL answers 2xx or 3xx.
wait_for() {
  local name="$1" url="$2" limit="${3:-120}" i=0
  until curl -fsS -o /dev/null "$url" 2>/dev/null; do
    i=$((i + 1))
    if [ "$i" -ge "$limit" ]; then
      log "$name did not answer $url within ${limit}s; its log:"
      tail -n 40 "$STATE/logs/$name.log" >&2 2>/dev/null || true
      exit 1
    fi
    sleep 1
  done
  log "$name is up ($url)"
}

# start <name> <command...>: run in the background with its own log and pid.
start() {
  local name="$1"; shift
  nohup "$@" >"$STATE/logs/$name.log" 2>&1 &
  echo $! >"$STATE/pids/$name"
}

# free <port>...: fail when something already listens there. Otherwise a stale
# server from an earlier run answers the health check in place of this one.
free() {
  local port
  for port in "$@"; do
    if (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; then
      die "port $port is already in use; stop what listens there (lsof -i :$port) or change it in scripts/e2e-stack.env"
    fi
  done
}

secret() { od -An -N24 -tx1 /dev/urandom | tr -d ' \n'; }

psql_admin() {
  if [ "$(cat "$STATE/mode")" = docker ]; then
    "${COMPOSE[@]}" exec -T postgres psql -v ON_ERROR_STOP=1 -q -U postgres "$@"
  else
    psql -v ON_ERROR_STOP=1 -q -h 127.0.0.1 -p "$E2E_PG_PORT" -U postgres "$@"
  fi
}

postgres_up() {
  if [ "$(cat "$STATE/mode")" = docker ]; then
    "${COMPOSE[@]}" up -d --wait postgres >&2
  else
    [ "$(id -u)" != 0 ] || die "initdb refuses to run as root: run the stack as another user, or with Docker"
    command -v initdb >/dev/null || die "no Docker and no initdb on PATH: install Postgres 16+ or Docker"
    LC_ALL=C initdb -D "$STATE/pg" -U postgres --auth=trust -E UTF8 --locale=C >"$STATE/logs/initdb.log" 2>&1 ||
      { tail -n 20 "$STATE/logs/initdb.log" >&2; die "initdb failed"; }
    LC_ALL=C pg_ctl -D "$STATE/pg" -l "$STATE/logs/postgres.log" -w \
      -o "-p $E2E_PG_PORT -c listen_addresses=127.0.0.1 -c unix_socket_directories='' -c fsync=off" start >&2
  fi
  # One owner role for every installation. Not a superuser and not BYPASSRLS,
  # so row level security binds it: the migrations force RLS on the owner.
  psql_admin -d postgres <<SQL
create role resotone_e2e login password 'e2e' nosuperuser nobypassrls;
create database resotone_e2e owner resotone_e2e;
create database resotone_e2e_bare owner resotone_e2e;
create database resotone_e2e_strict owner resotone_e2e;
SQL
  log "postgres is up ($(cat "$STATE/mode"), port $E2E_PG_PORT)"
}

build() {
  mkdir -p "$STATE/bin"
  log "go build (API and fakes)"
  (cd "$ROOT" && go build -o "$STATE/bin/resotone" ./cmd/resotone && go build -o "$STATE/bin/resotone-e2efake" ./cmd/resotone-e2efake)
  if [ ! -f "$ROOT/studio/.output/server/index.mjs" ] || [ "${E2E_REBUILD_STUDIO:-0}" = 1 ]; then
    log "nuxt build (Studio)"
    (cd "$ROOT/studio" && pnpm build >"$STATE/logs/studio-build.log" 2>&1) || { tail -n 40 "$STATE/logs/studio-build.log" >&2; exit 1; }
  fi
}

# api <name> <port> <database> <studio port> [KEY=VALUE...]
api() {
  local name="$1" port="$2" db="$3" studio="$4"; shift 4
  start "$name" env NODE_ENV=development PORT="$port" PUBLIC_URL="http://127.0.0.1:$port" \
    DATABASE_URL="postgres://resotone_e2e:e2e@127.0.0.1:$E2E_PG_PORT/$db?sslmode=disable" \
    RESONANS_EDITOR_URL="http://localhost:$studio" \
    RESONANS_LIMIT_SIGNIN_ACCOUNT=3/15m RESONANS_LIMIT_SIGNIN_SOURCE=100000/15m RESONANS_LIMIT_MAIL=1000/1h \
    RESONANS_APP_CODE_KEY="$(secret)" RESONANS_DEFAULT_LOCALE=en LOG_LEVEL=info "$@" "$STATE/bin/resotone"
}

# The node binary itself: a version manager's `node` shim runs it as a child,
# and the pid kept for down would then be the shim's.
NODE="$(node -p process.execPath)"

# studio <name> <port> <api port> [KEY=VALUE...]
studio() {
  local name="$1" port="$2" apiport="$3"; shift 3
  start "$name" env HOST=127.0.0.1 PORT="$port" NUXT_EDITOR_URL="http://localhost:$port" \
    NUXT_EDITOR_API_URL="http://127.0.0.1:$apiport" NUXT_EDITOR_SESSION_SECRET="$(secret)" \
    NUXT_PUBLIC_EDITOR_LOCALE=en "$@" "$NODE" "$ROOT/studio/.output/server/index.mjs"
}

up() {
  if [ -f "$STATE/mode" ]; then die "a stack is already up in $STATE; run down first"; fi
  free "$E2E_PG_PORT" "$E2E_FAKE_HTTP_PORT" "$E2E_FAKE_SMTP_PORT" "$E2E_API_PORT" "$E2E_API_BARE_PORT" \
    "$E2E_API_STRICT_PORT" "$E2E_STUDIO_PORT" "$E2E_STUDIO_BARE_PORT" "$E2E_STUDIO_STRICT_PORT" \
    "$E2E_STUDIO_DOWN_PORT"
  mkdir -p "$STATE/logs" "$STATE/pids"
  mode >"$STATE/mode"
  build
  postgres_up

  local fake="http://127.0.0.1:$E2E_FAKE_HTTP_PORT"
  start fake env E2EFAKE_HTTP_ADDR="127.0.0.1:$E2E_FAKE_HTTP_PORT" E2EFAKE_SMTP_ADDR="127.0.0.1:$E2E_FAKE_SMTP_PORT" \
    E2EFAKE_ISSUER="$fake" E2EFAKE_CLIENT_ID=resotone-studio E2EFAKE_AUDIENCE=resotone-api \
    E2EFAKE_REDIRECT_URIS="http://localhost:$E2E_STUDIO_PORT/auth/callback,http://localhost:$E2E_STUDIO_PORT/login,http://localhost:$E2E_STUDIO_STRICT_PORT/auth/callback,http://localhost:$E2E_STUDIO_STRICT_PORT/login" \
    E2EFAKE_DATABASE_URL="postgres://resotone_e2e:e2e@127.0.0.1:$E2E_PG_PORT/resotone_e2e?sslmode=disable" \
    "$STATE/bin/resotone-e2efake"
  wait_for fake "$fake/healthz"

  local sso_api=(RESONANS_JWT_ISSUER="$fake" RESONANS_JWKS_URL="$fake/jwks" RESONANS_JWT_AUDIENCE=resotone-api
    RESONANS_ALLOW_INSECURE_JWKS=1)
  local mail_api=(RESONANS_SMTP_HOST=127.0.0.1 RESONANS_SMTP_PORT="$E2E_FAKE_SMTP_PORT" RESONANS_SMTP_SECURITY=none
    RESONANS_MAIL_FROM=studio@e2e.test RESONANS_MAIL_POLL=200ms)
  # Webhooks with a secret, to a receiver on this machine.
  api api "$E2E_API_PORT" resotone_e2e "$E2E_STUDIO_PORT" "${mail_api[@]}" "${sso_api[@]}" \
    RESONANS_PREVIEW_SECRET="$(secret)" RESONANS_WEBHOOK_KEY="$(secret)" RESONANS_WEBHOOK_ALLOW_PRIVATE=1
  api api-bare "$E2E_API_BARE_PORT" resotone_e2e_bare "$E2E_STUDIO_BARE_PORT"
  api api-strict "$E2E_API_STRICT_PORT" resotone_e2e_strict "$E2E_STUDIO_STRICT_PORT" "${mail_api[@]}" "${sso_api[@]}" \
    RESONANS_SECOND_STEP_REQUIRED=1 RESONANS_SECOND_STEP_METHOD_CLAIM=amr RESONANS_SECOND_STEP_METHODS=otp
  wait_for api "http://127.0.0.1:$E2E_API_PORT/healthz"
  wait_for api-bare "http://127.0.0.1:$E2E_API_BARE_PORT/healthz"
  wait_for api-strict "http://127.0.0.1:$E2E_API_STRICT_PORT/healthz"

  local sso_studio=(NUXT_OIDC_ISSUER="$fake" NUXT_OIDC_CLIENT_ID=resotone-studio NUXT_OIDC_CLIENT_SECRET="$(secret)"
    NUXT_OIDC_ALLOW_INSECURE=1)
  studio studio "$E2E_STUDIO_PORT" "$E2E_API_PORT" "${sso_studio[@]}"
  studio studio-strict "$E2E_STUDIO_STRICT_PORT" "$E2E_API_STRICT_PORT" "${sso_studio[@]}" \
    NUXT_OIDC_SECOND_STEP_PARAMS="acr_values=mfa"
  studio studio-bare "$E2E_STUDIO_BARE_PORT" "$E2E_API_BARE_PORT"
  # Port 1 of loopback: nothing listens there, so the provider is down at once.
  studio studio-down "$E2E_STUDIO_DOWN_PORT" "$E2E_API_PORT" "${sso_studio[@]}" NUXT_OIDC_ISSUER=http://127.0.0.1:1
  wait_for studio "http://127.0.0.1:$E2E_STUDIO_PORT/healthz"
  wait_for studio-bare "http://127.0.0.1:$E2E_STUDIO_BARE_PORT/healthz"
  wait_for studio-strict "http://127.0.0.1:$E2E_STUDIO_STRICT_PORT/healthz"
  wait_for studio-down "http://127.0.0.1:$E2E_STUDIO_DOWN_PORT/healthz"
  log "stack is up; logs in $STATE/logs"
}

down() {
  [ -d "$STATE" ] || return 0
  if [ -d "$STATE/pids" ]; then
    local f pid i
    for f in "$STATE"/pids/*; do
      [ -f "$f" ] && kill "$(cat "$f")" 2>/dev/null || true
    done
    # Wait for each to exit, so that the next up finds its ports free.
    for f in "$STATE"/pids/*; do
      [ -f "$f" ] || continue
      pid="$(cat "$f")"
      for i in $(seq 1 50); do kill -0 "$pid" 2>/dev/null || break; sleep 0.2; done
      kill -9 "$pid" 2>/dev/null || true
    done
  fi
  if [ -f "$STATE/mode" ] && [ "$(cat "$STATE/mode")" = docker ]; then
    "${COMPOSE[@]}" down -v >&2 2>/dev/null || true
  elif [ -d "$STATE/pg" ]; then
    pg_ctl -D "$STATE/pg" -m fast stop >/dev/null 2>&1 || true
  fi
  rm -rf "$STATE/pg" "$STATE/pids" "$STATE/mode"
  log "stack is down"
}

status() {
  [ -f "$STATE/mode" ] || { log "no stack in $STATE"; return 0; }
  log "mode: $(cat "$STATE/mode")"
  for f in "$STATE"/pids/*; do
    if kill -0 "$(cat "$f")" 2>/dev/null; then log "$(basename "$f"): running"; else log "$(basename "$f"): stopped"; fi
  done
}

case "${1:-}" in
  up) up ;;
  down) down ;;
  status) status ;;
  run)
    trap 'down; exit 0' INT TERM
    trap down EXIT
    up
    while :; do sleep 1; done
    ;;
  *) die "usage: $0 up|down|run|status" ;;
esac
