# The authenticated list: where the 320 req/s went

Measured 2026-12-18 on the machine that produced `RESULTS-v3.586.0.md`.

## What was wrong

`internal/database/database.go` pins the connection pool to **one connection**
when the DSN is SQLite, and that is correct for writes: several writers
competing for one file lock is how "database is locked" arrives on a machine
doing almost nothing.

But the same DSN sets `journal_mode=WAL`, and WAL exists precisely so that
readers do not block. Capping the pool at one therefore serialised every
`SELECT` to solve a problem only writes have. A paginated list is a pure read
and runs two statements, a count and a page, so every concurrent list request
queued behind every other one.

## The fix

`database.UseSQLiteReadPool`, registered at boot beside `UseReplicas`. It opens
a second dbresolver handle on the **same file** with eight connections, and
dbresolver's routing rule is what makes it safe: `SELECT` goes to a replica,
writes go to the primary, and everything inside a transaction goes to the
primary **including its reads**. The dangerous case on SQLite is a read that
upgrades to a write mid transaction, and that cannot happen, because a
transaction never leaves the primary.

Unlike a real replica there is nothing stale to reason about. The replica is
the same file, so a read sees a committed write immediately and
read-your-writes holds by construction.

Off for Postgres, for MySQL, and for `:memory:`, where a second connection is a
second, empty database and a reader would answer "no such table" to everything.

## Go-level measurement

A seeded 1,000-row table, eight goroutines, the list path (count + page):

| connections | ns/op | with no count query |
|---|---|---|
| 1 | 184,554 | 178,886 |
| 4 | 87,245 | |
| 8 | **75,956** | 65,720 |
| 16 | 78,059 | |

Eight is the knee; sixteen is past it. The count query is 3% of the cost at one
connection and 13% at eight: it only becomes visible once the serialisation is
gone.

## End-to-end measurement

The same binary, the same machine, back to back, flipping
`DB_SQLITE_READ_CONNS` between runs. 20 VUs, 15 seconds, one JWT, the
generated admin list over 1,000 rows at `page_size=20`. Every arm asserts its
own precondition: an arm claiming the pool is on must have the boot line in its
log, and an arm claiming it is off must not.

| pair | reads off (`=1`) | reads on (`=8`) | ratio |
|---|---|---|---|
| 1 | 785 req/s | 2,413 req/s | 3.07x |
| 2 | 915 req/s | 2,798 req/s | 3.06x |
| 3 | 1,075 req/s | 2,092 req/s | 1.95x |

Zero failed requests and zero failed checks in all six arms.

**The ratio is between 1.95x and 3.07x, and the magnitude is not publishable
from this machine.** A first A-B-A run had its two identical control arms
disagree by 1.9x (1,047 and 547 req/s), which is the same instability
`RESULTS-v3.586.0.md` records. What is reproduced is the direction: every pair
favours the pool, and the weakest pair is still 1.95x.

Do not compare these absolute numbers to the 320.6 req/s in
`RESULTS-v3.586.0.md`. Different resource, different session, and the rate
limiter is out of the way here (see below). The controlled ratio above is the
claim; the absolute figures are not.

## The finding that matters more than the pool

A load test that signs in once and hammers one endpoint is partly measuring
Grit's rate limiter, not Grit.

The authenticated catch-all in `internal/ratelimit` is 600 requests per 10
seconds **per caller**, 20x that in development. 20 VUs sharing one token share
one bucket. Measured with the shipped limiter restored, at 20 VUs:

- 74,165 requests, **50,164 refused (67.6%)**
- roughly 1,600 req/s succeeded, which matches the development relaxation

So at 20 VUs the off arm (785 to 1,075 req/s) sits under that ceiling and was
not clipped, while the on arm (2,092 to 2,798) would have been. In production
the ceiling is 60 req/s for one caller.

Two consequences:

1. The gain above is real and arrives in production, because real traffic is
   many callers with their own buckets. It will not show up in a single-token
   flood.
2. Any head-to-head against a framework with no limiter is comparing Grit's
   security default against the absence of one. Say which it is.

The 320.6 req/s in `RESULTS-v3.586.0.md` was **not** limiter-bound: it is below
the development ceiling, and that run reported zero failed requests at its
peak by definition. It was genuine handler and database cost, which is what
this change addresses.

## Reproducing

```
DB_SQLITE_READ_CONNS=1   # reads serialised behind the write connection
DB_SQLITE_READ_CONNS=8   # the default
```

The boot log says which one you have. Measure one server at a time: a third of
throughput on this machine is machine state.
