import { DocsShell } from '@/components/docs/shell'
import { getDocMetadata } from '@/config/docs-metadata'

export const metadata = getDocMetadata('/docs/reference/environment')

/**
 * Every environment variable a generated project reads.
 *
 * This page is where the explanations live. A project's .env is a list of
 * settings and their defaults, because 421 lines of comment around 119
 * settings is a file nobody scrolls and an agent re-reads on every task. The
 * prose moved here unchanged, so stripping the file lost nothing.
 *
 * The data is in this file and not in config/ because both documentation
 * indexers read page.tsx. A section that is only a config file cannot be
 * searched, and a reference nobody can search is not a reference.
 *
 * internal/scaffold/env_documented_test.go reads this page and fails when a
 * generated .env has a setting it does not list, or it lists one no project
 * writes. That is the only thing keeping the two in step.
 */

interface EnvSection {
  /** The anchor, so /docs/reference/environment#storage is a stable address. */
  id: string
  /** Exactly the heading the .env carries, so the file and the page agree. */
  name: string
  /** What the section is for, and anything true of all of it. */
  blurb: string
}

interface EnvSetting {
  key: string
  section: string
  /** What a fresh project ships with. Empty means the setting is blank. */
  value: string
  /** Written commented out: the project works without it. */
  commented?: boolean
  /** Read by the API, but not written into .env: the default is in code. */
  absent?: boolean
  /** What it does, and what goes wrong when it is wrong. */
  doc: string
}

const SECTIONS: EnvSection[] = [
  {
    id: "app",
    name: "App",
    blurb: "What the app calls itself and where it answers. APP_ENV is the one to get right: unset means production, which is the strict reading of every other setting here.",
  },
  {
    id: "database",
    name: "Database",
    blurb: "Which engine the project talks to. Only the block for the provider you pick is read, so the others can stay exactly as they are.",
  },
  {
    id: "postgres",
    name: "Postgres: read when DB_PROVIDER=postgres",
    blurb: "docker-compose.yml reads these same values through ${VAR}, so the server and the client cannot drift apart. The password is generated per scaffold, which is why grit migrate works on a fresh project with nothing edited.",
  },
  {
    id: "mysql",
    name: "MySQL: read when DB_PROVIDER=mysql",
    blurb: "Nothing in docker-compose.yml starts MySQL, so these point at a server you run.",
  },
  {
    id: "sqlite",
    name: "SQLite: read when DB_PROVIDER=sqlite",
    blurb: "One file, the pure-Go driver, no CGO and no server. Add the path to .gitignore.",
  },
  {
    id: "docker-host-ports",
    name: "Docker host ports",
    blurb: "What docker-compose binds on your machine. Every Grit project defaults to the same numbers, so the second one you start fails with \"port is already allocated\": change them here and compose binds them, while the API builds its Postgres, Redis and MinIO addresses from them. Only the host side moves. Inside the compose network the services keep their standard ports.",
  },
  {
    id: "connection-pools",
    name: "Connection pools",
    blurb: "Each API process opens one pool for the app and one for Sentinel, and every replica does the same against one max_connections, 100 on a default Postgres. Size them so (DB_MAX_OPEN_CONNS + SENTINEL_DB_MAX_OPEN_CONNS) x replicas stays under max_connections - 10. The defaults fit three replicas. Behind pgbouncer, Postgres sees only pgbouncer's own pool size.",
  },
  {
    id: "tokens-and-keys",
    name: "Tokens and keys",
    blurb: "What signs a session and what encrypts a column. API keys are not here: they are created from the admin at /system/api-keys, sent as X-API-Key or a bearer token, and act as the user who created them.",
  },
  {
    id: "oauth-and-social-login",
    name: "OAuth and social login",
    blurb: "A provider's credentials, and where the links in generated mail point. Both URLs default to development origins, and in a split-domain deployment a wrong one is a customer landing on the operator's console with nothing saying so.",
  },
  {
    id: "sign-in-protection",
    name: "Sign-in protection",
    blurb: "Four layers, from counting to barring. Sentinel rate-limits by address; the lockout here protects one account from attempts spread across many addresses. Only wrong passwords on real accounts count, because otherwise anybody could lock an address they guess. When an account locks its owner is emailed a reset link, and completing the reset clears the lock: nothing to configure, but without a mailer a locked-out user waits out the window instead.",
  },
  {
    id: "redis",
    name: "Redis",
    blurb: "Unset, the API connects to localhost on REDIS_PORT, so moving the port moves the connection with it.",
  },
  {
    id: "frontend-origins",
    name: "Frontend origins",
    blurb: "Where the browser reaches the API and the admin. Baked into the Next.js bundles at build time, so changing one means building again.",
  },
  {
    id: "storage",
    name: "Storage: local, minio, s3, r2, b2",
    blurb: "Where uploads go. local keeps them in a folder the API serves from APP_URL/files, with no bucket, no Docker and nothing else to run. Outside production a MinIO that is not answering falls back to local on its own and says so in the log, so a new project takes uploads before Docker is running; production never falls back.",
  },
  {
    id: "minio",
    name: "MinIO: read when STORAGE_DRIVER=minio",
    blurb: "The local development bucket, started by docker-compose. The credentials are generated per scaffold and compose reads the same pair.",
  },
  {
    id: "aws-s3",
    name: "AWS S3: read when STORAGE_DRIVER=s3",
    blurb: "The keys fall back to the standard AWS ones, so an IAM role attached to your EC2, ECS or Lambda needs nothing set here.",
  },
  {
    id: "cloudflare-r2",
    name: "Cloudflare R2: read when STORAGE_DRIVER=r2",
    blurb: "R2_PUBLIC_URL is required for images to display: the endpoint is the S3 API host and answers only signed requests, so an img tag pointed at it gets a 401 while uploads keep succeeding. R2 also needs a CORS rule for the presigned upload: your admin and web origins, GET and PUT, any header, and ETag exposed.",
  },
  {
    id: "backblaze-b2",
    name: "Backblaze B2: read when STORAGE_DRIVER=b2",
    blurb: "The S3-compatible endpoint for your bucket's region, and an application key.",
  },
  {
    id: "email",
    name: "Email",
    blurb: "How mail is sent, and who it is from. Left empty, a real RESEND_API_KEY means Resend, and development sends to Mailhog and saves to storage/mail when Mailhog is not running. Production refuses MAIL_MAILER=log unless you say otherwise.",
  },
  {
    id: "smtp",
    name: "SMTP: read when MAIL_MAILER=smtp",
    blurb: "Unset, this is Mailhog on localhost.",
  },
  {
    id: "mailgun",
    name: "Mailgun: read when MAIL_MAILER=mailgun",
    blurb: "The sending domain and key from the Mailgun dashboard.",
  },
  {
    id: "postmark",
    name: "Postmark: read when MAIL_MAILER=postmark",
    blurb: "A server token, and which stream to send on.",
  },
  {
    id: "sendgrid",
    name: "SendGrid: read when MAIL_MAILER=sendgrid",
    blurb: "An API key with Mail Send permission.",
  },
  {
    id: "amazon-ses",
    name: "Amazon SES: read when MAIL_MAILER=ses",
    blurb: "SES API v2, with the usual AWS keys.",
  },
  {
    id: "cors",
    name: "CORS",
    blurb: "Browser origins allowed to call the API. The Wails desktop webview needs no entry: its origin varies by platform and build, so the middleware matches the wails.localhost host on any port instead.",
  },
  {
    id: "gorm-studio",
    name: "GORM Studio",
    blurb: "The database browser at /studio. It reads and edits every table, so its password is generated per scaffold, and in production it stays off whatever GORM_STUDIO_ENABLED says, because this file gets copied to servers whole.",
  },
  {
    id: "optional-modules",
    name: "Optional modules",
    blurb: "Grit ships every battery enabled. Switch one off and it mounts no routes, starts no workers, creates no tables and disappears from the admin nav. The code stays in the repo. All default to true, so leaving these unset changes nothing.",
  },
  {
    id: "ai",
    name: "AI",
    blurb: "One key, hundreds of models, through the Vercel AI Gateway.",
  },
  {
    id: "outbound-pacing",
    name: "Outbound pacing",
    blurb:
      "What this application will send a provider per second, so a rate limit is kept rather than discovered as a 429. These are the provider's own numbers, off its plan page, not settings of this application, and nothing set means unpaced. Per process, so divide by the replica count if you run several. Mail waits, because nobody is watching a queue worker and a message that leaves a second later still arrives; an AI completion is refused with the wait on it, because somebody is watching their browser.",
  },
  {
    id: "two-factor-authentication",
    name: "Two-factor authentication",
    blurb: "What an authenticator app shows beside the account.",
  },
  {
    id: "opentelemetry-tracing",
    name: "OpenTelemetry tracing",
    blurb: "Off until an endpoint is set. With one, every request, database query, cache lookup, outgoing HTTP call and queued job is a span, and the trace goes wherever you point it: Sentry, Grafana, Jaeger, Honeycomb, Datadog.",
  },
  {
    id: "pulse",
    name: "Pulse",
    blurb: "The performance dashboard at /pulse. It refuses to mount in production with its default password, which is why the value here is generated at scaffold time.",
  },
  {
    id: "mcp",
    name: "The running app as an MCP server",
    blurb: "Off by default. On, the API serves an MCP endpoint so an agent such as Claude Code or Cursor can read this system as whoever holds the credential. Every tool answers by making a request back through the router, so permissions, tenant scope and the activity log apply without the MCP package restating any of them. Writes are a separate switch.",
  },
  {
    id: "sentinel",
    name: "Sentinel",
    blurb: "The WAF, the rate limits and the threat log, at /sentinel. Same as Pulse: it refuses to mount in production with default credentials, and the secret key needs at least 32 bytes of entropy.",
  },
  {
    id: "theme",
    name: "Theme",
    blurb: "The visual identity of the auth pages and the dashboard. Mirrored to the frontends at build time so a server component renders the right theme with no flash of the wrong one.",
  },
]

