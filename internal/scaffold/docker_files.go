package scaffold

import (
	"fmt"
	"path/filepath"
	"strings"
)

func writeDockerFiles(root string, opts Options) error {
	files := map[string]string{
		filepath.Join(root, "docker-compose.yml"): dockerCompose(opts),
	}

	if opts.Architecture == ArchSingle {
		// Single-app: one binary (Go server + embedded SPA), one Dockerfile at
		// the project root. We deliberately skip apps/api/Dockerfile + the
		// multi-app docker-compose.prod.yml because both expect a monorepo
		// layout (apps/api/go.mod, apps/web, ...) that doesn't exist in
		// --single. PaaS tools like Dokploy auto-detect Dockerfiles, so any
		// leftover apps/api/Dockerfile gets picked up and fails the build.
		files[filepath.Join(root, "Dockerfile")] = dockerfileSingle()
	} else {
		files[filepath.Join(root, "docker-compose.prod.yml")] = dockerComposeProd(opts)
		// The overlay for a host whose Docker address pool is already full:
		// it joins an existing network rather than asking for a subnet.
		files[filepath.Join(root, "docker-compose.shared-network.yml")] = dockerComposeSharedNetwork(opts)
		files[filepath.Join(root, "apps", "api", "Dockerfile")] = dockerfileAPI()
		// Railway builds from this Dockerfile rather than guessing with
		// Nixpacks, and gets the health check and restart policy with it.
		// `grit deploy --railway` uploads apps/api as the context, which is
		// what the Dockerfile expects: it copies go.mod from the context root,
		// and the Go module is apps/api rather than the monorepo.
		files[filepath.Join(root, "apps", "api", "railway.json")] = railwayJSON()
		// The API image builds from apps/api, which the root .dockerignore does not cover.
		files[filepath.Join(root, "apps", "api", ".dockerignore")] = apiDockerIgnore
		// Frontend choice decides the image: a Vite app builds to a static
		// dist/ served by nginx, whereas Next.js builds a standalone Node
		// server. Handing a Vite app the Next.js Dockerfile fails the build —
		// it copies .next/standalone and runs `node server.js`, neither of
		// which a Vite build produces.
		if opts.ShouldIncludeWeb() {
			if opts.UseTanStack() {
				files[filepath.Join(webAppRoot(root, opts), "Dockerfile")] = dockerfileVite("web")
				files[filepath.Join(webAppRoot(root, opts), "nginx.conf")] = viteNginxConf("web")
			} else {
				files[filepath.Join(webAppRoot(root, opts), "Dockerfile")] = dockerfileNextJS("web")
			}
		}
		if opts.ShouldIncludeAdmin() {
			if opts.UseTanStack() {
				files[filepath.Join(root, "apps", "admin", "Dockerfile")] = dockerfileVite("admin")
				files[filepath.Join(root, "apps", "admin", "nginx.conf")] = viteNginxConf("admin")
			} else {
				files[filepath.Join(root, "apps", "admin", "Dockerfile")] = dockerfileNextJS("admin")
			}
		}
		if opts.ShouldIncludeDocs() {
			files[filepath.Join(root, "apps", "docs", "Dockerfile")] = dockerfileNextJS("docs")
		}
	}

	if opts.Architecture != ArchAPI {
		files[filepath.Join(root, ".dockerignore")] = dockerIgnore()
	}

	for path, content := range files {
		if err := writeFile(path, content); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}

	return nil
}

