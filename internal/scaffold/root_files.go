package scaffold

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// randomHex returns 2*n hex characters of cryptographically random bytes.
// Used to seed JWT, Sentinel and Pulse secrets at scaffold time so a fresh
// `grit new` project boots cleanly in production mode without the user
// having to manually replace placeholder credentials.
func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand should never fail on a real OS; if it did the scaffold
		// would be unusable. Fall back to a clearly-fake string so the user
		// at least sees something obvious to change rather than a silent
		// weak default.
		return "REPLACE_ME_crypto_rand_failed"
	}
	return hex.EncodeToString(b)
}

// randomBase64Key returns 32 random bytes in standard base64: the shape
// FIELD_ENCRYPTION_KEY takes, 44 characters.
func randomBase64Key() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		// Not base64, so the API refuses to start and names the variable, rather
		// than running with a key nobody generated.
		return "REPLACE_ME_crypto_rand_failed"
	}
	return base64.StdEncoding.EncodeToString(b)
}

// fieldEncryptionKeyComment introduces FIELD_ENCRYPTION_KEY in .env.
const auditChainKeyComment = `# Keys the activity log's hash chain (HMAC-SHA256). Unset, it derives from
# JWT_SECRET, which is why this is commented out: a project gets a keyed chain
# without setting anything. Set it when the chain should outlive a JWT_SECRET
# rotation, or when the two should be held by different people.
#
# Unkeyed, the chain is a plain SHA-256 over values anybody can read: somebody
# with database write access edits a row, re-links what follows it, and
# verification passes. Keep whichever secret keys it somewhere the database
# administrator is not.
`

const fieldEncryptionKeyComment = `# Encrypts two-factor secrets and every crypto.EncryptedString column
# (AES-256-GCM, 32 bytes in base64). Back it up with the database, but not in the
# same place: losing it locks every two-factor user out and leaves encrypted
# columns unreadable, and changing it does the same. Generate a new one for each
# environment: openssl rand -base64 32
`

// envExampleFile is .env with every generated secret replaced by a placeholder.
//
// .env.example is meant to be committed, and it was a byte-for-byte copy of .env:
// a real JWT secret, database password and dashboard passwords in the repository
// from the first git add, and in production for anybody who deployed with
// cp .env.example .env. The shape stays, so it still documents every variable.
func envExampleFile(opts Options) string {
	out := generatedSecret.ReplaceAllString(envFile(opts), "${1}=CHANGE_ME${2}")
	return encryptionKeyLine.ReplaceAllString(out, "${1}=CHANGE_ME${2}")
}

var (
	// generatedSecret matches a KEY=value line whose value is what randomHex
	// produces: 32 or more lowercase hex characters.
	generatedSecret = regexp.MustCompile(`(?m)^([A-Z][A-Z0-9_]*)=[0-9a-f]{32,}(\r?)$`)
	// encryptionKeyLine covers the field-encryption key, which is base64.
	encryptionKeyLine = regexp.MustCompile(`(?m)^(FIELD_ENCRYPTION_KEY)=\S+(\r?)$`)
)

func writeRootFiles(root string, opts Options) error {
	files := map[string]string{
		filepath.Join(root, ".env"):                                      envFile(opts),
		filepath.Join(root, ".env.example"):                              envExampleFile(opts),
		filepath.Join(root, ".gitignore"):                                rootGitignore(),
		filepath.Join(root, "README.md"):                                 readmeFile(opts),
		filepath.Join(root, "grit.json"):                                 gritJSON(opts),
		filepath.Join(root, ".claude", "skills", "grit", "SKILL.md"):     gritSkillFile(opts),
		filepath.Join(root, ".claude", "skills", "grit", "reference.md"): gritSkillReference(opts),
	}

	// Biome, the linter and formatter, sits where pnpm runs: the workspace
	// root, or a single app's frontend/.
	if opts.UsesPnpmWorkspace() {
		files[filepath.Join(root, biomeConfigFile)] = biomeConfig(false)
	} else if opts.Architecture == ArchSingle {
		files[filepath.Join(webAppRoot(root, opts), biomeConfigFile)] = biomeConfig(true)
	}

	if opts.UsesPnpmWorkspace() {
		files[filepath.Join(root, "pnpm-workspace.yaml")] = pnpmWorkspace(opts)
		files[filepath.Join(root, "package.json")] = rootPackageJSON(opts)
		files[filepath.Join(root, "grit.config.ts")] = gritConfig(opts)
		files[filepath.Join(root, ".npmrc")] = rootNpmrc()
	}
	// The task graph, only where there are tasks to graph.
	if opts.ShouldUseTurborepo() {
		files[filepath.Join(root, "turbo.json")] = turboJSON()
	}

	// Single-binary apps keep their SPA in frontend/ and have no workspace root,
	// so they never received an .npmrc. Without it `pnpm install` exits non-zero
	// with ERR_PNPM_IGNORED_BUILDS on esbuild — a failed install on a freshly
	// generated project.
	if opts.Architecture == ArchSingle && !opts.SingleUsesNext() {
		web := webAppRoot(root, opts)
		files[filepath.Join(web, ".npmrc")] = rootNpmrc()
		files[filepath.Join(web, "pnpm-workspace.yaml")] = pnpmAllowBuilds()
	}

	for path, content := range files {
		if err := writeFile(path, content); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}

	return nil
}

// adminURLEnv is the NEXT_PUBLIC_ADMIN_URL block, which depends on where this
// project's admin panel actually is.
//
// It is a URL only when the panel is its own application. In a double it is a
// route inside the web app, and setting the variable to localhost:3001 pointed
// the navbar at a port nothing listens on; in a single there is no Next.js app
// to read it at all. The web app compiles in the right default, so the variable
// is there to override it, not to restate it.
func adminURLEnv(opts Options) string {
	switch {
	case opts.ShouldIncludeAdmin():
		return `# The admin panel runs as its own app, on its own port. Set this to your
# production admin origin (e.g. https://admin.example.com) before shipping.
NEXT_PUBLIC_ADMIN_URL=http://localhost:3001`
	case opts.ShouldEmbedAdmin():
		return `# The admin panel is a route group inside this web app, so the link to it is a
# path and the app already knows it: /admin/dashboard. Set this only if you move
# the panel to an origin of its own.
# NEXT_PUBLIC_ADMIN_URL=`
	default:
		// No Next.js web app in this shape, so nothing reads it.
		return ""
	}
}

