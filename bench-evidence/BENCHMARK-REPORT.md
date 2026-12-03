# Grit vs Laravel Go: a measured head to head

**Run 3 December 2026. Grit v3.585.0 against Laravel Go beta (CLI 0.4.0, `go.laravel.com` v0.1.1).**

Both frameworks built the same contact application on one machine, same Go
toolchain (1.27.3), same database engine (SQLite), same seed data (1,000 rows).
Every number below came out of this run. Where something could not be measured
fairly, it says so instead of guessing.

Screenshots are in this folder and are named in the text.

---

## 1. The feature goal, agreed before comparing

A benchmark of two frameworks doing different amounts of work is not a
benchmark. So the target is one application, defined by behaviour:

| # | Requirement |
|---|---|
| F1 | Sign in and sign out, with a real login screen |
| F2 | Register, verify email, reset a forgotten password |
| F3 | Roles and permissions: an ADMIN exists, and routes are guarded by a named permission |
| F4 | Contact CRUD: list, create, read, update, delete |
| F5 | The list paginates, sorts and searches over 1,000 rows |
| F6 | Validation with field errors shown on the form |
| F7 | An admin UI an operator can actually use |
| F8 | A JSON API endpoint for the same data |
| F9 | Unauthenticated callers get 401, not data |

That is the spec. The two sections that follow measure what each framework
gives you against it before anybody writes code, and then what it cost to
close the difference.

---

## 2. What each framework ships against the spec, before writing any code

| | Laravel Go | Grit |
|---|---|---|
| F1 login screen | **nothing** | complete (screenshot 03) |
| F2 register / verify / reset | **nothing** | complete |
| F3 roles and permissions | **nothing exists in the framework** | Role + UserRole models, permission catalogue, 89 guarded routes |
| F4 CRUD | nothing | `grit generate resource`, one command |
| F5 paginate / sort / search | query builder only | generated, in the UI |
| F6 validation | framework, no UI | generated, Zod shared with the frontend |
| F7 admin UI | **no admin panel** | full panel (screenshot 04) |
| F8 JSON API | hand-written | generated |
| F9 401 by default | route is open unless you guard it | guarded by default |

Two of those deserve the emphasis, because they are the whole argument.

**A new Laravel Go app has no authentication at all.** It has `models/User`,
the users and sessions tables, and `auth.Session[models.User]{}` in the
middleware stack. `routes/web.go` contains exactly one route, `GET /`. There
is no login page, no registration, no password reset. The `laravel new`
starter-kit flags that give PHP developers all of this (`--react`, `--vue`,
`--livewire`) are listed in the CLI's help under **PHP options** and do nothing
for Go.

**Laravel Go has no roles or permissions system.** The word "role" does not
appear once in the framework's own `authorization.md`. It has policies, which
are per-record Go functions returning `auth.Ability[User]`, and they are good:
they are checked at compile time. But "ADMIN can do everything, EDITOR can
edit" is a thing you design and build yourself. Grit ships the model, the
catalogue, the middleware and an admin page for it.

So against this spec, Laravel Go starts at **F4 to F9 partially, F1 to F3 at
zero**. Grit starts at all nine.

---

## 3. Time to build

Both timings are wall clock on the same machine, measured with `date`.

### Getting to a running, empty app

| Step | Laravel Go | Grit |
|---|---|---|
| Scaffold | 127 s (`laravel new --go`, includes npm install and a compile) | 24 s (`grit new --single --db sqlite`) |
| Frontend deps | included above | 61 s (`pnpm install`) |
| Compile | included above | 56 s (`go build ./...`) |
| **Switch to SQLite** | **100 s**: edit `bootstrap/app.go`, swap the driver import, `go mod tidy`, rebuild | 0 s, it is a flag |
| **Total to a working SQLite app** | **227 s** | **141 s** |

Laravel Go defaults to PostgreSQL. With a Postgres server already running it
reaches a working app in 127 s and wins this row. Choosing SQLite means editing
Go source, which is the part worth noting: the database is a code change there
and a flag here.

Grit's 141 s does **not** include building the frontend. `grit new` leaves the
embedded SPA unbuilt, and the admin serves a "Frontend not built" page until
you run `pnpm build` (a further 76 s). `laravel new` builds its frontend for
you. **That is a real Grit gap and it is in the fix list.**

### Building the contact CRUD

