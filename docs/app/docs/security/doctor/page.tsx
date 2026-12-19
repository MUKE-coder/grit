import Link from 'next/link'
import { ArrowLeft, ArrowRight } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { DocsShell } from '@/components/docs/shell'
import { CodeBlock } from '@/components/code-block'
import { getDocMetadata } from '@/config/docs-metadata'

export const metadata = getDocMetadata('/docs/security/doctor')

const checks: { name: string; level: string; what: string }[] = [
  {
    name: 'encryption-key-unset',
    level: 'error',
    what: 'A model has an encrypted field and FIELD_ENCRYPTION_KEY is not set, so those columns are stored in the clear. Nothing fails: the write succeeds and the value is readable in the database.',
  },
  {
    name: 'encrypted-column-in-whitelist',
    level: 'warning',
    what: 'An encrypted column can be searched, sorted or filtered. Ciphertext differs on every write, so the query matches nothing.',
  },
  {
    name: 'owned-resource-unscoped',
    level: 'error',
    what: 'A resource with an owner that nothing scopes, or one method that lost its scoping while the others kept it. The list is the path people forget, and an export is the list without pages.',
  },
  {
    name: 'owner-settable-from-body',
    level: 'error',
    what: 'The create or update request accepts the owner column, so a caller can file a row under somebody else’s account.',
  },
  {
    name: 'resource-could-be-owned',
    level: 'warning',
    what: 'A resource references a user and is scoped to nobody, so every signed-in caller sees every row. Sometimes that is right, which is why it is a question.',
  },
  {
    name: 'tenant-package-missing',
    level: 'error',
    what: 'A model embeds tenant.Owned and the project has no internal/tenant to declare it, so nothing builds. Install the multitenant plugin, or take the embed off.',
  },
  {
    name: 'tenant-shared-resource',
    level: 'warning',
    what: 'The multitenant plugin is installed and a resource has no tenant.Owned, so its rows are shared across organizations.',
  },
  {
    name: 'pii-column-not-encrypted',
    level: 'warning',
    what: 'A column named like something that should not be readable in a database dump (an SSN, a card number, a diagnosis) is a plain column.',
  },
  {
    name: 'owned-resource-no-retention',
    level: 'warning',
    what: 'A resource owned by a user has no retention window, so its rows stay until someone deletes them or the user is erased. Often that is right, and then there is nothing to do. When a privacy policy promises they go after a fixed time, generate it with --retain.',
  },
  {
    name: 'owned-files-outlive-erasure',
    level: 'error',
    what: 'A resource owned by a user has a file column, and its erasure registration has no cleanup, so erasing the user deletes the row and leaves the file. Their own uploads already go with them; what survives is a file somebody else uploaded onto one of their rows, an administrator above all, because that uploads row is not theirs and the orphan sweep cannot see a file whose record has been deleted. Regenerating the resource writes the cleanup.',
  },
  {
    name: 'secret-column-not-declared',
    level: 'warning',
    what: 'A column named like a secret (anything ending in _token, _secret, _password, _api_key, a recovery phrase, a security answer) is sent in every response and can be filtered on. Declare it sensitive and the API stops returning it, the admin stops listing it, the export stops carrying it and an expression stops resolving it.',
  },
  {
    name: 'query-repeated-in-one-request',
    level: 'warning',
    what: 'The same query runs many times inside one request, which is what an N+1 looks like from the outside. The only check here that reads something a run produced: record a log with GRIT_QUERY_LOG=.grit/queries.jsonl while the app or its tests run, and this reads the file. Silent when there is none, and it says so when the log is older than the code.',
  },
  {
    name: 'generated-file-behind-its-source',
    level: 'warning',
    what: 'A model has changed since the files generated from it. grit sync keeps the shared types and Zod schemas honest; nothing kept the handler\u2019s create request, the service\u2019s writable columns or the admin form honest, so a column added to a model by hand left all three describing the model as it was, and the only symptom was that the value did not save. One finding per model, not one per file, and it says separately which of them you have edited, because regenerating those would take your work with them.',
  },
  {
    name: 'append-only-mutable-routes',
    level: 'error',
    what: 'An append-only resource still mounts PUT, PATCH or DELETE. The model and the database trigger refuse the write, so the endpoint can only fail.',
  },
  {
    name: 'outbox-topic-undelivered',
    level: 'warning',
    what: 'The project enqueues outbox messages on a topic no relay covers, so those rows stay pending forever. The event bus relays its own "event:" topics and leaves the rest to you.',
  },
  {
    name: 'studio-unprotected',
    level: 'error / warning',
    what: 'GORM Studio browses and edits every table. An error when it has no login at all, and when its password is still the default in production.',
  },
  {
    name: 'default-credentials',
    level: 'error / warning',
    what: 'Dashboard credentials still at their defaults, a JWT secret that is empty, a placeholder or under 32 characters, and an unkeyed security audit chain.',
  },
  {
    name: 'framework-library-behind',
    level: 'warning',
    what: 'Sentinel, GORM Studio or Pulse is below the version this CLI ships with, which for Sentinel means missing security fixes. grit upgrade raises them.',
  },
  {
    name: 'rate-limits-per-process',
    level: 'warning',
    what: 'Sentinel counts rate limits and lockouts in this process while Redis is configured, so each replica allows a client the full limit again.',
  },
  {
    name: 'public-allowlist-sensitive',
    level: 'warning',
    what: 'A --public allowlist publishes a column the generator holds back: a cost, a margin, a stock count, an internal note.',
  },
  {
    name: 'bool-default-true',
    level: 'error',
    what: 'A bool column with a database default of true, which can never be saved as false: GORM leaves a zero value out of the INSERT, the database fills in true, and the row is stored ticked with no error anywhere.',
  },
  {
    name: 'duplicate-unique-index',
    level: 'warning',
    what: 'One unique index declared twice on the same column, as uniqueIndex from the field modifier and a named composite that covers that column alone. AutoMigrate creates both and never drops one, so every insert writes a redundant B-tree.',
  },
  {
    name: 'checkout-trusts-body',
    level: 'error',
    what: 'A subscription checkout that reads trial_days or price_id out of the request body and hands them to Stripe unchecked, which lets a customer choose their own free trial length or subscribe to any recurring price in the Stripe account whose id they can name, including a retired one. Fixed in stripe plugin v1.4.0, which reads both off the plans table instead. Here because grit plugin update refuses to rewrite a handler it cannot vouch for, and that project keeps the old one.',
  },
  {
    name: 'sequence-first-use-race',
    level: 'error',
    what: 'A sequence counter that is created only when a row-level lock finds nothing. SELECT ... FOR UPDATE locks rows, so the first caller of a new counter wins and every other concurrent caller fails on the primary key: for a monthly counter that is the first number of every month. internal/sequence/sequence.go is written once and never refreshed, so grit upgrade is the only thing that fixes it.',
  },
  {
    name: 'sequence-import-gap',
    level: 'warning',
    what: 'A CSV importer inserting in batches under ON CONFLICT DO NOTHING while the model numbers a column in BeforeCreate. The hook runs before the insert reaches the database, so every row the database declines has already taken its number, and the series ends up with references belonging to rows that do not exist. grit upgrade carries the fix; this finds the hand-written importers it never looks at, and the projects whose numbering goes through a wrapper.',
  },
  {
    name: 'cors-origin-wildcard',
    level: 'error',
    what: 'A * in CORS_ORIGINS. It does not mean "allow everyone" here: origins are compared exactly and no browser sends an Origin of *, so the entry matches nothing and every cross-origin request is refused, including from your own frontend. Reported in every environment, because it is a broken policy rather than a weak one.',
  },
  {
    name: 'redis-off-in-deployment',
    level: 'warning',
    what: 'A deployed project with REDIS_URL empty while it has background jobs, cron, the realtime backplane or the response cache. An empty REDIS_URL is a deliberate setting and the right one on a laptop; in a deployment it means a queued email or a scheduled job is accepted and silently dropped, because the queue was never started.',
  },
  {
    name: 'storage-not-configured',
    level: 'error / warning',
    what: 'A STORAGE_DRIVER naming a backend with no bucket, or a driver this project does not have. Nothing fails at boot: the first upload is what discovers it, so it ships green and 500s on a user picking a file. A warning instead when a deployed project uses the local driver, where a redeploy replaces the container and takes every file with it while the rows still point at them.',
  },
  {
    name: 'mail-not-configured',
    level: 'warning',
    what: 'A deployed project whose RESEND_API_KEY is still the placeholder and whose SMTP_HOST is empty or Mailhog. Password reset and email verification are built in, so each one is accepted, queued, and fails in the worker where nobody is watching. The person sees "check your email" and waits.',
  },
  {
    name: 'plugin-file-missing',
    level: 'error',
    what: 'A file the plugin lockfile records as installed that is no longer on disk, which leaves the project between installed and removed: a mounted route can reference a handler that is gone. An edited file is not reported, because editing a plugin\'s file is allowed and the hashes exist so grit plugin update can tell the two apart.',
  },
  {
    name: 'sql-migration-unpaired',
    level: 'error / warning',
    what: 'A checked-in SQL migration with only one half, which stops grit migrate loading the directory at all. A warning when the up file changes the schema and the down file is empty, because that rolls back silently.',
  },
  {
    name: 'tenant-middleware-missing',
    level: 'error',
    what: 'A route group does not resolve the active organization, or resolves it after the permission gate, so a role held in one organization applies in another.',
  },
  {
    name: 'tenant-sso-no-organization',
    level: 'warning',
    what: 'A user provisioned by SSO or a social login joins no organization, so every tenant-owned list is empty for them.',
  },
  {
    name: 'database-not-durable',
    level: 'error',
    what: 'DB_PROVIDER is memory or sqlite while APP_ENV is production: a database that does not survive a restart, or one file on one machine that no second replica can read.',
  },
  {
    name: 'connection-pool-too-large',
    level: 'warning',
    what: 'DB_MAX_OPEN_CONNS times APP_INSTANCES is more than the database will give out, so a rolling deploy exhausts the connections rather than the replicas sharing them. Silent when a pooler is configured.',
  },
  {
    name: 'go-toolchain-vulnerable',
    level: 'warning',
    what: 'The Go on your PATH is older than the oldest patch of its minor without known standard-library vulnerabilities. The deployed image pins a safe Go, so this is about local test runs, grit start and desktop builds.',
  },
  {
    name: 'access-table-stale',
    level: 'warning',
    what: 'internal/access no longer matches the route files, so the routes screen and a Scout scan describe routes that have moved. grit routes --write brings it back.',
  },
  {
    name: 'pnpm-node-linker-missing',
    level: 'error',
    what: 'pnpm-workspace.yaml does not set nodeLinker, and pnpm 10 ignores .npmrc when a workspace file exists. Next then cannot resolve @swc/helpers and every page throws.',
  },
  {
    name: 'app-url-port-mismatch',
    level: 'warning',
    what: 'APP_URL has no port while APP_PORT is not 80 or 443, so every link the API builds (a reset link, an upload URL) points at a port nothing listens on.',
  },
  {
    name: 'api-address-mismatch',
    level: 'warning',
    what: 'A frontend\u2019s API_URL points at a port the API does not listen on, which reads as a frontend that cannot reach its backend for no apparent reason.',
  },
  {
    name: 'next-not-pinned',
    level: 'warning',
    what: 'Next is a range rather than an exact version, so an install can adopt a release published hours ago. One such release threw on every page.',
  },
  {
    name: 'ai-model-id-unresolvable',
    level: 'error',
    what: 'AI_GATEWAY_MODEL is not a model the gateway can resolve, so every AI request answers with a model error. Grit shipped such a default itself: anthropic/claude-sonnet-4-6, where the catalogue spells the minor with a dot.',
  },
  {
    name: 'next-public-not-a-build-arg',
    level: 'error',
    what: 'A NEXT_PUBLIC_ variable the app reads that its Dockerfile cannot accept, so the built image carries the development default. An error rather than a warning when NEXT_PUBLIC_STORAGE_URL is one of them: the CSP then permits only localhost, and every upload and every stored image is blocked with no HTTP status and nothing in any log.',
  },
  {
    name: 'route-declares-no-permission',
    level: 'error',
    what: 'A route you wrote that stands behind authentication and demands no permission, so any signed-in account can reach it. Forgetting a guard makes a route MORE permissive, which is why this is the mistake nothing complains about. Declare perm("x") on the route, or openToAnySignedIn("the reason") when the handler scopes every row to the caller. `grit routes --check` is the same question with an exit code, for CI.',
  },
  {
    name: 'docker-misses-workspace-packages',
    level: 'error',
    what: 'A packages/ member has its own node_modules and the builder stage does not copy it, so the image will not build. pnpm nests a dependency when two packages need different versions, and the failure is forty lines of type mismatch naming the same library twice, in a file you did not change.',
  },
]