func envFile(opts Options) string {
	// Generated per-scaffold so APP_ENV=production works out of the box.
	// Rotate any of these any time with `openssl rand -hex 32`.
	jwtSecret := randomHex(32)
	sentinelPassword := randomHex(16)
	sentinelSecretKey := randomHex(32)
	sentinelAuditKey := randomHex(32)
	pulsePassword := randomHex(16)
	studioPassword := randomHex(16)
	postgresPassword := randomHex(24) // strong default; new project just works
	provider := opts.DBProvider
	if provider == "" {
		provider = "postgres"
	}

	out := fmt.Sprintf(`# %s: Environment Variables

# App
APP_NAME=%s
# development or production. Unset means production, the strict one: rate limits
# on, the WAF blocking, GORM Studio and /docs off, and a default or short secret
# stops the server from starting.
APP_ENV=development
# The password grit seed gives admin@example.com. Unset, APP_ENV=development
# seeds admin123 and four demo accounts; any other APP_ENV refuses to seed the
# admin without a password of 12 or more characters, and skips the demo accounts.
# SEED_ADMIN_PASSWORD=
# Serve the API reference at /docs in production as well. It maps every route
# and has a console that calls them, so it is off there unless you say so.
API_DOCS_PUBLIC=false
# The port the API listens on. A platform that routes to a container injects
# PORT instead, and PORT wins where both are set, so a deploy binds what the
# platform is actually sending traffic to.
APP_PORT=8080
APP_URL=http://localhost:8080

# ─── Database ───────────────────────────────────────────────────────────
# Which engine this project talks to. One of:
#
#   postgres   the default, and what docker-compose.yml starts for you
#   mysql      MySQL 8 or MariaDB
#   sqlite     one file, pure Go, no CGO and no server to run
#   memory     SQLite in RAM: empty at every boot, for tests and demos
#
# Only the block for the provider you choose is read. The others can stay.
# Picked by 'grit new --db <provider>'; change it here any time.
DB_PROVIDER=%s

# Postgres — read when DB_PROVIDER=postgres
# Single source of truth: docker-compose.yml reads the same values via ${VAR},
# so they cannot drift. POSTGRES_PASSWORD is generated per scaffold, so
# 'grit migrate' works on a fresh project without any editing.
POSTGRES_USER=grit
POSTGRES_PASSWORD=%s
POSTGRES_DB=%s
POSTGRES_HOST=localhost
# 5434 (not the default 5432) avoids host collisions — see docker-compose.yml.
# The container still listens on 5432 inside the Docker network, which is
# why docker-compose.prod.yml overrides POSTGRES_PORT back to 5432 for
# inter-container traffic.
POSTGRES_PORT=5434
# require / verify-full for a managed Postgres that insists on TLS.
POSTGRES_SSLMODE=disable

# MySQL — read when DB_PROVIDER=mysql
# Nothing in docker-compose.yml starts MySQL: point these at your own server,
# or run one with
#   docker run -d --name mysql -p 3306:3306 \
#     -e MYSQL_ROOT_PASSWORD=root -e MYSQL_DATABASE=%s \
#     -e MYSQL_USER=grit -e MYSQL_PASSWORD=grit mysql:8
MYSQL_USER=grit
MYSQL_PASSWORD=grit
MYSQL_DB=%s
MYSQL_HOST=localhost
MYSQL_PORT=3306

# SQLite — read when DB_PROVIDER=sqlite
# A path, relative to apps/api. Add it to .gitignore.
SQLITE_PATH=./app.db
# ─── Docker host ports ──────────────────────────────────────────────────
#
# What docker-compose binds on your machine. Every Grit project defaults to
# the same numbers, so the second one you start fails with "port is already
# allocated". Change them here: compose binds them, and the API builds its
# Postgres, Redis and MinIO addresses from them unless a URL below is set.
#
# Only the host side moves. Inside the compose network the services keep
# their standard ports, so nothing else needs to know.
REDIS_PORT=6380
# The production Redis (docker-compose.prod.yml) takes this password. The
# development one has none.
REDIS_PASSWORD={{REDIS_PASSWORD}}
MAILHOG_SMTP_PORT=1025
MAILHOG_UI_PORT=8025
MINIO_PORT=9002
MINIO_CONSOLE_PORT=9003
{{MINIO_BIND_ADDRESS}}
# Override the connection string ONLY if you're pointing at an external
# Postgres (Neon, Supabase, RDS) or want to use SQLite. When set, this
# wins over the POSTGRES_* parts above.
#   DATABASE_URL=postgres://user:pass@host:5432/db?sslmode=require
#   DATABASE_URL=sqlite:./app.db           # pure-Go driver, no CGO
#   DATABASE_URL=sqlite::memory:           # gone on restart, great for tests
# DATABASE_URL=

`+envPoolNew+`
# JWT — generated at scaffold time. Rotate with: openssl rand -hex 32
JWT_SECRET=%s
`+fieldEncryptionKeyComment+`FIELD_ENCRYPTION_KEY={{FIELD_ENCRYPTION_KEY}}
`+auditChainKeyComment+`# AUDIT_CHAIN_KEY=
JWT_ACCESS_EXPIRY=15m
JWT_REFRESH_EXPIRY=168h

# Who minted a token and who it is for. Written into every token and checked
# on every token that carries them, so a token from staging is refused by
# production even if they share a secret. Safe to turn on at any time: tokens
# already issued carry neither and keep working until they expire.
JWT_ISSUER=
JWT_AUDIENCE=

# Asymmetric signing, for when another service has to verify these tokens.
#
# With a shared secret, every service that can verify can also mint, so one
# compromised service can forge an administrator token for all of them. Set a
# private key here and the API signs RS256 and publishes only the public half
# at /.well-known/jwks.json, which verifies and cannot sign.
#
# Generate one with:
#   openssl genrsa -out jwt-private.pem 2048
# Then either point at the file or paste the PEM block inline.
JWT_PRIVATE_KEY=
# During a rotation, the public half of the key you are retiring. Tokens it
# signed stay verifiable until they expire, instead of everyone being signed
# out at the moment of the switch. Remove it once one refresh lifetime has
# passed. Get it with:
#   openssl rsa -in jwt-private-old.pem -pubout
JWT_PREVIOUS_PUBLIC_KEY=

# OAuth2 — Social Login (Google + GitHub)
GOOGLE_CLIENT_ID=
GOOGLE_CLIENT_SECRET=
GITHUB_CLIENT_ID=
GITHUB_CLIENT_SECRET=
# Where a link in an email goes.
#
# OAUTH_FRONTEND_URL is the origin for the links the API mails out: verify your
# email, reset your password, finish signing in with a provider. The default is
# port 3001, which is the ADMIN app, because in development that is the app you
# are signed into.
#
# In a split-domain deployment that default is wrong and nothing will say so:
# the mail sends successfully and the customer lands on the operator's console.
# Set it to wherever your customers sign in.
#
#   OAUTH_FRONTEND_URL=https://app.example.com
#
OAUTH_FRONTEND_URL=http://localhost:3001

# And invitation links, if the multitenant plugin is installed.
#
# "grit plugin add multitenant" mails an invitation with an accept link on it.
# That link uses GRIT_WEB_URL when it is set, and falls back to the web app's
# development origin. Same failure as above and for the same reason: an invited
# colleague is not an operator and should not be sent to the admin.
#
# GRIT_WEB_URL=https://app.example.com

# The Domain the CSRF cookie is set with. Unset means host-only, which is right
# here: the API and the frontend are both on localhost.
#
# Set it when they are on sibling subdomains, which is the layout the deploy
# guide describes:
#
#   API at api.example.com, app at app.example.com  ->  .example.com
#
# The double-submit pattern needs the FRONTEND's JavaScript to read grit_csrf
# and echo it in X-CSRF-Token. Host-only, it cannot read a cookie the API set
# on its own hostname, and every cookie-authenticated write answers 403 with
# nothing saying why.
#
# Only as broad as it needs to be: any subdomain of what you put here can read
# the token.
CSRF_COOKIE_DOMAIN=

# Deep links the OAuth callback may send a sign-in code to, comma separated.
#
# For the mobile app. A browser gets HttpOnly cookies and a redirect; a native
# client cannot use those, so the callback redirects to the app with a one-time
# code which the app swaps for tokens at POST /api/auth/oauth/exchange. The
# code is single-use, lives for 60 seconds and is stored as a hash.
#
# An allowlist and not a pattern, deliberately. A callback that redirects
# wherever redirect_uri says, carrying a sign-in code, is an account takeover:
# the attacker starts the flow with their own redirect, the victim signs in, and
# the code arrives at the attacker's app. Anything not listed here is refused.
#
# Empty means no native sign-in, which is the right default for a project with
# no mobile app. The entry below is the scheme apps/expo/app.json registers.
OAUTH_NATIVE_REDIRECTS=`+opts.ProjectName+`://callback

# API keys are created from the admin at /system/api-keys — there is no env
# var for them. A key is sent as "X-API-Key: grit_..." or
# "Authorization: Bearer grit_...", and acts as the user who created it.

# Account lockout. Sentinel rate-limits by IP; this protects a single account
# from attempts spread across many addresses. Set LOGIN_MAX_ATTEMPTS=0 to
# disable. Only wrong passwords on real accounts count — an unknown email never
# locks anything, or anyone could lock an address they guess.
LOGIN_MAX_ATTEMPTS=10
LOGIN_LOCKOUT_MINUTES=15

# When an account locks, its owner is emailed a reset link, and completing that
# reset clears the lock. Nothing to configure: it needs a mailer, and without
# one a locked-out user waits out the window instead.

# Check a chosen password against the public breach corpus, on registering,
# changing and resetting. Off by default because it calls a third party.
# k-anonymity: the password is hashed here and only the first five characters
# of the hash are sent, so the service never learns which password was asked
# about. It fails open, so an outage there cannot stop people signing up.
PASSWORD_BREACH_CHECK=false

# The sign-in shield's challenge tier, between "let it through" and "bar this
# address". Set one of these and it starts working; leave them empty and the
# tier stays dormant.
SENTINEL_TURNSTILE_SECRET=
SENTINEL_HCAPTCHA_SECRET=
SENTINEL_RECAPTCHA_SECRET=

# Egress addresses or CIDRs a sign-in lockout never bars by address: your
# office, your VPN, a customer's corporate NAT. Behind one of those an address
# is hundreds of people, and barring it bars all of them. They are still
# counted, still throttled, and still subject to the (address, account)
# lockout, so this loosens the blunt control and not the precise one.
# Comma separated, for example: 203.0.113.0/24,198.51.100.7
SENTINEL_LOCKOUT_EXEMPT_IPS=

# Addresses or CIDRs auto-block never bars. Ten high-severity threats from one
# address inside ten minutes bars it for a day, which is a scanner and not a
# customer, but put your own monitoring and any partner that probes you here.
# Left empty this follows SENTINEL_LOCKOUT_EXEMPT_IPS above, because both
# answer the same question. Auto-block is on outside development.
SENTINEL_AUTOBLOCK_EXEMPT_IPS=

# The scheduled ban sweep. Sentinel'''s own auto-block catches a burst, ten
# high-severity threats from one address inside ten minutes. This catches the
# scanner patient enough to stay under that: every AUTO_BAN_INTERVAL_HOURS it
# counts each address''' high-severity threats over the window and bans the ones
# over the line. On outside development.
#
# MIN_THREATS is a threshold to exceed, not to meet: at 3, an address is banned
# on its fourth high-severity threat. Loopback and private addresses are never
# banned, whatever they do, because behind a proxy you have not told Sentinel to
# trust they are where all your users appear to come from.
SECURITY_AUTO_BAN=true
SECURITY_AUTO_BAN_MIN_THREATS=3
SECURITY_AUTO_BAN_WINDOW_HOURS=24
AUTO_BAN_INTERVAL_HOURS=6
# A ban with no end, until somebody lifts it from the Security page. Set false
# and a ban lasts a week instead.
SECURITY_AUTO_BAN_PERMANENT=true

# Require a confirmed email address before a password sign-in is accepted.
# Leave false on an existing project: every current user has a NULL
# email_verified_at and would be locked out the moment you switch it on.
REQUIRE_EMAIL_VERIFICATION=false

# Redis
# Unset, the API connects to localhost on REDIS_PORT above, so moving the port
# moves the connection with it. Set REDIS_URL for an external Redis, or to empty
# (REDIS_URL=) to run without Redis at all: cache, background jobs and cron then
# stay off instead of retrying a dial in a loop.
# REDIS_URL=redis://localhost:6380

# Public API URL — baked into Next.js bundles at build time
API_URL=http://localhost:8080

{{ADMIN_URL_ENV}}

`+envStorageHeadNew+`
# Browser-facing storage origin. Uploads are presigned PUTs the browser makes
# straight to object storage, and stored images load from the same host, so
# this origin must be allowed by the frontend Content-Security-Policy. In dev
# the admin/web CSP already defaults to the MinIO endpoint below. In PRODUCTION,
# set NEXT_PUBLIC_STORAGE_URL (Next.js apps) or VITE_STORAGE_URL (Vite apps) in
# the frontend environment to your public storage origin — e.g.
# https://<bucket>.s3.<region>.amazonaws.com or your CDN domain — or presigned
# uploads and image display will be blocked by CSP.
#
# If presigned PUTs go to a DIFFERENT host from the one files are served from,
# name that one too: NEXT_PUBLIC_STORAGE_UPLOAD_URL (or VITE_STORAGE_UPLOAD_URL)
# is added to connect-src and nothing else. A managed bucket usually does this,
# serving reads from its own CDN host and signing writes for the underlying S3
# endpoint, and the symptom is an upload that the API signs happily and the
# browser refuses with a console violation and no HTTP status.
# NEXT_PUBLIC_STORAGE_UPLOAD_URL=https://<account>.r2.cloudflarestorage.com

# MinIO (local development — used when STORAGE_DRIVER=minio)
# Unset, built from MINIO_PORT above. Set it only for a MinIO somewhere else.
# MINIO_ENDPOINT=http://localhost:9002
MINIO_ACCESS_KEY={{MINIO_ACCESS_KEY}}
MINIO_SECRET_KEY={{MINIO_SECRET_KEY}}
MINIO_BUCKET=%s-uploads
MINIO_REGION=us-east-1
MINIO_USE_SSL=false

# AWS S3 (used when STORAGE_DRIVER=s3)
# Leave S3_ENDPOINT empty to use the AWS regional default.
# S3_ACCESS_KEY + S3_SECRET_KEY fall back to AWS_ACCESS_KEY_ID +
# AWS_SECRET_ACCESS_KEY (and S3_REGION to AWS_REGION) so an IAM role
# attached to your EC2 / ECS / Lambda Just Works. S3_BUCKET and S3_ENDPOINT
# fall back to AWS_BUCKET and AWS_ENDPOINT_URL for the same reason: those are
# what the AWS SDKs read and what a managed bucket injects, so attaching one
# needs nothing set here.
S3_ENDPOINT=
S3_ACCESS_KEY=
S3_SECRET_KEY=
S3_BUCKET=
S3_REGION=us-east-1
# Optional. Set to a CloudFront/CDN domain, or to
# https://<bucket>.s3.<region>.amazonaws.com if the bucket is public.
S3_PUBLIC_URL=

# Cloudflare R2 (used when STORAGE_DRIVER=r2)
#
# R2_PUBLIC_URL is REQUIRED for images to display. The R2 endpoint below is
# the S3 API host and only answers signed requests, so an <img> pointed at it
# gets 401 — uploads succeed and nothing renders. Get a public origin by
# either enabling r2.dev on the bucket (Settings -> Public Development URL)
# or binding a custom domain, then paste it here WITHOUT the bucket name.
#
# R2 also needs a CORS rule for the presigned upload itself:
#   AllowedOrigins: your admin/web origins  AllowedMethods: GET, PUT
#   AllowedHeaders: *                       ExposeHeaders: ETag
R2_ENDPOINT=
R2_ACCESS_KEY=
R2_SECRET_KEY=
R2_BUCKET=
R2_REGION=auto
R2_PUBLIC_URL=

# Browser-facing origin for any driver. Per-driver vars
# (S3_PUBLIC_URL / R2_PUBLIC_URL / B2_PUBLIC_URL / MINIO_PUBLIC_URL) win over
# this one. Leave empty for MinIO in dev — it serves objects from the same
# host it takes API calls on.
STORAGE_PUBLIC_URL=

# Backblaze B2 (used when STORAGE_DRIVER=b2)
B2_ENDPOINT=
B2_ACCESS_KEY=
B2_SECRET_KEY=
B2_BUCKET=
B2_REGION=us-west-004

`+envMailHeadNew+`MAIL_FROM=noreply@%s.dev
`+envMailDriversNew+`
# Support inbox — every ticket opened in /system/support is emailed here
# (when RESEND_API_KEY is set). Leave empty in dev to skip email-out.
SUPPORT_EMAIL=

# CORS
# Browser origins allowed to call the API. The Wails desktop webview does NOT
# need an entry here: its origin varies (http://wails.localhost:34115 in dev,
# http://wails.localhost in a Windows build, wails://wails on macOS/Linux), so
# the CORS middleware matches the wails.localhost host on any port instead.
CORS_ORIGINS=http://localhost:3000,http://localhost:3001

# GORM Studio
# Studio browses and edits every table, so its password is generated per
# scaffold like the dashboard ones. Rotate with: openssl rand -hex 16
GORM_STUDIO_ENABLED=true
GORM_STUDIO_USERNAME=admin
GORM_STUDIO_PASSWORD=%s
GORM_STUDIO_READ_ONLY=false
GORM_STUDIO_DISABLE_SQL=false
# In production Studio stays off whatever GORM_STUDIO_ENABLED says, because this
# file gets copied to servers whole. This turns it on there, read-only and with
# no SQL editor.
GORM_STUDIO_IN_PRODUCTION=false

# ============================================
# Optional modules
# ============================================
# Grit ships every battery enabled. Switch one off and it mounts no routes,
# starts no workers, creates no tables, and disappears from the admin nav.
# The code stays in the repo — delete it by hand if you want it gone entirely.
# All default to true, so leaving these unset changes nothing.
MODULE_AI=true
MODULE_JOBS=true
MODULE_CRON=true
MODULE_BACKUP=true
MODULE_WEBHOOKS=true
MODULE_REALTIME=true
MODULE_FILES=true
MODULE_MAIL=true
MODULE_AUDIT=true
MODULE_FLAGS=true
MODULE_TWOFACTOR=true

# Enterprise SSO (OIDC + SAML). The one module that defaults to false.
#
# It mounts four public endpoints, and POST /auth/saml/:slug/acs parses a signed
# assertion through github.com/crewjam/saml. GO-2026-6909, the advisory that
# made this a flag, is fixed in the pinned v0.5.2, so what is left is the
# surface: most projects never configure an IdP, so this is off until you need
# it. See docs/security for what turning it on mounts.
MODULE_SSO=false

# AI — Vercel AI Gateway (one key, hundreds of models)
#
# The default model needs paid credits. A free-tier key authenticates fine and
# then refuses the request with "Free tier users do not have access to this
# model", so if /api/v1/ai/complete returns AI_FORBIDDEN, this line is why:
# either add credits or set a model your plan covers.
AI_GATEWAY_API_KEY=                           # Get from vercel.com/docs/ai-gateway/authentication-and-byok/api-keys
AI_GATEWAY_MODEL=anthropic/claude-sonnet-5.5  # provider/model format
AI_GATEWAY_URL=https://ai-gateway.vercel.sh/v1

# Two-Factor Authentication (TOTP)
TOTP_ISSUER=%s

# Observability — OpenTelemetry tracing
# Off until an endpoint is set. With one, every request, database query,
# cache lookup, outgoing HTTP call and queued job is a span, and the trace
# goes wherever you point it: Sentry, Grafana, Jaeger, Honeycomb, Datadog.
#   OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
#   OTEL_SERVICE_NAME=your-service        defaults to APP_NAME
#   OTEL_TRACES_SAMPLER_ARG=0.1           0.0 to 1.0; 1.0 in dev, 0.1 otherwise

# Observability — Pulse performance monitoring dashboard
# Pulse refuses to mount in APP_ENV=production with the literal default
# password "pulse" — the value below is generated at scaffold time so the
# gate is satisfied. Rotate with: openssl rand -hex 16
PULSE_ENABLED=true
PULSE_USERNAME=admin
PULSE_PASSWORD=%s
`+envPulseProfiling+`
# Security — Sentinel WAF, rate limiting, threat detection
# Same as Pulse: Sentinel refuses to mount in production with default
# credentials. SECRET_KEY needs at least 32 bytes of entropy — both values
# below are generated per scaffold. Rotate with: openssl rand -hex 16 (password)
# / openssl rand -hex 32 (secret key).
SENTINEL_ENABLED=true
SENTINEL_USERNAME=admin
SENTINEL_PASSWORD=%s
SENTINEL_SECRET_KEY=%s
# Keys the security audit log's hash chain, so an entry edited by someone with
# database access but not this key fails verification. Keep it: entries
# written under one key verify only with that key.
SENTINEL_AUDIT_KEY=%s
{{TRUSTED_PROXIES}}
# ─── Theme (v3.28+) ────────────────────────────────────────────────────
# Picks the visual identity for auth pages and the dashboard. Options:
#   atlas  — split-screen, team/organisation, Inter (default)
#   aurora — centered Clerk-style, consumer SaaS, Geist
#   pulse  — split-screen with carousel, ecommerce/brand, Onest + DM Serif
# Mirrored into NEXT_PUBLIC_THEME for the web + admin clients in
# next.config — the apps read it at build time so server components render
# the right theme without a flash of unstyled content.
THEME=%s

# The same value, where a Vite app can see it.
#
# Vite exposes only VITE_-prefixed variables to client code, so a TanStack app
# reading import.meta.env.VITE_THEME got undefined and fell back to atlas: the
# dashboard took its colours from the stylesheet and the sign-in screen took its
# layout from the fallback, so --theme emerald produced an emerald dashboard
# behind an indigo atlas login. Same flag, same theme name, two different
# answers. Next.js projects ignore this line.
VITE_THEME=%s

# Social login buttons (Google + GitHub). The OAuth API routes stay
# registered server-side either way; this only changes what the UI renders.
# NEXT_PUBLIC_SOCIAL_AUTH_ENABLED / EXPO_PUBLIC_SOCIAL_AUTH_ENABLED mirror
# the value to the browser and mobile bundles.
#
# Off by default because no provider is configured yet: GOOGLE_CLIENT_ID and
# GITHUB_CLIENT_ID above are empty, so the buttons would render and then fail
# with "no provider for google exists". Fill in a provider's credentials,
# then flip this to true.
SOCIAL_AUTH_ENABLED=false
`,
		opts.ProjectName, opts.ProjectName, // banner + APP_NAME
		provider,                           // DB_PROVIDER
		postgresPassword, opts.ProjectName, // POSTGRES_PASSWORD + POSTGRES_DB
		opts.ProjectName, opts.ProjectName, // the MySQL database, in the docker run hint and MYSQL_DB
		jwtSecret,
		opts.ProjectName, opts.ProjectName, // MINIO_BUCKET + MAIL_FROM
		studioPassword, opts.ProjectName, // GORM_STUDIO_PASSWORD + TOTP_ISSUER
		pulsePassword, sentinelPassword, sentinelSecretKey, sentinelAuditKey,
		opts.Theme, opts.Theme, // THEME and VITE_THEME — picked by --theme, defaults to atlas
	)

	// Every project encrypts its two-factor secrets and encrypted columns from the
	// start. .env.example gets a placeholder instead: see encryptionKeyLine.
	out = strings.Replace(out, "{{FIELD_ENCRYPTION_KEY}}", randomBase64Key(), 1)

	// MinIO's root credentials, generated like the rest. They were
	// minioadmin/minioadmin, which is the whole bucket to anyone who can reach it.
	out = strings.Replace(out, "{{MINIO_ACCESS_KEY}}", "grit"+randomHex(8), 1)
	out = strings.Replace(out, "{{MINIO_SECRET_KEY}}", randomHex(24), 1)
	out = strings.Replace(out, "{{REDIS_PASSWORD}}", randomHex(24), 1)
	out = strings.Replace(out, "{{MINIO_BIND_ADDRESS}}", minioBindEnv(opts), 1)
	out = strings.Replace(out, "{{TRUSTED_PROXIES}}", envTrustedProxies, 1)

	// A project scaffolded to need no servers should not open by failing to
	// reach one.
	//
	// --db sqlite and --db memory are the "nothing installed" choices: the
	// flag's own help says they need no database server at all, and somebody
	// taking one is not about to start a Redis for the cache. Redis pointed at
	// localhost regardless, so the first boot dialled five times and logged a
	// driver error before explaining itself, which is a poor first thing to
	// see. The app already reads an empty REDIS_URL as "run without Redis".
	if provider == "sqlite" || provider == "memory" {
		out = strings.Replace(out, "# REDIS_URL=redis://localhost:6380",
			"# No Redis, because --db "+provider+" scaffolds a project that needs no servers.\n"+
				"# Delete this line and start one for caching, background jobs and cron.\n"+
				"REDIS_URL=", 1)
	}

	// Where uploads go. The template carries the default, so only a different
	// choice is a replacement: envStorageHeadNew is shared with the repair that
	// fixes an existing project's .env, which has no Options to read, so the
	// chosen driver cannot live in the const itself.
	if driver := opts.StorageDriver; driver != "" && driver != "minio" {
		out = strings.Replace(out, "\nSTORAGE_DRIVER=minio\n", "\nSTORAGE_DRIVER="+driver+"\n", 1)
	}

	// The admin panel's URL is not a URL in every shape: see adminURLEnv.
	return strings.Replace(out, "{{ADMIN_URL_ENV}}", adminURLEnv(opts), 1)
}
func envCloudExampleFile(opts Options) string {
	return fmt.Sprintf(`# %s: Cloud Environment Variables
#
# Use this file if you DON'T have Docker and want to use cloud services instead.
# Copy this to .env and fill in your keys:
#
#   cp .env.cloud.example .env
#
# No Docker required — just your API keys.

# ─── App ───────────────────────────────────────────────
APP_NAME=%s
APP_ENV=development
APP_PORT=8080
APP_URL=http://localhost:8080

# ─── Database (Neon — https://neon.tech) ───────────────
# Create a free project at neon.tech, copy the connection string
DATABASE_URL=postgres://user:password@ep-xxx-xxx-123456.us-east-2.aws.neon.tech/neondb?sslmode=require

# Read replicas. Empty, and it should stay empty until the database's CPU is
# pegged by reads AFTER the indexes are right: a replica is money spent on a
# problem you may not have. Comma-separated postgres:// URLs.
#
# Set it and reads go to the replicas on the next boot, with writes, anything
# inside a transaction, and the few seconds after a person writes staying on
# the primary. Nothing in the code changes.
DATABASE_REPLICA_URLS=

# ─── JWT ───────────────────────────────────────────────
JWT_SECRET=change-me-to-a-random-string-at-least-32-chars
`+fieldEncryptionKeyComment+`FIELD_ENCRYPTION_KEY=CHANGE_ME
`+auditChainKeyComment+`# AUDIT_CHAIN_KEY=
JWT_ACCESS_EXPIRY=15m
JWT_REFRESH_EXPIRY=168h

# Who minted a token and who it is for. Written into every token and checked
# on every token that carries them, so a token from staging is refused by
# production even if they share a secret. Safe to turn on at any time: tokens
# already issued carry neither and keep working until they expire.
JWT_ISSUER=
JWT_AUDIENCE=

# Asymmetric signing, for when another service has to verify these tokens.
#
# With a shared secret, every service that can verify can also mint, so one
# compromised service can forge an administrator token for all of them. Set a
# private key here and the API signs RS256 and publishes only the public half
# at /.well-known/jwks.json, which verifies and cannot sign.
#
# Generate one with:
#   openssl genrsa -out jwt-private.pem 2048
# Then either point at the file or paste the PEM block inline.
JWT_PRIVATE_KEY=
# During a rotation, the public half of the key you are retiring. Tokens it
# signed stay verifiable until they expire, instead of everyone being signed
# out at the moment of the switch. Remove it once one refresh lifetime has
# passed. Get it with:
#   openssl rsa -in jwt-private-old.pem -pubout
JWT_PREVIOUS_PUBLIC_KEY=

# ─── Redis (Upstash — https://upstash.com) ─────────────
# Create a free Redis database at upstash.com, copy the Redis URL
REDIS_URL=rediss://default:your-password@your-endpoint.upstash.io:6379

# ─── Storage ──────────────────────────────────────────
# Active driver: r2 or b2 (no minio in cloud mode)
STORAGE_DRIVER=r2

# ─── Cloudflare R2 (https://dash.cloudflare.com) ─────
# Dashboard → R2 → Create Bucket → Manage R2 API Tokens
R2_ENDPOINT=https://your-account-id.r2.cloudflarestorage.com
R2_ACCESS_KEY=your-r2-access-key-id
R2_SECRET_KEY=your-r2-secret-access-key
R2_BUCKET=%s-uploads
R2_REGION=auto

# ─── Backblaze B2 (https://backblaze.com/cloud-storage) ─
# B2 Cloud Storage → Buckets → Create → App Keys → Add Key
B2_ENDPOINT=https://s3.us-west-004.backblazeb2.com
B2_ACCESS_KEY=your-b2-key-id
B2_SECRET_KEY=your-b2-application-key
B2_BUCKET=%s-uploads
B2_REGION=us-west-004

# ─── Email ─────────────────────────────────────────────
# MAIL_MAILER picks how mail is sent: resend, smtp, mailgun, postmark,
# sendgrid, ses or failover. Left empty, a real RESEND_API_KEY means Resend.
# MAIL_MAILER=
RESEND_API_KEY=re_your_api_key_here
MAIL_FROM=noreply@yourdomain.com
MAIL_FROM_NAME=
# MAIL_FAILOVER=resend,smtp

# SMTP (MAIL_MAILER=smtp). SMTP_ENCRYPTION is tls, starttls or none.
# SMTP_HOST=smtp.yourprovider.com
# SMTP_PORT=587
SMTP_USERNAME=
SMTP_PASSWORD=
SMTP_ENCRYPTION=

# Mailgun (MAIL_MAILER=mailgun). api.eu.mailgun.net for a domain in the EU.
MAILGUN_DOMAIN=
MAILGUN_SECRET=
MAILGUN_ENDPOINT=api.mailgun.net

# Postmark (MAIL_MAILER=postmark)
POSTMARK_TOKEN=
POSTMARK_MESSAGE_STREAM=outbound

# SendGrid (MAIL_MAILER=sendgrid)
SENDGRID_API_KEY=

# Amazon SES API v2 (MAIL_MAILER=ses), with the usual AWS keys.
AWS_SES_REGION=us-east-1

# ─── CORS ──────────────────────────────────────────────
# Browser origins allowed to call the API. The Wails desktop webview does NOT
# need an entry here: its origin varies (http://wails.localhost:34115 in dev,
# http://wails.localhost in a Windows build, wails://wails on macOS/Linux), so
# the CORS middleware matches the wails.localhost host on any port instead.
CORS_ORIGINS=http://localhost:3000,http://localhost:3001

# ─── GORM Studio ──────────────────────────────────────
GORM_STUDIO_ENABLED=true
GORM_STUDIO_USERNAME=admin               # Login username for the Studio UI
GORM_STUDIO_PASSWORD=change-me-in-prod   # Login password — CHANGE THIS in production!
GORM_STUDIO_READ_ONLY=false             # Refuse every write from Studio
GORM_STUDIO_DISABLE_SQL=true            # The SQL editor bypasses every GORM guard

# ─── AI (Vercel AI Gateway) ──────────────────────────
AI_GATEWAY_API_KEY=your-gateway-key  # Get from vercel.com/docs/ai-gateway/authentication-and-byok/api-keys
AI_GATEWAY_MODEL=anthropic/claude-sonnet-5.5  # provider/model format
AI_GATEWAY_URL=https://ai-gateway.vercel.sh/v1

# ─── TOTP (Two-Factor Authentication) ────────────────
TOTP_ISSUER=%s

# ─── Observability (OpenTelemetry tracing) ───────────
# Off until an endpoint is set. Then every request, query, cache lookup,
# outgoing call and job is a span. Sentry, Grafana, Jaeger, Honeycomb.
#   OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
#   OTEL_SERVICE_NAME=your-service        defaults to APP_NAME
#   OTEL_TRACES_SAMPLER_ARG=0.1           0.0 to 1.0

# ─── Observability (Pulse) ────────────────────────────
PULSE_ENABLED=true
PULSE_USERNAME=admin
PULSE_PASSWORD=change-me-in-production
`+envPulseProfiling+`
# ─── Security (Sentinel) ─────────────────────────────
SENTINEL_ENABLED=true
SENTINEL_USERNAME=admin
SENTINEL_PASSWORD=change-me-in-production
SENTINEL_SECRET_KEY=generate-a-random-string-here
SENTINEL_AUDIT_KEY=generate-a-random-string-here
`, opts.ProjectName, opts.ProjectName, opts.ProjectName, opts.ProjectName, opts.ProjectName)
}