func dockerCompose(opts Options) string {
	return fmt.Sprintf(`# Local development infrastructure.
#
# Every port is bound to 127.0.0.1 — that means these services are
# reachable from YOUR machine only, not from your LAN, not from the
# wider internet. Public binding (the Docker default) on a laptop on
# a coffee-shop wifi exposes Postgres with grit:grit credentials to
# the room. Don't do that.
#
# If you need to share infra with a teammate, use a VPN (Tailscale,
# Wireguard) and forward 127.0.0.1:5432 from your machine — never
# rebind to 0.0.0.0.
services:
  postgres:
    image: postgres:16-alpine
    container_name: %s-postgres
    restart: unless-stopped
    ports:
      # Host port 5434 (not the Postgres-default 5432) avoids two common
      # collisions: a Postgres service installed on the host, and Windows
      # WinNAT reserving 5432 inside its dynamic Hyper-V port range
      # ("An attempt was made to access a socket in a way forbidden..."
      # — see `+"`netsh int ipv4 show excludedportrange protocol=tcp`"+`).
      # The container still listens on 5432 inside the Docker network.
      - "127.0.0.1:${POSTGRES_PORT:-5434}:5432"
    # Credentials come from .env (POSTGRES_USER / POSTGRES_PASSWORD / POSTGRES_DB).
    # Edit them ONLY in .env — never duplicate them here. The :- syntax
    # provides a fallback so 'docker compose up' still works if the env
    # var is somehow missing.
    environment:
      POSTGRES_USER: ${POSTGRES_USER:-grit}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:-grit}
      POSTGRES_DB: ${POSTGRES_DB:-%s}
    volumes:
      - postgres-data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ${POSTGRES_USER:-grit}"]
      interval: 5s
      timeout: 5s
      retries: 5

  redis:
    image: redis:7-alpine
    container_name: %s-redis
    restart: unless-stopped
    ports:
      # Host 6380 (not the Redis-default 6379) avoids native Redis installs
      # — Memurai on Windows, brew/apt Redis on macOS/Linux, WSL Redis.
      # Container still listens on 6379 inside the Docker network.
      - "127.0.0.1:${REDIS_PORT:-6380}:6379"
    volumes:
      - redis-data:/data
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 5s
      timeout: 5s
      retries: 5

`+minioInitService+`  minio:
    `+minioImageNew+`    container_name: %s-minio
`+minioRunAsUser+``+minioInitDependsOn+`    restart: unless-stopped
    ports:
      # Host 9002 / 9003 (not the MinIO-default 9000 / 9001) avoids
      # collisions with Portainer (9000) and a handful of monitoring
      # stacks that grab 9000/9001. Container still listens on 9000/9001
      # inside the Docker network.
      #
`+devMinioPortsNew+``+devMinioCredsCommentNew+`    environment:
      MINIO_ROOT_USER: ${MINIO_ACCESS_KEY:?set MINIO_ACCESS_KEY in .env}
      MINIO_ROOT_PASSWORD: ${MINIO_SECRET_KEY:?set MINIO_SECRET_KEY in .env}
    volumes:
      - minio-data:/data
    command: server /data --console-address ":9001"

  mailhog:
    image: mailhog/mailhog
    container_name: %s-mailhog
    restart: unless-stopped
    ports:
      - "127.0.0.1:${MAILHOG_SMTP_PORT:-1025}:1025"
      - "127.0.0.1:${MAILHOG_UI_PORT:-8025}:8025"

volumes:
  postgres-data:
  redis-data:
  minio-data:
`, opts.ProjectName, opts.ProjectName, opts.ProjectName, opts.ProjectName, opts.ProjectName)
}

// frontendBuildArgs returns the build args for a frontend image. Vite inlines
// env at build time and only exposes VITE_*-prefixed vars, so a Vite app given
// NEXT_PUBLIC_API_URL silently builds against the localhost default and every
// API call fails in production.
func frontendBuildArgs(opts Options) string {
	if opts.UseTanStack() {
		return `        VITE_API_URL: ${API_URL:-http://localhost:8080}
        VITE_THEME: ${THEME:-atlas}`
	}
	return nextPublicComposeArgs("web")
}

// adminBuildArgs is the admin image's build args. The admin reads five
// variables the web app does not, including the two that decide when a session
// warns and when it ends.
func adminBuildArgs(opts Options) string {
	if opts.UseTanStack() {
		return `        VITE_API_URL: ${API_URL:-http://localhost:8080}
        VITE_THEME: ${THEME:-atlas}`
	}
	return nextPublicComposeArgs("admin")
}

