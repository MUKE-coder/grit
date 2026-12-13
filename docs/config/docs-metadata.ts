import type { Metadata } from 'next'

const base = 'https://gritframework.dev'

interface DocPage {
  title: string
  description: string
}

// Every doc page with its SEO title and description
export const docsMetadata: Record<string, DocPage> = {
  // Introduction
  '/docs': {
    title: 'Introduction',
    description:
      'Get started with Grit, the full-stack meta-framework that combines Go (Gin + GORM) with React (Next.js) and a Filament-like admin panel.',
  },

  // System Design
  '/docs/systems': {
    title: 'Systems: How Grit Is Built',
    description:
      'System design pages for every subsystem in Grit. Problem statement, functional and non-functional requirements, capacity estimation, high and low level design, data model, API surface, scaling and bottlenecks, one page per system.',
  },

  // Getting Started
  '/docs/stack-selector': {
    title: 'Stack Selector: Pick the Right Grit Combo',
    description:
      'Eleven Grit architecture combos with use cases, exact commands, trade-offs, and a capability matrix. Helps humans (and AI assistants) pick the right scaffold for what they\'re building, web portal, offline desktop, multi-platform, API only, and everything in between.',
  },
  '/docs/getting-started/installation': {
    title: 'Installation',
    description:
      'Install Grit CLI and set up your development environment. Requires Go 1.26+, Node.js 20+, pnpm, and Docker.',
  },
  '/docs/getting-started/quick-start': {
    title: 'Quick Start',
    description:
      'Create your first Grit project in under 5 minutes. Scaffold a full-stack app with Go API, Next.js frontend, and admin panel.',
  },
  '/docs/getting-started/setup': {
    title: 'grit setup',
    description:
      'The guided installer. Choose a starter, an architecture, a database and the Redis, storage and mail providers, then let setup install dependencies, start local services, migrate, seed and make the first commit. Separate from grit new, which stays the fast scriptable scaffold.',
  },
  '/docs/getting-started/create-a-project': {
    title: 'Create a project',
    description:
      'Scaffold and run your first Grit app. Install the CLI, then pick what you are building (API, Mobile (Expo), Desktop (Wails), or the full web + admin + API stack) with a complete copy-pasteable grit command sequence for each.',
  },
  '/docs/getting-started/prerequisites': {
    title: 'Prerequisites',
    description:
      'What you need before building with Grit: Go, Next.js & React, Docker, and a Go Playground to experiment in. Short primers for each, or skip straight to creating a project.',
  },
  '/docs/getting-started/coming-from': {
    title: 'Coming from Laravel, Django, or Next.js',
    description:
      'A translation guide for Laravel, Django, and Next.js developers: how models, migrations, seeders, the admin panel, and CLI commands map to Grit, and the one real mindset shift (shared Go↔TypeScript types).',
  },
  '/docs/getting-started/configuration': {
    title: 'Configuration',
    description:
      'Configure your Grit project with environment variables, database connections, JWT secrets, Redis, S3 storage, and more.',
  },
  '/docs/getting-started/philosophy': {
    title: 'Philosophy',
    description:
      'Why Grit exists, what it borrows from Laravel, Rails and Django, and what each of its decisions costs you: including when Go, React, or Grit itself is the wrong answer.',
  },
  '/docs/getting-started/project-structure': {
    title: 'Project Structure',
    description:
      'Understand the Grit monorepo structure: apps/api (Go), apps/web (Next.js), apps/admin (Next.js), and packages/shared.',
  },
  '/docs/getting-started/troubleshooting': {
    title: 'Troubleshooting',
    description:
      'Common issues and solutions when working with Grit projects, including Docker, database, and build errors.',
  },
  '/docs/getting-started/cli-cheatsheet': {
    title: 'CLI Cheatsheet',
    description:
      'Complete Grit CLI reference: every command, flag, and field type. Quick-copy recipes for scaffolding, code generation, migrations, seeding, and more.',
  },
  '/docs/getting-started/performance': {
    title: 'Performance & Benchmarks',
    description:
      'Why Grit is fast (compiled Go binary, gzip, connection pooling, Redis cache, presigned uploads, async jobs, ISR, Turbo), the full batteries-included list you get out of the box (auth, storage, email, jobs, cron, AI, Sentinel, Pulse, feature flags, webhooks, realtime), and an honest capability comparison against Laravel, Django, Next.js, Rails, and T3: including when not to use Grit.',
  },

  // Prerequisites
  '/docs/prerequisites/golang': {
    title: 'Go for Grit Developers',
    description:
      'Learn Go fundamentals for building Grit backends: variables, structs, functions, error handling, interfaces, pointers, goroutines, Gin routing, GORM, middleware, and JWT authentication.',
  },
  '/docs/prerequisites/nextjs': {
    title: 'Next.js for Grit Developers',
    description:
      'Learn Next.js fundamentals for building Grit frontends: App Router, server/client components, data fetching, routing, and React Query.',
  },
  '/docs/prerequisites/docker': {
    title: 'Docker for Grit Developers',
    description:
      'Learn Docker fundamentals for running Grit infrastructure: containers, images, docker-compose, PostgreSQL, Redis, and MinIO.',
  },

  // Concepts
  '/docs/concepts/architecture': {
    title: 'Architecture',
    description:
      'Understand Grit architecture: monorepo layout, Go API with handler-service-model pattern, Next.js frontend, shared types, and code generation.',
  },
  '/docs/concepts/architecture-style': {
    title: 'Architecture Style',
    description:
      'Which architecture style Grit is: a modular monolith with a layered Go API, an in-process event bus, a transactional outbox and sagas. Which styles it deliberately is not, and what it costs to refactor a Grit project from one style to another.',
  },
  '/docs/concepts/architecture-modes': {
    title: 'Architecture Modes',
    description:
      'Grit supports 5 architecture modes: triple (web + admin + API), double (web + API), single (embedded SPA), API only, and mobile. Choose the one that fits your project.',
  },
  '/docs/concepts/architecture-modes/triple': {
    title: 'Triple Architecture: Web + Admin + API',
    description:
      'The default and most feature-rich Grit architecture. Turborepo monorepo with 3 apps (web, admin, API) sharing types via packages/shared. Best for SaaS, marketplaces, and content platforms.',
  },
  '/docs/concepts/architecture-modes/double': {
    title: 'Double Architecture: Web + API',
    description:
      'Streamlined Turborepo monorepo with 2 apps (web + API). Admin features live as role-protected routes in the web app. Best for blogs, portfolios, and simpler SaaS applications.',
  },
  '/docs/concepts/architecture-modes/single': {
    title: 'Single Architecture: One Binary',
    description:
      'Single architecture in Grit: one Go binary serves both API and embedded React frontend via go:embed. Flat project structure, no monorepo, simplest deployment.',
  },
  '/docs/concepts/architecture-modes/api-only': {
    title: 'API Only Architecture: Headless Go Backend',
    description:
      'API-only architecture in Grit: pure Go backend with no frontend. All batteries included (auth, storage, email, jobs, AI). Perfect for mobile backends and microservices.',
  },
  '/docs/concepts/architecture-modes/mobile': {
    title: 'Mobile Architecture: API + Expo React Native',
    description:
      'Mobile architecture in Grit: Go API paired with Expo React Native in a Turborepo monorepo. SecureStore for tokens, Expo Router for navigation, shared types between backend and mobile.',
  },
  '/docs/concepts/architecture-modes/multi-client': {
    title: 'Multi-Client: API + Mobile + Desktop',
    description:
      'Combine --desktop with other flags to scaffold a shared-API multi-client SaaS. One Go backend serving Expo mobile and Wails desktop, with optional web and admin. The Linear / Notion / Slack pattern.',
  },
  '/docs/cli': {
    title: 'Command Explorer',
    description:
      'Every Grit CLI command with a simulated run and the exact files it creates, modifies or deletes. Searchable by command, use case or file path.',
  },
  '/docs/concepts/cli': {
    title: 'CLI Commands',
    description:
      'Complete reference for Grit CLI commands: grit new, grit generate resource, grit sync, grit add role, grit start, and grit remove.',
  },
  '/docs/concepts/offline-sync': {
    title: 'Offline Sync',
    description:
      'Local mirror, outbox and version-checked conflict handling shared by the web, admin, mobile and desktop clients. Installed with grit add offline.',
  },
  '/docs/concepts/code-generation': {
    title: 'Code Generation',
    description:
      'How Grit code generation works: generating full-stack resources with models, handlers, services, Zod schemas, TypeScript types, hooks, and admin pages.',
  },
  '/docs/concepts/file-fields': {
    title: 'Image, file and upload fields',
    description:
      'How to add a photo, an avatar, a logo, a document or a gallery to a resource. cover:file[image] is one file and gallery:files[image] is many; the brackets say what it accepts and leaving them off accepts anything the server allows. What it writes: a *files.FileRef JSON column rather than a string holding a path, so the admin can show a thumbnail and a size without a second request and deleting a record can delete its files. What you get: a dropzone with preview and progress, the accept list wired in, and image processing with EXIF stripped on the way in. The accept list is enforced by the API as well as the browser, through ?accepts= and internal/files/accepts.go, so a client that edits the request gets the same answer. Plus the accept aliases (image, video, audio, pdf, doc, all), where the bytes go per STORAGE_DRIVER, and the three things that catch people: a file field is nullable and a files field is not, required does not mean the upload succeeded, and renaming the field does not move the files.',
  },
  '/docs/concepts/field-types': {
    title: 'Field Types Reference',
    description:
      'Every field type for grit generate resource --fields, with its Go type, TypeScript type, Zod schema, and default admin form control and table column. The single source of truth for field mapping.',
  },
  '/docs/concepts/money': {
    title: 'Money',
    description:
      'The money field type: integer minor units plus an ISO 4217 currency, stored as two columns. Why float loses cents, how zero-decimal currencies like UGX and JPY are handled, the JSON shape, the admin form and table column, and how to migrate an existing float price column.',
  },
  '/docs/concepts/what-you-can-delete': {
    title: 'What you can delete from a generated project',
    description:
      'A new triple project is 847 files and the common reaction is "847 files I now maintain". Most of them are not that. Which groups you can take out and how: the sample Blog and Post, which have a command because a resource is nine files plus sixteen injections into files it does not own; six Go packages totalling 3,079 lines that nothing in a fresh project imports, measured by grepping every import and then by deleting them and running the build and the tests; and whole apps, which are better not scaffolded than deleted. What is load-bearing, with the import graph as the evidence rather than the names. And why there is no --lean preset: the only thing it could leave out is the six directories that cost disk and nothing else.',
  },
  '/docs/concepts/generated-files': {
    title: 'Generated File Map',
    description:
      'The definitive index of every file grit generate resource writes across the API, shared package, web, admin, mobile, and desktop apps: including which files are yours to edit versus regenerated by grit sync.',
  },
  '/docs/reference/environment': {
    title: 'Environment variables',
    description:
      'Every environment variable a Grit project reads: what it does, what it ships with and what goes wrong when it is wrong. 187 settings, each with its own anchor.',
  },
  '/docs/glossary': {
    title: 'Glossary',
    description:
      'Every Grit term in one sentence: resource, battery, blueprint, seeder, policy, row rule, triple, injection, manifest, outbox, saga and the rest, each with its own anchor.',
  },
  '/docs/concepts/naming-conventions': {
    title: 'Naming Conventions',
    description:
      'Naming conventions in Grit: Go files (snake_case), TypeScript files (kebab-case), React components (PascalCase), API routes (plural lowercase).',
  },
  '/docs/concepts/styles': {
    title: 'Style Variants',
    description:
      'Choose from 4 admin panel style variants in Grit: default, modern, minimal, and glass themes.',
  },
  '/docs/concepts/type-system': {
    title: 'Type System',
    description:
      'How Grit shares types between Go and TypeScript: Go structs to Zod schemas to TypeScript interfaces, keeping frontend and backend in sync.',
  },
  '/docs/concepts/performance': {
    title: 'Performance',
    description:
      'All performance optimisations built into every Grit project: Gzip, Request ID, connection pool tuning, Cache-Control, presigned uploads, background jobs, Redis caching, Server Components, ISR, React Query, next/image, and Turborepo.',
  },

  // Backend
  '/docs/backend/authentication': {
    title: 'Authentication',
    description:
      'Implement JWT authentication in Grit: login, register, token refresh, password hashing with bcrypt, and protected routes.',
  },
  '/docs/backend/passkeys': {
    title: 'Passkeys',
    description:
      'WebAuthn sign-in with a fingerprint, face or device PIN. Pure Go, usernameless, with the ceremony stored server-side and a management card in the admin.',
  },
  '/docs/backend/account-security': {
    title: 'Account Security',
    description:
      'The account security page, and the recovery-contact flow behind it: hashed single-use codes, a password required on every write, and a masked address even to the person reading it.',
  },
  '/docs/backend/oauth': {
    title: 'Social Login (OAuth2)',
    description:
      'Set up Google and GitHub OAuth2 social login in Grit: provider configuration, callback URLs, account linking, and production deployment.',
  },
  '/docs/backend/handlers': {
    title: 'Handlers',
    description:
      'Write Gin HTTP handlers in Grit: request parsing, validation with binding tags, JSON responses, pagination, and error handling.',
  },
  '/docs/backend/middleware': {
    title: 'Middleware',
    description:
      'Built-in Grit middleware: authentication, CORS, logging, rate limiting, cache, and how to write custom Gin middleware.',
  },
  '/docs/backend/variants': {
    title: 'Product Variants',
    description:
      'The five-table variant schema, why options are shop-wide, why affects_price lives on the option, and why a variant price is resolved rather than stored. Installed with grit add variants.',
  },
  '/docs/backend/documents': {
    title: 'Word documents',
    description:
      'internal/docx writes .docx files from Go with no dependency: page size, a named font, line spacing, justified text and a page break before each chapter, which is what a submission or a marking scheme specifies and what a list export cannot produce.',
  },
  '/docs/frontend/citations': {
    title: 'Citations and bibliographies',
    description:
      'Formatting APA, Harvard, IEEE or Chicago means running a CSL processor. Why it renders on the client, why the rendered output must be persisted rather than derived twice, the goja measurements that rule out the server, and the citeproc-js licence.',
  },
  '/docs/backend/invoices': {
    title: 'Invoices & Line Items',
    description:
      'Generate a parent resource with inline line items, create the parent and child separately, and auto-number records with grit generate sequence.',
  },
  '/docs/backend/migrations': {
    title: 'Migrations',
    description:
      'Database migrations in Grit with GORM AutoMigrate: adding fields, creating tables, and managing schema changes.',
  },
  '/docs/backend/models': {
    title: 'Models',
    description:
      'Define GORM models in Grit: struct tags, field types, relationships (belongs_to, many_to_many), hooks, and soft deletes.',
  },
  '/docs/backend/workflows': {
    title: 'Workflows (State Machines)',
    description:
      'Turn a status select into a process the server enforces: named transitions, per-transition permissions, endpoints that make an illegal jump unrepresentable, and a domain event per action.',
  },
  '/docs/backend/append-only': {
    title: 'Append-only records',
    description:
      'grit generate resource --append-only: rows created and read, never changed or deleted. Read and create routes, a GORM guard, and a database trigger that stops raw SQL too.',
  },
  '/docs/backend/retention': {
    title: 'Data retention',
    description:
      'grit generate resource --retain 90d: rows older than the window are removed for good every night, with the files they point at. For the retention a privacy policy promises.',
  },
  '/docs/backend/rbac': {
    title: 'RBAC',
    description:
      'Role-based access control in Grit: ADMIN, EDITOR, USER roles, RequireRole middleware, role-restricted routes, and grit add role.',
  },
  '/docs/backend/api-docs': {
    title: 'API Documentation',
    description:
      'Auto-generated API documentation in Grit with gin-docs: zero-annotation OpenAPI spec, interactive Scalar/Swagger UI, Postman/Insomnia export, and GORM model schemas.',
  },
  '/docs/backend/pulse': {
    title: 'Pulse (Observability)',
    description:
      'Self-hosted observability for Grit APIs with Pulse: request tracing, database monitoring, runtime metrics, error tracking, health checks, alerting, and Prometheus export.',
  },
  '/docs/backend/feature-flags': {
    title: 'Feature Flags & A/B Testing',
    description:
      'Ship behind flags in Grit: the FeatureFlag model, an in-memory Engine with IsEnabled/Variant, percentage rollouts, allow/block lists, date windows, sticky per-user bucketing, A/B variants, the exposure log, and admin CRUD.',
  },
  '/docs/backend/webhooks': {
    title: 'Webhooks',
    description:
      'Receive inbound webhooks in Grit: the universal POST /webhooks/:provider endpoint, built-in Stripe / GitHub / HMAC signature verifiers, event extraction, idempotent dedupe via WebhookEvent, handler dispatch, admin replay, and writing a custom verifier.',
  },
  '/docs/backend/realtime': {
    title: 'Realtime (WebSockets)',
    description:
      'Push live updates to clients in Grit with the realtime Hub: the GET /api/ws WebSocket endpoint, JWT handshake auth, SendToUser vs Broadcast, multi-device fan-out, the JSON event envelope, and a worked notify-on-job-finish example.',
  },
  '/docs/security': {
    title: 'Security Guide: OWASP Top 10:2025 defences',
    description:
      'How Grit defends every category of the OWASP Top 10:2025 by default, broken access control / IDOR via authz.MustOwn, SSRF via the safefetch package, injection via parameterised GORM queries, XSS via React escaping + CSP, auth flaws via Sentinel rate-limiting + JWT algorithm pinning + TOTP, security misconfiguration via the SecurityHeaders middleware, supply-chain via Dependabot + govulncheck, and tamper-evident audit logging.',
  },
  '/docs/testing': {
    title: 'Performance & Security Testing',
    description:
      'Run k6 load tests (smoke / average-load / stress / spike / soak / breakpoint) and methodology-driven penetration tests against a Grit app. Includes the 5-phase pentest methodology, the attack catalogue, CVSS scoring, and the audit-report structure that justifies a $2k–$10k engagement.',
  },
  '/docs/benchmarks': {
    title: 'Benchmarks: Grit vs Laravel, Django, Next.js, Express, Bun and Encore.ts',
    description:
      'Reproducible k6 benchmarks of Grit against Laravel 13, Django 5.1, Next.js 15, Express 5, Bun and Encore.ts: the same public CRUD resource, the same Postgres, identical container limits, 10,000 identical rows restored before every run, three repetitions, medians reported, every framework on its own ORM. Includes the full harness, the CPU evidence for which results are framework-bound and which are database-bound, the scenario Grit loses, and the three bugs the benchmark found in Grit itself.', // toolchain-version: historical (benchmark record: the versions that were measured)
  },
  '/docs/deployment/from-github': {
    title: 'Deploy from GitHub',
    description:
      'The production Docker Compose file explained line by line, how to get a Grit project onto GitHub without committing secrets, and how the deployment platforms differ: some run the real Compose engine, others translate your file into their own model, which changes hostnames and drops depends_on ordering.',
  },
  '/docs/demo': {
    title: 'Demo Application: Grit Motors',
    description:
      'A live, full-stack Grit demo built on grit new --single --vite: motorcycle dealership management, POS, loans + repayments, daily-boda fleet tracking, multi-tenant RBAC, in-app Security (Sentinel) + Observability (Pulse) dashboards. Source on GitHub, login pre-filled, database reset nightly.',
  },

  // Learnings — engineering journal: hands-on challenges, write-ups, what I learned
  '/docs/learnings': {
    title: 'Learnings: Engineering Journal',
    description:
      "A running log of hands-on challenges built on top of the Grit framework. Each entry walks through the problem, the solution, the numbers, and what was learned: load tests, security drills, performance tuning, and more.",
  },
  '/docs/learnings/stateless-service-load-test': {
    title: 'Stateless Service + k6 Load Test: Recording p50 / p95 / p99',
    description:
      "Scaffold a stateless Go API with `grit new myapp --api`, load-test the health endpoint with k6, capture p50 / p95 / p99 latency, and commit a chart of the run. Every command, every script, every metric explained from scratch.",
  },

  // Security — Defender's Handbook attack-by-attack mapping
  '/docs/security/defenders-handbook': {
    title: "Defender's Handbook ↔ Grit: Attack-by-Attack Defence Map",
    description:
      "Walks JB's Defender's Handbook chapter by chapter (nmap recon, Gobuster brute-force, Hydra login spray, SQL injection (UNION / blind / time-based), hash cracking, TOTP seed theft, SIM swap, AitM phishing proxies, MITM / SSL strip, evil-twin Wi-Fi, DDoS) and shows exactly how Grit defends each one by default, with file paths and code. Plus a bonus list of defences Grit ships beyond the handbook: SSRF (safefetch), IDOR (authz.MustOwn), CSRF middleware, HMAC webhook signatures, idempotency, tamper-evident audit log, Sentinel WAF + AuthShield + Anomaly + Geo, Pulse observability, JWT alg pinning, and the k6 6-test suite.",
  },

  // Security — GDPR data toolkit + Access Reviews
  // Backend — the request lifecycle
  '/docs/backend/request-lifecycle': {
    title: 'The Request Lifecycle: What Runs, In What Order',
    description:
      "Every middleware a request passes through in a Grit API, in the exact order they execute: maintenance mode, security headers, body limit, request ID, logging, panic recovery, CORS, gzip, CSRF, idempotency, then Sentinel's WAF and Pulse's tracing, then per-group auth, role checks and the activity logger. Explains where to hook your own logic, why CSRF only enforces on cookie-authenticated mutations, why order matters for CORS and recovery, and the specific ordering mistakes that cause the CORS/CSP/WAF bugs people actually hit.",
  },

  '/docs/frontend/i18n': {
    title: 'Internationalisation: One Cookie for the API, Web App and Admin',
    description:
      'How grit new --i18n and grit add i18n translate a Grit project: the grit_locale cookie the API, web app and admin share, next-intl catalogues in English, Spanish, French and Swahili, the language switcher, translating the admin through t(key, fallback), your resources’ labels under resources.<slug>, adding a language, and what grit upgrade repairs in projects from before v3.222.0.',
  },

  '/docs/deployment/kubernetes': {
    title: 'Kubernetes: manifests for a cluster',
    description:
      'grit deploy --k8s writes plain Kubernetes manifests and a kustomization into deploy/k8s: the API, the frontends the project has, a migration Job applied before the rollout, an autoscaler, a config map and a secret template. Why the probes are /healthz and /readyz rather than /api/health, why the migration Job carries the image tag, and why there is no worker Deployment.',
  },
  '/docs/deployment/multiple-instances': {
    title: 'Running More Than One Instance: Replicas Behind a Load Balancer',
    description:
      "What it takes to run several copies of a Grit API behind a load balancer: the same database, Redis, JWT secret and field-encryption key, migrations once per deploy, and no sticky sessions. What is shared between copies (sessions, the cache and idempotency keys, API-key rate limits, realtime events through a Redis backplane, the activity-log chain, jobs, permission changes, SSO connections, and scheduled jobs that run on one copy), and what is still counted per copy.",
  },

  // Security — enterprise SSO (OIDC)
  '/docs/security/sso': {
    title: 'Enterprise SSO: OpenID Connect Single Sign-On',
    description:
      "Let each customer's team sign in with their own identity provider. One OIDC connection per organisation, routed by email domain, configured at runtime in the admin: works with Okta, Entra ID, Auth0, Keycloak, Google Workspace, Ping and OneLogin. Users are provisioned on first login, roles are derived from IdP groups and re-applied on every sign-in, identities are linked by the provider's immutable subject rather than email, and client secrets are encrypted at rest and never returned by the API.",
  },

  '/docs/upgrades': {
    title: 'Upgrading a project',
    description:
      'grit upgrade brings an existing project up to the current templates without overwriting your edits: the manifest that knows which files are still Grit\'s, the 53 repairs that rewrite the files you share with it, and what travels on every upgrade.',
  },
  '/docs/stability': {
    title: 'Stability and hardening matrix',
    description:
      'An honest status per subsystem: stable, beta or new, with what Grit guarantees and the test that proves it, what stays your responsibility, and what went wrong once. Covers auth, two-factor and passkeys, RBAC, generated CRUD, owned resources, optimistic locking, encryption at rest, multitenancy, money, import and export, trees, the public API, append-only resources, realtime, durable events, backups, offline sync, workflows, feature flags, desktop and mobile. Plus how Grit is tested (492 CLI tests, 256 tests shipped into each project, 57 live checks on Postgres 15, 16 and 17, 44 grit doctor checks, gosec, govulncheck, Trivy, CodeQL, Scorecard) and what is not covered yet.',
  },
  '/docs/security/audit-log': {
    title: 'The audit log: a record you can prove was not edited',
    description:
      "Every authenticated write a Grit API accepts is recorded, and each entry is hashed together with the one before it: hash = SHA-256(prev_hash || canonical(row)). Editing a row, deleting one or inserting forged history breaks every hash from that point forward, and Verify chain names the first entry that disagrees. Bodies are stored as a SHA-256 digest rather than verbatim, so the log proves which payload was sent without becoming the most sensitive table in the database. Reads are opt-in per resource with --audit-reads, recording which records were returned and how many. A weekly audit:prune job trims old entries and re-anchors the chain so what remains still verifies.",
  },
  '/docs/security/policies': {
    title: 'Policies: rules about a record',
    description:
      "A permission says whether somebody may touch invoices at all; a policy says whether they may touch this invoice, now that the service has read it and can see it is already paid. Rules live in internal/policies, one file per resource, written and registered by grit generate resource. A rule is func(actor authz.Actor, record any) authz.Decision, returning authz.Allow() or authz.Deny(reason), and the reason reaches the user as a 403. Three abilities are checked, read, update and delete, by GetByID, by load on PUT, PATCH and DELETE, and since v3.451.0 per row on the bulk and bulk-edit paths. An ability with no rule allows, so a policy is a narrowing and never a grant. Includes a worked example, authz.Before for a blanket exemption, why an ADMIN is not exempt by default, and how to test a rule without a database.",
  },
  '/docs/security/doctor': {
    title: 'Project audit: grit doctor',
    description:
      'grit doctor audits a Grit project for the mistakes that fail silently: an encrypted field with no FIELD_ENCRYPTION_KEY, a resource nothing scopes to its owner, a method that lost its scoping, the owner accepted from a request body, a table shared across organizations with the multitenant plugin, PII in a plain column, an append-only resource still mounting writes, GORM Studio with no login or a default password, default dashboard credentials and a weak JWT secret, framework libraries behind their security floors, Sentinel counting rate limits per process, and a public allowlist publishing a held-back column, and a Go toolchain on PATH with known standard-library vulnerabilities. Exits non-zero on errors, so CI can run it.',
  },
  '/docs/security/scout': {
    title: 'Scout: scanning your own app',
    description:
      'Scout is a security scanner mounted inside your API, added with `grit add scout`. It checks response headers, TLS, DNS records, exposed files like a reachable .git or .env, secrets committed to the repository, Dockerfile practice, reachable CVEs in Go dependencies via govulncheck, and configuration such as Gin left in debug mode. Grit hands it the generated access table, so it reads each route’s real middleware chain instead of guessing which endpoints are protected from the shape of the URL. Four modes from passive to intrusive; safe is the default and sends no attack payloads.',
  },
  '/docs/security/compliance': {
    title: 'Privacy & Compliance: GDPR Toolkit + Access Reviews',
    description:
      "Two admin-only compliance surfaces every Grit app ships with, and exactly how each gets populated. The GDPR toolkit exports a user's full data bundle and erases a user (hard-deleting child PII, anonymizing the user row) with every erasure written to a tamper-evident, hash-chained deletion journal. Access Reviews snapshot every current role assignment into a point-in-time recertification campaign an admin works item by item, Keep or Revoke, where a revoke deletes the real grant, then signs off. Nothing is scheduled or seeded: both are populated on demand by an admin action.",
  },

  // Desktop — auto-updater + installers + release pipeline
  '/docs/desktop/auto-update': {
    title: 'Desktop Auto-Update + Installers: Binary Swap, NSIS Full + Slim',
    description:
      "Every grit new-desktop project ships with an in-app Wails-bound auto-updater (binary-swap on Windows, POSIX inode swap on Linux/macOS), two Windows installers (full ~150 MB with bundled WebView2 runtime, slim ~22 MB with online bootstrapper), and a one-shot release script that builds, signs and publishes both to a GitHub release. Every artifact carries an Ed25519 signature over a statement naming the app, the kind of file, the platform, the version and the digest, and the app refuses an update whose signature does not verify. Adapted from JB's production walkthrough.",
  },

  // AI Integration — wizard that generates the starter prompt for a chosen kit
  '/docs/ai-integration': {
    title: 'AI Integration: Generate a Grit Prompt for Your AI Agent',
    description:
      'Four-question wizard that produces a complete prompt for Claude Code, Cursor, Windsurf, Lovable, or any AI coding agent. Pick the platform, tech kit, and project shape: get back a paste-ready prompt that tells the agent exactly how to scaffold your idea with Grit and produce the four planning files (project-description, project-phases, design-style-guide, prompt.md).',
  },

  // Tech Kits — Laravel-style starter-kit hub + 7 detail pages
  '/docs/tech-kits': {
    title: 'Tech Kits: Starter Kits',
    description:
      'Pick the tech kit that matches the shape of your next app: single Go binary, Web + API monorepo, Triple (Web + Admin + API), Mobile (Expo), Desktop (Wails), or API-only. Each kit ships authentication, audit log, in-app Security + Observability dashboards, and the same code generator.',
  },
  '/docs/tech-kits/single': {
    title: 'Single Tech Kit: Go + embedded SPA',
    description:
      'Single Go binary with React (Next.js) embedded via go:embed. Smallest possible deploy. JWT auth, OAuth, 2FA, Pulse + Sentinel, code generator, all in one file.',
  },
  '/docs/tech-kits/single-vite': {
    title: 'Single + Vite Tech Kit: TanStack Router SPA',
    description:
      'Same single-binary shape, but with Vite + TanStack Router instead of Next.js. Sub-second cold starts, smaller bundle, lib/auth.ts with refresh-on-401 baked in.',
  },
  '/docs/tech-kits/double': {
    title: 'Double Tech Kit: Web + API monorepo',
    description:
      'apps/web (Next.js) + apps/api (Go) in a Turborepo. Shared Zod schemas and TS types in packages/shared. Deploy each app on its own schedule.',
  },
  '/docs/tech-kits/triple': {
    title: 'Triple Tech Kit: Web + Admin + API',
    description:
      'The full SaaS shape. Public marketing site, Filament-style admin panel, Go API: one monorepo. RBAC, invitation flow, audit log, and in-app Security + Observability dashboards pre-wired.',
  },
  '/docs/tech-kits/api': {
    title: 'API Tech Kit: Go backend only',
    description:
      'Pure Gin + GORM API. No frontend; bring your own. OpenAPI 3.0 auto-served at /docs. JWT, OAuth, 2FA, jobs, AI, audit log: same batteries as the full kits.',
  },
  '/docs/tech-kits/mobile': {
    title: 'Mobile Tech Kit: Expo + API',
    description:
      'Expo (React Native) frontend on a Grit API. Shared Zod schemas, mobile-friendly auth with refresh tokens in AsyncStorage, EAS Build configuration, OTA-ready.',
  },
  '/docs/tech-kits/desktop': {
    title: 'Desktop Tech Kit: Wails + GORM',
    description:
      'Native desktop binary with Wails v2 + React + Tailwind on the front and Go + GORM (SQLite or Postgres) on the back. Local auth, PDF + Excel export, frameless window, draggable panels.',
  },
  '/docs/ai-workflows/llms-txt': {
    title: 'llms.txt',
    description:
      'An llmstxt.org index for the framework and for the API you build with it: what gritframework.dev/llms.txt and llms-full.txt contain, the pair a scaffolded API serves, and why the OpenAPI spec is still the contract.',
  },
  '/docs/expert-skills': {
    title: 'The expert skills',
    description:
      'Twenty-seven skills that teach an AI assistant to build with Grit, plus the reference material they read: what each one does, when it fires, and how grit skills install puts them in your agent.',
  },
  '/docs/security/row-rules': {
    title: 'Row rules',
    description:
      'One expression per resource per action, applied to the query rather than checked after the rows come back: a list is filtered and a single record is not found, which is a 404 rather than a 403. How they sit beside authz and policies, why an empty rule adds nothing, why a create rule can only talk about the request, and why a rule that does not parse fails closed.',
  },
  '/docs/security/uploads': {
    title: 'Upload scanning',
    description:
      'Every other check in an upload handler trusts something the uploader chose: the Content-Type header, the filename, the extension. This reads byte 0, so a renamed executable is caught whatever it is called. Renamed executables, web shells, polyglots welded onto real images, macro documents, app packages, SVG, decompression bombs, and known malware with ClamAV. Why the image re-encode is not enough on its own, why GIF is the gap it leaves, both upload paths including presigned, and the two fingerprints every threat is recorded with.',
  },
  '/docs/security/rate-limits': {
    title: 'Rate limits',
    description:
      'One table of labelled rules for the whole API instead of a limit written at each route. A request is matched route, then route without method, then class of action, then prefix, so a handler written tomorrow is bounded whether or not anybody thought about it. Classes, audiences, turning one off, and why the credential rule has no audience.',
  },
  '/docs/backend/filtering': {
    title: 'Filter expressions',
    description:
      'A query language on every generated list endpoint: ?filter= is an expression over the fields of the model itself, compiled against its GORM schema so an unknown name is a 422 listing the known ones and every value is bound. Operators, relation paths, @request, date macros, :isset and :changed, and ?skip_total.',
  },
  '/docs/backend/db-callbacks': {
    title: 'Database callbacks',
    description:
      'Code that runs around every statement, registered once and wired onto every connection: the main pool, a worker\u2019s, the one a test opens. Declared ordering against the callbacks the framework already installs, an anchor that names nothing refused rather than ignored, and GRIT_QUERY_LOG to record a run for grit doctor to read offline.',
  },
  '/docs/backend/health': {
    title: 'Health checks',
    description:
      'GET /api/health in four states rather than a boolean: ok, degraded, off and unknown, so a dependency nobody configured stops reading as one that is down. How each component is probed, what the response carries, and how to register your own.',
  },
  '/docs/backend/sagas': {
    title: 'Sagas',
    description:
      'Steps that cross systems and have to either all finish or be undone: each with a Do and an Undo, the run persisted so it resumes after a crash, compensation newest first, and the three rules a step has to follow. Generated by grit generate workflow.',
  },
  '/docs/backend/outbox': {
    title: 'The transactional outbox',
    description:
      'Enqueue a message in the same transaction as the write it is about, and let a relay deliver it: keys for idempotency, retries with backoff, parked failures, and a doctor check for a topic no relay covers.',
  },
  '/docs/backend/errors': {
    title: 'Error codes',
    description:
      'Every error a Grit API returns, with the status it always carries and what a client should do about it. Generated from one catalogue, which also generates the typed codes in Go and the union type in TypeScript.',
  },
  '/docs/backend/response-format': {
    title: 'API Response Format',
    description:
      'Standard API response format in Grit: success responses with data/message, paginated lists with meta, and error responses with codes.',
  },
  '/docs/backend/seeders': {
    title: 'Seeders',
    description:
      'Seed your Grit database with initial data: admin users, sample records, and the built-in blog example with posts.',
  },
  '/docs/backend/public-api': {
    title: 'The public surface',
    description:
      'grit generate resource --public: read-only endpoints behind an API key, an allowlist response, one scope deciding what is live, and the typed read layer in apps/web.',
  },
  '/docs/backend/services': {
    title: 'Services',
    description:
      'The service pattern in Grit: business logic separation, GORM queries, pagination, filtering, and the Services struct.',
  },

  // Frontend
  '/docs/frontend/fetching-data': {
    title: 'Fetching Data in the Web App',
    description:
      'Create products in the Grit admin panel and read them on a public home page and product page: the --public flag, the publishable API key, server components, pagination, search and money formatting.',
  },
  '/docs/frontend/auth': {
    title: 'Auth and Protected Pages',
    description:
      'Sign-in, sign-up and protected pages in a Grit web app: the HttpOnly session cookies, the auth hooks, the proxy.ts edge gate, and why the gate is not the thing that protects a page.',
  },
  '/docs/frontend/hooks': {
    title: 'React Hooks',
    description:
      'Generated React Query hooks in Grit: useList, useGet, useCreate, useUpdate, useDelete for every resource with type safety.',
  },
  '/docs/frontend/portal': {
    title: 'Customer Portal',
    description:
      'The signed-in customer area in Grit: generated screens for an owned resource, the headless descriptor, and the organization and billing pages.',
  },
  '/docs/frontend/shared-package': {
    title: 'Shared Package',
    description:
      'The packages/shared module in Grit: Zod schemas, TypeScript types, API route constants shared between web and admin apps.',
  },
  '/docs/frontend/web-app': {
    title: 'Web App',
    description:
      'The Next.js web app in Grit: App Router pages, authentication flow, dashboard layout, API client, and React Query setup.',
  },

  // Admin Panel
  '/docs/admin/overview': {
    title: 'Admin Panel Overview',
    description:
      'Grit admin panel: a Filament-like dashboard with runtime resource definitions, DataTable, FormBuilder, widgets, and dark/light theme.',
  },
  '/docs/admin/resources': {
    title: 'Resources',
    description:
      'Define admin resources in Grit with defineResource(): columns, filters, sorting, search, forms, and permissions.',
  },
  '/docs/admin/datatable': {
    title: 'DataTable',
    description:
      'Advanced DataTable in Grit admin: sorting, filtering, search, pagination, column visibility, row selection, and custom cell renderers.',
  },
  '/docs/admin/custom-pages': {
    title: 'Custom Pages & Tables',
    description:
      'Replace the Grit admin table, form or whole page with your own components using useResourceController, and keep URL-synced sorting, filters, paging, selection and bulk delete.',
  },
  '/docs/admin/forms': {
    title: 'Forms',
    description:
      'FormBuilder in Grit admin: text, number, select, date, toggle, checkbox, radio, textarea, richtext, and relationship fields.',
  },
  '/docs/admin/multi-step-forms': {
    title: 'Multi-Step Forms',
    description:
      'Multi-step forms in Grit: modal-steps and page-steps variants with step indicators, per-step validation, and progress tracking.',
  },
  '/docs/admin/relationships': {
    title: 'Relationships & Trees',
    description:
      'Relationship fields in Grit: belongs_to, many_to_many, inline items, and self-referential hierarchies with --tree. Includes how to render level-2 categories on a level-1 page from a single request.',
  },
  '/docs/admin/widgets': {
    title: 'Dashboard Widgets',
    description:
      'Dashboard widgets in Grit admin: StatsCard, ChartWidget (Recharts), ActivityWidget, and WidgetGrid for building custom dashboards.',
  },
  '/docs/admin/roles': {
    title: 'Roles & Permissions UI',
    description:
      'The Grit admin permission editor at /system/roles: tri-state CRUD matrix, wildcard-preserving saves, locked built-in roles, and gating your own UI with usePermissions().',
  },
  '/docs/admin/trash': {
    title: 'Trash & Deleted Accounts',
    description:
      'The recycle bin at /system/trash and the closed accounts at /system/deleted-accounts: thirty-day retention with a nightly purge, restore and delete-forever, and why an administrator cannot close their own account.',
  },
  '/docs/admin/standalone-usage': {
    title: 'Standalone Usage',
    description:
      'Use Grit components (DataTable, FormBuilder, FormStepper) on any page in web or admin apps without the resource system.',
  },

  // Batteries
  '/docs/batteries': {
    title: 'Batteries Included',
    description:
      'Everything Grit ships out of the box, one card per battery: JWT authentication, RBAC & roles, S3/R2/MinIO file storage, Resend email, background jobs, cron scheduling, Redis caching, AI via the Vercel AI Gateway, the Sentinel WAF, Pulse observability, GORM Studio, feature flags, webhooks, and realtime WebSockets. No add-ons to install, it is all wired into every scaffolded project.',
  },
  '/docs/batteries/ai': {
    title: 'AI Integration',
    description:
      'AI integration in Grit: Claude and OpenAI support with streaming responses, configurable providers, and an AI handler.',
  },
  '/docs/batteries/caching': {
    title: 'Caching',
    description:
      'Redis caching in Grit: cache service, cache middleware for API responses, TTL configuration, and cache invalidation.',
  },
  '/docs/batteries/cron': {
    title: 'Cron Jobs',
    description:
      'Cron scheduling in Grit with asynq: define recurring tasks, cron expressions, admin dashboard for monitoring schedules.',
  },
  '/docs/batteries/email': {
    title: 'Email',
    description:
      'Send emails in Grit with Resend: welcome, password reset, verification, and notification templates with HTML layouts.',
  },
  '/docs/batteries/jobs': {
    title: 'Background Jobs',
    description:
      'Background job processing in Grit with asynq and Redis: email jobs, image processing, cleanup workers, and admin monitoring.',
  },
  // Named for the thing it documents. Titled "Security", a search for
  // "sentinel" could not hit it in the title at all and the page ranked below
  // a design essay about Sentinel. The sidebar has said "Security (Sentinel)"
  // all along.
  '/docs/batteries/security': {
    title: 'Sentinel (Security)',
    description:
      'Security in Grit with Sentinel: WAF, rate limiting, brute-force protection, anomaly detection, IP geolocation, and threat dashboard.',
  },
  '/docs/infrastructure/studio': {
    title: 'GORM Studio (Database Browser)',
    description:
      'GORM Studio is the database browser mounted at /studio in every Grit project: schema discovery from both the database and your GORM structs, a paginated grid with sorting and search, record editing, foreign-key navigation, a raw SQL editor with DDL blocking, schema and data export (SQL, JSON, YAML, DBML, ERD, CSV), import from JSON, CSV, SQL or Excel, Go struct generation, row-level scoping, hidden and read-only tables, an audit logger, and a login page whose token never touches browser storage.',
  },
  '/docs/batteries/media': {
    title: 'Image Optimisation',
    description:
      'A 6 MB phone photo stored as 150 KB with no configuration: resized, re-encoded per image, EXIF oriented then stripped, and a thumbnail alongside. Profiles when a field wants something different.',
  },
  '/docs/batteries/storage': {
    title: 'File Storage',
    description:
      'S3-compatible file storage in Grit: upload handler, image processing, MinIO for development, Cloudflare R2 or AWS S3 for production.',
  },

  // Plugins
  '/docs/plugins/go-modules': {
    title: 'Plugins',
    description:
      'Grit plugins: drop-in Go packages for WebSockets, Stripe payments, OAuth, notifications, search, video processing, conferencing, webhooks, i18n, and data export.',
  },

  // Infrastructure
  '/docs/infrastructure/database': {
    title: 'Database',
    description:
      'Database setup in Grit: PostgreSQL for production, SQLite for development, GORM Studio visual browser, and connection configuration.',
  },
  '/docs/getting-started/existing-projects': {
    title: 'Using Grit with an existing project',
    description:
      'Grit scaffolds new projects rather than converting old ones, but Pulse, Sentinel, GORM Studio and the UI blocks all work standalone. The honest brownfield options.',
  },
  '/docs/start': {
    title: 'Start here',
    description:
      'The ordered path from nothing to deployed: create a project, generate a resource, model relationships, secure it, and ship it. About ninety minutes.',
  },
  '/docs/versioning': {
    title: 'Versioning & breaking changes',
    description:
      'What Grit version numbers mean, what can change in a minor, and why upgrading the CLI cannot break a running application.',
  },
  '/docs/governance': {
    title: 'Governance & risk',
    description:
      'Who maintains Grit, what happens if they stop, and how to reduce your exposure: written for the person signing off on adoption.',
  },
  '/docs/scaling': {
    title: 'Scaling a Grit app, one break at a time',
    description:
      "Ten stages from one server to sharding, and where a Grit app actually starts. Config from env, one database module, uploads in object storage, a health endpoint, sessions as rows, cron elected to one instance, graceful shutdown, pgbouncer, asynq workers and a transactional outbox all ship on the first commit, which is Stages 1, 3, 4 and 8 done before you have a user. grit scale measures a running deployment (request percentiles, connection use against the ceiling, slowest queries, cache hit rate) and names one thing to do next, which is usually nothing. Read replicas are one environment variable with read-your-own-writes handled by a cookie. cache.Remember is cache-aside with fallback, jittered TTLs and stampede protection. grit doctor does the instances x pool < max_connections arithmetic.",
  },
  '/docs/deployment/docker-networks': {
    title: 'Docker address pools: "all predefined address pools have been fully subnetted"',
    description:
      "Every image builds and the deploy dies at the last step creating a network. Docker hands out bridge subnets from 172.17.0.0/12 in /16 blocks, about sixteen for the whole daemon, and does not return them when a deploy fails or a project is deleted. Grit generates a production stack that declares no network of its own, because Compose's implicit <project>_default gives the same DNS and isolation for one fewer subnet, and pins no container_name so a second copy of the stack can run beside the first. grit upgrade applies both to existing projects. For a host whose pool is already empty, docker-compose.shared-network.yml joins an existing network and asks for no subnet at all. The real fix is docker network prune -f and a default-address-pools entry of size 24 in daemon.json.",
  },
  '/docs/deployment/railway': {
    title: 'Deploy to Railway',
    description:
      "grit deploy --railway links your Railway project, adds Postgres and Redis with --provision, pushes the variables a deploy actually needs, uploads the API from apps/api and generates a URL. Railway's API cannot accept local source, so their CLI does the upload and Grit drives it. Of the hundred-odd entries in a generated .env it sends around sixty: empty placeholders, PORT, and the MinIO, Mailhog and compose-database settings are held back, APP_ENV is forced to production, and with --provision the database URLs become Railway references rather than copies. --dry-run prints the whole plan with values masked.",
  },
  '/docs/deployment': {
    title: 'Deployment',
    description:
      'Where to deploy a Grit app: Railway, Render, Fly.io, Dokploy, Coolify, a plain VPS or Docker Compose, with cost, effort and trade-offs for each.',
  },
  '/docs/deployment/environment': {
    title: 'Environment variables',
    description:
      'Required and conditional environment variables for a Grit deployment, and the build-time vs runtime distinction that fails silently.',
  },
  '/docs/deployment/build-locally': {
    title: 'Test the production build locally',
    description:
      'Reproduce a deployment on your own machine before shipping it. Catches type errors, missing build-time variables and cgo problems in two minutes.',
  },
  '/docs/deployment/checklist': {
    title: 'Go-live checklist',
    description:
      'Secrets, access, data and operations checks to work through before a Grit app takes real traffic.',
  },
  '/docs/deployment/vps': {
    title: 'Deployment',
    description:
      'Deploy Grit projects: Docker production builds, environment configuration, database setup, and hosting options.',
  },
  '/docs/deployment/dokploy': {
    title: 'Deploy with Dokploy',
    description:
      'Deploy your Grit application with Dokploy: self-hosted PaaS with Docker Compose, auto-SSL, GitHub integration, and a web dashboard on your own VPS.',
  },
  '/docs/infrastructure/docker': {
    title: 'Docker',
    description:
      'Docker setup in Grit: docker-compose for PostgreSQL, Redis, MinIO, and Mailhog. Production Dockerfiles for Go API and Next.js apps.',
  },
  '/docs/infrastructure/docker-cheatsheet': {
    title: 'Docker Cheatsheet',
    description:
      'Quick reference for Docker commands used with Grit: container management, volumes, networking, and troubleshooting.',
  },

  // Design
  '/docs/design/styles-and-themes': {
    title: 'Styles and themes',
    description:
      'The difference between --theme and --style in a Grit admin, with a screenshot of each. --theme (aurola, atlas, aurora, pulse, coral, amber, sky, mono, emerald) sets the colours, the fonts and the sign-in layout through CSS variables, and can be changed later with THEME in .env. --style (default, modern, minimal, glass) only decides what the dashboard page contains and is fixed when the project is generated. They compose, and grit swap replaces a single component.',
  },
  '/docs/design/theme': {
    title: 'Theme',
    description:
      'Grit design system: dark mode default, color palette, typography (Onest + JetBrains Mono), and component styling with Tailwind CSS.',
  },

  // Tutorials
  '/docs/tutorials': {
    title: 'Tutorials',
    description:
      'Learn Grit through guided courses. Follow a multi-lesson track for web, desktop, or mobile, or pick a focused 30-minute tutorial on a specific topic: auth, realtime, payments, offline-first, and more.',
  },
  '/docs/tutorials/contact-app': {
    title: 'Your First App',
    description:
      'Step-by-step tutorial: build a contact manager with Grit. Create Group and Contact resources, explore the admin panel, GORM Studio, and API docs.',
  },
  '/docs/tutorials/contacts/web': {
    title: 'Contacts: web app',
    description:
      'Build the contacts app as a Next.js site, an admin panel and a Go API, from grit new to a deployed server.',
  },
  '/docs/tutorials/contacts/desktop': {
    title: 'Contacts: desktop app',
    description:
      'Build the contacts app with a Wails desktop client beside the web apps, and ship it as an installable binary.',
  },
  '/docs/tutorials/contacts/mobile': {
    title: 'Contacts: mobile app',
    description:
      'Build the contacts app with an Expo client sharing the API and types, from grit new to the app stores.',
  },
  '/docs/tutorials/contacts/api': {
    title: 'Contacts: API only',
    description:
      'Build the contacts API alone: Go, auth, migrations and generated reference docs, with no frontend at all.',
  },
  '/docs/tutorials/contacts/single': {
    title: 'Contacts: one binary',
    description:
      'Build the contacts app as a single executable with the frontend embedded, and deploy it by copying one file.',
  },
  '/docs/tutorials/contacts/full': {
    title: 'Contacts: everything',
    description:
      'Build the contacts app with every client Grit scaffolds: web, admin, desktop, mobile and docs, against one API.',
  },
  '/docs/tutorials/blog': {
    title: 'Build a Blog Tutorial',
    description:
      'Step-by-step tutorial: build a full-stack blog with Grit including Go API, Next.js pages, admin panel, and SEO-friendly URLs.',
  },
  '/docs/tutorials/custom-endpoints': {
    title: 'Custom API Endpoints',
    description:
      'Build a shop with three resources, see every endpoint Grit generates for free, then write your own public and protected endpoints. Handlers and services explained from scratch, a GORM cheat sheet, seeding, adding fields, relationships, and consuming it all from Next.js and TanStack Start.',
  },
  '/docs/tutorials/ecommerce': {
    title: 'Build an E-Commerce App',
    description:
      'Tutorial: build a full-stack e-commerce application with Grit including products, categories, orders, and admin management.',
  },
  '/docs/tutorials/learn': {
    title: 'Learn Grit Step by Step',
    description:
      'Beginner tutorial: learn Grit from scratch by building a complete full-stack application with Go API and React frontend.',
  },
  '/docs/tutorials/product-catalog': {
    title: 'Build a Product Catalog',
    description:
      'Tutorial: build a product catalog with Grit using code generation, multi-step forms, standalone DataTable, and FormBuilder.',
  },
  '/docs/tutorials/saas': {
    title: 'Build a SaaS App',
    description:
      'Tutorial: build a multi-tenant SaaS application with Grit including authentication, billing, teams, and admin dashboard.',
  },

  // AI Workflows
  '/docs/ai-workflows/claude': {
    title: 'Using Grit with Claude',
    description:
      'How to use Claude AI to build Grit projects faster: prompting strategies, code generation, and AI-assisted development.',
  },
  '/docs/frontend/ui-components': {
    title: 'UI Components',
    description:
      'Grit UI &ndash; 100 ready-made React components for marketing, SaaS, ecommerce, auth and layout. Install with grit ui add, or npx shadcn add in any React project.',
  },
  '/docs/ai-workflows/app-mcp': {
    title: 'Your app as an MCP server',
    description:
      'Every Grit project answers an agent over MCP and answers its own team from an Ask panel in the admin, on the same tools: your API routes, called through your router with your permissions. Per-resource tools register themselves, grants are endpoints on an API key, and both write switches are off by default.',
  },
  '/docs/ai-workflows/mcp': {
    title: 'MCP Server',
    description:
      'Expose your Grit project to AI coding agents over the Model Context Protocol: ten tools over real routes, models, resources, permissions, file ownership and doctor findings, parsed from source. The default server is read-only because the tools that write files are not in it.',
  },
  '/docs/ai-workflows/antigravity': {
    title: 'Using Grit with Antigravity',
    description:
      'How to use Antigravity AI assistant with Grit projects for faster development and code generation.',
  },
  '/docs/ai-skill': {
    title: 'AI Skill',
    description:
      'The Grit AI skill: teach AI assistants about Grit conventions, architecture, and code patterns for better code generation.',
  },
  '/docs/ai-skill/llm-guide': {
    title: 'Complete LLM Reference',
    description:
      'The complete Grit reference for AI assistants and LLMs: framework overview, full project structure, every CLI command, all field types, code patterns, API conventions, code markers, naming rules, all batteries, performance features, and the golden rules never to break.',
  },

  // Desktop (Wails)
  '/docs/desktop': {
    title: 'Desktop App Development',
    description:
      'Build native desktop applications with Grit and Wails. Scaffold complete Wails projects with Go backend, React frontend, SQLite, authentication, and CRUD.',
  },
  '/docs/desktop/getting-started': {
    title: 'Getting Started with Desktop',
    description:
      'Prerequisites, scaffolding, and development workflow for Grit desktop apps using Wails, Go, and React.',
  },
  '/docs/desktop/first-app': {
    title: 'Your First Desktop App',
    description:
      'Step-by-step tutorial: build a Task Manager desktop app with Grit and Wails. Scaffold, generate resources, browse with GORM Studio, and compile for distribution.',
  },
  '/docs/desktop/resource-generation': {
    title: 'Desktop Resource Generation',
    description:
      'Generate full-stack CRUD resources for desktop apps. Models, services, TanStack Router route files, and 10 automatic code injections.',
  },
  '/docs/desktop/offline': {
    title: 'Building an Offline-First Desktop App',
    description:
      'Use Grit\'s built-in sync engine to ship desktop apps that work fully offline. Local SQLite mirror, outbox with squash semantics, manual Sync button, field-level conflict resolution, versioned writes, Git workflow applied to your data.',
  },
  '/docs/desktop/building': {
    title: 'Building & Distribution',
    description:
      'Compile Grit desktop apps into native executables. Cross-platform builds, NSIS installers, and distribution tips.',
  },
  '/docs/desktop/pos-app': {
    title: 'Build a POS App',
    description:
      'Advanced tutorial: build a Point of Sale desktop application with Grit Desktop. Product catalog, sales transactions, receipts, inventory tracking, and daily reports in a single native binary.',
  },
  '/docs/desktop/project-ideas': {
    title: '20 Desktop Project Ideas',
    description:
      'Ready-to-build desktop application ideas with Grit and Wails. Each project includes resources, field definitions, and grit generate commands to get started immediately.',
  },
  '/docs/desktop/llm-reference': {
    title: 'Desktop LLM Reference',
    description:
      'The complete Grit Desktop reference for AI assistants and LLMs: architecture, Wails bindings, CLI commands, resource generation, field types, code markers, DataTable, FormBuilder, building executables, and the golden rules.',
  },

  // Mobile (Expo)
  '/docs/mobile/getting-started': {
    title: 'Getting Started with Mobile',
    description:
      'Prerequisites, scaffolding, and the development workflow for Grit mobile apps with Expo. Covers grit new --mobile, project structure, grit start expo, and the device-vs-emulator API URL matrix.',
  },
  '/docs/mobile/first-app': {
    title: 'Your First Mobile App',
    description:
      'Step-by-step tutorial: build a Notes app with Grit and Expo. Scaffold the project, generate a resource, migrate and seed, then run the generated CRUD screens on your phone with Expo Go.',
  },
  '/docs/mobile/resource-generation': {
    title: 'Mobile Resource Generation',
    description:
      'Deep dive into the six Expo files grit generate resource emits: the typed React Query hook, list/detail/create/edit screens, and the shared form. How belongs_to renders as a picker and file fields as native uploads.',
  },
  '/docs/mobile/building': {
    title: 'Building & Publishing',
    description:
      'Ship Grit mobile apps with EAS Build: configure eas.json, build iOS and Android binaries, submit to the App Store and Google Play, and push JavaScript-only OTA updates with EAS Update.',
  },
  '/docs/mobile/offline': {
    title: 'Offline & Caching',
    description:
      'How Grit mobile apps behave offline: React Query in-memory caching, SecureStore token persistence, fast-fail networking with token refresh, and how to layer on true offline-first support.',
  },

  '/docs/contributing/first-contribution': {
    title: 'Your first contribution',
    description:
      'Fix your first docs page, find a good first issue, and write an issue report a maintainer can act on. No template changes needed.',
  },

  // Changelog
  '/docs/changelog': {
    title: 'Changelog',
    description:
      'All notable changes to Grit: new features, bug fixes, and breaking changes for each release.',
  },

  // Course
  '/course': {
    title: 'Grit Fullstack Course',
    description:
      'Master fullstack development with Grit. Build 5 real-world apps, complete 50+ assignments, and learn Go, React, Next.js from zero to production.',
  },

  // Playground
  '/playground': {
    title: 'Go Playground',
    description:
      'Interactive Go code editor powered by the official Go Playground API. Write, run, and share Go code directly in your browser.',
  },
}

// Helper to generate Metadata for a doc page
export function getDocMetadata(path: string): Metadata {
  const page = docsMetadata[path]
  if (!page) return {}

  return {
    title: page.title,
    description: page.description,
    alternates: {
      canonical: `${base}${path}`,
    },
    openGraph: {
      title: `${page.title} | Grit`,
      description: page.description,
      url: `${base}${path}`,
      type: 'article',
    },
  }
}