func rootGitignore() string {
	return `# Grit local state.
# .grit/manifest.json is deliberately NOT ignored: it records which files Grit
# generated and what it wrote, which is how grit upgrade knows to leave your
# edits alone. Commit it so the whole team gets that. The rest is local.
.grit/backups/
.grit/slots.json
# A recorded query log: tens of megabytes after a test run, and it names
# the lines of whoever recorded it. Read by: grit doctor --queries
.grit/queries.jsonl
# Where grit-tokens remembers how far it has read. A cache: losing it costs one
# slow run, and committing it puts this machine's usage history in the repo.
.grit/token-usage.json
.grit/tokens.html

# Dependencies
node_modules/
.pnpm-store/

# Build output
.next/
out/
dist/
build/
tmp/
# TypeScript, Next.js and Expo write these on every build or dev run.
*.tsbuildinfo
next-env.d.ts
.expo/

# Go
*.exe
*.exe~
*.dll
*.so
*.dylib
*.test
*.out
migrate.exe

# Environment
.env
.env.local
.env.*.local

# IDE
.vscode/
.idea/
*.swp
*.swo
*~

# OS
.DS_Store
Thumbs.db

# Docker volumes
postgres-data/
redis-data/
minio-data/

# Uploads kept on this machine (STORAGE_DRIVER=local). Real files somebody
# chose: photographs, invoices, whatever the app takes. They belong in storage,
# not in the history of the repository.
apps/api/storage/app/
storage/app/

# Turborepo
.turbo/

# Local databases. SQLite files hold real data: users with their password
# hashes, sessions and API keys, as well as Sentinel's WAF log.
*.db
*.db-shm
*.db-wal
*.sqlite
*.sqlite3

# Testing
e2e/test-results/
e2e/playwright-report/
coverage/

# Debug
*.log
npm-debug.log*
pnpm-debug.log*
`
}