// frontendRuntimeEnv is the web container's environment. A Next.js app renders
// its public pages on the server, which reaches the API over the Docker network
// by service name: NEXT_PUBLIC_API_URL is the browser's address, and inside the
// container localhost is the container itself.
func frontendRuntimeEnv(opts Options) string {
	if opts.UseTanStack() {
		return ""
	}
	return composeWebAPIEnv
}

func dockerComposeProd(opts Options) string {
	name := opts.ProjectName

	result := fmt.Sprintf(`# Production stack.
#
# Security posture: nothing in this file uses ` + "`ports:`" + ` — only
# ` + "`expose:`" + `. That means none of these services bind to the public host
# interface. Traffic reaches the API and the front-ends ONLY through
# your reverse proxy (Traefik, Caddy, nginx, or a managed PaaS like
# Dokploy/Coolify), which lives on the same Docker network and routes
# domain.com → ` + "`api:8080`" + `, app.domain.com → ` + "`admin:3000`" + `, etc.
#
# Postgres and Redis have NO host binding at all — they're reachable
# only by containers on this stack's own network. That is the property you
# want: a successful host-level compromise still has to pop a container
# to reach the database.
#
# That network is Compose's implicit <project>_default, and this file
# deliberately declares none of its own. Docker slices bridge subnets out
# of 172.17.0.0/12 in /16 blocks, which is about sixteen networks for the
# entire daemon, and it does not release them when a deploy fails or a
# project is deleted. A named network here would take a second subnet and
# buy nothing the default does not already give. On a host whose pool is
# already full, use docker-compose.shared-network.yml, which creates none.
#
# MinIO is included as an option but most production deployments use
# Cloudflare R2 or AWS S3 (see STORAGE_* in .env). Delete the minio
# service if you're on managed object storage.
#
# To configure your reverse proxy:
#   - Point your apex domain at the api container's expose port (8080)
#   - Point app.domain.com at the admin container (3000)
#   - Point www.domain.com at the web container (3000)
#   - Use Let's Encrypt or your PaaS' auto-TLS for HTTPS — never serve
#     the API over plain HTTP in production.

services:
` + composeMigrateService + composeDBProvider + composeAPIPostgresNew + composeAPIDependsNew + `
  api:
    build:
      context: ./apps/api
      dockerfile: Dockerfile
    restart: unless-stopped
    expose:
      - "8080"
    env_file:
      - .env
` + composeAPICommentNew + `    environment:
` + composeDBProvider + composeAPIPostgresNew + composeRedisURLNew + `      MINIO_ENDPOINT: http://minio:9000
` + composeAPIDependsNew + `      migrate:
        condition: service_completed_successfully
      redis:
        condition: service_healthy
`)

	if opts.ShouldIncludeWeb() {
		result += fmt.Sprintf(`
  web:
    build:
      context: .
      dockerfile: apps/web/Dockerfile
      args:
%s
%s    restart: unless-stopped
    expose:
      - "3000"
`, frontendBuildArgs(opts), frontendRuntimeEnv(opts))
	}

	if opts.ShouldIncludeAdmin() {
		result += fmt.Sprintf(`
  admin:
    build:
      context: .
      dockerfile: apps/admin/Dockerfile
      args:
%s
    restart: unless-stopped
    expose:
      - "3000"
`, adminBuildArgs(opts))
	}

	if opts.ShouldIncludeDocs() {
		result += `
  docs:
    build:
      context: .
      dockerfile: apps/docs/Dockerfile
    restart: unless-stopped
    expose:
      - "3002"
`
	}

	result += fmt.Sprintf(`
  postgres:
    image: postgres:16-alpine
    restart: unless-stopped
    # Only the settings Postgres reads, from the same .env the api uses. With
    # env_file it was handed all of .env: the JWT secret, the Sentinel keys and
    # every dashboard password. The password has no fallback, so a stack that
    # cannot find it refuses to start rather than run on "grit".
    environment:
      POSTGRES_USER: ${POSTGRES_USER:-grit}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:?set POSTGRES_PASSWORD in .env}
      POSTGRES_DB: ${POSTGRES_DB:-%s}
    volumes:
      - postgres-data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ${POSTGRES_USER:-grit} -d ${POSTGRES_DB:-%s}"]
      interval: 5s
      timeout: 5s
      retries: 5

  # Connection pooler. Postgres forks a backend process per connection, so
  # connection count — not query load — is usually what falls over first. The
  # API and the asynq workers are separate processes against the same database,
  # which is exactly that setup, and the failure ("too many clients already")
  # arrives long before any traffic that would justify it.
  #
  # transaction pooling multiplexes many client connections onto few server
  # ones. The tradeoff: session-scoped state (LISTEN/NOTIFY, session advisory
  # locks, prepared statements outside a transaction) does not survive it. Grit
  # uses none of those, but if you add them, point that code at postgres:5432
  # directly and leave everything else on the pooler.
  #
`+pgbouncerUseNew+`  pgbouncer:
    image: edoburu/pgbouncer:v1.25.2-p0
    restart: unless-stopped
    depends_on:
      postgres:
        condition: service_healthy
    environment:
      DB_HOST: postgres
      DB_PORT: 5432
      DB_USER: ${POSTGRES_USER:-grit}
      DB_PASSWORD: ${POSTGRES_PASSWORD:?set POSTGRES_PASSWORD in .env}
      DB_NAME: ${POSTGRES_DB:-%s}
`+pgbouncerListenNew+`      # Client slots the app may open, against server connections actually held
      # open to Postgres. The whole point is that the first number can be much
      # larger than the second.
      MAX_CLIENT_CONN: 500
      DEFAULT_POOL_SIZE: 20
      AUTH_TYPE: scram-sha-256
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -h 127.0.0.1 -p 6432 -U ${POSTGRES_USER:-grit}"]
      interval: 10s
      timeout: 5s
      retries: 5

  redis:
    image: redis:7-alpine
    restart: unless-stopped
`+composeRedisAuth+`    volumes:
      - redis-data:/data
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 5s
      timeout: 5s
      retries: 5

`+minioInitService+`  minio:
    `+minioImageNew+``+minioRunAsUser+``+minioInitDependsOn+`    restart: unless-stopped
    # Only its root credentials, with no default. Presigned uploads put MinIO
    # behind the public proxy, where minioadmin/minioadmin is the whole bucket.
    environment:
      MINIO_ROOT_USER: ${MINIO_ACCESS_KEY:?set MINIO_ACCESS_KEY in .env}
      MINIO_ROOT_PASSWORD: ${MINIO_SECRET_KEY:?set MINIO_SECRET_KEY in .env}
    volumes:
      - minio-data:/data
    command: server /data --console-address ":9001"

volumes:
  postgres-data:
  redis-data:
  minio-data:
`, name, name, name)

	return result
}