const SETTINGS: EnvSetting[] = [
  {
    key: "APP_NAME",
    section: "App",
    value: "<project>",
    doc: "What the app calls itself, in page titles, generated mail and the admin's own header.",
  },
  {
    key: "APP_ENV",
    section: "App",
    value: "development",
    doc: "development or production. Unset means production, the strict one: rate limits on, the WAF blocking, GORM Studio and /docs off, and a default or short secret stops the server from starting.",
  },
  {
    key: "SEED_ADMIN_PASSWORD",
    section: "App",
    value: "",
    commented: true,
    doc: "The password grit seed gives admin@example.com. Unset, APP_ENV=development seeds admin123 and four demo accounts; any other APP_ENV refuses to seed the admin without a password of twelve or more characters, and skips the demo accounts.",
  },
  {
    key: "API_DOCS_PUBLIC",
    section: "App",
    value: "false",
    doc: "Serve the API reference at /docs in production as well. It maps every route and has a console that calls them, so it is off there unless you say so.",
  },
  {
    key: "APP_PORT",
    section: "App",
    value: "8080",
    doc: "The port the API listens on. A platform that routes to a container injects PORT instead, and PORT wins where both are set, so a deploy binds what the platform is actually sending traffic to.",
  },
  {
    key: "APP_URL",
    section: "App",
    value: "http://localhost:8080",
    doc: "Where this API answers, as the outside world reaches it. Links in generated mail, local file URLs and the OAuth callbacks are all built from it, so a wrong value produces links that resolve to nothing. Change it whenever you change APP_PORT.",
  },
  {
    key: "PORT",
    section: "App",
    value: "",
    absent: true,
    doc: "Set by the platform, not by you: a host that routes to a container injects it, and it wins over APP_PORT, so a deploy binds the port traffic is actually arriving on.",
  },
  {
    key: "IMPORT_CONCURRENCY",
    section: "App",
    value: "4",
    absent: true,
    doc: "How many spreadsheet imports may run at once. Each one holds a parsed file in memory, so this is the limit that keeps a bulk import from taking the process down.",
  },
  {
    key: "DB_PROVIDER",
    section: "Database",
    value: "postgres",
    doc: "Which engine this project talks to: postgres (the default, and what docker-compose starts), mysql (MySQL 8 or MariaDB), sqlite (one file, pure Go, no CGO) or memory (SQLite in RAM, empty at every boot, for tests and demos). Picked by grit new --db, and changeable here at any time.",
  },
  {
    key: "DATABASE_URL",
    section: "Database",
    value: "",
    commented: true,
    doc: "A connection string that wins over the POSTGRES_* settings above. Use it for an external Postgres such as Neon, Supabase or RDS, or for SQLite: sqlite:./app.db for the pure-Go driver, sqlite::memory: for a database that is gone on restart.",
  },
  {
    key: "DATABASE_REPLICA_URLS",
    section: "Database",
    value: "",
    doc: "Read replicas, comma separated. Empty, and it should stay empty until the database's CPU is pegged by reads after the indexes are right: a replica is money spent on a problem you may not have. Set it and reads go to the replicas on the next boot, with writes, anything in a transaction, and the few seconds after a person writes staying on the primary. No code changes.",
  },
  {
    key: "ALLOW_SQLITE_IN_PRODUCTION",
    section: "Database",
    value: "false",
    absent: true,
    doc: "Lets APP_ENV=production run on SQLite. Refused without it: one file with one writer is not what a deployment wants, and finding out under load is expensive.",
  },
  {
    key: "DB_LOG_LEVEL",
    section: "Database",
    value: "warn",
    absent: true,
    doc: "info logs every statement with its timing, silent logs none. Worth info while you are chasing a query, and never in production, where it writes your data into the log.",
  },
  {
    key: "DB_PREPARED_STATEMENTS",
    section: "Database",
    value: "false",
    absent: true,
    doc: "Caches a prepared statement per query shape. Faster on a direct connection, and wrong behind a transaction-pooling pgbouncer, which is why it is off.",
  },
  {
    key: "DB_SKIP_DEFAULT_TRANSACTION",
    section: "Database",
    value: "false",
    absent: true,
    doc: "GORM wraps every single write in its own transaction. Turning that off is measurably faster and gives up the guarantee that a write with hooks either all happened or none did.",
  },
  {
    key: "POSTGRES_USER",
    section: "Postgres: read when DB_PROVIDER=postgres",
    value: "grit",
    doc: "The Postgres role the app connects as.",
  },
  {
    key: "POSTGRES_PASSWORD",
    section: "Postgres: read when DB_PROVIDER=postgres",
    value: "generated per project",
    doc: "Generated per scaffold, so a new project migrates without anything being edited first. docker-compose.yml reads the same value, so the server and the client cannot disagree.",
  },
  {
    key: "POSTGRES_DB",
    section: "Postgres: read when DB_PROVIDER=postgres",
    value: "<project>",
    doc: "The database name, defaulting to the project's own name.",
  },
  {
    key: "POSTGRES_HOST",
    section: "Postgres: read when DB_PROVIDER=postgres",
    value: "localhost",
    doc: "Where Postgres is. localhost for the container docker-compose starts; a hostname for a managed one.",
  },
  {
    key: "POSTGRES_PORT",
    section: "Postgres: read when DB_PROVIDER=postgres",
    value: "5434",
    doc: "The host port Postgres answers on. 5434 rather than the default 5432 avoids collisions with another project; the container still listens on 5432 inside the Docker network, which is why docker-compose.prod.yml puts it back for traffic between containers.",
  },
  {
    key: "POSTGRES_SSLMODE",
    section: "Postgres: read when DB_PROVIDER=postgres",
    value: "disable",
    doc: "require or verify-full for a managed Postgres that insists on TLS.",
  },
  {
    key: "MYSQL_USER",
    section: "MySQL: read when DB_PROVIDER=mysql",
    value: "grit",
    doc: "The MySQL user the app connects as.",
  },
  {
    key: "MYSQL_PASSWORD",
    section: "MySQL: read when DB_PROVIDER=mysql",
    value: "grit",
    doc: "The password for MYSQL_USER. Nothing in docker-compose.yml starts MySQL, so this points at a server you run.",
  },
  {
    key: "MYSQL_DB",
    section: "MySQL: read when DB_PROVIDER=mysql",
    value: "<project>",
    doc: "The database name, defaulting to the project's own name.",
  },
  {
    key: "MYSQL_HOST",
    section: "MySQL: read when DB_PROVIDER=mysql",
    value: "localhost",
    doc: "Where MySQL is.",
  },
  {
    key: "MYSQL_PORT",
    section: "MySQL: read when DB_PROVIDER=mysql",
    value: "3306",
    doc: "MySQL's port, 3306 unless you moved it.",
  },
  {
    key: "SQLITE_PATH",
    section: "SQLite: read when DB_PROVIDER=sqlite",
    value: "./app.db",
    doc: "The database file, relative to apps/api. Add it to .gitignore.",
  },
  {
    key: "REDIS_PORT",
    section: "Docker host ports",
    value: "6380",
    doc: "The host port docker-compose binds Redis on, and where the API looks unless REDIS_URL is set.",
  },
  {
    key: "REDIS_PASSWORD",
    section: "Docker host ports",
    value: "generated per project",
    doc: "The production Redis (docker-compose.prod.yml) takes this password. The development one has none.",
  },
  {
    key: "MAILHOG_SMTP_PORT",
    section: "Docker host ports",
    value: "1025",
    doc: "The port Mailhog takes mail on. Development mail goes here, and nothing leaves your machine.",
  },
  {
    key: "MAILHOG_UI_PORT",
    section: "Docker host ports",
    value: "8025",
    doc: "Where to read the mail Mailhog caught, in a browser.",
  },
  {
    key: "MINIO_PORT",
    section: "Docker host ports",
    value: "9002",
    doc: "MinIO's S3 API port on this machine. The API builds its MinIO endpoint from it unless MINIO_ENDPOINT is set.",
  },
  {
    key: "MINIO_CONSOLE_PORT",
    section: "Docker host ports",
    value: "9003",
    doc: "MinIO's own web console, for looking in the bucket.",
  },
  {
    key: "MINIO_BIND_ADDRESS",
    section: "Docker host ports",
    value: "127.0.0.1",
    doc: "Which interface MinIO's API port answers on. 127.0.0.1 keeps it to this machine; 0.0.0.0 opens it to your LAN, which an Expo app on a phone needs to load uploaded images. The root credentials are then the only thing between that network and the bucket.",
  },
  {
    key: "DB_MAX_OPEN_CONNS",
    section: "Connection pools",
    value: "25",
    commented: true,
    doc: "How many connections the app's pool may open. Lower it only if your queries are heavy enough to saturate the database, where a smaller pool acts as admission control and the queueing happens in the app instead of thrashing in Postgres.",
  },
  {
    key: "DB_MAX_IDLE_CONNS",
    section: "Connection pools",
    value: "25",
    commented: true,
    doc: "How many of those connections stay open between queries. Defaults to the open limit, because a lower number closes connections under load and Postgres forks a new backend for every one reopened.",
  },
  {
    key: "DB_SQLITE_READ_CONNS",
    section: "Connection pools",
    value: "8",
    commented: true,
    doc: "How many connections serve reads when the database is a SQLite file. The write pool is pinned to one connection, because several writers competing for one file lock is how \"database is locked\" arrives on a machine doing almost nothing, but the file is opened in WAL mode and WAL exists so that readers do not block. Eight is the measured knee: an authenticated list over a seeded 1,000-row table went from 184,554 ns/op at one connection to 75,956 ns/op at eight, and sixteen was no better. Set it to 1 or 0 to serve reads on the write connection as older projects did. Ignored for Postgres, for MySQL and for an in-memory database, where a second connection would be a second, empty database.",
  },
  {
    key: "SENTINEL_DB_MAX_OPEN_CONNS",
    section: "Connection pools",
    value: "5",
    commented: true,
    doc: "The same limit for Sentinel's own pool, which is separate from the app's and counts against the same max_connections.",
  },
  {
    key: "SENTINEL_DB_MAX_IDLE_CONNS",
    section: "Connection pools",
    value: "5",
    commented: true,
    doc: "How many of Sentinel's connections stay open between queries.",
  },
  {
    key: "JWT_SECRET",
    section: "Tokens and keys",
    value: "generated per project",
    doc: "Signs the tokens. Generated at scaffold time; rotate with openssl rand -hex 32, which signs everybody out.",
  },
  {
    key: "FIELD_ENCRYPTION_KEY",
    section: "Tokens and keys",
    value: "generated per project",
    doc: "Encrypts two-factor secrets and every crypto.EncryptedString column, AES-256-GCM with 32 bytes in base64. Back it up with the database but not in the same place: losing it locks every two-factor user out and leaves encrypted columns unreadable, and changing it does the same. Generate one per environment with openssl rand -base64 32.",
  },
  {
    key: "AUDIT_CHAIN_KEY",
    section: "Tokens and keys",
    value: "",
    commented: true,
    doc: "Keys the activity log's hash chain with HMAC-SHA256. Unset it derives from JWT_SECRET, which is why it is commented out: a project gets a keyed chain without setting anything. Set it when the chain should outlive a JWT_SECRET rotation, or when the two should be held by different people. Unkeyed, the chain is a plain SHA-256 over values anybody can read: somebody with database write access edits a row, re-links what follows it, and verification passes.",
  },
  {
    key: "JWT_ACCESS_EXPIRY",
    section: "Tokens and keys",
    value: "15m",
    doc: "How long an access token is good for. Short on purpose: the refresh token is what keeps somebody signed in, and it can be revoked.",
  },
  {
    key: "JWT_REFRESH_EXPIRY",
    section: "Tokens and keys",
    value: "168h",
    doc: "How long a refresh token lasts, which is how long somebody stays signed in without typing a password. Every refresh rotates it, and a reused one revokes the whole session.",
  },
  {
    key: "JWT_ISSUER",
    section: "Tokens and keys",
    value: "",
    doc: "Who minted a token and who it is for. Written into every token and checked on every token that carries them, so a token from staging is refused by production even if they share a secret. Safe to turn on at any time: tokens already issued carry neither and keep working until they expire.",
  },
  {
    key: "JWT_AUDIENCE",
    section: "Tokens and keys",
    value: "",
    doc: "Who the token is for, checked on every token that carries it. Set it with JWT_ISSUER.",
  },
  {
    key: "JWT_PRIVATE_KEY",
    section: "Tokens and keys",
    value: "",
    doc: "Asymmetric signing, for when another service has to verify these tokens. With a shared secret, every service that can verify can also mint, so one compromised service can forge an administrator token for all of them. Set a private key and the API signs RS256 and publishes only the public half at /.well-known/jwks.json, which verifies and cannot sign. Generate one with openssl genrsa -out jwt-private.pem 2048, then point at the file or paste the PEM inline.",
  },
  {
    key: "JWT_PREVIOUS_PUBLIC_KEY",
    section: "Tokens and keys",
    value: "",
    doc: "During a rotation, the public half of the key you are retiring, so the tokens it signed stay verifiable until they expire instead of everybody being signed out at the moment of the switch. Remove it once one refresh lifetime has passed. Get it with openssl rsa -in jwt-private-old.pem -pubout.",
  },
  {
    key: "GOOGLE_CLIENT_ID",
    section: "OAuth and social login",
    value: "",
    doc: "The Google OAuth client id, from the Google Cloud console under APIs and services, Credentials.",
  },
  {
    key: "GOOGLE_CLIENT_SECRET",
    section: "OAuth and social login",
    value: "",
    doc: "The secret half of the Google OAuth pair, from the Google Cloud console.",
  },
  {
    key: "GITHUB_CLIENT_ID",
    section: "OAuth and social login",
    value: "",
    doc: "The GitHub OAuth app's client id, from Settings, Developer settings, OAuth Apps.",
  },
  {
    key: "GITHUB_CLIENT_SECRET",
    section: "OAuth and social login",
    value: "",
    doc: "The secret half of the GitHub pair.",
  },
  {
    key: "SOCIAL_AUTH_ENABLED",
    section: "OAuth and social login",
    value: "false",
    doc: "Whether the Google and GitHub buttons render. The OAuth routes stay registered either way. Off by default because no provider is configured yet, and a button with no provider fails with \"no provider for google exists\".",
  },
  {
    key: "OAUTH_FRONTEND_URL",
    section: "OAuth and social login",
    value: "http://localhost:3001",
    doc: "The origin for the links the API mails out: verify your email, reset your password, finish signing in with a provider. The default is the admin's port, because in development that is the app you are signed into. In a split-domain deployment that default is wrong and nothing will say so: the mail sends successfully and the customer lands on the operator's console.",
  },
  {
    key: "GRIT_WEB_URL",
    section: "OAuth and social login",
    value: "https://app.example.com",
    commented: true,
    doc: "Where an invitation link points, when the multitenant plugin is installed. Falls back to the web app's development origin, which has the same failure as OAUTH_FRONTEND_URL and for the same reason: an invited colleague is not an operator and should not be sent to the admin.",
  },
  {
    key: "CSRF_COOKIE_DOMAIN",
    section: "OAuth and social login",
    value: "",
    doc: "The Domain the CSRF cookie is set with. Unset means host-only, which is right in development. Set it when the API and the frontend are on sibling subdomains: api.example.com and app.example.com means .example.com. The double-submit pattern needs the frontend's JavaScript to read grit_csrf and echo it in X-CSRF-Token, and host-only it cannot read a cookie the API set on its own hostname: every cookie-authenticated write answers 403 with nothing saying why. Only as broad as it needs to be, because any subdomain of what you put here can read the token.",
  },
  {
    key: "OAUTH_NATIVE_REDIRECTS",
    section: "OAuth and social login",
    value: "<project>://callback",
    doc: "Deep links the OAuth callback may send a sign-in code to, comma separated, for the mobile app. A browser gets HttpOnly cookies and a redirect; a native client cannot use those, so the callback redirects to the app with a one-time code it swaps for tokens. An allowlist and not a pattern, deliberately: a callback that redirects wherever redirect_uri says, carrying a sign-in code, is an account takeover. Empty means no native sign-in.",
  },
  {
    key: "LOGIN_MAX_ATTEMPTS",
    section: "Sign-in protection",
    value: "10",
    doc: "Wrong passwords before an account locks. 0 disables the lockout. Only wrong passwords on real accounts count: an unknown email never locks anything, or anyone could lock an address they guess.",
  },
  {
    key: "LOGIN_LOCKOUT_MINUTES",
    section: "Sign-in protection",
    value: "15",
    doc: "How long an account stays locked after LOGIN_MAX_ATTEMPTS wrong passwords.",
  },
  {
    key: "PASSWORD_BREACH_CHECK",
    section: "Sign-in protection",
    value: "false",
    doc: "Check a chosen password against the public breach corpus, on registering, changing and resetting. Off by default because it calls a third party. k-anonymity: the password is hashed here and only the first five characters of the hash are sent, so the service never learns which password was asked about. It fails open, so an outage there cannot stop people signing up.",
  },
  {
    key: "SENTINEL_TURNSTILE_SECRET",
    section: "Sign-in protection",
    value: "",
    doc: "The sign-in shield's challenge tier, between \"let it through\" and \"bar this address\". Set one of these and it starts working; leave them empty and the tier stays dormant.",
  },
  {
    key: "SENTINEL_HCAPTCHA_SECRET",
    section: "Sign-in protection",
    value: "",
    doc: "An hCaptcha secret, as an alternative to Turnstile for the sign-in challenge.",
  },
  {
    key: "SENTINEL_RECAPTCHA_SECRET",
    section: "Sign-in protection",
    value: "",
    doc: "A reCAPTCHA secret, as another alternative. Set one of the three, not all.",
  },
  {
    key: "SENTINEL_LOCKOUT_EXEMPT_IPS",
    section: "Sign-in protection",
    value: "",
    doc: "Egress addresses or CIDRs a sign-in lockout never bars: your office, your VPN, a customer's corporate NAT. Behind one of those an address is hundreds of people, and barring it bars all of them. They are still counted, still throttled, and still subject to the (address, account) lockout, so this loosens the blunt control and not the precise one.",
  },
  {
    key: "SENTINEL_AUTOBLOCK_EXEMPT_IPS",
    section: "Sign-in protection",
    value: "",
    doc: "Addresses or CIDRs auto-block never bars. Ten high-severity threats from one address inside ten minutes bars it for a day, which is a scanner and not a customer, but put your own monitoring and any partner that probes you here. Left empty this follows SENTINEL_LOCKOUT_EXEMPT_IPS, because both answer the same question.",
  },
  {
    key: "SECURITY_AUTO_BAN",
    section: "Sign-in protection",
    value: "true",
    doc: "The scheduled ban sweep, on outside development. Sentinel's own auto-block catches a burst; this catches the scanner patient enough to stay under it, counting each address's high-severity threats over a window. Loopback and private addresses are never banned, whatever they do, because behind a proxy you have not told Sentinel to trust they are where all your users appear to come from.",
  },
  {
    key: "SECURITY_AUTO_BAN_MIN_THREATS",
    section: "Sign-in protection",
    value: "3",
    doc: "How many high-severity threats an address may raise inside the window before the sweep bans it. A threshold to exceed: at 3, the ban lands on the fourth.",
  },
  {
    key: "SECURITY_AUTO_BAN_WINDOW_HOURS",
    section: "Sign-in protection",
    value: "24",
    doc: "How far back the sweep counts an address's threats.",
  },
  {
    key: "AUTO_BAN_INTERVAL_HOURS",
    section: "Sign-in protection",
    value: "6",
    doc: "How often the sweep runs.",
  },
  {
    key: "SECURITY_AUTO_BAN_PERMANENT",
    section: "Sign-in protection",
    value: "true",
    doc: "A ban with no end, until somebody lifts it from the Security page. Set false and a ban lasts a week instead.",
  },
  {
    key: "REQUIRE_EMAIL_VERIFICATION",
    section: "Sign-in protection",
    value: "false",
    doc: "Require a confirmed email address before a password sign-in is accepted. Leave it false on an existing project: every current user has a NULL email_verified_at and would be locked out the moment you switch it on.",
  },
  {
    key: "REDIS_URL",
    section: "Redis",
    value: "redis://localhost:6380",
    commented: true,
    doc: "An external Redis, or empty to run without one at all: cache, background jobs and cron then stay off instead of retrying a dial in a loop. Unset, the API connects to localhost on REDIS_PORT.",
  },
  {
    key: "REDIS_HOST",
    section: "Redis",
    value: "localhost",
    absent: true,
    doc: "Where Redis is, when REDIS_URL is unset. The URL is built from this and REDIS_PORT.",
  },
  {
    key: "API_URL",
    section: "Frontend origins",
    value: "http://localhost:8080",
    doc: "Where the browser reaches the API. Baked into the Next.js bundles at build time, so a change needs a rebuild.",
  },
  {
    key: "NEXT_PUBLIC_ADMIN_URL",
    section: "Frontend origins",
    value: "http://localhost:3001",
    doc: "Where the admin panel answers. It is a URL only when the panel is its own application: in a double it is a route inside the web app, which already knows the path, and in a single there is no Next.js app to read it. Set it when you move the panel to an origin of its own.",
  },
  {
    key: "STORAGE_DRIVER",
    section: "Storage: local, minio, s3, r2, b2",
    value: "minio",
    doc: "Which storage provider is live: local, minio, s3, r2 or b2. Only that driver's settings are read.",
  },
  {
    key: "ALLOW_LOCAL_STORAGE_IN_PRODUCTION",
    section: "Storage: local, minio, s3, r2, b2",
    value: "true",
    commented: true,
    doc: "Lets STORAGE_DRIVER=local run in production, for one server with the directory on a volume that is backed up. Without it, production refuses to start on the local driver.",
  },
  {
    key: "STORAGE_LOCAL_ROOT",
    section: "Storage: local, minio, s3, r2, b2",
    value: "storage/app",
    commented: true,
    doc: "Where the local driver keeps files, relative to apps/api.",
  },
  {
    key: "STORAGE_URL_SECRET",
    section: "Storage: local, minio, s3, r2, b2",
    value: "",
    commented: true,
    doc: "Signs the local driver's temporary URLs. Unset, JWT_SECRET is used.",
  },
  {
    key: "STORAGE_PUBLIC_PREFIXES",
    section: "Storage: local, minio, s3, r2, b2",
    value: "uploads/,thumbnails/",
    commented: true,
    doc: "Key prefixes anyone may read without a signed link, comma separated. Every other key, backups included, is private: S3 and MinIO enforce it with the bucket policy, the local driver with its file route. R2 and B2 have no bucket policies, so there a bucket is public or not whatever the key: keep private files in a private bucket and serve them with a temporary URL.",
  },
  {
    key: "STORAGE_DISKS",
    section: "Storage: local, minio, s3, r2, b2",
    value: "backups",
    commented: true,
    doc: "Named disks, such as a private bucket for backups, which use a disk named backups when there is one. Each takes STORAGE_DISK_<NAME>_* settings, and anything unset comes from that driver's own settings.",
  },
  {
    key: "STORAGE_DISK_BACKUPS_BUCKET",
    section: "Storage: local, minio, s3, r2, b2",
    value: "",
    commented: true,
    doc: "The bucket for the disk named backups. Every named disk takes the same set: DRIVER, BUCKET, ENDPOINT, ACCESS_KEY, SECRET_KEY, REGION, PUBLIC_URL and ROOT, and anything unset falls back to that driver's own settings.",
  },
  {
    key: "UPLOADS_CONFIDENTIAL",
    section: "Storage: local, minio, s3, r2, b2",
    value: "true",
    commented: true,
    doc: "Uploaded files are customer content: with this on, an administrator reads none of them, the owner reads their own, and a holder of uploads.confidential reads all of them with every read recorded in the activity log. It also removes uploads/ from the public prefixes, because hiding the rows while the files stayed readable by URL would be no protection at all.",
  },
  {
    key: "STORAGE_PUBLIC_URL",
    section: "Storage: local, minio, s3, r2, b2",
    value: "",
    doc: "The browser-facing origin for whichever driver is live. A per-driver setting (S3_PUBLIC_URL, R2_PUBLIC_URL, B2_PUBLIC_URL, MINIO_PUBLIC_URL) wins over this one. Leave it empty for MinIO in development, which serves objects from the same host it takes API calls on.",
  },
  {
    key: "NEXT_PUBLIC_STORAGE_UPLOAD_URL",
    section: "Storage: local, minio, s3, r2, b2",
    value: "https://<account>.r2.cloudflarestorage.com",
    commented: true,
    doc: "The host presigned PUTs go to, when it is not the host files are served from. It is added to the frontend's connect-src and nothing else. A managed bucket usually does this, serving reads from its own CDN and signing writes for the underlying S3 endpoint, and the symptom is an upload the API signs happily and the browser refuses with a console violation and no HTTP status.",
  },
  {
    key: "CLAMAV_ADDR",
    section: "Storage: local, minio, s3, r2, b2",
    value: "",
    absent: true,
    doc: "A ClamAV daemon, as host:port, to scan every upload before it is stored. Empty means the built-in check only: the magic bytes, the declared type and the extension have to agree.",
  },
  {
    key: "CLAMAV_FAIL_OPEN",
    section: "Storage: local, minio, s3, r2, b2",
    value: "false",
    absent: true,
    doc: "What happens when ClamAV cannot be reached. False refuses the upload, which is the safe reading of \"I do not know what this file is\".",
  },
  {
    key: "UPLOAD_ALLOWED_MIME",
    section: "Storage: local, minio, s3, r2, b2",
    value: "",
    absent: true,
    doc: "The only content types to accept, comma separated. Empty accepts whatever the per-field rules allow.",
  },
  {
    key: "UPLOAD_BLOCK_SUSPICIOUS",
    section: "Storage: local, minio, s3, r2, b2",
    value: "false",
    absent: true,
    doc: "Refuse an upload whose bytes disagree with its name, rather than storing it under the quarantine prefix. On, a disguised file never reaches the bucket.",
  },
  {
    key: "UPLOAD_QUARANTINE_PREFIX",
    section: "Storage: local, minio, s3, r2, b2",
    value: "quarantine/",
    absent: true,
    doc: "Where a suspicious upload goes instead of its normal key. Nothing serves from this prefix, so the file is kept for a look rather than thrown away.",
  },
  {
    key: "MINIO_ENDPOINT",
    section: "MinIO: read when STORAGE_DRIVER=minio",
    value: "http://localhost:9002",
    commented: true,
    doc: "Unset, built from MINIO_PORT above. Set it only for a MinIO somewhere else.",
  },
  {
    key: "MINIO_ACCESS_KEY",
    section: "MinIO: read when STORAGE_DRIVER=minio",
    value: "generated per project",
    doc: "Generated per scaffold. docker-compose.yml gives MinIO the same pair, so the bucket and the API agree with no editing.",
  },
  {
    key: "MINIO_SECRET_KEY",
    section: "MinIO: read when STORAGE_DRIVER=minio",
    value: "generated per project",
    doc: "The secret half of the MinIO pair, generated per scaffold.",
  },
  {
    key: "MINIO_BUCKET",
    section: "MinIO: read when STORAGE_DRIVER=minio",
    value: "<project>-uploads",
    doc: "The bucket uploads go into, created on first use.",
  },
  {
    key: "MINIO_REGION",
    section: "MinIO: read when STORAGE_DRIVER=minio",
    value: "us-east-1",
    doc: "A region name MinIO does not use but the S3 protocol requires.",
  },
  {
    key: "MINIO_USE_SSL",
    section: "MinIO: read when STORAGE_DRIVER=minio",
    value: "false",
    doc: "Whether to talk to MinIO over HTTPS. False for the local container, true for a MinIO behind a certificate.",
  },
  {
    key: "MINIO_HOST",
    section: "MinIO: read when STORAGE_DRIVER=minio",
    value: "localhost",
    absent: true,
    doc: "Where MinIO is, when MINIO_ENDPOINT is unset. The endpoint is built from this and MINIO_PORT.",
  },
  {
    key: "MINIO_PUBLIC_URL",
    section: "MinIO: read when STORAGE_DRIVER=minio",
    value: "",
    absent: true,
    doc: "The browser-facing origin for MinIO, when it is not the host the API signs against. Falls back to STORAGE_PUBLIC_URL.",
  },
  {
    key: "S3_ENDPOINT",
    section: "AWS S3: read when STORAGE_DRIVER=s3",
    value: "",
    doc: "Leave it empty for the AWS regional default. It falls back to AWS_ENDPOINT_URL, which is what the AWS SDKs read and what a managed bucket injects, so attaching one needs nothing set here.",
  },
  {
    key: "S3_ACCESS_KEY",
    section: "AWS S3: read when STORAGE_DRIVER=s3",
    value: "",
    doc: "An AWS access key. It falls back to AWS_ACCESS_KEY_ID, and S3_SECRET_KEY to AWS_SECRET_ACCESS_KEY, so an IAM role attached to your EC2, ECS or Lambda needs nothing set here.",
  },
  {
    key: "S3_SECRET_KEY",
    section: "AWS S3: read when STORAGE_DRIVER=s3",
    value: "",
    doc: "The secret half. Falls back to AWS_SECRET_ACCESS_KEY.",
  },
  {
    key: "S3_BUCKET",
    section: "AWS S3: read when STORAGE_DRIVER=s3",
    value: "",
    doc: "The bucket uploads go into. Falls back to AWS_BUCKET.",
  },
  {
    key: "S3_REGION",
    section: "AWS S3: read when STORAGE_DRIVER=s3",
    value: "us-east-1",
    doc: "The bucket's region. Falls back to AWS_REGION.",
  },
  {
    key: "S3_PUBLIC_URL",
    section: "AWS S3: read when STORAGE_DRIVER=s3",
    value: "",
    doc: "Optional: a CloudFront or CDN domain, or the bucket's own https://<bucket>.s3.<region>.amazonaws.com if it is public.",
  },
  {
    key: "AWS_BUCKET",
    section: "AWS S3: read when STORAGE_DRIVER=s3",
    value: "",
    absent: true,
    doc: "What S3_BUCKET falls back to. It is what the AWS SDKs read and what a managed bucket injects, so attaching one needs nothing set here.",
  },
  {
    key: "AWS_ENDPOINT_URL",
    section: "AWS S3: read when STORAGE_DRIVER=s3",
    value: "",
    absent: true,
    doc: "What S3_ENDPOINT falls back to, for the same reason as AWS_BUCKET.",
  },
  {
    key: "AWS_REGION",
    section: "AWS S3: read when STORAGE_DRIVER=s3",
    value: "",
    absent: true,
    doc: "What S3_REGION falls back to.",
  },
  {
    key: "R2_ENDPOINT",
    section: "Cloudflare R2: read when STORAGE_DRIVER=r2",
    value: "",
    doc: "The R2 S3 API host, which is the account endpoint and not the bucket. It answers only signed requests, which is why images need R2_PUBLIC_URL as well.",
  },
  {
    key: "R2_ACCESS_KEY",
    section: "Cloudflare R2: read when STORAGE_DRIVER=r2",
    value: "",
    doc: "An R2 access key, from the Cloudflare dashboard under R2, Manage API tokens.",
  },
  {
    key: "R2_SECRET_KEY",
    section: "Cloudflare R2: read when STORAGE_DRIVER=r2",
    value: "",
    doc: "The secret half of the R2 pair.",
  },
  {
    key: "R2_BUCKET",
    section: "Cloudflare R2: read when STORAGE_DRIVER=r2",
    value: "",
    doc: "The R2 bucket uploads go into.",
  },
  {
    key: "R2_REGION",
    section: "Cloudflare R2: read when STORAGE_DRIVER=r2",
    value: "auto",
    doc: "Always auto for R2.",
  },
  {
    key: "R2_PUBLIC_URL",
    section: "Cloudflare R2: read when STORAGE_DRIVER=r2",
    value: "",
    doc: "Required for images to display, because the endpoint above answers only signed requests: an image tag pointed at it gets a 401, so uploads succeed and nothing renders. Get a public origin by enabling r2.dev on the bucket (Settings, Public Development URL) or binding a custom domain, then paste it here without the bucket name on the end.",
  },
  {
    key: "B2_ENDPOINT",
    section: "Backblaze B2: read when STORAGE_DRIVER=b2",
    value: "",
    doc: "The Backblaze S3-compatible endpoint for your bucket's region.",
  },
  {
    key: "B2_ACCESS_KEY",
    section: "Backblaze B2: read when STORAGE_DRIVER=b2",
    value: "",
    doc: "A B2 application key id.",
  },
  {
    key: "B2_SECRET_KEY",
    section: "Backblaze B2: read when STORAGE_DRIVER=b2",
    value: "",
    doc: "The application key itself.",
  },
  {
    key: "B2_BUCKET",
    section: "Backblaze B2: read when STORAGE_DRIVER=b2",
    value: "",
    doc: "The B2 bucket uploads go into.",
  },
  {
    key: "B2_REGION",
    section: "Backblaze B2: read when STORAGE_DRIVER=b2",
    value: "us-west-004",
    doc: "The region in the endpoint, such as us-west-004.",
  },
  {
    key: "B2_PUBLIC_URL",
    section: "Backblaze B2: read when STORAGE_DRIVER=b2",
    value: "",
    absent: true,
    doc: "The browser-facing origin for the B2 bucket. Falls back to STORAGE_PUBLIC_URL.",
  },
  {
    key: "MAIL_MAILER",
    section: "Email",
    value: "",
    commented: true,
    doc: "How mail is sent: smtp, resend, mailgun, postmark, sendgrid, ses, log or failover. Left empty, a real RESEND_API_KEY means Resend, and development sends to Mailhog and saves to storage/mail when Mailhog is not running.",
  },
  {
    key: "MAIL_ALLOW_LOG_IN_PRODUCTION",
    section: "Email",
    value: "true",
    commented: true,
    doc: "Lets MAIL_MAILER=log run in production, where mail is written to the log instead of sent. Refused without it, because a deployment that quietly stops sending mail looks like one that is working.",
  },
  {
    key: "RESEND_API_KEY",
    section: "Email",
    value: "re_your_api_key",
    doc: "A Resend API key. A real one is also what makes Resend the mailer when MAIL_MAILER is unset.",
  },
  {
    key: "MAIL_FROM",
    section: "Email",
    value: "noreply@<project>.dev",
    doc: "The address generated mail is sent from. It has to be on a domain the provider has verified, or everything is rejected.",
  },
  {
    key: "MAIL_FROM_NAME",
    section: "Email",
    value: "",
    doc: "The name beside that address in an inbox. Empty uses the project name.",
  },
  {
    key: "MAIL_FAILOVER",
    section: "Email",
    value: "smtp,log",
    commented: true,
    doc: "An ordered list of mailers to try when MAIL_MAILER=failover, such as smtp,log. The first that accepts the message wins.",
  },
  {
    key: "MAIL_LOG_PATH",
    section: "Email",
    value: "storage/mail",
    absent: true,
    doc: "Where MAIL_MAILER=log writes messages instead of sending them. Also where development mail lands when Mailhog is not running, so you can read what the app sent with nothing installed.",
  },
  {
    key: "SMTP_HOST",
    section: "SMTP: read when MAIL_MAILER=smtp",
    value: "localhost",
    commented: true,
    doc: "The SMTP server. Unset, this is Mailhog on localhost.",
  },
  {
    key: "SMTP_PORT",
    section: "SMTP: read when MAIL_MAILER=smtp",
    value: "1025",
    commented: true,
    doc: "The SMTP port. Unset it is Mailhog's.",
  },
  {
    key: "SMTP_USERNAME",
    section: "SMTP: read when MAIL_MAILER=smtp",
    value: "",
    doc: "The SMTP account.",
  },
  {
    key: "SMTP_PASSWORD",
    section: "SMTP: read when MAIL_MAILER=smtp",
    value: "",
    doc: "Its password.",
  },
  {
    key: "SMTP_ENCRYPTION",
    section: "SMTP: read when MAIL_MAILER=smtp",
    value: "",
    doc: "tls, starttls or none. Empty means tls on port 465, none on localhost and starttls everywhere else.",
  },
  {
    key: "MAILGUN_DOMAIN",
    section: "Mailgun: read when MAIL_MAILER=mailgun",
    value: "",
    doc: "The sending domain you verified with Mailgun.",
  },
  {
    key: "MAILGUN_SECRET",
    section: "Mailgun: read when MAIL_MAILER=mailgun",
    value: "",
    doc: "The Mailgun sending key.",
  },
  {
    key: "MAILGUN_ENDPOINT",
    section: "Mailgun: read when MAIL_MAILER=mailgun",
    value: "api.mailgun.net",
    doc: "api.mailgun.net, or api.eu.mailgun.net for a domain in the EU.",
  },
  {
    key: "POSTMARK_TOKEN",
    section: "Postmark: read when MAIL_MAILER=postmark",
    value: "",
    doc: "The Postmark server token.",
  },
  {
    key: "POSTMARK_MESSAGE_STREAM",
    section: "Postmark: read when MAIL_MAILER=postmark",
    value: "outbound",
    doc: "Which Postmark stream to send on. outbound is the transactional one.",
  },
  {
    key: "SENDGRID_API_KEY",
    section: "SendGrid: read when MAIL_MAILER=sendgrid",
    value: "",
    doc: "A SendGrid API key with Mail Send permission.",
  },
  {
    key: "AWS_SES_REGION",
    section: "Amazon SES: read when MAIL_MAILER=ses",
    value: "us-east-1",
    doc: "The SES region, which has to be one where your sending identity is verified.",
  },
  {
    key: "AWS_ACCESS_KEY_ID",
    section: "Amazon SES: read when MAIL_MAILER=ses",
    value: "",
    commented: true,
    doc: "The standard AWS key, read by SES and used as the fallback for S3_ACCESS_KEY. Leave both empty on an instance with an IAM role.",
  },
  {
    key: "AWS_SECRET_ACCESS_KEY",
    section: "Amazon SES: read when MAIL_MAILER=ses",
    value: "",
    commented: true,
    doc: "The secret half of the standard AWS pair.",
  },
  {
    key: "SUPPORT_EMAIL",
    section: "Amazon SES: read when MAIL_MAILER=ses",
    value: "",
    doc: "Where a ticket opened in /system/support is emailed, when a mailer is configured. Leave it empty in development to skip sending.",
  },
  {
    key: "AWS_SESSION_TOKEN",
    section: "Amazon SES: read when MAIL_MAILER=ses",
    value: "",
    absent: true,
    doc: "The third part of a temporary AWS credential, which is what an assumed role gives you. Leave it empty for a long-lived key pair.",
  },
  {
    key: "CORS_ORIGINS",
    section: "CORS",
    value: "http://localhost:3000,http://localhost:3001",
    doc: "Browser origins allowed to call the API, comma separated.",
  },
  {
    key: "GORM_STUDIO_ENABLED",
    section: "GORM Studio",
    value: "true",
    doc: "Whether Studio is mounted at /studio. In production it stays off whatever this says: see GORM_STUDIO_IN_PRODUCTION.",
  },
  {
    key: "GORM_STUDIO_USERNAME",
    section: "GORM Studio",
    value: "admin",
    doc: "The username for Studio's own sign-in, which is separate from your app's.",
  },
  {
    key: "GORM_STUDIO_PASSWORD",
    section: "GORM Studio",
    value: "generated per project",
    doc: "Generated per scaffold, because Studio reads and edits every table.",
  },
  {
    key: "GORM_STUDIO_READ_ONLY",
    section: "GORM Studio",
    value: "false",
    doc: "Lets Studio browse but not change anything. Worth turning on anywhere real data lives.",
  },
  {
    key: "GORM_STUDIO_DISABLE_SQL",
    section: "GORM Studio",
    value: "false",
    doc: "Removes Studio's SQL editor, leaving the table browser.",
  },
  {
    key: "GORM_STUDIO_IN_PRODUCTION",
    section: "GORM Studio",
    value: "false",
    doc: "Turns Studio on in production, read-only and with no SQL editor. It is off there whatever GORM_STUDIO_ENABLED says, because this file gets copied to servers whole.",
  },
  {
    key: "MODULE_AI",
    section: "Optional modules",
    value: "true",
    doc: "The AI endpoints, the gateway client and the admin page for them.",
  },
  {
    key: "MODULE_JOBS",
    section: "Optional modules",
    value: "true",
    doc: "Background jobs: the queue, the workers and the admin page for them.",
  },
  {
    key: "MODULE_CRON",
    section: "Optional modules",
    value: "true",
    doc: "Scheduled jobs and the schedule page.",
  },
  {
    key: "MODULE_BACKUP",
    section: "Optional modules",
    value: "true",
    doc: "Database backups, the schedule for them and the restore command.",
  },
  {
    key: "MODULE_WEBHOOKS",
    section: "Optional modules",
    value: "true",
    doc: "Outbound webhooks, their delivery log and the retry schedule.",
  },
  {
    key: "MODULE_REALTIME",
    section: "Optional modules",
    value: "true",
    doc: "The websocket hub, channels and presence.",
  },
  {
    key: "MODULE_FILES",
    section: "Optional modules",
    value: "true",
    doc: "Uploads, image processing and the files page.",
  },
  {
    key: "MODULE_MAIL",
    section: "Optional modules",
    value: "true",
    doc: "Mail sending, the templates and the preview page.",
  },
  {
    key: "MODULE_AUDIT",
    section: "Optional modules",
    value: "true",
    doc: "The activity log and its hash chain.",
  },
  {
    key: "MODULE_FLAGS",
    section: "Optional modules",
    value: "true",
    doc: "Feature flags and the page for toggling them.",
  },
  {
    key: "MODULE_TWOFACTOR",
    section: "Optional modules",
    value: "true",
    doc: "Two-factor sign-in, recovery codes and the enrolment screens.",
  },
  {
    key: "MODULE_SSO",
    section: "Optional modules",
    value: "false",
    doc: "Enterprise SSO, OIDC and SAML: the one module that defaults to false. It mounts four public endpoints, one of which parses a signed assertion, so most projects leave it off until they need an IdP.",
  },
  {
    key: "AUDIT_RETENTION_DAYS",
    section: "Optional modules",
    value: "",
    absent: true,
    doc: "How long activity log entries are kept before the nightly job deletes them. Empty keeps them forever, which is the right default for a log whose point is that it is complete.",
  },
  {
    key: "GRIT_USER_CACHE",
    section: "Optional modules",
    value: "on",
    absent: true,
    doc: "Caches the signed-in user's row for a few seconds, so a burst of requests from one person is one read. Set it to off to read the row on every request, which is what you want when another system is editing users behind the app.",
  },
  {
    key: "AI_PROVIDER",
    section: "AI",
    value: "vercel",
    doc: "Which gateway to call: vercel, openrouter or cloudflare. All three speak the OpenAI chat-completions dialect, so the same code and the same tool calling work on each; what differs is the address, what the key is, and how model ids are spelled.",
  },
  {
    key: "AI_GATEWAY_API_KEY",
    section: "AI",
    value: "",
    doc: "The key for whichever provider is set. Vercel: an AI Gateway key. OpenRouter: an OpenRouter key. Cloudflare: a Cloudflare API token with AI Gateway read and edit, not a provider key.",
  },
  {
    key: "AI_GATEWAY_MODEL",
    section: "AI",
    value: "anthropic/claude-sonnet-5.5",
    doc: "Which model to call, in provider/model form. The default needs paid credits, and a free-tier key is refused with AI_FORBIDDEN rather than a billing error.",
  },
  {
    key: "AI_GATEWAY_URL",
    section: "AI",
    value: "",
    doc: "Overrides the provider's own address. Leave it empty unless you are pointing at a self-hosted or proxied endpoint: a URL set here wins over AI_PROVIDER, which is how a project that switched to OpenRouter keeps sending its OpenRouter key to Vercel.",
  },
  {
    key: "AI_CLOUDFLARE_ACCOUNT_ID",
    section: "AI",
    value: "",
    doc: "Cloudflare only, and required there: the account id is part of the address rather than a header. Find it with wrangler whoami or in the dashboard. Without it the API logs that AI is off rather than calling a URL with a hole in it.",
  },
  {
    key: "AI_CLOUDFLARE_GATEWAY_ID",
    section: "AI",
    value: "",
    doc: "Cloudflare only: sent as cf-aig-gateway-id. Workers AI models require it; third-party models fall back to the account's default gateway when it is empty.",
  },
  {
    key: "MAIL_RPS",
    section: "Outbound pacing",
    value: "",
    commented: true,
    doc: "Mail sends a second. The queue worker waits rather than refusing, so a send is delayed and never dropped. Unset means unpaced.",
  },
  {
    key: "MAIL_BURST",
    section: "Outbound pacing",
    value: "",
    commented: true,
    doc: "How many mail sends may go at once before pacing starts. Defaults to one second's worth, which is the shape a provider's own limit usually has.",
  },
  {
    key: "AI_GATEWAY_RPS",
    section: "Outbound pacing",
    value: "",
    commented: true,
    doc: "Gateway calls a second. A completion waits up to two seconds and anything longer is answered as a 429 with a Retry-After computed from the bucket, because there is a person at the other end of it. The message names this variable rather than blaming the gateway, which never saw the request.",
  },
  {
    key: "AI_GATEWAY_BURST",
    section: "Outbound pacing",
    value: "",
    commented: true,
    doc: "How many gateway calls may go at once before pacing starts. Defaults to one second's worth.",
  },
  {
    key: "TOTP_ISSUER",
    section: "Two-factor authentication",
    value: "<project>",
    doc: "The name shown beside the account in an authenticator app, so somebody with codes for six systems can tell which is yours.",
  },
  {
    key: "OTEL_EXPORTER_OTLP_ENDPOINT",
    section: "OpenTelemetry tracing",
    value: "",
    commented: true,
    doc: "Where to send traces, such as http://localhost:4318. Nothing is traced until this is set.",
  },
  {
    key: "OTEL_SERVICE_NAME",
    section: "OpenTelemetry tracing",
    value: "",
    commented: true,
    doc: "The name this service appears under in the trace viewer. Defaults to APP_NAME.",
  },
  {
    key: "OTEL_TRACES_SAMPLER_ARG",
    section: "OpenTelemetry tracing",
    value: "",
    commented: true,
    doc: "What fraction of requests to trace, 0.0 to 1.0. 1.0 in development, 0.1 otherwise.",
  },
  {
    key: "PULSE_ENABLED",
    section: "Pulse",
    value: "true",
    doc: "Whether Pulse is mounted at /pulse. It is the performance dashboard: requests, queries, jobs and the slowest of each.",
  },
  {
    key: "PULSE_USERNAME",
    section: "Pulse",
    value: "admin",
    doc: "The username for Pulse's own sign-in.",
  },
  {
    key: "PULSE_PASSWORD",
    section: "Pulse",
    value: "generated per project",
    doc: "Generated per scaffold. Pulse refuses to mount in production with its default password, so a generated value is what lets production start.",
  },
  {
    key: "PULSE_PROFILING",
    section: "Pulse",
    value: "false",
    doc: "Pulse's runtime profiles: heap, allocations, mutex, block and CPU, served as standard pprof so \"go tool pprof http://host/pulse/api/profile/heap\" works. Two switches on purpose, this one and PULSE_PROFILE_ENABLED in the server's own environment, because a profile leaks the shape of your code and one forgotten setting should not be enough to expose it.",
  },
  {
    key: "PULSE_MUTEX_PROFILE_FRACTION",
    section: "Pulse",
    value: "0",
    doc: "Samples what is contended, which nothing else here can answer. It costs the runtime a little while on, so it stays 0 until you are looking; 100 is a common starting point.",
  },
  {
    key: "PULSE_BLOCK_PROFILE_RATE",
    section: "Pulse",
    value: "0",
    doc: "Samples goroutines blocked on a channel or a lock. Costs a little while on, so it stays 0 until you are looking; 10000 is a common starting point.",
  },
  {
    key: "PULSE_EXPLAIN_SLOW_QUERIES",
    section: "Pulse",
    value: "false",
    doc: "Ask the database for the plan behind a slow SELECT and show it on Pulse's Database page. Off by default because it issues extra read-only queries. EXPLAIN only, never EXPLAIN ANALYZE, so the slow query is never run a second time.",
  },
  {
    key: "PULSE_STORAGE",
    section: "Pulse",
    value: "memory",
    absent: true,
    doc: "Where Pulse keeps what it records: memory loses it on restart, sqlite keeps it. Worth sqlite on a deployment, where the interesting request happened an hour ago.",
  },
  {
    key: "PULSE_STORAGE_DSN",
    section: "Pulse",
    value: "pulse.db",
    absent: true,
    doc: "The SQLite file for PULSE_STORAGE=sqlite, relative to apps/api.",
  },
  {
    key: "MCP_ENABLED",
    section: "The running app as an MCP server",
    value: "false",
    doc: "Whether the API serves an MCP endpoint at POST /api/v1/mcp, so an agent such as Claude Code or Cursor can read this system's own data. Off by default: exposing your records to an agent is a decision rather than something to discover. Every tool answers by making a request back through the router as the caller, so permissions, tenant scope and the activity log apply without the MCP package restating any of them.",
  },
  {
    key: "MCP_WRITE_ENABLED",
    section: "The running app as an MCP server",
    value: "false",
    doc: "Whether the create, update and delete tools are offered. A second decision on purpose: reading your data through an agent and letting one change it are different risks. With this off, the write tools are not listed and are refused by name if asked for.",
  },
  {
    key: "ASSISTANT_ENABLED",
    section: "The running app as an MCP server",
    value: "false",
    doc: "Whether the people who already use this application can ask it questions in their own words, at POST /api/v1/ai/ask. It shares the MCP tool layer, so it reaches exactly what the person asking reaches, and it needs AI_GATEWAY_API_KEY set. Separate from MCP_ENABLED because letting your own team ask is a different decision from letting an outside agent connect.",
  },
  {
    key: "ASSISTANT_MAX_STEPS",
    section: "The running app as an MCP server",
    value: "",
    doc: "How many model-and-tool steps one answer may take. Empty is 20, which is room for a job like \"create twenty contacts from this list\" to finish; six was not, and a model that ran out reported work it had not done.",
  },
  {
    key: "ASSISTANT_WRITES",
    section: "The running app as an MCP server",
    value: "false",
    doc: "Whether the assistant may change anything, as opposed to reading. Separate from MCP_WRITE_ENABLED, so an outside agent and your own team can be trusted differently.",
  },
  {
    key: "MCP_INSTRUCTIONS",
    section: "The running app as an MCP server",
    value: "",
    doc: "One paragraph handed to an agent when it connects, saying what this system is for and how your team uses it. This is the difference between an agent that guesses at your domain and one that was told. For longer, per-topic instructions write .grit/skills/<name>.md, which the get_skill tool serves.",
  },
  {
    key: "SENTINEL_ENABLED",
    section: "Sentinel",
    value: "true",
    doc: "Whether Sentinel is mounted. Like Pulse, it refuses to start in production with default credentials, which is why the password and the secret key below are generated per project.",
  },
  {
    key: "SENTINEL_USERNAME",
    section: "Sentinel",
    value: "admin",
    doc: "The username for Sentinel's dashboard.",
  },
  {
    key: "SENTINEL_PASSWORD",
    section: "Sentinel",
    value: "generated per project",
    doc: "Generated per scaffold, for the same reason as Pulse's.",
  },
  {
    key: "SENTINEL_SECRET_KEY",
    section: "Sentinel",
    value: "generated per project",
    doc: "Signs Sentinel's own session cookies and needs at least 32 bytes of entropy. Generated per scaffold.",
  },
  {
    key: "SENTINEL_AUDIT_KEY",
    section: "Sentinel",
    value: "generated per project",
    doc: "Keys the security audit log's hash chain, so an entry edited by somebody with database access but not this key fails verification. Keep it: entries written under one key verify only with that key.",
  },
  {
    key: "TRUSTED_PROXIES",
    section: "Sentinel",
    value: "127.0.0.0/8,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7",
    commented: true,
    doc: "The reverse proxies whose X-Forwarded-For and X-Forwarded-Proto the API believes, as addresses or CIDRs. Unset trusts loopback and the private ranges, which covers a proxy on this machine or on the Docker network. \"none\" trusts no proxy. Behind a CDN that connects to the API directly, list its ranges.",
  },
  {
    key: "SENTINEL_TRUSTED_PROXIES",
    section: "Sentinel",
    value: "",
    absent: true,
    doc: "The proxies Sentinel itself believes, which defaults to whatever TRUSTED_PROXIES says. Set it only when the WAF sits behind something the app does not.",
  },
  {
    key: "THEME",
    section: "Theme",
    value: "atlas",
    doc: "The visual identity for the auth pages and the dashboard: atlas (split-screen, team, Inter), aurora (centered, consumer SaaS, Geist) or pulse (split-screen with a carousel, ecommerce, Onest and DM Serif). Mirrored into NEXT_PUBLIC_THEME for the Next.js apps at build time.",
  },
  {
    key: "VITE_THEME",
    section: "Theme",
    value: "atlas",
    doc: "The same value where a Vite app can see it. Vite exposes only VITE_-prefixed variables to client code, so without this a TanStack project read undefined and fell back to atlas: an emerald dashboard behind an indigo sign-in screen. Next.js projects ignore it.",
  },
]

