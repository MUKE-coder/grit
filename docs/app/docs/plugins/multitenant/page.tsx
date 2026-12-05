import Link from 'next/link'
import { ArrowLeft, ArrowRight, Building2, AlertTriangle, ShieldCheck } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { DocsShell } from '@/components/docs/shell'
import { CodeBlock } from '@/components/code-block'
import { PluginSteps, RelatedPlugins } from '@/components/plugin-detail'
import type { PluginStep, RelatedPlugin } from '@/components/plugin-detail'
import { MaturityBadge } from '@/components/maturity-badge'

export const metadata = {
  title: 'Multi-tenancy plugin: Grit',
  description:
    'Organizations, per-organization roles, and automatic query scoping that fails closed.',
  alternates: { canonical: 'https://gritframework.dev/docs/plugins/multitenant' },
}

const STEPS: PluginStep[] = [
  {
    title: 'Install it',
    run: 'grit plugin add multitenant',
    then: 'Writes the organization, membership and invitation models, the tenant package holding the GORM callbacks, and organization controls for generated clients.',
  },
  {
    title: 'Run the migration',
    run: 'cd apps/api && go run cmd/migrate/main.go',
    then: 'Applies the plugin models through Grit migration history. Existing tenant data is not moved or deleted.',
  },
  {
    title: 'Make a model tenant-owned',
    run: 'type Deal struct {\n	ID    string `gorm:"primarykey;size:36" json:"id"`\n	Title string `json:"title"`\n\n	tenant.Owned   // <- this line is the whole opt-in\n}',
    language: 'go',
    then: 'Embedding tenant.Owned adds OrgID and brings the model under scoping. Until a model has it, it stays shared across organisations, which is the right default for a currency table and the wrong one for a deal.',
  },
  {
    title: 'Migrate again, and backfill',
    run: 'cd apps/api && go run cmd/migrate/main.go',
    then: 'The new org_id column starts empty on existing rows, and an empty org_id matches no organisation. Rows that predate this are invisible to every scoped query until you give them one, so backfill before anybody looks.',
  },
  {
    title: 'Work in a different organisation',
    run: 'curl -H "X-Organization-ID: org_123" localhost:8080/api/v1/deals',
    then: 'The API resolves an organisation on its own, so this header is only needed to override which one. A caller who belongs to none fails closed with NO_ORGANIZATION rather than being answered with everything.',
  },
  {
    title: 'Run a scheduled job for every organisation',
    run: '// A sweep, with the organisation set on the context each call gets.\nreturn tenant.ForEach(ctx, db, func(ctx context.Context, orgID string) error {\n\treturn sendOverdueReminders(ctx, db)\n})',
    language: 'go',
    then: 'Active organisations only, soft-deleted ones skipped, in a stable order. Pass the ctx it hands you down into every query, or the query is unscoped or refused. One organisation failing does not stop the rest: the errors come back joined and each names its organisation, because a sweep that returns at the first error leaves everybody after it unprocessed and the only symptom is one customer whose reminders stopped. Pair it with notify.Once so a reminder is sent once per organisation rather than once in total.',
  },
  {
    title: 'Opt one query out, visibly',
    run: '// A platform-wide report, deliberately across organisations.\nvar total int64\ntenant.Unscoped(db).Model(&models.Deal{}).Count(&total)',
    language: 'go',
    then: 'Scoping is automatic so that forgetting is impossible; the escape hatch is explicit so that crossing tenants shows up in review. Read internal/tenant/tenant.go before using it.',
  },
]

const RELATED: RelatedPlugin[] = [
  { name: 'Impersonate', href: '/docs/plugins/impersonate', why: 'Once data is per-organisation, the fastest way to answer "what does this member actually see" is to be them for a minute.' },
  { name: 'Kanban boards', href: '/docs/plugins/kanban', why: 'Boards become per-organisation the moment Board, BoardColumn and BoardCard embed tenant.Owned. Nothing else changes.' },
  { name: 'Saved views', href: '/docs/plugins/saved-views', why: 'Views are already per-user; with organisations in play they are the natural way to keep one team\'s filters apart from another\'s.' },
]