// dockerfileSingle is the Dockerfile for --single architecture: one binary
// that bundles the Go server and an embedded SPA. Multi-stage:
//
//  1. nodeImage        builds the frontend bundle to /app/frontend/dist
//  2. golang:<GoToolchainPin>-alpine builds the Go binary with //go:embed picking up
//     the frontend output from the project root
//  3. runtimeAlpineImage runtime, drops to a non-root user, with a HEALTHCHECK
//
// Notes that paid for themselves debugging real deploys:
//   - pnpm is pinned to pnpmVersion, the release CI installs. pnpm@latest
//     moves between majors, and pnpm 9 ignored onlyBuiltDependencies.
//   - chown /app to the runtime user BEFORE the USER directive. Otherwise
//     Sentinel/Pulse fail to open their embedded SQLite stores and report
//     the misleading "out of memory (14)" — which is actually
//     SQLITE_CANTOPEN for permission-denied.
func dockerfileSingle() string {
	return `# syntax=docker/dockerfile:1.7
# ---------- Stage 1: build the SPA bundle ----------
FROM ` + nodeImage + ` AS frontend
WORKDIR /app/frontend

` + pnpmPinNew + `
COPY frontend/package.json frontend/pnpm-lock.yaml* ./
RUN pnpm install --no-frozen-lockfile

COPY frontend/ ./
RUN pnpm build

# ---------- Stage 2: build the Go binary ----------
FROM golang:` + GoToolchainPin + `-alpine AS gobuild
WORKDIR /app

RUN apk add --no-cache git
COPY go.mod go.sum ./
RUN go mod download

# Copy source, then drop the freshly-built SPA bundle into the location the
# //go:embed all:frontend/dist directive expects (project root).
COPY . .
COPY --from=frontend /app/frontend/dist ./frontend/dist

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/server .

# ---------- Stage 3: minimal runtime ----------
FROM ` + runtimeAlpineImage + `
RUN apk add --no-cache ca-certificates tzdata

# Packages a plugin needs at runtime go here, such as ffmpeg for grit plugin
# add video.
# grit:runtime-packages

# Create non-root user.
RUN addgroup -S app && adduser -S -G app app

WORKDIR /app
COPY --from=gobuild /out/server ./server

# IMPORTANT: chown happens before the USER directive. Sentinel/Pulse open
# embedded SQLite stores relative to CWD; without write access here they
# crash with "unable to open database file: out of memory (14)".
RUN chown -R app:app /app

USER app

EXPOSE 8080
ENV PORT=8080

` + apiHealthcheck + `CMD ["./server"]
`
}

