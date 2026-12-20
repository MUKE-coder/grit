---
title: "How to use Grit Billing: credits, metering and a ledger that always explains the balance"
subtitle: "Charging a flat monthly fee is a database column. Charging for what somebody consumes is a distributed systems problem wearing a pricing page. Here is the whole reserve-and-settle cycle, the three jobs you must schedule, the one rule that makes a balance auditable, and the five mistakes that are silent until a provider invoice arrives."
series: "The Daily Grit"
edition: 29
date: 2026-12-19
readingTime: "15 min"
author: "Muke JohnBaptist"
tags: [go, billing, saas, ai, stripe, tutorial]
canonical: "https://gritframework.dev/blog/how-to-use-grit-billing"
---

There are two kinds of paid software and only one of them is easy.

The easy kind sells access. Pro costs thirty dollars, Pro gets SSO and ten team members, and the whole implementation is a subscription row and a middleware that reads it. Grit ships that for free, and it has since v3.640.0: `Gate.Require("sso")` refuses a feature the tier never had, `Gate.RequireRoom("team_members")` refuses the eleventh member, and the pricing page reads the same table the gate does.

The hard kind sells consumption. Somebody runs an agent that makes four hundred model calls, and you find out what it cost after it is over. Nothing in a middleware helps you here, because the number you need to check does not exist until the work is finished.

That gap is what Grit Billing is. This post is how to use it.

## Where the line falls, and why I drew it there

Grit itself stays entirely free, and so does the `stripe` plugin. No licence check, no gated code path, nothing in core that phones home. I want the promise on the docs site to stay literally true, so Grit Billing is a separate private repository, sold as source, the same way the blueprints are.

The line I settled on:

**What you are allowed to do is free. What you are charged for consuming is paid.**

| Free, in Grit | Grit Billing |
|---|---|
| Plans, on/off features, one limit type | Credits granted by a plan, a purchase, a promotion or an admin |
| `Gate.Require`, `Gate.RequireRoom` | Reserve, settle and release, so a call cannot overspend |
| The pricing and billing pages | An AI rate card with effective dates |
| Trials, claimed once per account | A kill switch for metered spending |

If your product sells seats and features, stop reading. You already have everything you need and it costs nothing.

## Installing it

Grit Billing extends the Stripe plugin and will not install without it.

```bash
grit plugin add stripe
grit plugin add https://github.com/MUKE-coder/grit-billing.git
```

Reach for HTTPS first. It uses whatever credential helper `gh auth login` already set up, so it needs no SSH key. The SSH form works too, and fails with `Permission denied (publickey)` on any machine that has only ever used the GitHub CLI, which is most of them.

Installing from a repository Grit does not control asks for confirmation. To script it, pipe the answer:

```bash
echo y | grit plugin add https://github.com/MUKE-coder/grit-billing.git
```

Pin a version if you want reproducible installs. The repository is tagged per release:

```bash
grit plugin add https://github.com/MUKE-coder/grit-billing.git#v0.2.1
```

What arrives is Go source in your project, not a dependency: `internal/credits/` and two model files. Six tables are registered for you. Run `grit migrate` and they exist.

```
credit_grants            where credits came from
credit_ledger            append-only history
credit_reservations      holds taken before expensive work
credit_reservation_items which grant each held credit came from
ai_rate_cards            what a model costs, with effective dates
ai_spend_pauses          the kill switch
```

`credits` is a library, not a route. There is no controller to mount. You call it from the service that does the expensive work.

## Step one: price your models, before anything else

Do this first, because the alternative is the single most expensive mistake available here.

`credits.RateFor` returns an error for a model nothing prices. It does not return zero. That is deliberate and it is the design decision I would defend hardest in the whole package: a missing price charged as free is a model somebody added to the code and forgot to price, serving traffic at your expense until the provider's invoice arrives a month later. An error stops the call. A zero does not stop anything.

Rates are credits per million tokens, in your own unit, never currency:

