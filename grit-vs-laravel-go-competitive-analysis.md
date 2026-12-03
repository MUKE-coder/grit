# Grit vs Laravel Go and Laravel Rust

**Written 2026-12-03, two days after Laravel Go shipped.**

Laravel released two frameworks in two days. Laravel Rust on 1 December, Laravel Go on
2 December. Both official, both by Taylor Otwell, both MIT, both beta. Laravel Go is a
direct competitor to Grit: same language, same layer, same claim.

This document is the capability inventory, the concepts worth taking, and the three
benchmarks. It marks what is verified and what is not, because the difference matters
when deciding what to build.

Sources read in full: the two announcement posts and the two landing pages. The docs
(`laravel.com/go/docs`) were **not** read, and several conclusions below are pending on
them. They are listed in "What to read next".

---

## 1. What actually shipped

| | Laravel Rust | Laravel Go |
|---|---|---|
| Announced | 1 Dec 2026 | 2 Dec 2026 |
| Status | Beta, "near feature parity to Laravel PHP" | Beta |
| Licence | MIT | MIT |
| Built on | Axum + Tokio | **`net/http` + goroutines, "no third-party web framework underneath"** |
| Language floor | not stated | Go 1.27+ |
| Frontend | Inertia: React, Vue, Svelte + TS, Tailwind, Vite | same |
| Templates | Jinja syntax | Go `html/template` |
| Published perf numbers | **yes, detailed** | **none at all** |

Laravel Cloud now also auto-detects and runs Rails, Django, Go and Rust apps, which is
the commercial point of the exercise: the frameworks are free, the hosting is not.

### Their published numbers (Rust only, vs PHP)

| Metric | Laravel Rust | Laravel PHP |
|---|---|---|
| Peak throughput | 1,774 req/s | 97 req/s |
| Median latency | 62 ms | 78 ms |
| Memory | 16 MB | 134 MB |
| Median wake from scale-to-zero | 154 ms | 712 ms |

Methodology, quoted: *"peak throughput is the busiest 10-second window with zero failed
requests during a 20-minute ramp; latency and memory are recorded at a steady 50 req/s;
wake time is the median restore time from sleep across nine regions."*

That methodology is good, and we should adopt it verbatim. Note what it is not: a
comparison against any Go or Rust framework. It is a comparison against PHP.

**Laravel Go published no performance figures whatsoever.** The blog says only
"an order-of-magnitude jump in performance over Laravel PHP" and "very similar
real-world speed" to Rust, with "(barely!)" conceding the top end. The landing page says
"massive throughput" and "builds finish in milliseconds". No numbers.

---

## 2. The threat, honestly ranked

**The threat is not performance.** Two mature Go frameworks on `net/http` and Gin land
within noise of each other on a JSON endpoint, and both are 10-20x PHP. Whoever wins
that benchmark wins a rounding error. I would not spend the quarter there.

**The threat is the agent story, and it is real.** Every new Laravel Go app ships:

- `AGENTS.md`
- `CLAUDE.md`, which imports `@AGENTS.md`
- `.agents/skills/` containing seven skills: `writing-laravel-go-apps`,
  `database-and-models`, `auth-and-authorization`, `validation-and-input`,
  `queues-and-workflows`, `testing-laravel-go-apps`, `inertia-frontend`
- version-matched Markdown docs bundled inside the `go.laravel.com` module itself

And the framing is explicit: *"humans will increasingly neither write nor manually read
application code at scale"*, *"built for a future where coding agents write most of the
code and the compiler verifies it"*.

**Where Grit stands on that today, verified in the codebase:**