export default function DoctorPage() {
  return (
    <DocsShell>
            {/* Header */}
            <div className="mb-10">
              <span className="tag-mono text-accent/80 mb-3 block">Security &amp; Testing</span>
              <h1 className="text-4xl font-bold tracking-tight mb-4">Project audit: grit doctor</h1>
              <p className="text-lg text-muted-foreground leading-relaxed">
                <code>grit doctor</code> reads your project and reports the mistakes that do not
                announce themselves. Every check exists because the mistake it finds was made once,
                in a real project, and cost something to find.
              </p>
            </div>

            <div className="prose-grit">
              <p>
                A build catches a type error. A test catches a wrong answer. Neither catches an
                encrypted column with no key, a list that was never scoped to its owner, or a
                database browser whose password is still <code>studio</code>. Those work, which is
                the problem.
              </p>

              <CodeBlock terminal code={`$ grit doctor

  45 checks over 0 resource(s)

  ✓ Nothing to report.`} />

              <p>
                That is a project with nothing to say about it, which is the point: a linter that
                cries wolf is a linter people turn off. That claim is checked rather than asserted:
                the docs workflow scaffolds a project on every change to these pages and runs this,
                which fails if anything is reported.
              </p>

              <CodeBlock terminal verify="doctor-clean" code={`grit doctor`} />

              <p>
                Here is the same command on an older project with ten resources:
              </p>

              <CodeBlock terminal code={`$ grit doctor

  45 checks over 10 resource(s)

  ✗ Product has encrypted fields, and FIELD_ENCRYPTION_KEY is not set in .env, so they are stored in the clear
      set FIELD_ENCRYPTION_KEY to 32 random bytes (openssl rand -base64 32), or set it in the deployment's environment
      (encryption-key-unset)
  ⚠ /studio still has its default password, and it can browse and edit every table
      set GORM_STUDIO_PASSWORD in .env: openssl rand -hex 16
      (studio-unprotected)
  ⚠ SENTINEL_AUDIT_KEY is not set, so the security audit log's chain is unkeyed
      set SENTINEL_AUDIT_KEY in .env: openssl rand -hex 32
      (default-credentials)
  ⚠ github.com/MUKE-coder/sentinel/v2 is at v2.2.1, below v2.5.0: security fixes from v2.2.2
      run grit upgrade, which raises it
      (framework-library-behind)

  1 error(s), 5 warning(s)`} />

              <p>
                Every finding names the check it came from, so you can talk about it, and a fix you
                can act on. The first one there is a real bug from a live test: the column was
                readable in Postgres and the API had answered 201.
              </p>

              {/* ── What it checks ─────────────────────────────── */}
              <h2 id="checks">What it checks</h2>
              <div className="rounded-lg border border-border/30 bg-card/30 overflow-hidden mb-6">
                <table className="w-full text-sm">
                  <thead>
                    <tr className="border-b border-border/30 bg-accent/20">
                      <th className="text-left px-4 py-2.5 font-medium text-foreground/80">Check</th>
                      <th className="text-left px-4 py-2.5 font-medium text-foreground/80">Level</th>
                      <th className="text-left px-4 py-2.5 font-medium text-foreground/80">What it means</th>
                    </tr>
                  </thead>
                  <tbody className="text-muted-foreground">
                    {checks.map((c) => (
                      <tr key={c.name} className="border-b border-border/20">
                        <td className="px-4 py-2.5 font-mono text-xs text-accent/60 align-top whitespace-nowrap">{c.name}</td>
                        <td className="px-4 py-2.5 text-xs align-top whitespace-nowrap">{c.level}</td>
                        <td className="px-4 py-2.5">{c.what}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>

              {/* ── In CI ─────────────────────────────── */}
              <h2 id="ci">In CI</h2>
              <p>
                <code>grit doctor</code> exits non-zero when anything is an error, and{' '}
                <code>--json</code> prints the report for a machine to read:
              </p>
              <CodeBlock language="yaml" filename=".github/workflows/ci.yml" code={`- name: Audit the project
  run: grit doctor`} />
              <CodeBlock terminal code={`$ grit doctor --json
{
  "Findings": [
    {
      "Level": "error",
      "Check": "encryption-key-unset",
      "Resource": "Product",
      "Message": "has encrypted fields, and FIELD_ENCRYPTION_KEY is not set in .env, so they are stored in the clear",
      "Fix": "set FIELD_ENCRYPTION_KEY to 32 random bytes (openssl rand -base64 32), or set it in the deployment's environment"
    }
  ],
  "Resources": ["Invoice", "Product"],
  "Checks": 13
}`} />

              {/* ── What it reads ─────────────────────────────── */}
              <h2 id="what-it-reads">What it reads, and what it does not</h2>
              <p>
                It reads your project: the models, handlers, services, routes, <code>.env</code> and{' '}
                <code>go.mod</code>. It connects to nothing, so it is safe to run anywhere and it
                cannot check what only the database knows.
              </p>
              <p>
                Two things follow from that. A deployment that sets its secrets outside{' '}
                <code>.env</code> will still be told the keys are missing, because from here they
                are. And only generated resources are audited: the framework&apos;s own tables are
                skipped, because a session row referencing a user is not a user-owned resource.
                Asked the loose way, every project reported four framework tables as
                possibly-owned, including a project with no resources of its own.
              </p>

              {/* ── Its first finding ─────────────────────────────── */}
              <h2 id="first-finding">Its first finding</h2>
              <p>
                Run against Grit&apos;s own test projects, the first thing it found was in the
                scaffold: every project shipped <code>GORM_STUDIO_PASSWORD=studio</code>, a known
                password on a tool that browses and edits every table, while the Sentinel and Pulse
                passwords beside it were generated per project. From v3.227.0 the Studio password is
                generated too, so a new project has nothing to report here, and an older one is told.
              </p>
            </div>

            {/* Nav */}
            <div className="flex items-center justify-between pt-6 mt-10 border-t border-border/30">
              <Button variant="ghost" size="sm" asChild className="text-muted-foreground/60 hover:text-foreground">
                <Link href="/docs/security/defenders-handbook" className="gap-1.5">
                  <ArrowLeft className="h-3.5 w-3.5" />
                  Defender&apos;s Handbook
                </Link>
              </Button>
              <Button variant="ghost" size="sm" asChild className="text-muted-foreground/60 hover:text-foreground">
                <Link href="/docs/testing" className="gap-1.5">
                  Performance &amp; Pentest Testing
                  <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              </Button>
            </div>
    </DocsShell>
  )
}