// prettierConfig and prettierIgnore are what Grit wrote before Biome replaced
// Prettier. New projects do not get them; upgrade compares against them to
// recognise a copy nobody has edited, which is the only kind it removes.
func prettierConfig() string {
	return `{
  "semi": false,
  "singleQuote": true,
  "trailingComma": "es5",
  "tabWidth": 2,
  "printWidth": 100,
  "bracketSpacing": true,
  "arrowParens": "always",
  "endOfLine": "lf",
  "plugins": ["prettier-plugin-tailwindcss"]
}
`
}

func prettierIgnore() string {
	return `node_modules/
.next/
dist/
build/
out/
coverage/
.turbo/
pnpm-lock.yaml
*.min.js
*.min.css
`
}

func pnpmWorkspace(opts Options) string {
	return pnpmWorkspaceFor(opts.Architecture == ArchSingle,
		opts.ShouldIncludeDesktop(), opts.ShouldIncludeExpo())
}

// pnpmWorkspaceFor takes the three facts rather than the Options, because the
// upgrade path has a directory on disk and no Options to describe it.
func pnpmWorkspaceFor(isSingle, includeDesktop, includeExpo bool) string {
	// node-linker, and why it is here rather than only in .npmrc.
	//
	// Next under webpack requires @swc/helpers from its own compiled client
	// chunks, and pnpm's default isolated layout does not put that anywhere
	// Next can reach. .npmrc has said node-linker=hoisted for this reason for a
	// long time, and pnpm 10 ignores it when a workspace file exists: it reads
	// nodeLinker from here instead.
	//
	// A --single --next gained a workspace file in v3.38x and therefore lost the
	// setting. The install recorded nodeLinker: isolated, node_modules/@swc did
	// not exist, and every page failed with "_interop_require_wildcard._ is not
	// a function" and "react.createContext is not a function": errors that read
	// like React is broken and mean a package could not be resolved.
	ws := `# Next under webpack resolves @swc/helpers from its own compiled chunks, and
# pnpm's isolated layout does not put it anywhere it can reach. .npmrc says the
# same thing for projects with no workspace file; pnpm 10 reads it from here
# when there is one, and ignores the .npmrc.
nodeLinker: hoisted

`

	// A single has no apps/. Since v3.380.0 its frontend is the project root
	// itself, which is the workspace root and needs no entry: listing
	// "frontend" named a directory that is not there.
	members := `  - "apps/*"
`
	if isSingle {
		members = ""
	}
	ws += "packages:\n" + members + `  - "packages/*"
`
	// The Wails desktop client keeps its React app in apps/desktop/frontend,
	// which "apps/*" doesn't match. Add it so a single root ` + "`pnpm install`" + `
	// covers the desktop frontend too (otherwise it only gets installed the
	// first time you run ` + "`wails dev`" + `).
	if includeDesktop {
		ws += `  - "apps/desktop/frontend"
`
	}
	// React/react-dom are pinned to one exact version directly in every
	// frontend package.json (see the *_files.go templates) so the two always
	// match — React 19 hard-errors on a version mismatch. Exact direct pins are
	// more reliable than a pnpm override (pnpm 10 didn't consistently apply the
	// react-dom override, leaving react and react-dom on different 19.x lines).
	ws += "\n" + pnpmAllowBuilds()
	if includeExpo {
		ws += pnpmExpoAudit
	}
	return ws
}