```go
db.Create(&models.AIRateCard{
    Provider:        "anthropic",
    Model:           "claude-opus-5",
    InputRate:       15,   // credits per million input tokens
    OutputRate:      75,   // output is usually several times input
    CachedInputRate: 2,    // zero means charge cache hits at InputRate
    EffectiveFrom:   time.Now(),
    Note:            "launch pricing",
})
```

Two things in that struct are load bearing.

**Input and output are separate columns on purpose.** A summariser and a generator have opposite shapes, and one blended rate overcharges whichever one your customer actually runs.

**A row is never updated.** A price change is a new row with a later `EffectiveFrom`. That is what makes the question "what did this cost on the third" answerable, and `RateFor` takes a moment rather than assuming now, so a settle that lands after midnight charges the rate that was in force when the call was made.

For an action priced per call rather than per token, an image or a transcription, set `FixedRate` and the token rates are ignored.

## Step two: grant the credits

Credits arrive from four places, and the source matters because it decides the order they get spent in.

```go
const (
    CreditSourcePromotion = "promotion"  // spent first: costs you least, most likely to lapse
    CreditSourcePlan      = "plan"
    CreditSourcePurchase  = "purchase"   // spent last: the customer paid for these
    CreditSourceAdmin     = "admin"
)
```

A plan's monthly allowance is one call, and it is safe to make on every renewal:

```go
err := credits.GrantPlanAllowance(ctx, db, sc, subscriptionID, "ai_credits",
    5000, periodStart, periodEnd)
```

The idempotency key is the subscription and the period, which is why you can call this straight from the `invoice.paid` webhook without knowing whether it has already run. A redelivered invoice grants one month's credits. So does a webhook that arrives out of order after the next one.

Credits from a plan expire when the period does. That is the default because silent rollover turns an unused allowance into a liability that grows for as long as the customer does not use the product, and the month they do use it they spend a year of it in an afternoon.

Everything else goes through `Grant`:

```go
_, err := credits.Grant(ctx, db, sc, credits.GrantInput{
    Key:            "ai_credits",
    Amount:         10_000,
    Source:         models.CreditSourcePurchase,
    ExpiresAt:      nil,                      // nil means these never lapse
    IdempotencyKey: "purchase:" + paymentIntentID,
    Reason:         "10k credit pack",
})
```

**`IdempotencyKey` is required and the call fails without one.** Credits are granted from webhooks, retried jobs and admin actions, all three of which happen twice sooner or later. Name it after the thing that caused it, not the attempt: the invoice id, the period, the payment intent. Granting the same key twice returns the first grant and changes nothing, no second batch of credits and no second ledger row.

A support correction is `credits.Adjust`, and `reason` is required there too. Every manual change to somebody's balance has to say who and why. A reason that is optional is a reason that is absent on the one row anybody ever goes looking for.

## Step three: spend them, which is the actual product

Here is the thing people get wrong, and it is not a subtle bug.

```go
// Wrong, in a way that passes every test you will write for it.
balance, _ := credits.Available(ctx, db, sc, "ai_credits")
if balance < cost {
    return ErrNoCredits
}
doTheExpensiveThing()
```

Two calls arriving together both read "enough" and both spend it. You find out when a customer with 500 credits runs up 4,000 worth of provider bill, and the test suite is green the whole time, because a test that calls a function twice in sequence cannot produce the interleaving that breaks it.

The credits have to leave the balance **before** the work begins, and come back if it turns out to have cost less. That is a reservation.

For a model call, use `Hold` and `Charge`:

```go
hold, card, err := credits.Hold(ctx, db, sc, credits.HoldInput{
    Provider:        "anthropic",
    Model:           "claude-opus-5",
    PromptTokens:    prompt,
    MaxOutputTokens: ceiling,
    IdempotencyKey:  jobID,
})
if err != nil {
    return err
}
defer credits.Release(ctx, db, hold.ID) // a no-op once settled

resp, err := client.Complete(ctx, req)
if err != nil {
    return err // the deferred Release gives the hold back in full
}

cost, err := credits.Charge(ctx, db, hold, card, credits.Usage{
    InputTokens:       resp.Usage.Input,
    OutputTokens:      resp.Usage.Output,
    CachedInputTokens: resp.Usage.CacheRead,
})
```