- `grit new` ships **no** `AGENTS.md`, **no** `CLAUDE.md`, **no** `.agents/skills/`.
- `WriteAgentsDoc` exists but is an opt-in CLI command the developer has to know to run
  ([init_files.go:43](internal/scaffold/init_files.go#L43)). Nothing calls it from
  `scaffold.go` or `upgrade.go`.
- Grit's 28 expert skills are a plugin for *our* Claude Code, not for the user's project.

So Laravel is now shipping, by default, in every new app, the thing we have more of and
ship none of. That is the gap that matters, and it is the cheapest to close.

**The third thing to take seriously** is that both frameworks are built around
compile-time guarantees as a selling point: Rust will not compile an input struct with no
authorization declaration; Go's policies are "verified at compile time" and a misspelled
validation field fails to compile because rules reference struct pointers (`&f.Title`)
rather than strings. That is a genuinely good idea and it is the kind of thing agents
benefit from most, because the compiler catches what the agent got wrong.

---

## 3. Capability matrix

Verified means I read it on their pages or in our source. Unverified means the marketing
pages did not say and I have not read their docs.

| Capability | Laravel Go | Grit |
|---|---|---|
| HTTP layer | `net/http`, no framework | Gin |
| ORM | own generic fluent builder, `model.Query[T]()` | GORM |
| Migrations | Go funcs, compiled into the binary | SQL + `grit migrate` |
| Auth | login, register, email verify, sessions, OAuth (Google, GitHub, Microsoft) | same, plus passkeys, 2FA/TOTP, magic links, SSO/SAML, API keys, lockout, sessions UI |
| Authorization | policies as Go funcs, "verified at compile time" | RBAC + per-resource policies + row rules + Scout |
| Validation | struct + `Rules` method, field refs are pointers so typos fail to compile | Zod shared with the frontend, generated from the Go model |
| Queues | structs with `Handle`, retries, chains, batches, `queue:"model"` tag | asynq: retries, cron, dead-letter, admin dashboard |
| Durable workflows | **`run.Do`, `run.Sleep`, suspend on webhook/approval, no orchestrator** | sagas: Do/Undo, resume after crash, **no sleep/suspend/approval** |
| Realtime | Reverb (written in Go), Echo, presence channels, `useEcho` | own hub + React Query bindings |
| Frontend | Inertia (React/Vue/Svelte) + `html/template` | separate Next.js (triple), or single/double shapes |
| Observability | **automatic OpenTelemetry spans for requests, queries, cache, HTTP, jobs, commands** | OTel tracing present ([api_tracing_files.go](internal/scaffold/api_tracing_files.go)) + Pulse |
| Admin panel | *unverified, not mentioned on either page* | **full resource-based admin, 30 field types, widgets, bulk actions** |
| Generators | *unverified, not mentioned on either page* | **`grit generate resource` across Go, TS, Zod, hooks, admin** |
| Agent skills in the project | **7 skills + AGENTS.md + CLAUDE.md, by default** | none by default |
| Docs for agents | version-matched Markdown in the module | `grit docs search` compiled into the CLI, offline |
| Mobile | not mentioned | Expo |
| Desktop | not mentioned | Wails, offline-first |
| DB browser | not mentioned | GORM Studio |
| WAF | not mentioned | Sentinel |
| Upload scanning | not mentioned | v3.585.0 |
| Audit chain, GDPR | not mentioned | hash-chained log, erasure journal |
| Multi-tenancy | not mentioned | plugin |
| Plugins | "package development" mentioned | 60+ |
| Managed hosting | **Laravel Cloud, first-party, autoscaling, scale-to-zero** | Dokploy/VPS guides |

**Do not read the blank cells as "they lack it".** A marketing page is not a feature
list. Several of those are probably in their docs; the admin panel and the generators are
the two I would most expect to genuinely be absent, because neither page mentions them
anywhere and both are things Laravel would advertise.

---

## 4. What to borrow, ranked by leverage

### 4.1 Ship agent skills in every new project, first

This is the one that is both strategically urgent and nearly free, because we already
have the content.

- `grit new` writes `AGENTS.md` and `CLAUDE.md` unconditionally. The writer already
  exists; it needs calling from both delivery lists and the upgrade writer.
- Add `.agents/skills/` to the scaffold, with project-scoped skills derived from the
  expert plugin: generating a resource, the field types, the admin panel, auth and
  policies, queues, testing, the frontend shape this project actually has.
- The skills must be **shape-aware**. Laravel ships one set; ours should differ for
  single, double and triple, because the honest answer to "where does this page live"
  differs. That is a thing they cannot easily copy.

`grit docs search` is already a better retrieval story than bundled Markdown: one tool
call returning scored results beats loading a docs tree into context. We should say so,
and we should measure it (see §5.2).

### 4.2 Durable workflows: add sleep, suspend and approval

Our sagas and their workflows solve different halves. Ours compensate; theirs wait.
Verified against [saga.go.tmpl](internal/scaffold/templates/api/saga/saga.go.tmpl): zero
occurrences of sleep, suspend or wait.

What to add to the existing engine rather than build beside it:

- `run.Sleep(d)` that suspends the run and resumes later, with the wake time as a row.
- Suspend pending a webhook, and pending a human approval, both resumable.
- Keep Do/Undo. Compensation is ours and they do not have it.

"A trial ends in 14 days, then charge, and if the charge fails, release the seat" needs
both halves. That is a sellable combination.

### 4.3 Make the compiler catch what the agent got wrong

Their best idea, and it suits us because Grit's audience increasingly builds with agents.

- Validation field references as pointers (`&f.Title`) instead of strings, so a
  misspelled field is a compile error rather than a silently skipped rule.
- Named-route URL generation with typed route constants. We have **no** named route URL
  generation at all; grep found nothing. Hardcoded paths in handlers and templates are
  exactly what an agent gets subtly wrong.
- Route model binding: `model.FromRoute[models.Post](r, "post")`, 404 on miss. Removes
  the most repeated six lines in every handler.

### 4.4 `queue:"model"`

A job field tagged `queue:"model"` persists only the model ID and reloads the row before
`Handle`. That is the stale-payload bug every queue system has, fixed with a struct tag.
Small, obviously correct, worth copying as-is.

### 4.5 Automatic OTel spans across the board

We have tracing. They have *automatic* spans on requests, DB queries, cache lookups,
outgoing HTTP, queued jobs and console commands, configured by one OTLP endpoint in
`.env`. Worth auditing how many of those six we cover without the developer wiring
anything.

### 4.6 Scale-to-zero wake time as a published metric

They publish 154 ms. We do not measure it. For anyone deploying to a scale-to-zero
platform it is the number that decides whether the first request feels broken, and a Go
binary should win it comfortably. Cheap to measure, good to own.

---

## 5. The three benchmarks

A benchmark that proves we beat PHP proves nothing: they already published that, for a
different language, and nobody choosing between Grit and Laravel Go cares. **Every
comparison below is Grit against Laravel Go, same machine, same database, same workload.**
Laravel Rust is a secondary datapoint for the speed one only.

Publishing their methodology verbatim is deliberate: it makes our numbers directly
comparable to the ones they already published, and it removes the "you measured it
differently" rebuttal.

### 5.1 Speed

**Methodology, theirs, quoted and reused:** peak throughput is the busiest 10-second
window with zero failed requests during a 20-minute ramp; latency and memory at a steady
50 req/s; wake time is the median restore from sleep.

**Three workloads, not one.** A single JSON endpoint is the benchmark everybody games.

1. **Read JSON**: paginated list of 50 rows from a 1,000,000-row seeded table, with a
   filter and a sort. This is what an API actually does.
2. **Authenticated write**: POST with validation, a policy check, one insert, one event.
   This exercises the layers that differ between frameworks.
3. **Server-rendered page**: the same list as HTML, to compare `html/template` plus
   Inertia against our Next.js shape honestly. Note the shapes differ: theirs renders in
   the Go process, ours (triple) has a Node process. That is a real architectural
   difference and the number should show it rather than hide it.

**Also report**, because they are cheap and some favour us:

- cold start and wake-from-zero (they claim 154 ms)
- RSS at idle and at 50 req/s (they claim 16 MB for Rust)
- binary size, and compile time from clean and incremental
- p50, p95, p99, not just the median they published
- CPU at a fixed request rate, not just at saturation

**Rules.** k6 out of process, never in-process (we have the harness, and the reason is in
`load-generator-out-of-process`). Same Postgres, same instance class, same seed data, both
frameworks warm. Publish the harness, the seed script and the raw output, not a chart.
State the hardware. Run each three times and report the spread, because a single run of
their 20-minute ramp is not reproducible.

**Expected outcome, stated in advance so we do not fool ourselves:** roughly parity on
throughput, us slightly behind on the server-rendered page because of the Node hop, us
ahead on nothing dramatic. If that is the result, publish it anyway. A framework that
publishes an honest draw is more credible than one that publishes a win, and the
interesting numbers are in §5.2 and §5.3.

### 5.2 Token usage

**Nobody has claimed this category.** Neither Laravel page mentions tokens, and their
whole pitch is agent-written code. If we publish a rigorous token benchmark first, we
define the metric. This is the one I would lead with.

**The unit:** total tokens an agent consumes to take a fixed spec from `new` to passing an
acceptance suite. Input, output and cache reads counted separately, because cached input
is an order of magnitude cheaper and a framework that bundles 200 KB of Markdown looks
worse than it is if you count naively.

**The protocol:**

- One spec, written once, framework-neutral. No framework's vocabulary in it.
- Same model, same agent harness, same system prompt, no human turns.
- Fresh project each time. Run n=5 per framework; agent runs vary enormously and a single
  run is an anecdote.
- Each framework gets whatever it ships for agents: their seven skills and bundled docs,
  our skills and `grit docs search`. **That is the point of the measurement**, not a
  confound to control away.
- **Report tokens only alongside the acceptance-suite result.** Tokens spent on a broken
  app are not a win, and the honest failure mode here is "cheapest run produced the least
  working app". Report the pass rate per framework in the same table, and treat a failed
  run's tokens as unbounded rather than averaging it in.

**Our hypothesis, to be tested and not assumed:** `grit generate resource post title:string body:text`
emits the model, service, handler, routes, Zod schema, TS types, React hooks, admin
resource and admin page in one tool call of maybe 30 tokens. An agent writing the same by
hand spends thousands of output tokens and gets the conventions subtly wrong. If that
holds, the gap is large and structural, not a tuning difference.

**The counter-hypothesis to test honestly:** our generator only helps if the agent knows
to call it, and discovering that costs context. Theirs ships skills by default; until
§4.1 lands, we may genuinely lose this benchmark. Which is a reason to run it before
publishing anything.

### 5.3 Time to a working project

**The spec and its acceptance suite are the whole benchmark.** Without an executable
definition of done, "we built it in 40 minutes" is marketing.

**The spec**, something real and small enough to finish: a multi-tenant helpdesk, say.
Auth with email verification; organisations with invitations; tickets with statuses,
assignment and attachments; a comment thread; a role that can only see its own
organisation's tickets; an admin view; email on assignment; a background job that closes
stale tickets; a list endpoint with filtering, sorting and pagination.

**The acceptance suite** is written first, against the HTTP API only, framework-agnostic,
and never shown to the agent. Perhaps 40 assertions. It encodes the tenancy isolation
rule, which is where these builds actually fail.

**What to measure:** wall clock; agent turns; tokens (ties to §5.2); human interventions,
counted and classified; acceptance assertions passing at first claim of done; assertions
passing after one round of fixes; whether tenancy isolation holds.

**The honest risk:** we wrote the spec, so we will unconsciously write one that suits
Grit. Mitigation: derive the spec from an existing third-party sample app brief, or write
three specs and publish all three results including the one that goes worst.

### Order

Run **token usage first**. It is the unclaimed category, it is where our generator and
skills should show up, and it is the one whose result should change what we build next.
Speed second, because parity is the likely answer and it is a defensive publication.
Time-to-project last, because it is the most work and depends on the acceptance suite
being right.

---

## 6. What not to copy

- **Inertia instead of our Next.js.** Their monolith is genuinely simpler and genuinely
  less capable. Our shapes exist because a customer-facing Next.js app, an Expo app and a
  desktop build share one API and one set of types. Collapsing that to Inertia would trade
  our architecture for theirs and lose the mobile and desktop story.
- **Compiling migrations into the binary.** Neat, and it suits "deploy a binary with no
  source". Our SQL migrations are inspectable, diffable and reviewable by a DBA, which
  matters more to the people running Grit in production.
- **Dropping Gin for bare `net/http`.** Their "no third-party framework underneath" is a
  marketing line. The cost of Gin is not measurable next to a database round trip, and
  rewriting the router would be months for nothing a user can perceive. Measure it in
  §5.1 and settle it with a number.
- **"Humans will neither write nor read application code."** They have made that bet
  rhetorically. It is a strong position for a hosting business and a weak one for a
  framework whose users debug their own code at 2am. We can be the best framework for
  agents *and* readable by the person on call, and that is a better position than theirs.

---

## 7. What to read next

Everything below is unread and each one could change a conclusion above.

1. `laravel.com/go/docs`, in particular whether there are generators and an admin panel.
   Those two blanks in §3 are load-bearing, and I have marked them unverified rather than
   claimed them.
2. `laravel.com/blog/laravel-rust-benchmark`: the full methodology behind the 1,774 req/s.
3. `laravel.com/go/docs/installation`: the exact `laravel new --go` flags and what the
   scaffold contains, file by file. That is the direct comparison against `grit new`.
4. `.agents/skills/` in a real generated Laravel Go app: install it and read all seven
   skills. We should know exactly what they tell an agent before we write ours.
5. `laravel.com/blog/a-letter-to-the-laravel-community` and the Cloud posts, for where the
   commercial pressure is actually pointing.

**Immediate next step:** install Laravel Go, scaffold an app, read the seven skills and
the generated tree. Everything in §4.1 should be decided against what they actually ship,
not against their landing page.