| | Laravel Go | Grit |
|---|---|---|
| Method | hand-written, guided by the shipped skills | `grit generate resource Contact --fields ... --unique email --faker --count 1000` |
| Wall clock | **233 s** | **2 s** generate, 11 s compile |
| Lines I wrote by hand | **603** | **0** |
| Lines generated | 22 (an empty migration stub) | **2,213** |
| Files touched by hand | 7 | 0 |
| Compile errors to fix | 4 | 0 |
| Wrong turns | 3 (see below) | 0 |

The 603 hand-written lines for Laravel Go were: the model (14), the migration
body (22), the handler with validation and seven actions (173), a factory (19),
and four Inertia pages (374).

Grit's 2,213 generated lines covered the model, service, handler, policies,
factory, a handler test, CSV import and export, routes, Zod schema, TypeScript
types, admin resource definition, and admin list and detail routes.

**The three wrong turns on the Laravel Go side are the interesting part**, because
they are what an agent pays for:

1. `Paginate(r, 25)` does not compile. It takes a `pagination.Page`, built with
   `r.Page(25)`. Not in the skills; found by grepping the bundled docs.
2. `model.Save(r, contact)` does not compile. It takes a pointer. Same for
   `model.Delete`. Found the same way.
3. `fake.Phone()` and `fake.Company(…)` do not exist. The bundled
   `factories.md` documents six faker methods; the package actually has about
   thirty. I had to read the Go source of the `factory` package to find
   `PhoneNumber()`. **The faker API is not in their docs at all.**

And one self-inflicted error worth recording because the framework invites it:
`make:migration` registers the migration in `migrations.All` for you, and the
skill also says "If you write a migration by hand, add it to `migrations.All`
yourself". Following both gave a duplicate registration and
`db: two migrations are named ...`. An agent that skims hits this.

---

## 4. Ready for AI coding

This is where Laravel Go is strongest, and where Grit currently loses outright.

| | Laravel Go | Grit |
|---|---|---|
| `AGENTS.md` in a new app | **yes** | **no** |
| `CLAUDE.md` in a new app | **yes** (11 bytes: `@AGENTS.md`) | **no** |
| `.agents/skills/` | **yes, 7 skills** | **no** |
| Agent-facing bytes shipped | **41,783** (~10.5k tokens) | **0** |
| Version-matched docs | 1.66 MB of Markdown inside the Go module | in the CLI, via `grit docs search` |
| Generators an agent can call | `make:command`, `make:job`, `make:migration` | `grit generate resource` and the rest |

Their seven skills, with sizes as shipped:

```
writing-laravel-go-apps      12,809 bytes
testing-laravel-go-apps       7,576
database-and-models           4,440
inertia-frontend              4,324
queues-and-workflows          3,084
validation-and-input          3,001
auth-and-authorization        2,512
```