// pnpmExpoAudit keeps the security workflow's pnpm audit passing on a project
// with the Expo app. Every high advisory it reported was in Expo's bundler,
// which is a production dependency of the Expo app, so the audit counts it.
//
// PostCSS is moved to a fixed release: 8.4 to 8.5 is compatible, and the app
// bundles with it. image-size has no fixed 1.x release, only 2.x, which metro
// cannot take, and metro only reads the sizes of the project's own image
// assets at bundle time, never a file a user uploads, so those two are
// accepted here. Remove them when metro moves to image-size 2.
const pnpmExpoAudit = `
# Expo's bundler: see pnpmExpoAudit in Grit's scaffold for the reasoning.
overrides:
  "@expo/metro-config>postcss": "^8.5.28"

auditConfig:
  ignoreGhsas:
    # image-size 1.x in metro: denial of service parsing ICNS, JXL and HEIF.
    # Only the project's own image assets are read, at bundle time.
    - GHSA-w3rx-r6r6-pgpr
    - GHSA-5p2g-fcmc-qvqq
`

// pnpmAllowBuilds allows the dependency install scripts this stack needs.
// pnpm 11 turned an ignored build script into a hard ERR_PNPM_IGNORED_BUILDS
// failure, so esbuild — which fetches its platform binary in postinstall — has
// to be listed or `pnpm install` exits non-zero on a freshly generated project.
// pnpm 11 renamed the setting to allowBuilds and no longer reads the "pnpm"
// field in package.json at all; the pnpm 10 spelling is kept alongside it so
// the project installs on either major.
func pnpmAllowBuilds() string {
	return `allowBuilds:
  esbuild: true

# pnpm 10 spelling of the same setting.
onlyBuiltDependencies:
  - esbuild
`
}