export default function MultitenantPage() {
  return (
    <DocsShell>
          <div className="mb-3 flex items-center gap-2">
            <Building2 className="h-5 w-5 text-accent" />
            <span className="font-mono text-xs uppercase tracking-wider text-muted-foreground">
              Plugin
            </span>
          </div>

          <h1 className="mb-4 font-display text-4xl font-bold tracking-tight">
            Multi-tenancy
          </h1>
          <p className="mb-10 text-lg text-muted-foreground">
            One user, many organizations, a different role in each, with query
            scoping that can&apos;t be forgotten.
          </p>
          <MaturityBadge areas={['multitenancy']} />

          <div className="prose-grit">
            <CodeBlock language="bash" code={`grit plugin add multitenant
cd apps/api && go run cmd/migrate/main.go`} />

            <h2>Why a plugin</h2>
            <p>
              Most apps are single-tenant, and putting <code>org_id</code> on every table is
              a schema decision no framework should make for you. Install it when you need
              it.
            </p>

            <h2>Marking a model as tenant-owned</h2>
            <p>
              Embed <code>tenant.Owned</code>. That&apos;s what opts a table into isolation:
            </p>
            <CodeBlock language="go" code={`type Invoice struct {
    ID     string
    Amount int
    tenant.Owned   // adds OrgID + the index
}`} />

            <div className="not-prose my-5 rounded-xl border border-amber-500/30 bg-amber-500/[0.05] p-4 text-sm leading-relaxed">
              <p className="text-foreground">
                <strong className="text-amber-400">Generated resources are shared until you do this.</strong>
              </p>
              <p className="mt-2 text-muted-foreground">
                <code>grit generate resource</code> does not know this plugin is
                installed, so a model it writes has no <code>OrgID</code> and no
                scoping. That is the right default for a shared table like a country
                list, and the wrong one for anything belonging to a customer. Open the
                model and embed <code>tenant.Owned</code> for each resource that
                belongs to an organization, and remember it again after any{' '}
                <code>--force</code> regeneration.
              </p>
              <p className="mt-2 text-muted-foreground">
                Scoping applies per model, so a table without <code>OrgID</code> is
                simply never filtered. Nothing warns you: the endpoint works, returns
                rows, and returns everyone&apos;s.
              </p>
            </div>

            <p>Then just query normally: scoping is applied for you:</p>
            <CodeBlock language="go" code={`// Only the active organization's invoices.
db.WithContext(ctx).Find(&invoices)

// OrgID is stamped on insert; you never set it.
db.WithContext(ctx).Create(&Invoice{Amount: 100})`} />

            <div className="my-8 rounded-xl border border-accent/30 bg-accent/5 p-5">
              <div className="mb-2 flex items-center gap-2">
                <ShieldCheck className="h-4 w-4 text-accent" />
                <strong className="text-foreground">Scoping fails closed</strong>
              </div>
              <p className="mb-0 text-sm text-muted-foreground">
                A query against a tenant-owned model with <em>no</em> active organization
                returns an error. It does not quietly return every tenant&apos;s
                rows. Hand-written scoping fails the other way: forget one{' '}
                <code>WHERE</code> and you get a silent cross-tenant leak that no test
                catches, because the query returns <em>more</em> rows rather than failing.
              </p>
            </div>

            <h2>Cross-tenant work</h2>
            <p>
              Platform admin screens and background sweeps need to see everything. Opt out
              explicitly, so each call is deliberate and greppable:
            </p>
            <CodeBlock language="go" code={`tenant.Unscoped(db).Find(&allInvoices)`} />

            <h2>How the active organization is chosen</h2>
            <p>
              The server decides, in this order: the <code>X-Organization-ID</code> header when
              the request carries one, the user&apos;s only organization, then the one they were
              working in most recently. A client that has stored nothing still gets an
              organization, which is why the header is an override rather than a requirement.
            </p>
            <p>
              Opening one organization&apos;s own record does not change which one is active for
              the requests after it. Reading an organization is not switching to it.
            </p>
            <p>
              <strong>No subdomains</strong>: they force DNS and TLS decisions on every
              deployment and make local development awkward.
            </p>
            <CodeBlock language="bash" code={`curl https://api.example.com/api/invoices \\
  -H "Authorization: Bearer ..." \\
  -H "X-Organization-ID: 01H..."`} />
            <p>
              Membership is <strong>always verified against the database</strong>. Trusting
              the header alone would let any signed-in user read another tenant&apos;s data
              by editing one request header.
            </p>
            <p>
              Requesting an organization you don&apos;t belong to returns <code>404</code>,
              not <code>403</code>. A 403 confirms it exists and lets an attacker
              enumerate tenants.
            </p>

            <h2>When there is no active organization</h2>
            <p>
              A tenant-owned row cannot be read or written without one, and the scoping
              callback fails closed rather than guessing. The caller is told so:{' '}
              <code>400</code> with <Link href="/docs/backend/errors">the code</Link>{' '}
              <code>NO_ORGANIZATION</code>, which happens when they belong to no
              organization, or to several and named none.
            </p>
            <CodeBlock
              language="json"
              filename="400 Bad Request"
              code={`{
  "error": {
    "code": "NO_ORGANIZATION",
    "message": "no active organization: the account is a member of none, or this context was built without one"
  }
}`}
            />
            <p>
              Until v3.233.0 this arrived as a 500 saying &quot;Failed to fetch deals&quot;,
              because the error reached the generic handler and nothing knew what it meant.
            </p>

            <h2>Roles per organization</h2>
            <p>
              Membership carries a role, so somebody can be an editor in one organization and
              a viewer in another. It reuses the{' '}
              <Link href="/docs/security/authorization">roles</Link> you already have, with no
              parallel permission system.
            </p>
            <CodeBlock
              language="bash"
              code={`# Give Dave the "Deal Closer" role, in this organization only
curl -X POST https://api.example.com/api/v1/organizations/01H.../members \\
  -H "Authorization: Bearer ..." \\
  -d '{"user_id": "01H...", "role_id": "01H..."}'`}
            />
            <p>
              The semantics, because they are a choice: an organization role <strong>adds</strong>{' '}
              permissions inside that organization. Platform roles, the ones assigned with{' '}
              <code>PUT /users/:id/roles</code>, stay global. So an organization can grant but
              cannot take away, and a project with no membership roles behaves exactly as it did.
            </p>
            <p>
              This is what v3.233.0 fixed: the membership role was stored, put on the request
              context, and read by nothing, so being an administrator of one organization meant
              being one in every organization you belonged to.
            </p>

            <h2>Single sign-on does not join an organization</h2>
            <p>
              A user provisioned by SSO or a social login belongs to no organization, so every
              tenant-owned endpoint answers <code>NO_ORGANIZATION</code> for them until somebody
              puts them in one. That is deliberate: which organization a new user joins is a
              policy the framework cannot guess, and guessing would be a cross-tenant bug rather
              than a convenience. Map it where you know it, from the email domain, the SSO
              connection, or a group the identity provider releases.{' '}
              <code>grit doctor</code> reminds you when both are present.
            </p>

            <h2>Adding it</h2>
            <p>
              <code>grit new &lt;name&gt; --multitenant</code> at scaffold time, or{' '}
              <code>grit plugin add multitenant</code> in a project that already exists. Both go
              through the same install, so they write the same project.
            </p>
            <p>
              Either way, nothing is scoped until you say which models are owned. Add{' '}
              <code>tenant.Owned</code> to a model, or generate it with{' '}
              <code>--tenant-owned</code>. That is deliberate: putting <code>org_id</code> on
              every table is a schema decision no framework should make for you, and a model
              that is shared on purpose (a currency table, a country list) would be the thing
              it broke.
            </p>

            <h2>Choosing the active organization</h2>
            <p>
              A client sends <code>X-Organization-ID</code> only for a choice somebody
              deliberately made. Every other request names none and the server resolves it, so a
              user who has never chosen never sends the header at all.
            </p>
            <p>
              A user who belongs to two gets a switcher in the web and Expo mobile clients, and in the admin panel where a platform screen needs to know which organization it is acting on.
              It renders nothing below two organizations, so a single-tenant project looks as it
              did. Switching clears the React Query cache rather than invalidating it: an
              invalidated query serves its old data while it refetches, and that data belongs to
              the organization being left.
            </p>
            <p>
              The header itself is the framework&apos;s, in <code>lib/active-org.ts</code> and
              the <code>api-core</code> interceptor, and it is present in every project whether
              or not the plugin is. It sends nothing until something sets a value, so a
              single-tenant project carries a few inert lines and nothing else.
            </p>

            <h2>Onboarding, members and invitations</h2>
            <p>
              Create an organization and manage it from the account area of the web app, at
              <code>/account/organization</code>: profile, logo, invitations, members and
              role labels all live there. Tenant users never need the platform admin panel,
              which also carries the system tools. Invitations expire after seven days by default;
              set <code>GRIT_ORG_INVITATION_TTL</code> to a duration from <code>1h</code> to{' '}
              <code>720h</code> to change that. Re-sending rotates the single-use token, while
              revoking invalidates it immediately. The API stores a token hash, not the token.
            </p>
            <p>
              The accept page carries the whole flow. It asks a public preview endpoint what the
              link is, then offers the right action: sign in with the invited address, create the
              account there (the email is fixed to the invitation), verify the address, or accept.
              A link opened while signed in as somebody else says so and offers to switch. Nobody
              needs to find a separate login page first, and a person with no account is not left
              at a dead end.
            </p>
            <p>
              Accepting requires a verified address and is idempotent: a second click, or a return
              after the first request already added the member, lands in the organization instead
              of answering invalid. A spent link is only a way back in for the person it added.
              Delivery uses the project&apos;s configured mail service. Set <code>GRIT_WEB_URL</code>
              {' '}when the web app is hosted at a different origin from the API.
            </p>
            <p>
              Organization owners can manage members, transfer ownership, edit the visible
              Owner, Admin and Member labels, and archive or restore an organization. Labels
              never change the underlying role identifiers or permissions. Archiving suspends
              access while retaining tenant-owned data. The database remains shared; only
              models embedding <code>tenant.Owned</code> are scoped.
            </p>

            <h2>The organization profile</h2>
            <p>
              The settings screen edits the organization&apos;s identity and, when the project
              needs them, its legal and postal details: name, slug, description, website, logo,
              legal name, tax id, tax country, address, city, region, postal code and country.
              Only the name is required. The fields are optional storage, not behaviour: a
              single-tenant-style project that never fills them behaves exactly as before.
            </p>
            <p>
              The slug is editable and checked against the database before saving; the same
              check backs a live availability endpoint for the form. Creating two organizations
              with the same name no longer fails, because the second gets a suffixed slug
              (<code>acme</code>, <code>acme-2</code>). A tax id is unique across organizations,
              stored normalized in upper case, and empty values are stored as <code>NULL</code>
              so organizations without one do not collide.
            </p>
            <p>
              The logo is uploaded through the API and stored by the project&apos;s configured
              storage driver, the same one every other upload uses. It appears in the
              organization switcher on the admin, web and mobile clients, and as a preview in
              the settings form. PNG, JPEG, WebP and GIF up to 2 MB are accepted; the type is
              sniffed from the bytes rather than trusted from the request.
            </p>

            <h2>An organization has roles of its own</h2>
            <p>
              A role&apos;s name is unique per owner, not across the platform, so two customers
              can each have an &quot;Accountant&quot; and an edit by one does not change the
              other&apos;s permissions. A role with an empty <code>owner_org_id</code> is the
              platform&apos;s; one carrying an organization&apos;s id belongs to that
              organization, is listed only through that organization&apos;s endpoint, and cannot
              be read, edited or handed out by anybody else.
            </p>
            <p>
              Who may author one: the organization&apos;s owner, a platform administrator, or a
              member holding <code>orgroles.manage</code>. Who may change the membership: the
              same three, with <code>orgmembers.manage</code>. Nothing grants either by default,
              so until the owner authors such a role only they can do these things, which is the
              safe default rather than the convenient one.
            </p>

            <h2>What an organization&apos;s role may hold</h2>
            <p>
              Never <code>*</code>, and never the platform&apos;s own administration:{' '}
              <code>users.</code>, <code>roles.</code>, <code>settings.</code>,{' '}
              <code>apikeys.</code>, <code>audit.</code> and the rest. A membership role&apos;s
              grants are merged into every request made with that organization active, and the
              platform&apos;s routes check the permission key rather than who owns the role, so
              one of those in a customer&apos;s role is that customer reading everybody&apos;s
              data.
            </p>
            <p>
              Beyond that, the ceiling is the author&apos;s own grants, with one widening for the
              owner, who holds no role by default and would otherwise be refused every role they
              tried to write. An owner may hand out a permission they do not hold when the model
              behind it is tenant-owned: the tenant callback scopes it to the organization in the
              request, so a member holding it sees their own rows. On a model with no{' '}
              <code>org_id</code> the identical grant hands them every organization&apos;s rows,
              so it is refused, and the refusal says which model and what to do about it. The
              schema is the only thing that knows the difference, so the schema is what gets
              asked.
            </p>

            <h2>Endpoints</h2>
            <CodeBlock language="text" code={`GET    /api/organizations                       orgs you belong to
POST   /api/organizations                       create (you become owner)
GET    /api/organizations/archived              archived orgs you own
GET    /api/organizations/:id                   profile, any member
PATCH  /api/organizations/:id                   owner or platform admin
GET    /api/organizations/slug-availability     live slug check
POST   /api/organizations/:id/logo              multipart image
DELETE /api/organizations/:id/logo
GET    /api/organizations/:id/members
POST   /api/organizations/:id/members
DELETE /api/organizations/:id/members/:userId
POST   /api/organizations/:id/invitations       invite by email
GET    /api/organizations/:id/invitations       list pending invitations
POST   /api/organizations/:id/invitations/:invitationId/resend
DELETE /api/organizations/:id/invitations/:invitationId
GET    /api/organization-invitations/preview    public; token is the credential
POST   /api/organization-invitations/accept     verified email required
PATCH  /api/organizations/:id/role-labels
POST   /api/organizations/:id/transfer-owner
POST   /api/organizations/:id/archive
POST   /api/organizations/:id/restore

GET    /api/organizations/:id/roles             any member may read
POST   /api/organizations/:id/roles             owner, admin, or orgroles.manage
PUT    /api/organizations/:id/roles/:roleId
DELETE /api/organizations/:id/roles/:roleId     refused while anybody holds it`} />

            <div className="my-8 rounded-xl border border-amber-500/30 bg-amber-500/5 p-5">
              <div className="mb-2 flex items-center gap-2">
                <AlertTriangle className="h-4 w-4 text-amber-500" />
                <strong className="text-foreground">Adding this to an existing app</strong>
              </div>
              <p className="mb-0 text-sm text-muted-foreground">
                Existing rows have no <code>org_id</code>. Before adding{' '}
                <code>tenant.Owned</code> to a model that already has data, create a default
                organization and backfill it, or those rows become invisible
                to every scoped query.
              </p>
            </div>
          </div>

          <PluginSteps steps={STEPS} intro={'Taking a single-tenant project to one where a user belongs to several organisations and holds a different role in each. Nothing is scoped until you say which models are owned, which is step 3.'} />

          <RelatedPlugins items={RELATED} />

          <div className="mt-12 flex items-center justify-between border-t border-border/40 pt-6">
            <Button asChild variant="ghost">
              <Link href="/docs/plugins/authoring">
                <ArrowLeft className="mr-2 h-4 w-4" />
                Plugins
              </Link>
            </Button>
            <Button asChild variant="ghost">
              <Link href="/docs/security/authorization">
                Roles &amp; Permissions
                <ArrowRight className="ml-2 h-4 w-4" />
              </Link>
            </Button>
          </div>
    </DocsShell>
  )
}