`Hold` puts three things in the right order, which is the whole reason it exists on top of `Reserve`:

1. The pause is checked **before** a hold is taken.
2. The hold is sized from the rate card, not from a number somebody typed.
3. The card that was used comes back, so the settle charges the same price even if the card changes mid-call.

That third one is why you pass `card` to `Charge` rather than looking the rate up again. A price change between the request and the response must not reprice a call that was already quoted.

The hold is deliberately the **worst case**: the prompt plus the output ceiling, at the output rate. It has to cover what the call could cost or holding is pointless. `Charge` gives back everything the call did not use, so an estimate that is too high costs the customer nothing except that part of their balance being unavailable while it runs.

For work whose cost you know up front, an export, an SMS, a seat, there is a one-liner that still goes through a reservation so the usage history has one shape:

```go
err := credits.Spend(ctx, db, sc, credits.ReserveInput{
    Key:            "sms",
    Amount:         1,
    IdempotencyKey: "sms:" + messageID,
    Reason:         "delivery notification",
})
```

## Step four: schedule three jobs

This is the step that gets skipped, and two of the three are not optional.

Grit's scheduler is asynq, so each one is a registration in `internal/cron/cron.go` and a handler in `internal/jobs`. The registration side:

```go
// internal/cron/cron.go, beside the built-in tasks
_, err = scheduler.Register("* * * * *",
    asynq.NewTask("credits:sweep", nil),
    asynq.MaxRetry(3), asynq.Timeout(time.Minute))
if err != nil {
    return nil, fmt.Errorf("registering credit sweep: %w", err)
}
RegisteredTasks = append(RegisteredTasks, Task{
    Name:     "Return holds nobody settled",
    Schedule: "* * * * *",
    Type:     "credits:sweep",
})
```

And the handler, mounted in the same `mux.HandleFunc` list as everything else, so it shows up on the admin's Cron page with the rest:

```go
// internal/jobs
func handleCreditsSweep(deps Deps) asynq.HandlerFunc {
    return func(ctx context.Context, _ *asynq.Task) error {
        n, err := credits.Sweep(ctx, deps.DB, time.Now())
        if err != nil {
            return err
        }
        if n > 0 {
            log.Printf("credits: returned %d stranded holds", n)
        }
        return nil
    }
}
```

Three of those: `credits:sweep` on `* * * * *`, `credits:expire` on `0 * * * *`, and `credits:check` on `0 3 * * *`, whose handler alerts on any result at all:

```go
bad, err := credits.Check(ctx, deps.DB)
if err != nil {
    return err
}
for _, d := range bad {
    alert(d.String()) // any result is an incident, not a metric
}
```

**`Sweep` returns holds nobody settled.** A worker that died mid-call holds a customer's credits for ever otherwise. The default TTL is fifteen minutes, long enough for any single model call and short enough that a crash does not strand a balance until somebody notices. A job that legitimately runs longer calls `credits.Extend` rather than taking a bigger hold up front.

**`Expire` lapses credits past their date.** This is the one that looks unnecessary, because the balance is already correct without it: every read excludes an expired grant. It exists so the customer does not watch 400 credits vanish with nothing in the history saying why.

**`Check` proves the one rule.** More on that next. Alert on any result at all.

## The one rule

For every account and meter, **the sum of ledger deltas equals the sum of remaining over that account's grants.**

That single sentence is the only thing connecting the balance a customer is shown to the history that explains it. Once the two can disagree, there is no way to tell which one is wrong. `credits.Check` reads every row and returns the accounts where they differ:

```
org 7f3a ai_credits: the history adds up to 4200 and the balance is 4150, a gap of -50
```

Two consequences of holding that rule look like missing features until you see why.