// rootNpmrc pins pnpm to a flat (hoisted) node_modules. Next.js Turbopack
// can't resolve packages that live only in a nested pnpm dependency — most
// visibly @tiptap/starter-kit's transitive extension packages (the rich-text
// editor), which makes `next build` fail with "Can't resolve
// '@tiptap/extension-horizontal-rule'". A hoisted layout puts every dependency
// where Turbopack (and any other tool that assumes an npm-style tree) can find
// it. Vite and the Go tooling are unaffected.
func rootNpmrc() string {
	return `# Flat node_modules so Next.js Turbopack can resolve every dependency,
# including transitive ones (e.g. tiptap starter-kit's extension packages).
# pnpm's default nested layout hides transitive deps from Turbopack's resolver.
node-linker=hoisted
`
}

func turboJSON() string {
	return `{
  "$schema": "https://turbo.build/schema.json",
  "tasks": {
    "build": {
      "dependsOn": ["^build"],
      "outputs": [".next/**", "!.next/cache/**", "dist/**"]
    },
    "dev": {
      "cache": false,
      "persistent": true
    },
    "lint": {},
    "type-check": {
      "dependsOn": ["^build"]
    },
    "test": {
      "dependsOn": ["^build"]
    }
  }
}
`
}

func rootPackageJSON(opts Options) string {
	// dev runs the frontend dev servers via pnpm's own parallel runner rather
	// than `turbo dev`. turbo ships a platform-specific native binary that can
	// fail to load on Windows (exit 0xC0000135 / STATUS_DLL_NOT_FOUND when the
	// VC++ runtime is missing), which would otherwise block `grit start` on a
	// fresh machine. pnpm needs no native binary, so `dev` always works; turbo
	// is kept for build/lint/test where its caching pays off.
	// A Next single has one frontend and no Turborepo: its scripts name
	// frontend/ directly, and call it rather than a task runner that is not
	// installed. Without this it inherited the monorepo's scripts, which filter
	// ./apps/* (nothing, so `grit start` brought up no frontend at all) and shell
	// out to turbo (not a dependency here, so build, lint and test all failed on
	// a command not found).
	if opts.SingleUsesNext() {
		return singleNextRootPackageJSON(opts)
	}

	scripts := fmt.Sprintf(`    "dev": "pnpm --parallel --filter \"./apps/*\" --if-present run dev",
    "build": "turbo build",
    "lint": "turbo lint",
    "format": "` + biomeFormatScript + `",
    "type-check": "turbo type-check",
    "dev:api": "cd apps/api && air",`)

	if opts.ShouldIncludeWeb() {
		scripts += `
    "dev:web": "cd apps/web && pnpm dev",`
	}
	if opts.ShouldIncludeAdmin() {
		scripts += `
    "dev:admin": "cd apps/admin && pnpm dev",`
	}
	if opts.ShouldIncludeExpo() {
		scripts += `
    "dev:expo": "cd apps/expo && npx expo start",`
	}
	if opts.ShouldIncludeDesktop() {
		scripts += `
    "dev:desktop": "cd apps/desktop && wails dev",
    "build:desktop": "cd apps/desktop && wails build",`
	}
	if opts.ShouldIncludeDocs() {
		scripts += `
    "dev:docs": "cd apps/docs && pnpm dev",`
	}

	scripts += `
    "docker:up": "docker compose up -d",
    "docker:down": "docker compose down",
    "docker:logs": "docker compose logs -f",
    "test": "turbo test",
    "test:e2e": "playwright test",
    "test:e2e:ui": "playwright test --ui"`

	// react and react-dom MUST resolve to the exact same version — react-dom
	// throws "Incompatible React versions" (React error #527) at mount
	// otherwise, and the app renders a blank screen with no other clue.
	//
	// apps/expo pins react to 19.1.0 (React Native requires an exact match), so
	// React version pinning lives in pnpm-workspace.yaml (see pnpmWorkspace):
	// pnpm 10 ignores the package.json "pnpm.overrides" field, so keeping it
	// here would only print a deprecation warning on every install.
	return fmt.Sprintf(`{
  "name": "%s",
  "private": true,
  "scripts": {
%s
  },
  "devDependencies": {
    `+biomeDevDependency+`,
    "@playwright/test": "^1.48.0",
    "turbo": "^2.0.0"
  },
  `+packageManagerNew+`
}
`, opts.ProjectName, scripts)
}