func dockerfileAPI() string {
	return `# Build stage
#
# IMAGE_BACKEND selects the image optimisation backend.
#
#   purego  (default) no system libraries, static binary, JPEG + lossless WebP
#   vips              libvips: lossy WebP and AVIF, and files roughly 4x
#                     smaller on a photograph, at the cost of cgo and a
#                     runtime dependency on libvips
#
#   docker build --build-arg IMAGE_BACKEND=vips -f Dockerfile.api .
#
# Docker is the right place to opt in: the image controls the environment, so
# libvips is guaranteed present at build and at run. "grit deploy" cannot do
# this, because it cross-compiles to linux/amd64 with CGO_ENABLED=0 from your
# machine, and cgo cannot cross-compile without a target toolchain.
ARG IMAGE_BACKEND=purego

FROM golang:` + GoToolchainPin + `-alpine AS builder

WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build binary
ARG IMAGE_BACKEND
RUN if [ "$IMAGE_BACKEND" = "vips" ]; then       apk --no-cache add vips-dev build-base pkgconfig &&       CGO_ENABLED=1 GOOS=linux go build -tags vips -o /app/server ./cmd/server ;     else       CGO_ENABLED=0 GOOS=linux go build -o /app/server ./cmd/server ;     fi

# The migrate command, in the same image.
#
# It was not here, and cmd/server migrates only for DB_PROVIDER=memory, so a
# first deploy on Postgres came up with no tables and answered "relation does
# not exist" to every request, with no binary in the image to run by hand
# (grit#177). Always the pure-Go build: migrations touch the database and
# nothing else, so the image backend is irrelevant to them.
RUN CGO_ENABLED=0 GOOS=linux go build -o /app/migrate ./cmd/migrate

# Run stage
FROM ` + runtimeAlpineImage + `
ARG IMAGE_BACKEND

RUN apk --no-cache add ca-certificates tzdata

# The vips build links against libvips, so the runtime image needs it too. The
# default build is static and adds nothing.
RUN if [ "$IMAGE_BACKEND" = "vips" ]; then apk --no-cache add vips; fi

# Packages a plugin needs at runtime go here, such as ffmpeg for grit plugin
# add video.
# grit:runtime-packages

# Non-root runtime user — Sentinel/Pulse open embedded SQLite stores under
# /app, so chown before USER or those fail with the misleading
# "out of memory (14)" SQLITE_CANTOPEN error.
RUN addgroup -S app && adduser -S -G app app

WORKDIR /app

COPY --from=builder /app/server .
# Run as its own one-shot step, not from the server's entrypoint: two replicas
# starting together would both migrate, and a migration is a thing to watch
# happen once. See the migrate service in docker-compose.prod.yml.
COPY --from=builder /app/migrate .

RUN chown -R app:app /app

USER app

EXPOSE 8080

` + apiHealthcheck + `CMD ["./server"]
`
}