function Setting({ s }: { s: EnvSetting }) {
  return (
    <div id={s.key} className="scroll-mt-24 border-b border-border/40 py-5 last:border-0">
      <dt className="mb-1.5 flex flex-wrap items-baseline gap-x-3">
        <code className="font-mono text-[13px] font-semibold text-foreground">{s.key}</code>
        {s.value ? (
          <span className="font-mono text-xs text-muted-foreground/80">= {s.value}</span>
        ) : (
          <span className="text-xs text-muted-foreground/60">empty</span>
        )}
        {s.absent && (
          <span className="rounded border border-border/60 px-1.5 py-0.5 text-[10px] uppercase tracking-wide text-muted-foreground/70">
            not in .env
          </span>
        )}
        {s.commented && (
          <span className="rounded border border-border/60 px-1.5 py-0.5 text-[10px] uppercase tracking-wide text-muted-foreground/70">
            commented out
          </span>
        )}
        <a
          href={`#${s.key}`}
          className="ml-auto font-mono text-[11px] text-muted-foreground/40 transition-colors hover:text-accent"
          aria-label={`Link to ${s.key}`}
        >
          #
        </a>
      </dt>
      <dd className="text-[15px] leading-relaxed text-muted-foreground">{s.doc}</dd>
    </div>
  )
}