func gritConfig(opts Options) string {
	style := opts.Style
	if style == "" {
		style = "default"
	}
	config := fmt.Sprintf(`// Grit Framework Configuration
export default {
  name: "%s",
  style: "%s",
  api: {
    port: 8080,
    prefix: "/api",
  },`, opts.ProjectName, style)

	if opts.ShouldIncludeWeb() {
		config += `
  web: {
    port: 3000,
  },`
	}
	if opts.ShouldIncludeAdmin() {
		config += `
  admin: {
    port: 3001,
  },`
	}
	if opts.ShouldIncludeExpo() {
		config += `
  expo: {
    scheme: "` + opts.ProjectName + `",
  },`
	}
	if opts.ShouldIncludeDesktop() {
		config += `
  desktop: {
    framework: "wails",
    port: 5174,
  },`
	}
	if opts.ShouldIncludeDocs() {
		config += `
  docs: {
    port: 3002,
  },`
	}

	config += `
};
`
	return config
}

// readmeFile is the first file anybody opens, so it describes the project that
// was generated rather than the one the template was written for.
//
// It used to be a fixed triple-tier page. An --api project was told to run
// `pnpm install` and `pnpm dev` with no package.json; a SQLite project was
// told to start PostgreSQL in Docker; the structure named apps/web,
// apps/admin and turbo.json whether or not they existed. Every command in an
// API-only project's Quick Start failed. `grit new` already prints the right
// steps per shape, so the knowledge was there and the README did not ask.
func readmeFile(opts Options) string {
	var b strings.Builder

	fmt.Fprintf(&b, "# %s\n\nBuilt with [Grit](https://gritframework.dev).\n\n", opts.ProjectName)

	// ── Quick Start ─────────────────────────────────────────────────────
	b.WriteString("## Quick Start\n\n```bash\n")
	b.WriteString("# Go hot reload, bundled by the CLI; this installs it globally instead\ngo install github.com/air-verse/air@latest\n")
	if needsDockerServices(opts) {
		fmt.Fprintf(&b, "\n# The services this project talks to: %s\ndocker compose up -d\n", dockerServiceList(opts))
	}
	if opts.ShouldIncludeFrontend() {
		b.WriteString("\n# Frontend dependencies\npnpm install\n")
	}
	b.WriteString("\n# Create the tables\ngrit migrate\n")
	b.WriteString("\n# Sample data, optional\ngrit seed\n")
	if opts.Architecture == ArchAPI {
		b.WriteString("\n# Run the API\ngrit start server\n")
	} else {
		b.WriteString("\n# Run everything\ngrit start\n")
	}
	if opts.ShouldIncludeExpo() {
		b.WriteString("\n# Run the mobile app\ngrit start expo\n")
	}
	b.WriteString("```\n\n")

	// ── Cloned? ─────────────────────────────────────────────────────────
	b.WriteString("## Cloned this project?\n\n")
	b.WriteString("`.env` holds this machine's secrets and is not committed; `.env.example` is, with\n")
	b.WriteString("`CHANGE_ME` in their place. Create yours before anything else:\n\n")
	b.WriteString("```bash\ngrit env        # .env from .env.example, every secret freshly generated\ngrit migrate\ngrit seed\n```\n\n")
	b.WriteString("To share a database that already holds encrypted data, put the team's\n")
	b.WriteString("`FIELD_ENCRYPTION_KEY` in `.env` instead of the new one.\n\n")

	// ── Structure ───────────────────────────────────────────────────────
	fmt.Fprintf(&b, "## Project Structure\n\n```\n%s/\n%s```\n\n", opts.ProjectName, projectTree(opts))

	// ── Services ────────────────────────────────────────────────────────
	b.WriteString("## Services\n\n| Service | URL |\n|---------|-----|\n")
	for _, row := range readmeServices(opts) {
		fmt.Fprintf(&b, "| %s | %s |\n", row.label, row.url)
	}
	b.WriteString("\n")

	// ── Running one piece at a time ─────────────────────────────────────
	b.WriteString("## Development\n\n```bash\n")
	fmt.Fprintf(&b, "# The Go API, with hot reload\ncd %s && air\n", readmeAPIDir(opts))
	for _, cmd := range readmeDevCommands(opts) {
		fmt.Fprintf(&b, "\n# %s\n%s\n", cmd.what, cmd.run)
	}
	b.WriteString("```\n\n")

	// ── No Docker ───────────────────────────────────────────────────────
	if opts.DBProvider == "postgres" || opts.DBProvider == "mysql" {
		b.WriteString("## No Docker? No Problem\n\nIf you cannot run Docker, use cloud services instead:\n\n")
		b.WriteString("```bash\ncp .env.cloud.example .env\n```\n\nThen fill in your keys for:\n\n")
		b.WriteString("- **[Neon](https://neon.tech)** — PostgreSQL (free tier)\n")
		b.WriteString("- **[Upstash](https://upstash.com)** — Redis (free tier)\n")
		b.WriteString("- **[Cloudflare R2](https://dash.cloudflare.com)** — File storage (free tier)\n")
		b.WriteString("- **[Resend](https://resend.com)** — Email (free tier)\n\n")
	} else {
		fmt.Fprintf(&b, "## No servers to run\n\nThis project uses %s, so there is no database process to start.\n"+
			"Redis is off unless you set `REDIS_URL`, and files go to `storage/` unless you\nset `STORAGE_DRIVER`.\n\n",
			readmeDBName(opts))
	}

	// ── Stack ───────────────────────────────────────────────────────────
	b.WriteString("## Tech Stack\n\n")
	for _, line := range readmeStack(opts) {
		fmt.Fprintf(&b, "- %s\n", line)
	}

	fmt.Fprintf(&b, "\n---\n\n*Built with Grit v%s*\n", opts.Version)
	return b.String()
}

// needsDockerServices reports whether this project has anything for docker
// compose to start. A SQLite project with no Redis has nothing.
func needsDockerServices(opts Options) bool {
	return opts.DBProvider == "postgres" || opts.DBProvider == "mysql"
}

// dockerServiceList names them, so the comment above the command is true.
func dockerServiceList(opts Options) string {
	switch opts.DBProvider {
	case "mysql":
		return "MySQL, Redis, MinIO, Mailhog"
	default:
		return "PostgreSQL, Redis, MinIO, Mailhog"
	}
}

// readmeDBName is the database in a word.
func readmeDBName(opts Options) string {
	switch opts.DBProvider {
	case "memory":
		return "SQLite in memory"
	case "mysql":
		return "MySQL"
	case "postgres":
		return "PostgreSQL"
	default:
		return "SQLite"
	}
}

// readmeAPIDir is where the Go module lives, which differs between a single
// project and a monorepo.
func readmeAPIDir(opts Options) string {
	if opts.Architecture == ArchSingle {
		return "api"
	}
	return "apps/api"
}

