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

// fieldEncryptionKeyComment is the one warning .env keeps. Every other
// explanation is on the reference page; losing this key is not recoverable, and
// the file is where somebody is standing when they change it.
const fieldEncryptionKeyComment = `# Losing this locks every two-factor user out and leaves encrypted columns unreadable. Back it up.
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
	// blankRun is two or more blank lines, which is what a placeholder filled
	// with nothing leaves behind.
	blankRun = regexp.MustCompile(`\n{3,}`)
)

func writeRootFiles(root string, opts Options) error {
	files := map[string]string{
		filepath.Join(root, ".env"):                                      envFile(opts),
		filepath.Join(root, ".env.example"):                              envExampleFile(opts),
		filepath.Join(root, ".env.cloud.example"):                        envCloudExampleFile(opts),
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
		return "NEXT_PUBLIC_ADMIN_URL=http://localhost:3001"
	case opts.ShouldEmbedAdmin():
		return "# NEXT_PUBLIC_ADMIN_URL="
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
# Every setting is explained at https://gritframework.dev/docs/reference/environment

# ─── App ──────────────────────────────────────────────────────────────
APP_NAME=%s
APP_ENV=development
# SEED_ADMIN_PASSWORD=
API_DOCS_PUBLIC=false
APP_PORT=8080
APP_URL=http://localhost:8080

# ─── Database ─────────────────────────────────────────────────────────
DB_PROVIDER=%s
# DATABASE_URL=
DATABASE_REPLICA_URLS=

# ─── Postgres: read when DB_PROVIDER=postgres ─────────────────────────
POSTGRES_USER=grit
POSTGRES_PASSWORD=%s
POSTGRES_DB=%s
POSTGRES_HOST=localhost
POSTGRES_PORT=5434
POSTGRES_SSLMODE=disable

# ─── MySQL: read when DB_PROVIDER=mysql ───────────────────────────────
MYSQL_USER=grit
MYSQL_PASSWORD=grit
MYSQL_DB=%s
MYSQL_HOST=localhost
MYSQL_PORT=3306

# ─── SQLite: read when DB_PROVIDER=sqlite ─────────────────────────────
SQLITE_PATH=./app.db

# ─── Docker host ports ────────────────────────────────────────────────
REDIS_PORT=6380
REDIS_PASSWORD={{REDIS_PASSWORD}}
MAILHOG_SMTP_PORT=1025
MAILHOG_UI_PORT=8025
MINIO_PORT=9002
MINIO_CONSOLE_PORT=9003
{{MINIO_BIND_ADDRESS}}

`+envPoolNew+`

# ─── Tokens and keys ──────────────────────────────────────────────────
JWT_SECRET=%s
`+fieldEncryptionKeyComment+`FIELD_ENCRYPTION_KEY={{FIELD_ENCRYPTION_KEY}}
# AUDIT_CHAIN_KEY=
JWT_ACCESS_EXPIRY=15m
JWT_REFRESH_EXPIRY=168h
JWT_ISSUER=
JWT_AUDIENCE=
JWT_PRIVATE_KEY=
JWT_PREVIOUS_PUBLIC_KEY=

# ─── OAuth and social login ───────────────────────────────────────────
GOOGLE_CLIENT_ID=
GOOGLE_CLIENT_SECRET=
GITHUB_CLIENT_ID=
GITHUB_CLIENT_SECRET=
SOCIAL_AUTH_ENABLED=false
OAUTH_FRONTEND_URL=http://localhost:3001
# GRIT_WEB_URL=https://app.example.com
CSRF_COOKIE_DOMAIN=
OAUTH_NATIVE_REDIRECTS=`+opts.ProjectName+`://callback

# ─── The running app as an MCP server ────────────────────────
MCP_ENABLED=false
MCP_WRITE_ENABLED=false
MCP_INSTRUCTIONS=
ASSISTANT_ENABLED=false
ASSISTANT_WRITES=false
ASSISTANT_MAX_STEPS=

# ─── Sign-in protection ───────────────────────────────────────────────
LOGIN_MAX_ATTEMPTS=10
LOGIN_LOCKOUT_MINUTES=15
PASSWORD_BREACH_CHECK=false
SENTINEL_TURNSTILE_SECRET=
SENTINEL_HCAPTCHA_SECRET=
SENTINEL_RECAPTCHA_SECRET=
SENTINEL_LOCKOUT_EXEMPT_IPS=
SENTINEL_AUTOBLOCK_EXEMPT_IPS=
SECURITY_AUTO_BAN=true
SECURITY_AUTO_BAN_MIN_THREATS=3
SECURITY_AUTO_BAN_WINDOW_HOURS=24
AUTO_BAN_INTERVAL_HOURS=6
SECURITY_AUTO_BAN_PERMANENT=true
REQUIRE_EMAIL_VERIFICATION=false

# ─── Redis ────────────────────────────────────────────────────────────
# REDIS_URL=redis://localhost:6380

# ─── Frontend origins ─────────────────────────────────────────────────
API_URL=http://localhost:8080
{{ADMIN_URL_ENV}}

`+envStorageHeadNew+`# NEXT_PUBLIC_STORAGE_UPLOAD_URL=https://<account>.r2.cloudflarestorage.com

# ─── MinIO: read when STORAGE_DRIVER=minio ────────────────────────────
# MINIO_ENDPOINT=http://localhost:9002
MINIO_ACCESS_KEY={{MINIO_ACCESS_KEY}}
MINIO_SECRET_KEY={{MINIO_SECRET_KEY}}
MINIO_BUCKET=%s-uploads
MINIO_REGION=us-east-1
MINIO_USE_SSL=false

# ─── AWS S3: read when STORAGE_DRIVER=s3 ──────────────────────────────
S3_ENDPOINT=
S3_ACCESS_KEY=
S3_SECRET_KEY=
S3_BUCKET=
S3_REGION=us-east-1
S3_PUBLIC_URL=

# ─── Cloudflare R2: read when STORAGE_DRIVER=r2 ───────────────────────
R2_ENDPOINT=
R2_ACCESS_KEY=
R2_SECRET_KEY=
R2_BUCKET=
R2_REGION=auto
R2_PUBLIC_URL=

# ─── Backblaze B2: read when STORAGE_DRIVER=b2 ────────────────────────
B2_ENDPOINT=
B2_ACCESS_KEY=
B2_SECRET_KEY=
B2_BUCKET=
B2_REGION=us-west-004

`+envMailHeadNew+`MAIL_FROM=noreply@%s.dev
SUPPORT_EMAIL=
`+envMailDriversNew+`

# ─── CORS ─────────────────────────────────────────────────────────────
CORS_ORIGINS=http://localhost:3000,http://localhost:3001

# ─── GORM Studio ──────────────────────────────────────────────────────
GORM_STUDIO_ENABLED=true
GORM_STUDIO_USERNAME=admin
GORM_STUDIO_PASSWORD=%s
GORM_STUDIO_READ_ONLY=false
GORM_STUDIO_DISABLE_SQL=false
GORM_STUDIO_IN_PRODUCTION=false

# ─── Optional modules ─────────────────────────────────────────────────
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
MODULE_SSO=false

# ─── AI ───────────────────────────────────────────────────────────────
AI_PROVIDER=vercel
AI_GATEWAY_API_KEY=
AI_GATEWAY_MODEL=anthropic/claude-sonnet-5.5
AI_GATEWAY_URL=
AI_CLOUDFLARE_ACCOUNT_ID=
AI_CLOUDFLARE_GATEWAY_ID=

# ─── Outbound pacing ──────────────────────────────────────────────────
# MAIL_RPS=
# MAIL_BURST=
# AI_GATEWAY_RPS=
# AI_GATEWAY_BURST=

# ─── Two-factor authentication ────────────────────────────────────────
TOTP_ISSUER=%s

# ─── OpenTelemetry tracing ────────────────────────────────────────────
# OTEL_EXPORTER_OTLP_ENDPOINT=
# OTEL_SERVICE_NAME=
# OTEL_TRACES_SAMPLER_ARG=

# ─── Pulse ────────────────────────────────────────────────────────────
PULSE_ENABLED=true
PULSE_USERNAME=admin
PULSE_PASSWORD=%s
`+envPulseProfiling+`

# ─── Sentinel ─────────────────────────────────────────────────────────
SENTINEL_ENABLED=true
SENTINEL_USERNAME=admin
SENTINEL_PASSWORD=%s
SENTINEL_SECRET_KEY=%s
SENTINEL_AUDIT_KEY=%s
{{TRUSTED_PROXIES}}

# ─── Theme ────────────────────────────────────────────────────────────
THEME=%s
VITE_THEME=%s

`,
		opts.ProjectName, opts.ProjectName, // banner + APP_NAME
		provider,                           // DB_PROVIDER
		postgresPassword, opts.ProjectName, // POSTGRES_PASSWORD + POSTGRES_DB
		opts.ProjectName, // MYSQL_DB
		jwtSecret,
		opts.ProjectName, opts.ProjectName, // MINIO_BUCKET + MAIL_FROM
		studioPassword, opts.ProjectName, // GORM_STUDIO_PASSWORD + TOTP_ISSUER
		pulsePassword, sentinelPassword, sentinelSecretKey, sentinelAuditKey,
		opts.Theme, opts.Theme, // THEME and VITE_THEME, picked by --theme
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
			"# Empty because --db "+provider+" needs no servers. Point it at a Redis for caching, jobs and cron.\n"+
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
	out = strings.Replace(out, "{{ADMIN_URL_ENV}}", adminURLEnv(opts), 1)

	// A placeholder a shape fills with nothing leaves a gap. One blank line
	// between sections, in every project.
	return blankRun.ReplaceAllString(out, "\n\n")
}
func envCloudExampleFile(opts Options) string {
	return fmt.Sprintf(`# %s: Cloud Environment Variables
#
# For running without Docker, against managed services. Copy it to .env and
# fill in your keys: cp .env.cloud.example .env
# Every setting is explained at https://gritframework.dev/docs/reference/environment

# ─── App ──────────────────────────────────────────────
APP_NAME=%s
APP_ENV=development
APP_PORT=8080
APP_URL=http://localhost:8080

# ─── Database (Neon: https://neon.tech) ───────────────
DATABASE_URL=postgres://user:password@ep-xxx-xxx-123456.us-east-2.aws.neon.tech/neondb?sslmode=require
DATABASE_REPLICA_URLS=

# ─── Tokens and keys ──────────────────────────────────
JWT_SECRET=change-me-to-a-random-string-at-least-32-chars
`+fieldEncryptionKeyComment+`FIELD_ENCRYPTION_KEY=CHANGE_ME
# AUDIT_CHAIN_KEY=
JWT_ACCESS_EXPIRY=15m
JWT_REFRESH_EXPIRY=168h
JWT_ISSUER=
JWT_AUDIENCE=
JWT_PRIVATE_KEY=
JWT_PREVIOUS_PUBLIC_KEY=

# ─── Redis (Upstash: https://upstash.com) ─────────────
REDIS_URL=rediss://default:your-password@your-endpoint.upstash.io:6379

# ─── Storage: r2 or b2, there is no MinIO here ────────
STORAGE_DRIVER=r2

# ─── Cloudflare R2 (https://dash.cloudflare.com) ──────
# Dashboard, R2, Create Bucket, then Manage R2 API Tokens
R2_ENDPOINT=https://your-account-id.r2.cloudflarestorage.com
R2_ACCESS_KEY=your-r2-access-key-id
R2_SECRET_KEY=your-r2-secret-access-key
R2_BUCKET=%s-uploads
R2_REGION=auto

# ─── Backblaze B2 (https://backblaze.com) ─────────────
# B2 Cloud Storage, Buckets, Create, then App Keys, Add Key
B2_ENDPOINT=https://s3.us-west-004.backblazeb2.com
B2_ACCESS_KEY=your-b2-key-id
B2_SECRET_KEY=your-b2-application-key
B2_BUCKET=%s-uploads
B2_REGION=us-west-004

# ─── Email ────────────────────────────────────────────
# MAIL_MAILER=
RESEND_API_KEY=re_your_api_key_here
MAIL_FROM=noreply@yourdomain.com
MAIL_FROM_NAME=
# MAIL_FAILOVER=resend,smtp
# SMTP_HOST=smtp.yourprovider.com
# SMTP_PORT=587
SMTP_USERNAME=
SMTP_PASSWORD=
SMTP_ENCRYPTION=
MAILGUN_DOMAIN=
MAILGUN_SECRET=
MAILGUN_ENDPOINT=api.mailgun.net
POSTMARK_TOKEN=
POSTMARK_MESSAGE_STREAM=outbound
SENDGRID_API_KEY=
AWS_SES_REGION=us-east-1

# ─── CORS ─────────────────────────────────────────────
CORS_ORIGINS=http://localhost:3000,http://localhost:3001

# ─── GORM Studio ──────────────────────────────────────
GORM_STUDIO_ENABLED=true
GORM_STUDIO_USERNAME=admin
GORM_STUDIO_PASSWORD=change-me-in-prod
GORM_STUDIO_READ_ONLY=false
GORM_STUDIO_DISABLE_SQL=true

# ─── AI (Vercel AI Gateway) ───────────────────────────
AI_GATEWAY_API_KEY=your-gateway-key
AI_GATEWAY_MODEL=anthropic/claude-sonnet-5.5
AI_GATEWAY_URL=https://ai-gateway.vercel.sh/v1

# ─── Outbound pacing ──────────────────────────────────────────────────
# MAIL_RPS=
# MAIL_BURST=
# AI_GATEWAY_RPS=
# AI_GATEWAY_BURST=

# ─── Two-factor authentication ────────────────────────
TOTP_ISSUER=%s

# ─── OpenTelemetry tracing ────────────────────────────
# OTEL_EXPORTER_OTLP_ENDPOINT=
# OTEL_SERVICE_NAME=
# OTEL_TRACES_SAMPLER_ARG=

# ─── Pulse ────────────────────────────────────────────
PULSE_ENABLED=true
PULSE_USERNAME=admin
PULSE_PASSWORD=change-me-in-production
`+envPulseProfiling+`
# ─── Sentinel ─────────────────────────────────────────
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
	b.WriteString("Every setting in that file is explained, one entry each, at\n")
	b.WriteString("[gritframework.dev/docs/reference/environment](https://gritframework.dev/docs/reference/environment).\n")
	b.WriteString("The file itself is a list of settings and their defaults: the explanations\n")
	b.WriteString("are on the page, where they can be searched and linked.\n\n")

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