**A ledger row is written only when credits actually move.** If a call cost more than was held and the balance cannot cover the difference, the shortfall is recorded on the reservation, not as a negative delta against no grant. Writing a -50 with no credits behind it would make the customer's story read nicely and break the only statement you can check, which is trading the thing that can be verified for the thing that sounds good.

**A reservation remembers which grant each credit came from.** That is the fourth table, the one people leave out and then cannot add later. A hold of 30 might draw 10 from a promotional grant lapsing tomorrow, 15 from this month's allowance and 5 from a purchase that never expires. If only 12 are used, 18 go back, and without a line-by-line record the return has to pick a grant. Picking means a promotional credit about to lapse can come back as a purchased credit that never does, and in the other direction a purchased credit can come back onto a grant that dies tomorrow. Somebody paid for that one.

So a partial return goes back exactly where it came from, in reverse draw order: the draw spends soonest-to-expire first, so a return has to come off the other end.

## Five things that will bite you

These are the ones I either got wrong or nearly did.

**1. The draw order is portability, not just policy.** The `ORDER BY` leads with `expires_at IS NULL` because NULLs sort first on SQLite and last on Postgres. Ordering on `expires_at` alone is the identical code with the opposite policy on the two databases, and a green suite on whichever one you happened to run.

**2. There are no row locks, on purpose.** Every balance change is a conditional update, `SET remaining = remaining - n WHERE id = ? AND remaining >= n`, with `RowsAffected` checked. That is atomic on Postgres, MySQL and SQLite with no dialect switch. Rewrite it as a read, a decision and a plain update and it passes every test except one, then oversells the balance the first time two calls arrive together. If you touch that code path, keep `TestTheDrawIsAConditionalUpdate`.

**3. Rounding is up, and never to zero.** A call that rounds to nothing is free, and an unlimited number of free calls is a provider bill with no floor. One credit on a tiny call is a rounding error a customer can see. Zero credits on a tiny call is an attack on your margin.

**4. Credits are not money.** They are a usage right inside your application: they cannot be withdrawn, cannot be sent to another account, and have no cash value. Build either of the first two and you are holding customers' money, which in most places needs a licence this product does not pretend to give you.

**5. `Overdraft` is a ceiling, not a default.** It ships at zero, which means a settle can never push a grant below zero: if the work cost more than was held, you absorb the difference and the next call is refused because the balance is empty. Raise it only if you would rather the customer carried the debt, and know that a non-zero overdraft puts a negative number on a screen somebody has to explain.

## Refusing well

Two different refusals, because they are two different screens.

```go
if short, ok := credits.Insufficient(err); ok {
    respond.Fail(c, respond.Code("CREDITS_EXHAUSTED"),
        fmt.Sprintf("This needs %d credits and you have %d.",
            short.Requested, short.Available),
        map[string]string{
            "requested": strconv.FormatInt(short.Requested, 10),
            "available": strconv.FormatInt(short.Available, 10),
        })
    return
}
if errors.Is(err, credits.ErrPaused) {
    // They have the credits and cannot spend them. Different sentence,
    // different screen, and nothing to buy.
}
if credits.NoRate(err) {
    // Your configuration problem, not theirs. 500 and a loud log.
}
```

`ErrInsufficient` carries the numbers because every caller shows them. A refusal that says only "not enough credits" sends the customer to a balance page to work out how short they were.

One trap in that first branch, and it is not the plugin's: `respond.Code("CREDITS_EXHAUSTED")` is legal Go whether or not the code exists, because `Code` is a string type. If you have not declared it, `StatusOf` does not know it and your customer gets a **500** for a refusal you wrote carefully. Declare it in `.grit/error-codes.yaml` and run `grit sync`, which folds it into both `codes.go` and `errors.ts` so the frontend can type a case for it:

```yaml
codes:
  - code: CREDITS_EXHAUSTED
    status: 402
    category: limit
    area: billing
    meaning: The account has no credits left on this meter.
    client: Show the balance and the top-up button. Do not retry.
```