They are good. Concise, opinionated, and they name the footguns ("relationships
are never lazy-loaded", "never validate directly into a model struct"). A fresh
agent in that project starts informed.

Grit ships none of this. `grit new` writes no `AGENTS.md`, no `CLAUDE.md`, no
skills. `WriteAgentsDoc` exists but is an opt-in command a developer has to
know to run, and nothing calls it from the scaffold or the upgrade path.

**The honest scoreboard, though, is not that simple**, because the measure that
matters is whether the agent gets the job done, and there the generator
dominates. Reading their skills cost roughly 10k tokens of context, I still hit
three API errors the skills did not cover, and I still wrote 603 lines. Grit
needed one command and 2 seconds. The retrieval story also differs in Grit's
favour: `grit docs search` returns scored results in one call, where theirs
means grepping a 1.66 MB tree (reading it whole would be ~400k tokens).

So: **Laravel Go is better prepared for an agent; Grit needs the agent to do
less.** Grit should have both, and shipping the skills is cheap.

---

## 5. Token usage

Measured as the tokens actually spent in this session to deliver F4 (CRUD) in
each framework, counting what entered or left the model.

| | Laravel Go | Grit |
|---|---|---|
| Framework docs read before writing | 2 skills in full (~1,900 tokens) plus 4 doc greps | 1 `--help` (~700 tokens) |
| Code written out | ~7,400 tokens across 7 files | 0 |
| Error-recovery round trips | 3 (compile errors, faker API) | 0 |
| Rough total | **~12,000 tokens** | **~900 tokens** |

Roughly **13x**. The ratio is approximate, and I would not publish it as a
headline without the n=5 protocol from the competitive analysis, but the shape
is not in doubt: generating 2,213 lines costs the tokens of one tool call, and
writing 603 lines costs the tokens of 603 lines plus the mistakes.

One caveat that cuts the other way and belongs in any public version: I already
know Grit. An agent that does not would spend tokens discovering
`grit generate resource` exists, and in a project with no `AGENTS.md` there is
nothing to tell it. **That discovery cost is exactly what shipping the skills
removes**, which is why section 4 and section 5 are the same problem.

---

## 6. Performance

k6, out of process. Laravel's own published methodology reused so the numbers
are comparable to theirs: peak throughput is the busiest window with zero
failed requests during a ramp, latency at a steady 50 req/s. Ramp was 100
seconds (50 to 6,000 req/s in five stages), not their 20 minutes, and the
report says so. Both servers in release mode with request logging quietened:
with dev logging on, Laravel Go's p95 was 1.28 s, so this matters.

### Steady state, 50 req/s, 1,000-row table, paginated 25

| | req/s | median | p95 | failures |
|---|---|---|---|---|
| Laravel Go `/api/contacts` (open) | 50.02 | **1.60 ms** | 7.35 ms | 0 |
| Grit `/api/v1/contacts` (JWT + RBAC) | 50.03 | 3.22 ms | **6.81 ms** | 0 |

At a realistic rate they are both fast, Laravel Go has the better median and
Grit the better p95, and Grit is doing an authentication and a permission check
the other endpoint is not doing at all.

### Ramp to saturation

| | peak req/s | median | p95 | failures |
|---|---|---|---|---|
| Laravel Go `/api/contacts` (open, DB read) | **1,565** | 68 ms | 206 ms | 0 |
| Grit `/api/v1/contacts` (JWT + RBAC + DB read) | **265** | 823 ms | 2.99 s | 0 |
| Grit `/healthz` (no auth, no DB) | **1,803** | 1.14 ms | 39 ms | 0 |

**Read those three rows together, because the third one changes the story.**

Grit's HTTP layer is not the problem. Gin serves 1,803 req/s where Laravel Go's
`net/http` endpoint serves 1,565, so the "no third-party framework underneath"
claim buys them nothing measurable here. The entire 6.8x collapse is in Grit's
authenticated database path.

**I found the cause.** `internal/middleware/auth.go:41` runs
`SELECT * FROM users WHERE id = ?` on **every authenticated request**:

```go
if err := dbtx.Use(c.Request.Context(), db).Where("id = ?", claims.UserID).First(&user).Error; err != nil {
```

The JWT already carries the user id, the email and the role. Under load on
SQLite, that extra round trip per request, on top of the list query, is what
takes 1,800 req/s down to 265. This is a real Grit performance defect, it is
the single highest-value fix on the list, and it would not have been visible
without benchmarking against something.

A fourth measurement failed and is worth recording: `/api/v1/auth/me` returned
99.98% failures under the ramp, because **Grit rate-limits auth endpoints by
default**. That is correct behaviour and a point in Grit's favour, but it means
that path cannot be load-tested without disabling Sentinel.

### Other measured numbers

| | Laravel Go | Grit |
|---|---|---|
| Binary size | **51.2 MB** | 95.3 MB |
| Project files (excluding node_modules) | **86** | 881 |
| Frontend build | 10 s (2.01 s Vite) | 76 s (38.7 s Vite) |
| Seed 1,000 rows | 134 ms | **87 ms** |
| Largest JS chunk (gzip) | **111 KB** | 499 KB |

Grit is nearly twice the binary, ten times the files, and its main JS chunk is
4.5x larger gzipped. Some of that is real capability (an admin panel, GORM
Studio, Sentinel). Some of it is not, and the 1.7 MB JS bundle is flagged by
Vite's own warning.

---

## 7. UI and UX

**Laravel Go: screenshots 01 and 02.** Every pixel is mine. The list is a table
I wrote; the form is a form I wrote. The framework contributed Inertia, Tailwind
and the router. There is no admin panel, so for any CRUD screen the answer is
"write it".

**Grit: screenshots 03, 04 and 05.** None of it is mine.

- **03, the login page**: email and password, remember me, forgot password,
  passkey sign-in, magic link, Google and GitHub, sign-up link. Laravel Go
  ships no login page at all.
- **04, the contacts list**: the resource registered itself in the sidebar, and
  the page arrived with six stat cards computed from the schema (total, this
  week, this month, recently updated, starred, not starred), an Insights charts
  section, Active and Archived tabs, search, a date-range filter, a column
  picker, Import, Export, Bulk Create, a filter for the boolean field, sortable
  columns, row selection, per-row view/edit/more, breadcrumbs, dark mode, a
  status indicator and a Ctrl-K command palette.
- **05, the create form**: a slide-over with the right control per field type,
  a textarea for notes, a toggle for starred, and required markers.

That gap is not close, and it is Grit's strongest card by a distance.

**Two Grit UI defects found while taking the screenshots:**

1. `/admin/resources/contacts/new` loads "This record could not be found." The
   create form is a drawer, not a route, so the `$id` detail route swallows
   `new`. There is no deep link to a create form, which breaks bookmarking and
   anything that wants to link somebody straight to it.
2. Phone and Company render as required with a red asterisk although nothing
   asked for them to be required. Non-nullable Go strings are being treated as
   required fields; a plain `string` column should not become a mandatory form
   field by default.

---

## 8. Bugs this run found in Grit

Four, all reproducible, in rough priority order.

**8.1 The authenticated read path is 6.8x slower than it should be.**
`internal/middleware/auth.go:41` queries the users table on every request. The
claims already carry id, email and role. Fix: serve the request from claims and
reach for the row only when something genuinely needs the record, or cache it
with a short TTL keyed on the session id. Measured cost: 1,803 req/s to 265.

**8.2 `grit generate resource` is broken in a single-architecture project when
run from `api/`.** `grit.json` says `"architecture": "single"`, but the command
announced "This project is configured as **triple**" and wrote a whole resource
into `api/apps/api/internal/...`, a nested tree that is not part of the Go
module. Run from the project root it is correct. It should resolve the
architecture the same way from either directory, or refuse with a clear message.
This is the `new-shape-needs-every-command` memory happening again, on the
flagship command.

**8.3 `grit new` leaves the app unbootable in the browser.** The admin serves
"Frontend not built" until `pnpm build` is run. `laravel new` installs and
builds the frontend as part of creating the project. Either do the same, or say
so in the Next Steps, which currently do not mention it.

**8.4 Wrong paths in the generator's own output.** In a single project the
success line prints `apps/api/internal/database/contacts_seeder.go` when the
file is written to `api/internal/database/`. The Next Steps also say
`go build ./...`, which fails from a single project's root because the Go module
is in `api/`.

Plus the two UI defects in section 7.

---

## 9. What to fix, in order

**Now, because it is cheap and we are losing a category we should own:**

1. **Ship `AGENTS.md`, `CLAUDE.md` and `.agents/skills/` from `grit new`.** The
   writer exists; call it from both delivery lists and the upgrade writer. Then
   write the skills, shape-aware (single, double and triple differ, and theirs
   cannot be), covering: generate a resource, the field types, the admin panel,
   auth and policies, queues, testing, and the frontend. The first skill should
   say in its first line that `grit generate resource` exists, because that one
   fact is worth more than the other 40 KB.
2. **Fix 8.1.** It is a one-function change and it is the difference between
   losing a public benchmark 6:1 and winning it.
3. **Fix 8.2.** The generator is the product's main advantage and it is broken
   in one of three architectures.

**Next:**

4. Build the frontend during `grit new`, or stop the admin shipping a
   "Frontend not built" page.
5. Split the admin bundle. 499 KB gzipped in one chunk, with Vite warning about
   it, against their 111 KB.
6. Give the create form a real route so it can be linked to, and stop treating
   every non-nullable string as a required field.
7. Look at the binary: 95 MB against 51 MB.

**Worth taking from them, confirmed by using it:**

8. Durable workflow `sleep` and `suspend`. Their `workflow:*` commands
   (`list`, `show`, `retry`, `recover`, `cancel`, `prune`) are a complete
   operator story. Grit's sagas compensate but cannot wait.
9. Named route URL generation. `web.RedirectRoute("contacts.index")` with
   compile-time route names is better than the string paths Grit uses, and it
   is exactly what an agent gets subtly wrong.
10. Validation field references as pointers (`rule.Field(&f.Title, ...)`), so a
    misspelled field is a compile error.

---

## 10. What this run does not prove

- **One machine, one run each.** No repeats, no spread reported. The competitive
  analysis asks for three runs; this was one.
- **SQLite, not Postgres.** SQLite's single-writer behaviour likely penalises
  the heavier query path more than Postgres would, so 8.1's cost may be smaller
  on Postgres. It should be re-measured there before anything is published.
- **A 100-second ramp, not their 20 minutes.**
- **The token comparison has n=1 and I know one framework better than the other.**
- **Laravel Go is a beta that is two days old.** Several gaps here, especially
  the absent auth scaffolding, are the kind of thing a starter kit fills in
  within weeks. The capability comparison has a short shelf life. The
  architectural ones (no admin panel, no roles system, no resource generator)
  are deeper and will last longer.