export default function EnvironmentReferencePage() {
  return (
    <DocsShell>
      <div className="mb-10">
        <span className="tag-mono text-accent/80 mb-3 block">Reference</span>
        <h1 className="mb-4 text-4xl font-bold tracking-tight">Environment variables</h1>
        <p className="text-lg leading-relaxed text-muted-foreground">
          Every setting a generated project reads: what it does, what it ships with, and
          what goes wrong when it is wrong. {SETTINGS.length} of them, in the order your{' '}
          <code className="font-mono text-[13px]">.env</code> lists them, plus the ones it
          does not list because the default in code is what almost everybody wants. Each has
          its own link, so anything can point at one exactly:{' '}
          <code className="font-mono text-[13px]">/docs/reference/environment#JWT_SECRET</code>.
        </p>
      </div>

      <div className="mb-12 rounded-xl border border-border/60 bg-card/30 p-5">
        <p className="mb-4 text-sm leading-relaxed text-muted-foreground">
          Your <code className="font-mono text-[13px]">.env</code> is a list of settings and
          their defaults, with one header per section and no prose. The explanations are
          here, where they can be searched and linked, rather than in a 591-line file that
          has to be scrolled past every time somebody changes a port.
        </p>
        <p className="mb-4 text-sm leading-relaxed text-muted-foreground">
          Two labels matter when you are reading an entry.{' '}
          <strong className="text-foreground">Commented out</strong> means the line is in
          your file with a <code className="font-mono text-[13px]">#</code> in front of it:
          delete that and it takes effect.{' '}
          <strong className="text-foreground">Not in .env</strong> means the file does not
          mention it at all and the default is in the code, so add the line yourself to
          change it.
        </p>
        <ul className="flex flex-wrap gap-x-5 gap-y-2 text-sm">
          {SECTIONS.map((s) => (
            <li key={s.id}>
              <a href={`#${s.id}`} className="text-accent hover:underline">
                {s.name.split(':')[0]}
              </a>
              <span className="ml-1.5 text-xs text-muted-foreground/60">
                {SETTINGS.filter((e) => e.section === s.name).length}
              </span>
            </li>
          ))}
        </ul>
      </div>

      {SECTIONS.map((section) => (
        <section key={section.id} id={section.id} className="mb-14 scroll-mt-24">
          <h2 className="mb-1.5 font-display text-2xl font-semibold tracking-tight">
            {section.name}
          </h2>
          <p className="mb-4 max-w-3xl text-sm leading-relaxed text-muted-foreground">
            {section.blurb}
          </p>
          <dl className="rounded-xl border border-border/50 px-5">
            {SETTINGS.filter((s) => s.section === section.name).map((s) => (
              <Setting key={s.key} s={s} />
            ))}
          </dl>
        </section>
      ))}

      <section className="border-t border-border/60 pt-8">
        <h2 className="mb-3 font-display text-xl font-semibold tracking-tight">
          A setting that is not here
        </h2>
        <p className="max-w-2xl text-sm leading-relaxed text-muted-foreground">
          Two kinds are deliberately absent. API keys are created from the admin at{' '}
          <code className="font-mono text-[13px]">/system/api-keys</code> and have no
          setting at all. And a plugin brings its own: installing one writes its settings
          into <code className="font-mono text-[13px]">.env</code> and{' '}
          <code className="font-mono text-[13px]">.env.example</code>, empty, each under a
          comment saying where to get it.
        </p>
      </section>
    </DocsShell>
  )
}
