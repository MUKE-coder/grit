import Link from 'next/link'
import { ArrowLeft, ArrowRight, CreditCard } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { DocsShell } from '@/components/docs/shell'
import { CodeBlock } from '@/components/code-block'
import { PluginSteps, RelatedPlugins } from '@/components/plugin-detail'
import type { PluginStep, RelatedPlugin } from '@/components/plugin-detail'

export const metadata = {
  title: 'Stripe plugin',
  description:
    'Take payments and subscriptions through Stripe: the price decided on the server, the order settled by a verified webhook exactly once, refunds from the admin, a payment form for the web app, and hosted billing for recurring plans.',
  alternates: { canonical: 'https://gritframework.dev/docs/plugins/stripe' },
}

const STEPS: PluginStep[] = [
  {
    title: 'Install it',
    run: 'grit plugin add stripe',
    then: 'Writes the checkout handlers, the webhook endpoint and the models behind them.',
  },
  {
    title: 'Paste your two test keys',
    run: 'STRIPE_SECRET_KEY=sk_test_...\nNEXT_PUBLIC_STRIPE_PUBLISHABLE_KEY=pk_test_...',
    then: 'The install writes both lines into .env, empty, with a comment above each. Take the pair from dashboard.stripe.com/test/apikeys. That is everything payments needs.',
  },
  {
    title: 'Run the migration',
    run: 'cd apps/api && go run cmd/migrate/main.go',
    then: 'Payments and processed event ids are rows. The second table is what makes a redelivered webhook harmless.',
  },
  {
    title: 'Optional: forward webhooks to your machine',
    run: 'stripe listen --forward-to localhost:8080/webhooks/stripe',
    then: 'Prints a whsec_... to put in STRIPE_WEBHOOK_SECRET, which .env carries commented out. Skip it and payments still work: the return page asks Stripe how it went. Note the path, which is /webhooks/stripe and not under /api.',
  },
  {
    title: 'With webhooks on, take a payment and then replay it',
    run: 'stripe trigger payment_intent.succeeded',
    then: 'Run it twice. The second delivery must change nothing: Stripe redelivers on its own schedule, and a handler that is not idempotent double-charges or double-ships the first time that happens in production.',
  },
]

const RELATED: RelatedPlugin[] = [
  { name: 'Multi-tenancy', href: '/docs/plugins/multitenant', why: 'Install it in either order. With it, an organisation owns its billing: its own Stripe customer, its own plan, its own invoice history.' },
  { name: 'Webhooks', href: '/docs/backend/webhooks', why: 'Outbound webhooks, to the Standard Webhooks spec, for telling other systems what you just charged for.' },
]

