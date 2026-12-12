import Link from 'next/link'
import { ArrowLeft, ArrowRight, Activity, Bug, FileCheck } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { DocsShell } from '@/components/docs/shell'
import { CodeBlock } from '@/components/code-block'
import { LaneFlow } from '@/components/lane-flow'
import { getDocMetadata } from '@/config/docs-metadata'

export const metadata = getDocMetadata('/docs/testing')

export default function TestingPage() {
  return (
    <DocsShell>
            <div className="mb-10">
              <span className="tag-mono text-accent/80 mb-3 block">Testing</span>
              <h1 className="text-4xl font-bold tracking-tight mb-4">
                Performance &amp; Security Testing
              </h1>
              <p className="text-lg text-muted-foreground leading-relaxed">
                How to run load tests with k6 and a methodology-driven penetration
                test against a Grit app. Both produce evidence — a before/after latency
                graph, a list of closed vulnerabilities — that&apos;s exactly what serious
                clients pay a premium for.
              </p>
              <LaneFlow
                id="testing-svc"
                lanes={['Test a Grit app', 'Evidence clients pay for']}
                nodes={[
                  { id: 'load', lane: 0, row: 0, title: 'Load test', sub: 'latency under load', tone: 'cyan' },
                  { id: 'sec', lane: 0, row: 1, title: 'Security scan', sub: 'vulnerabilities', tone: 'rose' },
                  { id: 'graph', lane: 1, row: 0, title: 'Latency graph', sub: 'before / after', tone: 'blue' },
                  { id: 'vulns', lane: 1, row: 1, title: 'Closed vulns', sub: 'report', tone: 'green' },
                ]}
                edges={[
                  { from: 'load', to: 'graph', label: 'produces', tone: 'blue' },
                  { from: 'sec', to: 'vulns', label: 'produces', tone: 'green' },
                ]}
                legend={[{ tone: 'cyan', label: 'Performance' }, { tone: 'rose', label: 'Security' }]}
                caption="Load and security tests both produce hard evidence — the deliverables clients pay a premium for"
              />
            </div>

            <div className="rounded-lg border border-accent/20 bg-accent/5 p-4 mb-8">
              <p className="text-sm text-muted-foreground leading-relaxed">
                <strong className="text-foreground">Go deeper:</strong> the{' '}
                <Link href="/courses/testing" className="text-accent hover:underline">Testing Your Grit App</Link>{' '}
                course walks through Go, Vitest and Playwright suites end to end.
              </p>
            </div>

            <div className="prose-grit">
              {/* ── 1. PERFORMANCE TESTING ─────────────────────────────────── */}
              <h2 id="performance-testing" className="flex items-center gap-2">
                <Activity className="h-5 w-5 text-accent" />
                Performance testing with k6
              </h2>
              <p>
                Every fresh Grit project ships a complete k6 suite in
                <code> tests/k6/</code> covering the six load-test types: smoke,
                average-load, stress, spike, soak, breakpoint. They share a single user
                journey via <code>tests/k6/lib/common.js</code> — edit the journey once,
                reshape the load profile per test.
              </p>

              <h3 id="install-k6" className="mt-6">Install k6</h3>
              <CodeBlock language="bash" code={`# macOS
brew install k6

# Linux (Debian/Ubuntu)
sudo gpg -k && sudo gpg --no-default-keyring \\
  --keyring /usr/share/keyrings/k6-archive-keyring.gpg \\
  --keyserver hkp://keyserver.ubuntu.com:80 \\
  --recv-keys C5AD17C747E3415A3642D57D77C6C491D6AC1D69
echo "deb [signed-by=/usr/share/keyrings/k6-archive-keyring.gpg] https://dl.k6.io/deb stable main" \\
  | sudo tee /etc/apt/sources.list.d/k6.list
sudo apt-get update && sudo apt-get install k6

# Windows
winget install k6`} />

              <h3 id="six-test-types" className="mt-6">The six test types — when to run each</h3>
              <div className="overflow-x-auto my-4">
                <table className="w-full text-sm border-collapse">
                  <thead>
                    <tr className="border-b border-border/40">
                      <th className="text-left px-4 py-2 font-medium">Type</th>
                      <th className="text-left px-4 py-2 font-medium">Question it answers</th>
                      <th className="text-left px-4 py-2 font-medium">When</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr className="border-b border-border/20">
                      <td className="px-4 py-2.5 font-mono text-xs">smoke.js</td>
                      <td className="px-4 py-2.5">Script + system handle minimal load?</td>
                      <td className="px-4 py-2.5">Every PR (CI gate)</td>
                    </tr>
                    <tr className="border-b border-border/20">
                      <td className="px-4 py-2.5 font-mono text-xs">average-load.js</td>
                      <td className="px-4 py-2.5">Normal expected traffic behaviour?</td>
                      <td className="px-4 py-2.5">Every PR (CI gate)</td>
                    </tr>
                    <tr className="border-b border-border/20">
                      <td className="px-4 py-2.5 font-mono text-xs">stress.js</td>
                      <td className="px-4 py-2.5">Failure mode at the limit?</td>
                      <td className="px-4 py-2.5">Before launch</td>
                    </tr>
                    <tr className="border-b border-border/20">
                      <td className="px-4 py-2.5 font-mono text-xs">spike.js</td>
                      <td className="px-4 py-2.5">Survive a sudden surge + recover?</td>
                      <td className="px-4 py-2.5">Before launch</td>
                    </tr>
                    <tr className="border-b border-border/20">
                      <td className="px-4 py-2.5 font-mono text-xs">soak.js</td>
                      <td className="px-4 py-2.5">Memory leaks / resource creep over hours?</td>
                      <td className="px-4 py-2.5">Before major releases</td>
                    </tr>
                    <tr>
                      <td className="px-4 py-2.5 font-mono text-xs">breakpoint.js</td>
                      <td className="px-4 py-2.5">Exact capacity — VU count at failure?</td>
                      <td className="px-4 py-2.5">Capacity planning</td>
                    </tr>
                  </tbody>
                </table>
              </div>

              <h3 id="run-tests" className="mt-6">Run a test</h3>
              <CodeBlock language="bash" code={`# 1. Start the API (in another terminal)
grit start server

# 2. Run any test
export BASE_URL=http://localhost:8080
k6 run tests/k6/smoke.js              # 30s — does it work?
k6 run tests/k6/average-load.js       # 9m — baseline at 100 VUs
k6 run tests/k6/stress.js             # 9m — 4× load
k6 run tests/k6/spike.js              # 4m — 50 → 1000 → 50
k6 run tests/k6/breakpoint.js         # 1h — slow ramp to 5000
k6 run tests/k6/soak.js               # 4h — overnight`} />

              <h3 id="ci-gate" className="mt-6">Wire smoke + average-load into CI</h3>
              <p>
                k6 exits non-zero when a threshold breaches — that&apos;s how it gates the
                pipeline. Add a job to your workflow:
              </p>
              <CodeBlock filename=".github/workflows/perf.yml" code={`name: perf
on: [pull_request]
jobs:
  k6:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - name: Build and start API
        run: |
          go build -o /tmp/server .
          /tmp/server &
          sleep 5
      - uses: grafana/setup-k6-action@v1
      - name: Smoke + average-load
        env:
          BASE_URL: http://localhost:8080
        run: |
          k6 run tests/k6/smoke.js
          k6 run tests/k6/average-load.js`} />

              <h3 id="reading-results" className="mt-6">Reading the result</h3>
              <p>
                Open <code>/pulse/ui/</code> in another tab during the run — Pulse shows
                you live request traces and DB query timings so you can see the bottleneck
                appear in real time. Look for:
              </p>
              <ul className="list-disc pl-6 my-3">
                <li><strong>Smoke</strong>: must always pass. Failure = the script is broken, not the system.</li>
                <li><strong>Average-load</strong>: p95 ≤ 500 ms and error-rate ≤ 1% is the default SLO. Loosen / tighten in <code>lib/common.js</code>.</li>
                <li><strong>Stress</strong>: graceful degradation (latency climbs, errors stay low) vs collapse (error spike). The former is fine; the latter needs work.</li>
                <li><strong>Spike</strong>: the recovery curve is the answer. p95 must return to baseline within ~1 min after the surge.</li>
                <li><strong>Soak</strong>: a slowly tilting latency line over 4h = memory leak or unclosed connections. Check Pulse&apos;s runtime metrics for steady memory growth.</li>
                <li><strong>Breakpoint</strong>: the VU count at which thresholds first breach is your real capacity. Plan launches at 50% of this.</li>
              </ul>

              {/* ── 2. SECURITY / PENTEST ──────────────────────────────────── */}
              <h2 id="security-testing" className="flex items-center gap-2 mt-12">
                <Bug className="h-5 w-5 text-accent" />
                Security testing — the pentest methodology
              </h2>

              <div className="p-4 rounded-lg border border-danger/30 bg-danger/5 my-4">
                <p className="text-sm text-foreground/90 mb-0">
                  <strong className="text-danger">Only test what you&apos;re authorised to test.</strong>
                  Techniques are identical for attack and defence — the line between
                  &quot;security professional&quot; and &quot;criminal&quot; is the signed scope. Practise
                  on your own apps, OWASP Juice Shop, PortSwigger labs, HackTheBox.
                  Anything else is a crime in most countries, regardless of intent.
                </p>
              </div>

              <h3 id="five-phases" className="mt-6">The five-phase methodology</h3>
              <p>
                Follow these in order, every time. The methodology (not the tools) is
                what makes a pentest thorough and repeatable.
              </p>

              <ol className="list-decimal pl-6 my-3 space-y-1">
                <li><strong>Scope &amp; authorisation</strong> — signed scope + rules of engagement before anything technical.</li>
                <li><strong>Recon &amp; mapping</strong> — passive (OSINT, Shodan) + active (Nmap, Burp + ffuf).</li>
                <li><strong>Vulnerability discovery</strong> — automated scan + manual testing of logic &amp; access control.</li>
                <li><strong>Exploitation</strong> — prove impact with the minimum necessary; chain low-sev findings into bigger ones.</li>
                <li><strong>Reporting &amp; remediation</strong> — CVSS-scored report with reproduction steps + fixes.</li>
              </ol>

              <h3 id="toolkit" className="mt-6">The toolkit</h3>
              <div className="overflow-x-auto my-4">
                <table className="w-full text-sm border-collapse">
                  <thead>
                    <tr className="border-b border-border/40">
                      <th className="text-left px-4 py-2 font-medium">Tool</th>
                      <th className="text-left px-4 py-2 font-medium">For</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr className="border-b border-border/20">
                      <td className="px-4 py-2.5 font-mono text-xs">Burp Suite (Community)</td>
                      <td className="px-4 py-2.5">Intercepting proxy — see / replay / modify every request. The center of any web pentest.</td>
                    </tr>
                    <tr className="border-b border-border/20">
                      <td className="px-4 py-2.5 font-mono text-xs">Nmap</td>
                      <td className="px-4 py-2.5">Port + service scanning — what&apos;s exposed.</td>
                    </tr>
                    <tr className="border-b border-border/20">
                      <td className="px-4 py-2.5 font-mono text-xs">ffuf / Gobuster</td>
                      <td className="px-4 py-2.5">Content discovery — brute-force hidden directories &amp; endpoints.</td>
                    </tr>
                    <tr className="border-b border-border/20">
                      <td className="px-4 py-2.5 font-mono text-xs">sqlmap</td>
                      <td className="px-4 py-2.5">Automate SQL-injection detection + exploitation safely.</td>
                    </tr>
                    <tr className="border-b border-border/20">
                      <td className="px-4 py-2.5 font-mono text-xs">Nuclei</td>
                      <td className="px-4 py-2.5">Template-based vuln scanning against a huge community library.</td>
                    </tr>
                    <tr>
                      <td className="px-4 py-2.5 font-mono text-xs">govulncheck + pnpm audit</td>
                      <td className="px-4 py-2.5">Supply chain — already wired into <code>.github/workflows/security.yml</code>.</td>
                    </tr>
                  </tbody>
                </table>
              </div>

              <h3 id="pentest-grit-app" className="mt-6">Running a pentest against a Grit app — what to test</h3>
              <p>
                Map each OWASP Top 10:2025 category to a concrete test against the
                generated API. Cross-reference defences on the
                {' '}<Link href="/docs/security" className="text-accent hover:underline">Security Guide</Link>{' '}
                page.
              </p>

              <h4 className="mt-4">Broken Access Control / IDOR (A01)</h4>
              <CodeBlock language="bash" code={`# Login as user A
TOKEN_A=$(curl -s -X POST http://localhost:8080/api/auth/login \\
  -H 'Content-Type: application/json' \\
  -d '{"email":"a@example.com","password":"password"}' | jq -r '.data.tokens.access_token')

# Create an invoice
INV_ID=$(curl -s -X POST http://localhost:8080/api/invoices \\
  -H "Authorization: Bearer $TOKEN_A" \\
  -d '{"amount":100}' | jq -r '.data.id')

# Now login as user B and try to read user A's invoice
TOKEN_B=$(curl -s -X POST http://localhost:8080/api/auth/login \\
  -H 'Content-Type: application/json' \\
  -d '{"email":"b@example.com","password":"password"}' | jq -r '.data.tokens.access_token')

curl -s http://localhost:8080/api/invoices/$INV_ID \\
  -H "Authorization: Bearer $TOKEN_B"
# Expected: 404 (NOT 403, NOT 200). authz.MustOwn returns 404 so existence
# of A's invoice doesn't leak to B.`} />

              <h4 className="mt-4">SQL Injection (A05)</h4>
              <CodeBlock language="bash" code={`# Try classic payloads on any parameter that hits the DB
curl "http://localhost:8080/api/users?email=' OR '1'='1"
curl "http://localhost:8080/api/users?email=admin' --"
# Expected: 200 with a normal (empty) response. GORM parameterises so the
# input is interpreted as data, never SQL.

# Time-based blind probe
curl "http://localhost:8080/api/users?email=' OR pg_sleep(5)--"
# Expected: response in <100ms (no delay). The DB never sees the payload as SQL.`} />

              <h4 className="mt-4">XSS (A05)</h4>
              <CodeBlock language="bash" code={`# Try stored XSS via a field that's later rendered
curl -X POST http://localhost:8080/api/blogs \\
  -H "Authorization: Bearer $TOKEN_ADMIN" \\
  -d '{"title":"<script>alert(1)</script>","content":"x"}'

# View the blog in the SPA. React escapes by default → the script tag
# renders as text. The CSP header blocks inline script as a 2nd layer.
# Check the response headers:
curl -I http://localhost:8080/ | grep -i content-security
# Expected: Content-Security-Policy: default-src 'self'; script-src 'self'; ...`} />

              <h4 className="mt-4">SSRF (A01 — 2025)</h4>
              <CodeBlock language="bash" code={`# Try to make the server fetch the AWS metadata endpoint via any feature
# that fetches user-provided URLs (webhook delivery, image-from-URL, etc).
curl -X POST http://localhost:8080/api/webhooks/dispatch \\
  -H "Authorization: Bearer $TOKEN" \\
  -d '{"url":"http://169.254.169.254/latest/meta-data/iam/security-credentials/"}'

# Expected: 400 with "URL not allowed". internal/safefetch blocks the
# request at validation AND re-blocks at TCP-connect time if DNS rebinds.`} />

              <h4 className="mt-4">Authentication brute force (A07)</h4>
              <CodeBlock language="bash" code={`# Hammer the login endpoint
for i in $(seq 1 20); do
  curl -s -X POST http://localhost:8080/api/auth/login \\
    -H 'Content-Type: application/json' \\
    -d '{"email":"victim@example.com","password":"guess'$i'"}'
done
# Expected after ~5 attempts: 429 "Rate limited" (Sentinel's per-route limit).
# After more attempts at the same email: the account locks (AuthShield).`} />

              <h4 className="mt-4">Misconfiguration / verbose errors (A02)</h4>
              <CodeBlock language="bash" code={`# Probe for verbose error pages
curl http://localhost:8080/api/this-route-does-not-exist
curl http://localhost:8080/api/users/invalid-uuid

# Expected: generic error JSON, no stack trace, no DB driver names.
# Also check the security headers are set:
curl -I http://localhost:8080/api/health | grep -iE 'x-frame|x-content|content-security|strict-transport|referrer'`} />

              {/* ── 3. AUDIT REPORT ─────────────────────────────────────────── */}
              <h2 id="audit-report" className="flex items-center gap-2 mt-12">
                <FileCheck className="h-5 w-5 text-accent" />
                The audit report — what to deliver
              </h2>
              <p>
                A polished, CVSS-scored, evidence-backed report is what justifies the
                fee. Structure it for two readers — an executive who needs the bottom
                line on page 1, and an engineer who needs enough detail to reproduce
                each finding.
              </p>

              <ol className="list-decimal pl-6 my-3 space-y-1">
                <li><strong>Executive summary</strong> (1 page) — overall risk posture, finding counts by severity, top 3 business risks.</li>
                <li><strong>Scope &amp; methodology</strong> — what was tested, what wasn&apos;t, dates, approach (e.g. &quot;authorised black-box web pentest per OWASP WSTG&quot;).</li>
                <li><strong>Findings</strong> — one entry per vuln, sorted critical-first. Each finding needs: title, CVSS score + severity, affected component, plain-English risk description, reproduction steps, evidence (screenshots, request/response), and a specific fix.</li>
                <li><strong>Remediation roadmap</strong> — prioritised list with SLAs (Critical: 7 days, High: 14 days, Medium: 30 days, Low: 90 days).</li>
                <li><strong>Appendices</strong> — raw tool output, full logs.</li>
              </ol>

              <h3 id="cvss" className="mt-6">CVSS scoring (FIRST.org)</h3>
              <div className="overflow-x-auto my-4">
                <table className="w-full text-sm border-collapse">
                  <thead>
                    <tr className="border-b border-border/40">
                      <th className="text-left px-4 py-2 font-medium">Score</th>
                      <th className="text-left px-4 py-2 font-medium">Severity</th>
                      <th className="text-left px-4 py-2 font-medium">SLA</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr className="border-b border-border/20">
                      <td className="px-4 py-2.5 font-mono">9.0–10.0</td>
                      <td className="px-4 py-2.5 text-danger font-medium">Critical</td>
                      <td className="px-4 py-2.5">24h – 7 days</td>
                    </tr>
                    <tr className="border-b border-border/20">
                      <td className="px-4 py-2.5 font-mono">7.0–8.9</td>
                      <td className="px-4 py-2.5 text-warning font-medium">High</td>
                      <td className="px-4 py-2.5">within 7 days</td>
                    </tr>
                    <tr className="border-b border-border/20">
                      <td className="px-4 py-2.5 font-mono">4.0–6.9</td>
                      <td className="px-4 py-2.5">Medium</td>
                      <td className="px-4 py-2.5">14–30 days</td>
                    </tr>
                    <tr>
                      <td className="px-4 py-2.5 font-mono">0.1–3.9</td>
                      <td className="px-4 py-2.5 text-muted-foreground">Low</td>
                      <td className="px-4 py-2.5">60–90 days</td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <p>
                Adjust the raw CVSS by business context — a &quot;Critical&quot; on an air-gapped
                internal tool may be a real-world Low; a &quot;Medium&quot; on a public payment
                endpoint may be a real-world Critical. Document the adjustment and the
                reasoning. That documented judgment is the senior-level deliverable.
              </p>

              <h2 id="continuous-evidence" className="mt-10">Continuous evidence — between pentests</h2>
              <p>
                A pentest is a snapshot. Between tests, three things keep the system
                defensible and prove it:
              </p>
              <ul className="list-disc pl-6 my-3">
                <li><strong>Audit trails</strong> — Grit&apos;s <code>middleware.LogSecurityEvent</code> + the activity-log hash chain provide tamper-evident records of every authN/authZ event.</li>
                <li><strong>Continuous scanning</strong> — <code>.github/workflows/ci.yml</code> runs go vet, govulncheck and gosec on every PR, <code>scan.yml</code> scans a freshly generated application daily, and Dependabot raises PRs the moment a CVE drops.</li>
                <li><strong>Remediation tracking</strong> — every finding flows from discovery → ticket (severity + owner + SLA) → fix → re-test. That documented loop is what SOC 2 / ISO 27001 auditors ask to see.</li>
              </ul>

              <h2 id="two-databases" className="mt-10">
                The suite covers different ground on SQLite and on Postgres
              </h2>
              <p>
                <code>testkit.DB(t)</code> gives a test an in-memory SQLite
                database, unless <code>GRIT_TEST_DATABASE_URL</code> points at a
                real Postgres, in which case it gives the test its own schema
                there. That is a convenience with a consequence worth knowing:
                the two schemas are not the same, so the same suite proves
                different things depending on one environment variable.
              </p>
              <p>
                On Postgres the schema is built the way{' '}
                <code>grit migrate</code> builds it: AutoMigrate, then the
                append-only triggers, then every checked-in SQL pair in{' '}
                <code>apps/api/migrations/</code>. On SQLite it is AutoMigrate
                and the triggers, and the pairs are skipped, because most of
                what a pair is for cannot run there: SQLite has no{' '}
                <code>ADD CONSTRAINT</code>, no <code>CONCURRENTLY</code> and no
                extensions.
              </p>
              <p>
                So anything a project expresses in a pair, a CHECK constraint, a
                partial index, a trigger, a backfill, is absent from a SQLite
                run. The dangerous half of that is the quiet half:
              </p>
              <CodeBlock
                language="go"
                code={`// Without the constraint in the schema this passes, having proved nothing.
func TestAValidReferenceIsAccepted(t *testing.T) {
	db := testkit.DB(t)
	if err := db.Create(&models.Reference{Doi: "10.1000/abc"}).Error; err != nil {
		t.Fatal(err)
	}
}`}
              />
              <p>
                A test asserting that something is <em>refused</em> fails loudly
                when the constraint is missing. A test asserting that something
                is <em>accepted</em> goes green. So a test whose subject is
                something a pair creates says so:
              </p>
              <CodeBlock
                language="go"
                code={`func TestAReferenceNeedsAStableIdentifier(t *testing.T) {
	testkit.RequireSQLMigrations(t)   // fails, loudly, on a schema without them
	db := testkit.DB(t)
	// ...
}`}
              />
              <p>
                It fails rather than skipping, deliberately. A skipped guarantee
                reads in a CI log exactly like a guarantee that held, and the
                fall back to SQLite is the default, so a full-suite run on a
                developer machine would skip quietly for ever. If a project
                measures the cost of applying its pairs per test, which is real
                when one of them builds an hnsw index,{' '}
                <code>GRIT_TEST_SKIP_SQL_MIGRATIONS=true</code> turns them off
                and this guard then catches every test that needed them.
              </p>

              <h2 id="real-concurrency" className="mt-10">
                A concurrency test needs more than one connection
              </h2>
              <p>
                <code>testkit.DB(t)</code> caps its pool at a single connection, and it has to:
                every connection to <code>:memory:</code> gets its own empty database, and on
                Postgres the test&apos;s schema is selected with a session-level{' '}
                <code>SET search_path</code>, which applies to the connection that ran it. The
                consequence is the kind this page keeps returning to. Goroutines sharing that
                handle queue on the one connection instead of interleaving, so a test written
                the obvious way passes whether or not the locking it is testing works.
              </p>
              <p>
                That is not hypothetical. The sequence package could not survive concurrent
                callers at a counter&apos;s first use for months, and the way it was found was
                deleting an unrelated row lock, watching the test pass anyway, and realising the
                test had never been concurrent.
              </p>
              <p>
                <code>testkit.Handles(t, n)</code> returns <em>n</em> independent handles to one
                freshly migrated database, each with its own pool. SQLite gets a file rather
                than <code>:memory:</code>, and the Postgres schema is pinned in the connection
                string rather than in the session. One goroutine per handle, never one handle
                shared by several:
              </p>
              <CodeBlock
                language="go"
                code={`func TestTheFirstNumberSurvivesConcurrentCallers(t *testing.T) {
	const callers = 8
	handles := testkit.Handles(t, callers)

	start := make(chan struct{})
	var wg sync.WaitGroup
	numbers := make([]string, callers)
	errs := make([]error, callers)
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int, h *gorm.DB) {
			defer wg.Done()
			<-start          // every caller waits, then all of them go at once
			numbers[i], errs[i] = sequence.Next(h, cfg, at)
		}(i, handles[i])
	}
	close(start)
	wg.Wait()
	// then: no errors, and eight distinct numbers
}`}
              />
              <p>
                One instant shared by every caller, not <code>time.Now()</code> inside each
                goroutine, so they contend for the same counter row rather than passing for the
                wrong reason across a month boundary. The same shape works for anything that
                claims a row: stock, an outbox, a seat limit.
              </p>

              <h2 id="a-caller-who-is-not-an-admin" className="mt-10">
                A caller who holds a permission and is not an administrator
              </h2>
              <p>
                <code>testkit.User(t, db, email, models.RoleUser)</code> makes
                somebody with no permissions at all, and{' '}
                <code>models.RoleAdmin</code> makes somebody with all of them.
                For a long time those were the only two, which is fine until the
                thing under test is what sits between them.
              </p>
              <p>
                An ADMIN is exempt from ownership scoping. So a test that signs
                in as one and reads a row proves the handler works, and proves
                nothing about who may read it. On a{' '}
                <code>--confidential</code> resource it is worse than nothing:
                an administrator is meant to see no rows there, so the test
                asserts the opposite of the rule and fails on a resource that is
                behaving correctly.
              </p>
              <CodeBlock
                language="go"
                code={`// A caller holding exactly these keys, on a role of their own.
owner := testkit.Granted(t, db, "owner@example.com", "records.view", "records.edit")

// And the third tier of a --confidential resource: reads rows they do not own.
reader := testkit.Granted(t, db, "reader@example.com", "records.view", "records.confidential")`}
              />
              <p>
                The grants go on a role created for that user, so two tests in
                one package cannot widen each other&apos;s caller, and the grant
                cache is invalidated before the call returns. Without that last
                part the first lookup for a new user is cached as &ldquo;no
                grants&rdquo; and the permission never takes effect, which reads
                as a 403 from a caller who was granted the thing.
              </p>

              <h2 id="what-ships" className="mt-10">What ships in your project</h2>
              <p>
                A scaffolded project arrives with a populated suite, not just the
                harness. Go tests run with <code>go test ./...</code> from{' '}
                <code>apps/api</code>; the frontend suites with{' '}
                <code>pnpm test</code> in each app.
              </p>
              <div className="rounded-lg border border-border/40 bg-surface-2/40 p-4 my-4">
                <p className="text-sm text-muted-foreground leading-relaxed mb-2">
                  <strong className="text-foreground">The auth and session paths</strong>{' '}
                  are covered deliberately rather than incidentally, because
                  four findings of an external review were in code with no test
                  on it:
                </p>
                <ul className="list-disc pl-6 text-sm text-muted-foreground space-y-1">
                  <li><code>handlers/auth_test.go</code>: register, login, forgot-password, verification</li>
                  <li><code>handlers/auth_session_test.go</code>: Refresh and its rotation, a replayed token, a raced retry inside the grace window, Logout with a cookie and with a bearer token</li>
                  <li><code>middleware/auth_test.go</code>: both credentials accepted, and six things refused, including a refresh token where an access token belongs</li>
                  <li><code>middleware/csrf_test.go</code>: the cookie&apos;s attributes, and the guard&apos;s nine decisions in both directions</li>
                  <li><code>services/session_test.go</code>: the state machine: rotation, both timeouts, owner scoping, the per-handle revocation hook</li>
                  <li><code>handlers/realtime_test.go</code>: the socket handshake over a real listener, including a cross-origin cookie refusal</li>
                </ul>
              </div>
              <p>
                In the admin panel, the claims are made against the components
                every resource page is built from rather than once per resource:{' '}
                <code>data-table.test.tsx</code>,{' '}
                <code>table-pagination.test.tsx</code>,{' '}
                <code>form-schema.test.tsx</code> (the form refuses what the
                resource&apos;s Zod schema refuses),{' '}
                <code>field-inputs.test.tsx</code>,{' '}
                <code>conditional-fields.test.tsx</code> and{' '}
                <code>proxy.test.ts</code>, which runs the edge gate rather than
                reading it. A per-resource copy would test the same component
                once per resource, grow with the project, and break the moment
                you customise the page it was generated for.
              </p>
              <p>
                Each generated resource adds four handler tests of its own:
                anonymous refused, a signed-in user without the permission
                refused, an admin sees what was created, an unknown id is a 404.
              </p>
              <p>
                Every one of these travels with <code>grit upgrade</code>, which
                was not true of the frontend suites until v3.481.0: they were
                written at scaffold time only, so a test added to the framework
                reached new projects and nobody else.
              </p>

              <h2 id="docs-checks">The docs are tested too</h2>
              <p>
                &quot;The docs said to do X and X did not work&quot; is the most repeated root
                cause in this project&apos;s changelog: a command that had been renamed, a flag
                that never existed, a field type the generator refuses. Every instance was found
                by a person following a page, which is the most expensive way to find it.
              </p>
              <p>
                So the build reads the docs. Every grit command shown on any page, 586 of them today, is
                resolved against the real command tree: the command has to exist, and so does
                every flag it is given. Every <code>--fields</code> spec goes through the same
                parser the generator uses, so a documented field type that does not exist fails
                the build rather than somebody&apos;s afternoon. Two bugs turned up the first time
                it ran: a page telling people to run <code>grit migrate:fresh</code>, a spelling
                Grit never had, and a tutorial whose <code>status:select</code> field the
                generator refuses because a select needs options.
              </p>
              <p>
                That catches a command that is wrong. It does not catch steps that are each valid
                and do not work in order, so a block can claim more by naming a flow:
              </p>
              <CodeBlock
                language="tsx"
                filename="docs/app/docs/backend/migrations/page.tsx"
                code={`<CodeBlock
  terminal
  verify="migrate-rollback"
  code={\`grit generate resource Widget --fields "name:string"
grit migrate
grit migrate status
grit migrate down --dry-run
grit migrate down --yes\`}
/>`}
              />
              <p>
                The <code>Docs</code> workflow scaffolds a project per flow, migrates it, and runs
                that flow&apos;s blocks in page order against a real Postgres, failing on the
                first non-zero exit.
              </p>
              <p>
                <strong className="text-foreground">A flow can also be a file.</strong>{' '}
                That matters more than it sounds. Executed coverage sat at four
                blocks while the docs grew to 193 pages, and that was not a
                discipline problem: adding a marked block means editing a React
                component, finding the right place in the JSX, and getting a
                template literal inside it right. The two numbers were the
                finding.
              </p>
              <CodeBlock
                language="markdown"
                filename="docs/content/verified/remove-resource.md"
                code={`---
page: /docs/cli
title: grit remove resource undoes every injection
---

Why this flow exists, for whoever reads the file next.

\`\`\`bash
grit generate resource Widget --fields "name:string,price:money"
grit migrate
cd apps/api && go build ./... && go vet ./... && cd ..

grit remove resource Widget --force
cd apps/api && go build ./... && go vet ./...
\`\`\``}
              />
              <p>
                Ten lines, and the runner does not care which source a flow came
                from. The <code>page:</code> is the page the flow is evidence
                about, and{' '}
                <code>go run ./tools/docsamples -check</code> fails if that page
                has moved: a flow pointing somewhere that no longer exists still
                runs, still passes, and has stopped being evidence about
                anything a reader can find.
              </p>
              <p>
                Eight flows are covered today. From the pages: the migration
                rollback walkthrough, the SQL migration cycle,{' '}
                <code>grit doctor</code> reporting nothing on a correct project,
                and a generated resource compiling and vetting clean. From files:{' '}
                <code>grit remove resource</code> reversing every injection, a
                generated seeder being registered rather than merely written,{' '}
                <code>grit generate field</code> reaching the whitelist as well
                as the model, and <code>grit backup --output</code> writing an
                archive with no storage credentials.
              </p>
              <p>
                Most blocks are not marked, and the reason is worth stating: they start a server,
                bring up docker compose, or carry a placeholder only you can fill in. Marking them
                would mean pretending. What every block does get is the command and field-spec
                check, which is the part that silently rots.
              </p>

              <h2 id="live-checks" className="mt-10">How Grit itself is tested: live checks on every Postgres</h2>
              <p>
                This is about the framework rather than your application, and it is the answer to a
                fair question: what stops a Grit release breaking something that used to work?
              </p>
              <p>
                Grit&apos;s worst bugs were never found by a unit test. An export that returned an
                empty file with a 200, a list that handed one account another account&apos;s rows, a
                save that silently overwrote a newer one, a replace that appended instead of
                replacing. Each was found by building a real application and using it. Unit tests over
                generated source cannot catch them, because they are behaviours of the running thing,
                and several are behaviours of the database.
              </p>
              <p>
                So that verification is kept as code. <code>tests/live/verify.py</code> drives a
                running generated application over HTTP and reads Postgres behind it, where the
                database is the only witness: whether an encrypted column is really ciphertext,
                whether a move rewrote a subtree, whether a replace left one line or three.{' '}
                <code>.github/workflows/live.yml</code> scaffolds a project on every push, generates
                the resource shapes those bugs lived in (owned, tree, public, money, encrypted, a
                relation, line items), migrates, starts the server and runs the suite against{' '}
                <strong>Postgres 15, 16 and 17</strong>.
              </p>
              <ul className="list-disc pl-6 my-3">
                <li><strong>Optimistic locking</strong> — an ETag per version, a 409 naming the current one, and twenty simultaneous writes on one version where exactly one may land.</li>
                <li><strong>Ownership</strong> — every path by id, the list, the export and the bulk route, including a staff account that holds the delete permission and still cannot touch another user&apos;s row.</li>
                <li><strong>Data</strong> — money exact to the minor unit, an encrypted column unreadable in the table, a relation id that matches nothing refused rather than dropped, line items replaced rather than appended.</li>
                <li><strong>Surfaces</strong> — the public endpoints behind an API key publishing an allowlist, the tree&apos;s moves and reorders, CSV import including an owned resource where only an ADMIN may name another owner.</li>
              </ul>
              <p>
                The same suite runs by hand against any project:{' '}
                <code>python tests/live/verify.py http://localhost:8080 --db myapp</code>. Adding a
                check is the rule whenever a bug is found by using an application rather than by a
                test, which is how the list above got its length.
              </p>

              <h2 id="resources" className="mt-10">Resources</h2>
              <ul className="list-disc pl-6 my-3">
                <li><a className="text-accent hover:underline" href="https://portswigger.net/web-security" target="_blank" rel="noreferrer">PortSwigger Web Security Academy</a> — the best free pentest labs anywhere.</li>
                <li><a className="text-accent hover:underline" href="https://owasp.org/www-project-juice-shop/" target="_blank" rel="noreferrer">OWASP Juice Shop</a> — the deliberately vulnerable practice app.</li>
                <li><a className="text-accent hover:underline" href="https://owasp.org/Top10/" target="_blank" rel="noreferrer">OWASP Top 10:2025</a> — the canonical risk map.</li>
                <li><a className="text-accent hover:underline" href="https://owasp.org/www-project-web-security-testing-guide/" target="_blank" rel="noreferrer">OWASP WSTG</a> — 90+ web-app test cases mapped to the Top 10.</li>
                <li><a className="text-accent hover:underline" href="https://grafana.com/docs/k6/latest/" target="_blank" rel="noreferrer">k6 docs</a> — load-testing reference.</li>
                <li><a className="text-accent hover:underline" href="https://first.org/cvss/" target="_blank" rel="noreferrer">FIRST CVSS</a> — official scoring spec + calculator.</li>
              </ul>
            </div>

            <div className="flex items-center justify-between pt-6 mt-10 border-t border-border/30">
              <Button variant="ghost" size="sm" asChild className="text-muted-foreground/60 hover:text-foreground">
                <Link href="/docs/security" className="gap-1.5">
                  <ArrowLeft className="h-3.5 w-3.5" />
                  Security Guide
                </Link>
              </Button>
              <Button variant="ghost" size="sm" asChild className="text-muted-foreground/60 hover:text-foreground">
                <Link href="/docs/backend/pulse" className="gap-1.5">
                  Pulse (Observability)
                  <ArrowRight className="h-3.5 w-3.5" />
                </Link>
              </Button>
            </div>
    </DocsShell>
  )
}