// projectTree is the directory listing, with only the directories that exist.
func projectTree(opts Options) string {
	var b strings.Builder
	if opts.Architecture == ArchSingle {
		b.WriteString("├── api/              # Go backend (Gin + GORM)\n")
		if opts.UseTanStack() {
			b.WriteString("├── src/              # The SPA the binary embeds\n")
		} else {
			b.WriteString("├── app/              # Next.js App Router\n")
			b.WriteString("├── admin-panel/      # The admin, as a route group\n")
		}
		b.WriteString("├── packages/shared/  # Shared types, schemas, constants\n")
		b.WriteString("└── docker-compose.yml\n")
		return b.String()
	}

	b.WriteString("├── apps/\n")
	// The API is the last app when it is the only one, which an --api project
	// is. A tree that draws a branch onwards from the last entry is describing
	// a directory that is not there.
	apiBranch := "│   ├──"
	if !opts.ShouldIncludeWeb() && !opts.ShouldIncludeAdmin() &&
		!opts.ShouldIncludeExpo() && !opts.ShouldIncludeDesktop() && !opts.ShouldIncludeDocs() {
		apiBranch = "│   └──"
	}
	b.WriteString(apiBranch + " api/          # Go backend (Gin + GORM)\n")
	if opts.ShouldIncludeWeb() {
		if opts.UseTanStack() {
			b.WriteString("│   ├── web/          # Vite + TanStack frontend\n")
		} else {
			b.WriteString("│   ├── web/          # Next.js frontend\n")
		}
	}
	if opts.ShouldIncludeAdmin() {
		if opts.UseTanStack() {
			b.WriteString("│   ├── admin/        # Vite + TanStack admin panel\n")
		} else {
			b.WriteString("│   ├── admin/        # Next.js admin panel\n")
		}
	}
	if opts.ShouldIncludeExpo() {
		b.WriteString("│   ├── expo/         # React Native mobile app\n")
	}
	if opts.ShouldIncludeDesktop() {
		b.WriteString("│   ├── desktop/      # Wails desktop app\n")
	}
	if opts.ShouldIncludeDocs() {
		b.WriteString("│   ├── docs/         # Documentation site\n")
	}
	b.WriteString("├── packages/\n")
	b.WriteString("│   └── shared/       # Shared types, schemas, constants\n")
	b.WriteString("├── docker-compose.yml\n")
	if opts.UsesPnpmWorkspace() {
		b.WriteString("└── turbo.json\n")
	} else {
		b.WriteString("└── grit.json\n")
	}
	return b.String()
}

type readmeRow struct{ label, url string }

// readmeServices lists what this project actually serves.
func readmeServices(opts Options) []readmeRow {
	rows := []readmeRow{
		{"API", "http://localhost:8080"},
		{"API docs", "http://localhost:8080/docs"},
		{"GORM Studio", "http://localhost:8080/studio"},
	}
	if opts.ShouldIncludeSingleSPA() {
		rows = append(rows, readmeRow{"Frontend", "http://localhost:5173"})
	}
	if opts.ShouldIncludeWeb() {
		rows = append(rows, readmeRow{"Web app", "http://localhost:3000"})
	}
	if opts.ShouldIncludeAdmin() {
		rows = append(rows, readmeRow{"Admin panel", "http://localhost:3001"})
	}
	if opts.ShouldIncludeExpo() {
		rows = append(rows, readmeRow{"Expo", "exp://localhost:8081"})
	}
	if opts.ShouldIncludeDesktop() {
		rows = append(rows, readmeRow{"Desktop", "`wails dev`, from apps/desktop"})
	}
	if opts.ShouldIncludeDocs() {
		rows = append(rows, readmeRow{"Docs", "http://localhost:3002"})
	}
	switch opts.DBProvider {
	case "postgres":
		rows = append(rows, readmeRow{"PostgreSQL", "localhost:5434"})
	case "mysql":
		rows = append(rows, readmeRow{"MySQL", "localhost:3308"})
	}
	if needsDockerServices(opts) {
		rows = append(rows,
			readmeRow{"Redis", "localhost:6380"},
			readmeRow{"MinIO console", "http://localhost:9003"},
			readmeRow{"Mailhog", "http://localhost:8025"},
		)
	}
	return rows
}

type readmeCmd struct{ what, run string }

// readmeDevCommands is how to run each frontend on its own.
func readmeDevCommands(opts Options) []readmeCmd {
	var out []readmeCmd
	if opts.Architecture == ArchSingle {
		if opts.ShouldIncludeFrontend() {
			out = append(out, readmeCmd{"The frontend", "pnpm dev"})
		}
		return out
	}
	if opts.ShouldIncludeWeb() {
		out = append(out, readmeCmd{"The web app", "cd apps/web && pnpm dev"})
	}
	if opts.ShouldIncludeAdmin() {
		out = append(out, readmeCmd{"The admin panel", "cd apps/admin && pnpm dev"})
	}
	if opts.ShouldIncludeExpo() {
		out = append(out, readmeCmd{"The mobile app", "cd apps/expo && pnpm start"})
	}
	if opts.ShouldIncludeDesktop() {
		out = append(out, readmeCmd{"The desktop app", "cd apps/desktop && wails dev"})
	}
	if opts.UsesPnpmWorkspace() && opts.ShouldIncludeFrontend() {
		out = append(out, readmeCmd{"Every frontend at once, via Turborepo", "pnpm dev"})
	}
	return out
}

// readmeStack is what this project is built from, as built.
func readmeStack(opts Options) []string {
	lines := []string{"**Backend:** Go + Gin + GORM"}
	if opts.ShouldIncludeFrontend() {
		if opts.UseTanStack() {
			lines = append(lines, "**Frontend:** Vite + React + TanStack Router + TypeScript")
		} else {
			lines = append(lines, "**Frontend:** Next.js (App Router) + React + TypeScript")
		}
		lines = append(lines, "**Styling:** Tailwind CSS + shadcn/ui")
	}
	if opts.ShouldIncludeExpo() {
		lines = append(lines, "**Mobile:** Expo + React Native + NativeWind")
	}
	if opts.ShouldIncludeDesktop() {
		lines = append(lines, "**Desktop:** Wails + React")
	}
	lines = append(lines, "**Database:** "+readmeDBName(opts))
	if needsDockerServices(opts) {
		lines = append(lines, "**Cache:** Redis")
	}
	if opts.UsesPnpmWorkspace() {
		lines = append(lines, "**Monorepo:** Turborepo + pnpm")
	}
	if opts.ShouldIncludeFrontend() {
		lines = append(lines,
			"**Validation:** Zod (shared schemas)",
			"**Data fetching:** React Query (TanStack Query)",
		)
	}
	return lines
}

func gritJSON(opts Options) string {
	// What was actually built, not what was asked for.
	//
	// A single project left its Frontend field empty for years, because it only
	// had one answer. It has two now: --single --next builds a Next app in
	// frontend/, --single on its own builds the Vite SPA the binary embeds. The
	// default still has to be spelled out here, or the file says "" and every
	// tool that reads it has to know the default to interpret the silence.
	frontend := opts.Frontend
	if opts.Architecture == ArchSingle && !opts.SingleUsesNext() {
		frontend = FrontendTanStack
	}
	// saas is one bit with a large consequence: it is what makes
	// `grit generate resource --owned-by user` write the customer's screens
	// as well as the operator's. Recorded in the project rather than asked on
	// every generate, because a project either has customers or it does not.
	return fmt.Sprintf(`{
  "architecture": "%s",
  "frontend": "%s",
  "version": "%s",
  "saas": %t,
  "apps": {
    "expo": %t,
    "desktop": %t,
    "docs": %t
  }
}
`, string(opts.Architecture), string(frontend), opts.Version, opts.SaaS,
		opts.ShouldIncludeExpo(), opts.ShouldIncludeDesktop(), opts.ShouldIncludeDocs())
}

// singleNextRootPackageJSON is the workspace root of a Next single.
//
// One frontend and no Turborepo, so every script names frontend/ and runs it
// directly. The monorepo's scripts filter ./apps/*, which a single project does
// not have: `grit start` ran pnpm dev, pnpm matched no package, and the API came
// up alone with nothing serving the admin. The build, lint, type-check and test
// scripts called turbo, which is not a dependency here.
func singleNextRootPackageJSON(opts Options) string {
	return fmt.Sprintf(`{
  "name": "%s",
  "private": true,
  "scripts": {
    "dev": "pnpm --filter ./frontend dev",
    "build": "pnpm --filter ./frontend build",
    "start": "pnpm --filter ./frontend start",
    "lint": "pnpm --filter ./frontend lint",
    "format": "`+biomeFormatScript+`",
    "type-check": "pnpm --filter ./frontend type-check",
    "dev:api": "air",
    "dev:web": "pnpm --filter ./frontend dev",
    "docker:up": "docker compose up -d",
    "docker:down": "docker compose down",
    "docker:logs": "docker compose logs -f",
    "test": "pnpm --filter ./frontend --if-present test",
    "test:e2e": "playwright test",
    "test:e2e:ui": "playwright test --ui"
  },
  "devDependencies": {
    `+biomeDevDependency+`,
    "@playwright/test": "^1.48.0"
  },
  `+packageManagerNew+`
}
`, opts.ProjectName)
}
