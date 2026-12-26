# Resotone — the development stack, run with `tilt up -- --dev` (see Tiltfile).
#
# Needs NO secrets (see docker-compose.tilt.yml): no login, tenant via
# X-Dev-Tenant (editor) / X-Scope-OrgID (delivery), boot auto-migrate. The
# editor runs as a dev server with live reload.
# Server on http://localhost:3000 (healthz: /healthz).

# Host ports, overridable so this stack can run beside another one (the
# platform's Tilt holds 3000 and 5433). Defaults are the ports documented here.
#   RESONANS_API_PORT=3060 RESONANS_PG_PORT=5434 tilt up --port 10351
api_port = os.getenv('RESONANS_API_PORT', '3000')
pg_port = os.getenv('RESONANS_PG_PORT', '5433')
studio_port = os.getenv('RESONANS_STUDIO_PORT', '3030')
api_url = 'http://localhost:' + api_port
studio_url = 'http://localhost:' + studio_port
# docker-compose.tilt.yml reads the two it maps.
os.putenv('RESONANS_API_PORT', api_port)
os.putenv('RESONANS_PG_PORT', pg_port)

docker_compose('docker-compose.tilt.yml')

# Tilt builds the Go image from the compose `build:` context and live-reloads on
# source changes. Group everything under a 'resotone' label.
dc_resource('postgres', labels=['resotone'])
dc_resource('resotone', labels=['resotone'])

# Manual button: seed the demo course (all block types + quiz + page)
# for the dev tenant 11111111-1111-1111-1111-111111111111. Run once after up.
local_resource(
    'resotone-seed',
    cmd='docker compose -f docker-compose.tilt.yml --profile seed run --rm resotone-seed',
    labels=['resotone'],
    auto_init=False,
    trigger_mode=TRIGGER_MODE_MANUAL,
    resource_deps=['resotone'],
)

# The editor (Resotone Studio) in dev mode — no login, tenant via X-Dev-Tenant —
# at http://localhost:3030. For live preview, run a site that has a preview route
# beside it (examples/visual-editing).
local_resource(
    'resotone-studio',
    serve_cmd='pnpm install --frozen-lockfile && pnpm dev --port ' + studio_port,
    serve_dir='studio',
    serve_env={
        'RESONANS_DEV_API': api_url,
        'NUXT_PUBLIC_DEV_TENANT': '11111111-1111-1111-1111-111111111111',
    },
    links=[link(studio_url, 'Resotone editor')],
    labels=['resotone'],
    resource_deps=['resotone'],
)