The third branch matters as much as the first two. A model nothing prices is **your** mistake, so it is a 500 and an alert, never a 402. Telling a customer to pay for your misconfiguration is the worst available answer, and I shipped a version of exactly that mistake in the entitlements work two releases ago.

## The kill switch

The failure this product is exposed to is not a customer overspending. It is a loop in somebody's agent spending **your** provider budget at machine speed on a Saturday.

```go
// Stop one account.
credits.PauseSpending(ctx, db, sc, "runaway agent, see INC-204", adminID, nil)

// Stop everybody. An empty scope is the global pause.
credits.PauseSpending(ctx, db, credits.Scope{}, "provider outage", adminID, nil)
```

It takes effect on the next call with no deploy, and the pause, who set it and why live in a table somebody can read during an incident rather than in an environment variable that needs a release to clear.

## Showing a balance

```go
b, err := credits.BalanceOf(ctx, db, sc, "ai_credits")
```

`Available` is what can be spent right now. `Held` is what reservations are holding, shown separately because a customer watching their balance drop mid-run deserves to know it is reserved rather than gone. `Granted` and `Spent` are lifetime totals from the ledger. `NextExpiry` and `ExpiringSoon` are there so the usage page can say "400 of your 1,200 credits expire on the 31st" instead of only naming a date.

## Verifying it in your own project

There is no module to compile in the plugin repository: the Go lives as templates, and only a project can build it. So the way to check a change is to generate a project and run the tests the plugin installs.

```bash
grit new scratch --api --db sqlite && cd scratch
grit plugin add stripe
grit plugin add https://github.com/MUKE-coder/grit-billing.git
cd apps/api && go test ./internal/credits/ -count=1
```

46 tests. The most useful one is `TestTheLedgerAlwaysExplainsTheBalance`, which runs a 400-step random sequence of grants, holds, settles, releases, expiries and adjustments, and asserts the invariant after **every** step. It is how I find the bug I did not think of, which is most of them.

One test is honest about what it cannot prove. `TestTheBalanceCannotBeOverspentByCallsArrivingTogether` **skips on SQLite and says so**: shared-cache mode deadlocks on concurrent write transactions, and a file-backed WAL database refuses the read-then-write lock upgrade without ever calling the busy handler. Point `DATABASE_URL` at a Postgres database to run it. I have not yet run it on real Postgres, because the machine I shipped this from has no Docker daemon, so treat the concurrency guarantee as argued from the code and not yet measured. That proof is owed and I will publish the run.

## Taking a new version

As of Grit v3.641.0, this works the way it should:

```bash
grit plugin update billing
```

It re-reads the repository, rewrites the files the plugin owns, and leaves alone every file you have edited since, naming them. It prints the commit it moved from and the one it moved to, because a patch release can ship a fix without changing the version number.

That sounds unremarkable and it was broken until three days ago, which is worth saying out loud since it affected exactly the case a paid plugin exists to serve. The lockfile recorded every file a plugin wrote and nothing about where it came from, so for a repository install there was nothing to re-read, and the only way through was remove-then-add. That deletes every file the plugin owns before putting them back, so it loses precisely the local edits the careful update path exists to preserve. A plugin sold with a year of updates cannot have "delete your files first" as its supported upgrade route.

On an older CLI, or on a project installed by one, reinstall once and updates work from then on:

```bash
grit plugin remove billing --force
echo y | grit plugin add https://github.com/MUKE-coder/grit-billing.git
```

## What is not in it yet

Being specific is better than a roadmap page. Not built:

Spending caps per API key and per agent, the margin report, the customer-facing usage page, the admin revenue screens, versioned plans, per-customer overrides, add-ons, seats, mobile money renewals, and the MCP tools.

What is built is the part everything else sits on: credits that cannot be overspent, a ledger that always explains the balance, prices that are data, and a switch that stops the bleeding.

If you are charging for consumption, start with the rate card and the three jobs. Everything else in this post is downstream of those two.
