import Link from 'next/link'
import { ArrowLeft, ArrowRight, Puzzle, RotateCcw, PackageCheck } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { DocsShell } from '@/components/docs/shell'
import { CodeBlock } from '@/components/code-block'

export const metadata = {
  title: 'Plugins — Grit',
  description:
    'What Grit plugins are: reversible code generation recorded in a lockfile. The plugin model, the CLI, the first-party catalog, and how removal is derived rather than written.',
  alternates: { canonical: 'https://gritframework.dev/docs/plugins/overview' },
}

export default function PluginsOverviewPage() {
  return (
    <DocsShell>
          <div className="mb-3 flex items-center gap-2">
            <Puzzle className="h-5 w-5 text-accent" />
            <span className="font-mono text-xs uppercase tracking-wider text-muted-foreground">
              Plugins
            </span>
          </div>

          <h1 className="mb-4 font-display text-4xl font-bold tracking-tight">
            Plugins
          </h1>
          <p className="mb-10 text-lg leading-relaxed text-muted-foreground">
            A Grit plugin generates real code into your repo — models, routes, pages, migrations —
            not a runtime dependency that hides in <code>node_modules</code>. And because every
            install is recorded, plugins do the one thing most plugin systems can&apos;t: cleanly
            uninstall.
          </p>

          {/* What a plugin is */}
          <h2 className="mb-4 mt-12 text-2xl font-semibold tracking-tight">What a plugin is</h2>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            Most frameworks extend through packages: you install one, it lives in your dependency
            folder, and at runtime it reaches in and registers itself. That&apos;s fine until you
            want to <em>see</em> what it did or <em>remove</em> it — the code isn&apos;t yours, it&apos;s
            behind a version number.
          </p>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            Grit plugins work the other way around. <code>grit plugin add multitenant</code> writes
            Go models, handlers, routes, admin pages and migrations directly into{' '}
            <code>apps/api</code>, <code>apps/admin</code> and the rest of your project. After it
            runs, the code is <strong>yours</strong>: read it, edit it, step through it in a
            debugger. There&apos;s no hidden runtime library deciding your app&apos;s behavior.
          </p>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            This is the same idea as <Link href="/docs/concepts/code-generation" className="text-accent hover:underline">code generation</Link>:{' '}
            <code>grit generate resource</code> gives you a model, a service, a handler and an admin
            page you own. A plugin is that, bigger and reusable — a packaged code generation.
          </p>

          {/* The lockfile */}
          <div className="my-8 rounded-xl border border-border bg-card/40 p-6">
            <div className="mb-2 flex items-center gap-2">
              <RotateCcw className="h-4 w-4 text-accent" />
              <span className="font-semibold">The part most systems can&apos;t do: uninstall</span>
            </div>
            <p className="mb-3 text-sm leading-relaxed text-muted-foreground">
              When a plugin runs, Grit records <strong>everything</strong> it did — every file it
              created and every injection it made — into a lockfile:
            </p>
            <CodeBlock language="text" code={`.grit/plugins.lock.json`} />
            <p className="mt-3 text-sm leading-relaxed text-muted-foreground">
              So removal isn&apos;t a second pile of code the author maintains — it&apos;s derived.{' '}
              <code>grit plugin remove</code> reads the lockfile and replays the install backwards:
              it deletes the files it added and reverts the injections, in reverse order. Commit the
              lockfile, and your plugins are as reversible as a git branch. A framework whose plugins
              publish migrations into your app can&apos;t cleanly reverse them — publishing is a
              one-way door. Grit&apos;s can, because the install is a recorded, replayable
              transaction.
            </p>
          </div>

          {/* CLI */}
          <h2 className="mb-4 mt-12 text-2xl font-semibold tracking-tight">The commands</h2>
          <CodeBlock language="bash" code={`grit plugin list                 # what's available
grit plugin search billing       # find one by what it does, not its name
grit plugin info impersonate     # what a plugin does before you run it
grit plugin add impersonate      # install (refuses to run on a dirty git tree)
grit plugin update impersonate   # take this CLI's version of the files it owns
grit plugin update --all         # every installed plugin
grit plugin remove impersonate   # replay the install backwards

grit plugin add github.com/you/grit-calendar        # a plugin that is not built in
grit plugin add github.com/you/grit-calendar#v1.2.0 # pinned to a tag
grit plugin update calendar --ref v1.3.0            # move that pin
grit plugin update calendar --from ../grit-calendar # read it from somewhere else`} />
          <p className="mt-4 leading-relaxed text-muted-foreground">
            <code>grit plugin add</code> refuses to run with uncommitted changes, so the diff it
            produces is always clean and reviewable. Read the diff, commit it, and it&apos;s part of
            your app like anything else.
          </p>

          <h2 className="mb-4 mt-12 text-2xl font-semibold tracking-tight">Keeping a plugin up to date</h2>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            A plugin gets fixes like everything else, and until <code>grit plugin update</code> those
            fixes reached nobody: <code>add</code> refuses once a plugin is installed, and remove
            then add loses your edits and re-inserts the patches at their markers, which moves them
            relative to code you have written since. That is not theory. Doing it to a shop built on
            Grit put the payment service below the code that constructs things from it, and the API
            stopped compiling.
          </p>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            So an update rewrites only what it can prove nobody has touched. Every file is
            fingerprinted when the plugin writes it: one whose fingerprint still matches is replaced,
            one that differs is left exactly as it is and named. Files the plugin has gained simply
            arrive, which is what most plugin releases are, and a patch already in place is never
            applied twice or moved. Nothing is ever deleted. <code>grit upgrade</code> runs this for
            every installed plugin, because a command nobody runs fixes nobody&apos;s project.
          </p>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            Two things it will not do quietly. A project installed before Grit recorded fingerprints
            cannot be vouched for at all, and there half an update is worse than none: the file a
            release adds is usually the one another file has to change to use, so the update stops,
            changes nothing, and tells you which files it cannot judge. And a file you have edited
            is never overwritten. Both are the same way out:
          </p>
          <CodeBlock language="bash" code={`grit plugin update stripe --overwrite   # take the plugin's version of everything
git diff                                # and read exactly what that did`} />

          <h2 className="mb-4 mt-12 text-2xl font-semibold tracking-tight">
            Plugins that are not built into the CLI
          </h2>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            A built-in plugin updates from the binary you are holding. A plugin installed from a
            repository or a directory has to be read again from wherever it came from, and until
            Grit v3.641.0 the lockfile never recorded that: it knew every file the plugin had
            written and not one thing about where they came from. So <code>update</code> refused,
            and the only way through was remove-then-add, which deletes every file the plugin owns
            before putting them back. That loses exactly the edits this command exists to protect,
            which is{' '}
            <a href="https://github.com/MUKE-coder/grit/issues/344" target="_blank"
            rel="noopener noreferrer">grit#344</a>, and it mattered most for a plugin somebody sells
            with a year of updates, where &quot;delete your files first&quot; cannot be the answer.
          </p>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            The lockfile records the URL, the ref and the commit now, so <code>update</code> clones
            it again and compares. It prints the commit it moved from and the one it moved to,
            because a plugin can ship a fix without changing its version, and
            &quot;already up to date&quot; over a set of files that were just rewritten is the one
            line somebody reads to decide whether to look at the diff.
          </p>
          <CodeBlock language="bash" code={`grit plugin update calendar
#   from https://github.com/you/grit-calendar.git
#   -> calendar (1.2.0 -> 1.2.1)
#      OK apps/api/internal/calendar/event.go
#      Left alone, because you have edited them since the plugin wrote them:
#        apps/api/internal/calendar/sync.go
#      a1b2c3d4 to e5f6a7b8`} />
          <p className="mt-4 mb-4 leading-relaxed text-muted-foreground">
            An update takes the tip of the ref it was installed from, and the commit is recorded for
            provenance rather than as a lock. Pinning the commit would make the command a no-op by
            default, which is not what anybody types it for. To hold a version still, install from a
            tag: the ref is remembered, so an update re-reads that tag and finds the same thing
            until you pass <code>--ref</code>.
          </p>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            <code>--from</code> points an update at a different place and records it, taking a
            repository URL or a directory. It is how you iterate on a plugin you are writing, how
            you move a project onto a fork, and the one-command repair for a project installed by a
            CLI older than v3.641.0, whose lockfile has no source to read:
          </p>
          <CodeBlock language="bash" code={`grit plugin update calendar --from ../grit-calendar
grit plugin update calendar --from github.com/you/grit-calendar#v2.0.0`} />
          <p className="mt-4 leading-relaxed text-muted-foreground">
            <code>grit upgrade</code> reads the recorded source too, which took one more release
            than it should have: there are two commands that update plugins, and v3.641.0 taught
            only the one people type less often. A test now reads both call sites, because a test
            per command passes while the pair is broken.
          </p>

          {/* Go module plugins */}
          <h2 className="mb-4 mt-12 text-2xl font-semibold tracking-tight">
            Go module plugins
          </h2>
          <p className="leading-relaxed text-muted-foreground">
            A second set lives at{' '}
            <a
              href="https://github.com/MUKE-coder/grit-plugins"
              className="text-accent hover:underline"
              target="_blank"
              rel="noreferrer"
            >
              github.com/MUKE-coder/grit-plugins
            </a>
            . These are ordinary Go modules rather than code generators, so they install with{' '}
            <code>go get</code> and you wire them into your routes yourself.
          </p>
          <CodeBlock language="bash" code={`go get github.com/MUKE-coder/grit-plugins/grit-websockets`} />
          <div className="mt-4 overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-border text-left">
                  <th className="py-2 pr-4 font-medium text-foreground">Module</th>
                  <th className="py-2 font-medium text-foreground">What it adds</th>
                </tr>
              </thead>
              <tbody className="text-muted-foreground">
                {[
                  ['grit-websockets', 'Realtime hub with rooms, presence and typing indicators'],
                  ['grit-notifications', 'In-app and push notifications with a delivery log'],
                  ['grit-search', 'Full-text search across resources'],
                  ['grit-stripe', 'Subscriptions, checkout and the webhook plumbing'],
                  ['grit-oauth', 'Sign in with Google, GitHub and friends'],
                  ['grit-i18n', 'Translated API messages and locale negotiation'],
                  ['grit-video', 'Video upload, transcode and playback'],
                  ['grit-export', 'Scheduled exports to CSV and XLSX'],
                  ['grit-conference', 'Audio and video rooms'],
                  ['grit-webhooks', 'The library behind the webhooks plugin above'],
                ].map(([name, what]) => (
                  <tr key={name} className="border-b border-border/50">
                    <td className="py-2 pr-4 font-mono text-xs text-foreground">{name}</td>
                    <td className="py-2">{what}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className="mt-4 leading-relaxed text-muted-foreground">
            <code>grit plugin list</code> prints these too, under a separate heading, so the
            command is a complete picture of what is available rather than of what it can
            install itself.
          </p>

          {/* Guarantees */}
          <h2 className="mb-4 mt-12 text-2xl font-semibold tracking-tight">
            What the installer guarantees
          </h2>
          <ul className="mb-4 space-y-3 leading-relaxed text-muted-foreground">
            <li className="flex gap-3">
              <PackageCheck className="mt-0.5 h-4 w-4 shrink-0 text-accent" />
              <span><strong>No overwrite.</strong> A plugin can&apos;t clobber a file that already exists — it creates, or it fails loudly.</span>
            </li>
            <li className="flex gap-3">
              <PackageCheck className="mt-0.5 h-4 w-4 shrink-0 text-accent" />
              <span><strong>A missing marker is an error.</strong> If an injection&apos;s anchor isn&apos;t found, the install stops rather than silently doing nothing.</span>
            </li>
            <li className="flex gap-3">
              <PackageCheck className="mt-0.5 h-4 w-4 shrink-0 text-accent" />
              <span><strong>No double install.</strong> Installing an already-installed plugin is refused.</span>
            </li>
            <li className="flex gap-3">
              <PackageCheck className="mt-0.5 h-4 w-4 shrink-0 text-accent" />
              <span><strong>Requirements both ways.</strong> A plugin&apos;s dependencies must be present to install it, and can&apos;t be removed while it&apos;s still installed.</span>
            </li>
          </ul>

          {/* The catalog */}
          <h2 className="mb-4 mt-12 text-2xl font-semibold tracking-tight">
            First-party plugins
          </h2>
          <p className="mb-6 leading-relaxed text-muted-foreground">
            The built-in catalog covers the big, opinionated pieces that don&apos;t belong in every
            app, and the small high-value features that the best admin ecosystems treat as add-ons.
          </p>
          <div className="grid gap-3 sm:grid-cols-2">
            {[
              { href: '/docs/plugins/multitenant', name: 'multitenant', desc: 'Organizations, per-org roles, and automatic query scoping that fails closed.' },
              { href: '/docs/plugins/mcp', name: 'mcp', desc: 'An MCP server for your app, so an agent works through the same permissions and audit trail a person does.' },
              { href: '/docs/plugins/impersonate', name: 'impersonate', desc: 'An admin signs in as another user, with an audit trail and one-click return.' },
              { href: '/docs/plugins/command-palette', name: 'command-palette', desc: '⌘K navigation across the admin. Frontend-only — touches no Go.' },
              { href: '/docs/plugins/saved-views', name: 'saved-views', desc: "Save a table's filters and sort as named, per-user views." },
            ].map((p) => (
              <Link
                key={p.href}
                href={p.href}
                className="group rounded-xl border border-border bg-card/40 p-4 transition-colors hover:border-accent/40"
              >
                <div className="mb-1 font-mono text-sm font-semibold text-foreground group-hover:text-accent">
                  {p.name}
                </div>
                <p className="text-sm leading-relaxed text-muted-foreground">{p.desc}</p>
              </Link>
            ))}
          </div>

          <p className="mt-8 leading-relaxed text-muted-foreground">
            Want to build one? See{' '}
            <Link href="/docs/plugins/authoring" className="text-accent hover:underline">
              Writing a plugin
            </Link>
            . Plugins are how Grit stays small at the core and still grows: the batteries every app
            needs are built in, and the bigger, opinionated pieces are plugins — real code, in your
            repo, that you can always take back out.
          </p>

          {/* Nav */}
          <div className="mt-14 flex items-center justify-between border-t border-border pt-6">
            <Button variant="ghost" asChild>
              <Link href="/docs/batteries/modules">
                <ArrowLeft className="mr-2 h-4 w-4" />
                Turning modules off
              </Link>
            </Button>
            <Button variant="ghost" asChild>
              <Link href="/docs/plugins/multitenant">
                Multi-tenancy plugin
                <ArrowRight className="ml-2 h-4 w-4" />
              </Link>
            </Button>
          </div>
    </DocsShell>
  )
}