export default function StripePluginPage() {
  return (
    <DocsShell>
          <div className="mb-3 flex items-center gap-2">
            <CreditCard className="h-5 w-5 text-accent" />
            <span className="font-mono text-xs uppercase tracking-wider text-muted-foreground">Plugin</span>
          </div>

          <h1 className="mb-4 font-display text-4xl font-bold tracking-tight">Stripe</h1>
          <p className="mb-8 text-lg leading-relaxed text-muted-foreground">
            Take money for an order without trusting the browser with the price. Your server works out what is owed,
            Stripe&apos;s form takes the card, and the order is marked paid when Stripe says so, once, however many
            times Stripe says it.
          </p>

          <CodeBlock language="bash" code={`grit plugin add stripe
grit migrate
pnpm install`} />

          <p className="mb-4 mt-4 leading-relaxed text-muted-foreground">
            The install writes four settings into the project&apos;s <code>.env</code> and{' '}
            <code>.env.example</code>, empty, each under a comment saying what it is. Paste a test pair from the
            Stripe dashboard into <code>STRIPE_SECRET_KEY</code> and{' '}
            <code>NEXT_PUBLIC_STRIPE_PUBLISHABLE_KEY</code> and you are taking payments. Without a secret key the
            payment routes answer <code>PAYMENTS_UNAVAILABLE</code> rather than failing somewhere less obvious. On a
            project made before v3.311.0, run <code>grit upgrade</code> first.
          </p>

          <h2 className="mb-4 mt-12 text-2xl font-semibold tracking-tight">Webhooks are optional</h2>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            Two keys are enough, and that is a supported way to run this rather than a degraded one. The difference
            is only where the app learns what happened.
          </p>
          <div className="mb-4 overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-border text-left">
                  <th className="py-2 pr-4 font-medium text-foreground">Without a webhook secret</th>
                  <th className="py-2 font-medium text-foreground">With one</th>
                </tr>
              </thead>
              <tbody className="text-muted-foreground">
                <tr className="border-b border-border/50">
                  <td className="py-2 pr-4">
                    The page Stripe returns to calls <code>refresh</code>, which reads the payment or the checkout
                    session back with the secret key and records what Stripe says.
                  </td>
                  <td className="py-2">The event arrives the moment it happens, and settles it with no page open.</td>
                </tr>
                <tr>
                  <td className="py-2 pr-4">
                    A subscription is re-read at the one moment it can change on its own: the end of the period
                    Stripe last named. Before that, nothing can have happened; after it, the renewal, the failed card
                    or the cancellation made in the billing portal has, and the row is a guess.
                  </td>
                  <td className="py-2">
                    None of that reading happens: the events are the better answer, so the row is never stale and
                    there is nothing to re-read.
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            So: skip the secret while you are building, and set it before you take real money, because a deployment
            has somewhere for Stripe to send events and an event is always sooner than the next page load. Either
            way, Stripe&apos;s word is what marks a payment paid. Never the browser&apos;s.
          </p>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            The reading back is already wired up in the pages the plugin writes. The payment result page calls{' '}
            <code>refresh</code> for a one-off payment, and the billing page calls{' '}
            <code>useSettleCheckout()</code> for a subscription: Stripe returns the customer to{' '}
            <code>/billing?session_id=cs_...</code>, the hook reads that session back and records what it says, and
            the session id comes out of the URL so a reload does not ask twice. On a page of your own named in{' '}
            <code>success_path</code>, call the hook there.
          </p>

          <h2 className="mb-4 mt-12 text-2xl font-semibold tracking-tight">Start a payment from your own handler</h2>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            There is deliberately no route that starts a payment. Your checkout handler already knows the order, so
            it works out the total and asks for that amount. The browser receives a client secret that can confirm
            this one payment and nothing else.
          </p>
          <CodeBlock language="go" code={`// In your checkout handler, after the order is priced on the server.
started, err := h.Payments.Create(ctx, payments.Checkout{
    UserID:    userID,
    Reference: "order:" + order.ID,
    Amount:    order.TotalCents, // cents, as Stripe counts
    Currency:  "usd",
})
// started.ClientSecret goes to the browser; started.Payment is the row.`} />
          <p className="mb-4 mt-4 leading-relaxed text-muted-foreground">
            A customer who reloads the checkout gets the same payment back, not a second one. If the basket changed,
            the payment for the old amount is canceled at Stripe first, so its secret cannot be used to pay the old
            price.
          </p>

          <h2 className="mb-4 mt-12 text-2xl font-semibold tracking-tight">Billing with organisations</h2>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            With the{' '}
            <Link href="/docs/plugins/multitenant" className="underline underline-offset-4 hover:text-foreground">
              multi-tenancy plugin
            </Link>{' '}
            installed, billing belongs to the organisation rather than to the person who happened to click
            Checkout. That is the normal shape of a multitenant product: the organisation owns the subscription
            and the invoice history, another admin can open the portal and change the card, and the subscription
            survives the subscriber leaving.
          </p>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            Take the scope off the request rather than reading an organisation from the body. A client naming an
            organisation is a client choosing whose card to charge.
          </p>
          <CodeBlock language="go" code={`scope := payments.ScopeFrom(c)   // user_id, and org_id when one is active

started, err := h.Payments.Create(ctx, payments.Checkout{
    UserID:    scope.UserID,
    OrgID:     scope.OrgID,       // empty without the multitenant plugin
    Reference: "invoice:" + invoice.ID,
    Amount:    invoice.TotalCents,
    Currency:  "usd",
})`} />
          <p className="mb-4 mt-4 leading-relaxed text-muted-foreground">
            Every read narrows to that scope: a payment made with organisation A active is not readable, and not
            refundable, while B is, for the same signed-in person. The admin payment list is scoped too, because
            an admin list is the easiest place to read somebody else&apos;s money by accident. A genuinely
            platform-wide view is <code>payments.Unscoped()</code>, spelled out at the call site.
          </p>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            Each organisation gets its own Stripe customer, so two organisations hold two plans with two cards and
            two tax ids, and one person can belong to both. The organisation also rides on the subscription&apos;s
            metadata, which is what lets a webhook settle the right organisation: Stripe sends no organisation
            header, so the stored row and the metadata are the only things that can say.
          </p>
          <div className="mb-4 rounded-lg border border-border bg-muted/30 p-4 text-sm leading-relaxed text-muted-foreground">
            <strong className="text-foreground">One implementation, not two.</strong> There is no multitenant
            variant of this plugin. <code>org_id</code> is a nullable column that is simply never set in a project
            without organisations, so a single-tenant app behaves exactly as it did. A variant would mean the
            security-critical half, webhook verification and event idempotency and the conditional state updates,
            existed twice and drifted, with the second copy getting less review. It would also make the install
            order load-bearing, and it is not: add the plugins in either order.
          </div>
          <div className="mb-4 rounded-lg border border-warning/30 bg-warning/5 p-4 text-sm leading-relaxed text-muted-foreground">
            <strong className="text-foreground">Payments from before you had organisations</strong> have{' '}
            <code>org_id</code> NULL, and an organisation-scoped read will not return them. Only you know which
            organisation each belongs to, so the backfill is yours to write:{' '}
            <code>UPDATE payments SET org_id = &apos;...&apos; WHERE ...</code>, and the same for{' '}
            <code>subscriptions</code>.
          </div>

          <h2 className="mb-4 mt-12 text-2xl font-semibold tracking-tight">Mark the order paid</h2>
          <CodeBlock language="go" code={`// routes.go, after paymentService is made.
paymentService.OnSucceeded = func(ctx context.Context, tx *gorm.DB, p models.Payment) error {
    orderID, ok := strings.CutPrefix(p.Reference, "order:")
    if !ok {
        return nil
    }
    return tx.Model(&models.Order{}).
        Where("id = ? AND total_cents = ?", orderID, p.Amount).
        Update("status", "paid").Error
}`} />
          <p className="mb-4 mt-4 leading-relaxed text-muted-foreground">
            It runs inside the transaction that marks the payment succeeded. If it returns an error, neither
            change is kept, the webhook is recorded as failed, and replaying it from the admin runs both again.
            <code> OnRefunded</code> works the same way for refunds.
          </p>

          <h2 className="mb-4 mt-12 text-2xl font-semibold tracking-tight">The payment form</h2>
          <CodeBlock language="tsx" code={`import { StripeCheckout, PaymentResult } from "@/components/stripe-checkout";

// The checkout page: started is what your endpoint answered.
<StripeCheckout started={started} returnPath="/orders/thanks" />

// The return page: reads ?payment= and checks with Stripe.
<PaymentResult id={searchParams.get("payment") ?? undefined} />`} />
          <p className="mb-4 mt-4 leading-relaxed text-muted-foreground">
            Stripe&apos;s Payment Element, in the app&apos;s colours, with whatever payment methods are switched on
            in the dashboard. Card details go from the browser to Stripe and never reach the API. The plugin adds
            Stripe.js to the web app&apos;s Content-Security-Policy: its script, its frames and its API, each of
            which the browser otherwise refuses with nothing but a console message.
          </p>

          <h2 className="mb-4 mt-12 text-2xl font-semibold tracking-tight">Subscriptions</h2>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            A recurring charge brings card updates, failed renewals, dunning, proration, tax and cancellation with it,
            and every one of those is a screen somebody has to build and keep correct. So subscriptions go through
            Stripe&apos;s own hosted checkout and billing portal, which are already localised and already handle
            3-D Secure. The only thing your app has to get right is what happens when access starts and stops.
          </p>
          <CodeBlock language="go" code={`// routes.go, after subscriptionService is made.
subscriptionService.OnActive = func(ctx context.Context, tx *gorm.DB, s models.Subscription) error {
    return tx.Model(&models.User{}).Where("id = ?", s.UserID).Update("plan", "pro").Error
}
subscriptionService.OnEnded = func(ctx context.Context, tx *gorm.DB, s models.Subscription) error {
    return tx.Model(&models.User{}).Where("id = ?", s.UserID).Update("plan", "free").Error
}`} />
          <p className="mb-4 mt-4 leading-relaxed text-muted-foreground">
            The browser asks for a checkout and goes where it is told. Your plan table holds the price ids you made in
            the Stripe dashboard; nothing about the plan is hard-coded in the plugin.
          </p>
          <CodeBlock language="tsx" code={`import { startSubscription, openBillingPortal } from "@/lib/subscription";
import { useSubscription } from "@/hooks/use-subscription";

const { data } = useSubscription();   // { subscription, entitled }

<button onClick={() => startSubscription({ price_id: "price_...", success_path: "/billing/done" })}>
  Subscribe
</button>

// Already subscribed: cards, invoices and cancelling all live in Stripe's portal.
<button onClick={() => openBillingPortal("/billing")}>Manage billing</button>`} />
          <p className="mb-8 mt-4 leading-relaxed text-muted-foreground">
            Return URLs are built from <code>SITE_URL</code> and a path, never from a URL the caller sends, because a
            return URL the browser chooses is an open redirect with a payment attached.
          </p>

          <h2 className="mb-4 mt-12 text-2xl font-semibold tracking-tight">What each renewal charged</h2>
          <p className="mb-4 leading-relaxed text-muted-foreground">
            A subscription row says what somebody is entitled to. It says nothing about the money: what they paid, when,
            or whether this month went through. So every paid invoice is recorded as a <code>Payment</code>, the same
            row a one-off purchase writes, referenced <code>subscription:&lt;id&gt;</code>, and your{' '}
            <code>OnSucceeded</code> hook runs for it exactly as it does for a one-off. A receipt written once covers
            both.
          </p>
          <CodeBlock language="go" code={`paymentService.OnSucceeded = func(ctx context.Context, tx *gorm.DB, p models.Payment) error {
    if strings.HasPrefix(p.Reference, "subscription:") {
        return sendRenewalReceipt(ctx, p)   // a renewal
    }
    return markOrderPaid(ctx, tx, p)        // a one-off purchase
}`} />
          <p className="mb-4 mt-4 leading-relaxed text-muted-foreground">
            A renewal that failed is recorded too, with what the bank said, because that is the one somebody has to see.
            A redelivered invoice changes nothing, and a failure event arriving late cannot unpay an invoice that was
            paid. What this buys you is an app that can answer &quot;what did we take this month&quot; and &quot;what
            did this customer pay&quot; out of its own database, with no trip to the Stripe dashboard.
          </p>
          <p className="mb-8 leading-relaxed text-muted-foreground">
            An invoice whose subscription this app has never seen is recorded as a failed webhook rather than shrugged
            off: Stripe retries, by then the subscription event has usually arrived, and the retry runs. Money is not
            something to drop quietly.
          </p>

          <h2 className="mb-4 mt-12 text-2xl font-semibold tracking-tight">What you get</h2>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-border text-left">
                  <th className="py-2 pr-4 font-medium text-foreground">Endpoint</th>
                  <th className="py-2 font-medium text-foreground">Does</th>
                </tr>
              </thead>
              <tbody className="text-muted-foreground">
                <tr className="border-b border-border/50">
                  <td className="py-2 pr-4 font-mono text-xs">POST /webhooks/stripe</td>
                  <td className="py-2">
                    Stripe&apos;s events, verified with <code>STRIPE_WEBHOOK_SECRET</code> and stored once per event
                    id. Settles payments, cancellations and refunds. Unset the secret and every event is refused,
                    which is why it is the one thing that decides whether this endpoint counts.
                  </td>
                </tr>
                <tr className="border-b border-border/50">
                  <td className="py-2 pr-4 font-mono text-xs">GET /api/v1/payments/:id</td>
                  <td className="py-2">One of your payments, as recorded.</td>
                </tr>
                <tr className="border-b border-border/50">
                  <td className="py-2 pr-4 font-mono text-xs">POST /api/v1/payments/:id/refresh</td>
                  <td className="py-2">
                    Asks Stripe how it stands and records it, so the return page works where no webhook reaches the
                    API, such as on a laptop.
                  </td>
                </tr>
                <tr className="border-b border-border/50">
                  <td className="py-2 pr-4 font-mono text-xs">GET /api/v1/admin/payments</td>
                  <td className="py-2">Every payment, filterable by status, reference and user.</td>
                </tr>
                <tr className="border-b border-border/50">
                  <td className="py-2 pr-4 font-mono text-xs">POST /api/v1/admin/payments/:id/refund</td>
                  <td className="py-2">Refunds all of a payment, or the amount given.</td>
                </tr>
                <tr className="border-b border-border/50">
                  <td className="py-2 pr-4 font-mono text-xs">GET /api/v1/subscriptions/me</td>
                  <td className="py-2">
                    What this account is subscribed to, and <code>entitled</code>: the one question the rest of the app
                    asks.
                  </td>
                </tr>
                <tr className="border-b border-border/50">
                  <td className="py-2 pr-4 font-mono text-xs">POST /api/v1/subscriptions/checkout</td>
                  <td className="py-2">The hosted checkout URL for a price. An account that already pays is sent to the portal instead.</td>
                </tr>
                <tr className="border-b border-border/50">
                  <td className="py-2 pr-4 font-mono text-xs">POST /api/v1/subscriptions/portal</td>
                  <td className="py-2">Stripe&apos;s billing portal: cards, invoices, cancelling.</td>
                </tr>
                <tr>
                  <td className="py-2 pr-4 font-mono text-xs">POST /api/v1/subscriptions/refresh</td>
                  <td className="py-2">
                    Settles the checkout on the page Stripe returns to, without waiting for the webhook. A session
                    belonging to somebody else grants nothing.
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <h2 className="mb-4 mt-12 text-2xl font-semibold tracking-tight">The details that matter</h2>
          <ul className="mb-8 list-disc space-y-3 pl-6 leading-relaxed text-muted-foreground">
            <li>
              <strong className="text-foreground">Stripe&apos;s word, never the browser&apos;s.</strong> A redirect
              back to your site proves nothing. A payment is marked paid by a signed webhook, or by the API reading
              the intent back from Stripe with the secret key, and only when the amount and currency Stripe reports
              are the ones the payment was for.
            </li>
            <li>
              <strong className="text-foreground">At least once, in any order.</strong> Stripe retries and does not
              promise order. Every change is a conditional update from the states it may come from, so a second
              delivery changes nothing and a late <code>processing</code> cannot undo a <code>succeeded</code>.
            </li>
            <li>
              <strong className="text-foreground">Retries do not charge twice.</strong> Each intent is created with
              the payment&apos;s own id as its idempotency key, and each refund with a key made of what has been
              refunded so far, so a double click makes one refund.
            </li>
            <li>
              <strong className="text-foreground">A failed renewal does not lock anyone out on the first retry.</strong>{' '}
              <code>past_due</code> still counts as entitled, because Stripe spends the next couple of weeks retrying
              the card and most of those succeed. Access ends when Stripe gives up, at <code>unpaid</code> or
              <code> canceled</code>. Cancelling keeps the days already paid for.
            </li>
            <li>
              <strong className="text-foreground">No SDK.</strong> Four REST calls with the API version pinned.
              stripe-go&apos;s webhook parser refuses any event whose API version differs from the library&apos;s,
              which breaks a working endpoint on the first upgrade; the signature check every Grit project already
              has does not care.
            </li>
          </ul>

          <p className="mb-8 leading-relaxed text-muted-foreground">
            Built for the storefront blueprint, and checked against a running API on a new project: a wrong signature
            was refused with 401, a redelivered event was skipped as a duplicate, a late <code>processing</code> left a
            paid payment paid, an intent reporting 1 cent against a payment of 1000 was recorded as a failed event
            with that reason and left unpaid, and a partial refund was recorded. The shipped tests run the rest against
            a fake Stripe.
          </p>

          <p className="mb-8 leading-relaxed text-muted-foreground">
            Testing webhooks locally: <code>stripe listen --forward-to localhost:8080/webhooks/stripe</code> prints
            the signing secret to use. Or skip it: the return page&apos;s refresh settles card payments on its own.
          </p>

          <PluginSteps steps={STEPS} intro={'Taking a payment, and surviving the parts of Stripe that are not the happy path: retries and redelivered webhooks.'} />

          <RelatedPlugins items={RELATED} />

          <div className="mt-16 flex items-center justify-between border-t border-border/50 pt-8">
            <Link href="/docs/plugins/video">
              <Button variant="ghost" className="gap-2">
                <ArrowLeft className="h-4 w-4" />
                Video
              </Button>
            </Link>
            <Link href="/docs/plugins/authoring">
              <Button variant="ghost" className="gap-2">
                Writing a plugin
                <ArrowRight className="h-4 w-4" />
              </Button>
            </Link>
          </div>
    </DocsShell>
  )
}