func dockerfileNextJS(app string) string {
	return fmt.Sprintf(`# Build stage
FROM `+nodeImage+` AS base

`+pnpmPinNew+`
# Install dependencies
FROM base AS deps
WORKDIR /app

# pnpm-lock.yaml is written by the first pnpm install, so a project that has
# not run one yet does not have it. The glob keeps this COPY working either
# way: Docker only fails when nothing matches, and package.json always does.
COPY package.json pnpm-workspace.yaml pnpm-lock.yaml* ./
COPY apps/%s/package.json ./apps/%s/
# The whole workspace, not a hand-listed subset. Both apps depend on
# @repo/upload as well as @repo/shared, and naming members here meant pnpm
# stopped with ERR_PNPM_WORKSPACE_PKG_NOT_FOUND the first time one was
# added. Costs the install cache when packages/ changes; the builder stage
# copies everything a few lines later anyway.
COPY packages ./packages

# Frozen when there is a lockfile to freeze to, which is what a repo that
# commits its lock wants, and a plain install when there is not, so a
# freshly scaffolded project still builds an image.
RUN if [ -f pnpm-lock.yaml ]; then pnpm install --frozen-lockfile; else pnpm install; fi

# Build
FROM base AS builder
WORKDIR /app

# The root node_modules and the app's own.
#
# packages/shared/node_modules was named here once and pnpm never creates it:
# the workspace sets nodeLinker: hoisted, so a package with no binaries of its
# own gets no node_modules directory at all, and COPY --from has no "if it
# exists". A docker build stopped on that line, which made a first production
# deploy of a triple project impossible (grit#177).
COPY --from=deps /app/node_modules ./node_modules
COPY --from=deps /app/apps/%s/node_modules ./apps/%s/node_modules
COPY . .

# And the workspace packages, WITH whatever node_modules the install gave them.
#
# hoisted puts one copy of each dependency at the root, except where two
# packages need different versions, and then it nests one. A packages/* member
# whose dependency pins a peer more tightly than the root does therefore gets
# its own node_modules, and without it that package resolves the root's older
# copy and the build fails with forty lines of structural type mismatch naming
# two paths that are the same library at two versions. It reads as a bug in
# your own code, in a file you did not touch (grit#216).
#
# The whole directory rather than a node_modules inside it: /app/packages
# always exists in deps, because the deps stage copies it before installing,
# so this cannot hit the grit#177 problem. After COPY . . , or the context
# copy puts a source tree with no node_modules back over it.
COPY --from=deps /app/packages ./packages

%s
RUN pnpm --filter %s build

`+nextRunnerNew+`
ENV NODE_ENV=production

RUN addgroup --system --gid 1001 nodejs
RUN adduser --system --uid 1001 nextjs

COPY --from=builder /app/apps/%s/.next/standalone ./
COPY --from=builder /app/apps/%s/.next/static ./apps/%s/.next/static
COPY --from=builder /app/apps/%s/public ./apps/%s/public

# chown before USER so the runtime user can write to /app (Next.js writes
# build manifests + cache here at startup).
RUN chown -R nextjs:nodejs /app

USER nextjs

EXPOSE 3000

ENV PORT=3000
ENV HOSTNAME="0.0.0.0"

`+strings.ReplaceAll(nextHealthcheck, "%", "%%")+`CMD ["node", "apps/%s/server.js"]
`, app, app, app, app, nextPublicDockerfileArgs(app), app, app, app, app, app, app, app)
}

func dockerIgnore() string {
	return dockerIgnoreNew
}

// railwayJSON emits apps/api/railway.json.
func railwayJSON() string {
	return `{
  "$schema": "https://railway.com/railway.schema.json",
  "build": {
    "builder": "DOCKERFILE",
    "dockerfilePath": "Dockerfile"
  },
  "deploy": {
    "healthcheckPath": "/api/v1/health",
    "healthcheckTimeout": 60,
    "restartPolicyType": "ON_FAILURE",
    "restartPolicyMaxRetries": 5
  }
}
`
}
