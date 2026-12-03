# Benchmark re-run after the v3.586.0 fixes

**3 December 2026. Grit v3.586.0 against Laravel Go beta (CLI 0.4.0, `go.laravel.com` v0.1.1).**

Same machine, same workload as the first run: a paginated read of 25 rows from a
1,000-row contacts table on SQLite, both servers in release mode with request
logging quietened.

**Every number below was taken in one sitting with nothing else running.** That
matters more than it sounds, and it is the first finding.

---

## 1. The methodology problem, and what it cost

The first run's numbers are not comparable to these, and neither are the first
three attempts at this run. Measured on this machine, the same unchanged binary
produced:

| Laravel Go, same build, same workload | peak req/s |
|---|---|
| First session | 1,565 |
| This session, idle machine | 1,061 |

And Grit v3.585.0, unchanged, gave 265 req/s in the first session and 115.8 in
this one. A third of the apparent throughput is machine state: background Go
test processes, two servers competing, thermal headroom.

So the first attempt at this re-run looked like a regression. It was not. The
rule this run established, and which any published benchmark has to follow:

- Kill every background process first. `go test` leaves children behind.
- Run one server at a time. Two Grit binaries on one machine cost both of them
  about 60% of peak.
- Compare only numbers taken minutes apart, never across sessions.

---

## 2. Results

All four taken back to back, one server at a time, idle machine.

| | peak req/s | median | p95 |
|---|---|---|---|
| **Grit `/healthz`** (no auth, no DB) | **1,990** | 0.53 ms | 3.3 ms |
| **Laravel Go `/api/contacts`** (no auth, DB read) | **1,061** | 153 ms | 432 ms |
| **Grit v3.586.0 `/api/v1/contacts`** (JWT + RBAC + DB) | **320.6** | 600 ms | 3.0 s |
| Grit v3.585.0, the same endpoint before the fix | 115.8 | 2.25 s | 7.4 s |

Steady state at 50 req/s, which is the rate a real application actually sees:

| | median | p95 |
|---|---|---|
| Laravel Go | 1.6 ms | 7.4 ms |
| Grit v3.586.0 | 4.3 ms | 7.6 ms |

### What the fix did

**115.8 to 320.6 req/s: 2.77x.** Median latency under the ramp fell from 2.25
seconds to 600 ms, p95 from 7.4 s to 3.0 s.

That is one change: `internal/middleware/auth.go` no longer runs
`SELECT * FROM users WHERE id = ?` on every authenticated request. The row is
cached for five seconds, invalidated by the authz generation counter and by an
explicit call wherever a user is disabled or changed.

### What the fix did not do, and a mistake inside it

The first version of the cache made things **worse**: 170 req/s, down from 265.
`authz.Generation()` checked the cluster watch, and `Watch.Changed()` takes a
mutex. Putting one global lock on the hot path cost more than the query it was
removing. It is a plain atomic load now, and `GrantsFor` still polls the watch
on the same request, so cross-replica invalidation is unaffected.

Worth recording as a lesson: a cache that adds a lock to a path running
thousands of times a second can lose to the query it replaced.

---

## 3. What the three Grit rows mean together

This is the useful decomposition and it says where the remaining work is.

```
1,990 req/s   Gin, routing, middleware stack, JSON encoding
  ↓ -84%      auth + RBAC + GORM + the list query
  320 req/s   the endpoint a user actually calls
```

**Grit's HTTP layer is not the bottleneck and never was.** At 1,990 req/s it is
nearly twice Laravel Go's 1,061 on their own endpoint, so "no third-party web
framework underneath" buys them nothing measurable here. Swapping Gin out would
be months of work for a number nobody can perceive.

**Grit is still 3.3x behind on the authenticated read**, and that is the honest
headline. The two endpoints are not doing the same work: Grit verifies a JWT,
resolves permission grants, applies row scoping and runs a richer query with a
count. Laravel Go's route is open and does none of it. But a user comparing
"the list endpoint I get from each framework" sees 320 against 1,061, and that
comparison is fair in the only sense that matters to them.

The remaining 84% is now in GORM and the list query rather than in a stray
lookup, which is a harder problem and the right next one.

---

## 4. Everything else that shipped, verified in a fresh project

| | Before | After |
|---|---|---|
| `AGENTS.md`, `CLAUDE.md` in a new project | absent | present |
| Agent skills | none | **8**, shape-aware, 13 KB |
| Laravel Go's equivalent | 7 skills, 41 KB | |
| Tracing settings in `.env` | absent | 3 entries |
| `grit generate resource` from `api/` in a single project | wrote `api/apps/api/internal/`, reported "triple" | correct paths |
| Generated policy file | 68 lines, 52 of them comments | **29 lines** |

The generator bug is the one I would most want to have caught earlier: in a
single-architecture project the Go module is `api/`, which holds `go.mod` and
`internal/`, so the project-root walk matched there and stopped one level below
the real root. `grit.json` was never read, the architecture fell back to triple,
and a resource landed in a tree no Go module compiles. It reported success.
`grit.json` now wins across the whole walk before any shape fallback.

---

## 5. What is still open

- **The 84% between `/healthz` and the real endpoint.** Profile it with Pulse.
  The candidates are the grants resolution, the count query that accompanies
  every paginated list, and GORM's reflection on the row scan.
- **SQLite, not Postgres.** SQLite's single-writer behaviour likely exaggerates
  the cost of every extra query, so the auth fix may be worth less on Postgres
  and the GORM cost more. Re-measure there before publishing anything.
- **One run each.** No repeats, no spread. Three runs minimum before this goes
  anywhere public.
- **Comment reduction is part-done.** 263 archaeology lines still ship into
  every generated project across 127 files. The structural offenders are fixed;
  a blanket sweep across template strings risks breaking a raw string or a
  repair anchor, and two tests caught exactly that when it was attempted.
