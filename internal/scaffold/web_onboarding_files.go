package scaffold

// The path somebody takes after creating an account, and where it lands them.
//
// Before v3.594.0 the register page pushed to "/", so signing up put you back
// on the marketing page you had just left, with no sign that anything had
// happened. The flow had no end.
//
// Two files fix it and one of them is a handful of lines on purpose:
//
//	lib/after-signup.ts   where to go once the account exists
//	app/(app)/dashboard   what is there when you arrive
//
// after-signup.ts is small because it is an extension point. A project with
// organizations cannot go straight to a dashboard: every tenant-scoped query
// answers 400 until the person belongs somewhere, so they have to create an
// organization first. That is one injected line in this file rather than a
// branch in the register page, and it is a list because the next plugin that
// needs a setup step will need the same thing.

// webAfterSignupTS is the default answer: there is nowhere to go but in.
//
// The setup list is empty here and the multitenant plugin injects into it. The
// plugin does not overwrite this file: a plugin that overwrites a file it did
// not create loses whatever the user put there, and removing it would then
// delete the framework's own copy.
func webAfterSignupTS() string {
	return `// Where a new account goes once it exists.
//
// Setup steps come first, then the dashboard. The list is where a plugin adds
// a step somebody must complete before the app works at all: the multitenant
// plugin puts organization setup here, because a tenant-scoped query answers
// 400 until the account belongs somewhere.
//
// Add your own step by putting its path at the top of the list.

const SETUP_STEPS: string[] = [
  // grit:signup-steps
];

// Where "Sign up" in the navigation goes. Normally the register form. A
// project that sells something puts its pricing page here instead, because
// choosing a tier comes before making an account.
const SIGNUP_ENTRY: string[] = [
  // grit:signup-entry
];

// Where a tier chosen on the pricing page is finally paid for. The Stripe
// plugin puts its billing page here.
//
// Without this the tier travelled the whole way through sign-up as a query
// parameter and was then dropped on the floor: somebody picked Pro, signed
// up, named their organisation, and arrived at a dashboard that read "No plan
// yet" with nothing anywhere having mentioned the choice again. Empty on a
// project that sells nothing, and then forgetting the plan is the right
// answer, because there is nothing to charge for.
const PLAN_REDEEM: string[] = [
  // grit:plan-redeem
];

/** Carries ?plan= onto a path that may already have a query of its own. */
function withPlan(path: string, plan?: string | null): string {
  if (!plan) {
    return path;
  }
  const separator = path.includes("?") ? "&" : "?";
  return path + separator + "plan=" + encodeURIComponent(plan);
}

/** The href behind every "Sign up" and "Get started" in the chrome. */
export function signupHref(): string {
  return SIGNUP_ENTRY[0] || "/register";
}

/** The first screen a new account should see, carrying the plan it chose. */
export function afterSignupPath(plan?: string | null): string {
  if (SETUP_STEPS.length > 0) {
    return withPlan(SETUP_STEPS[0], plan);
  }
  // No setup steps on this project, so sign-up is already over.
  return afterSetupPath(plan);
}

/**
 * Where somebody goes once every setup step is behind them.
 *
 * The last step calls this rather than hard-coding the dashboard, so the plan
 * gets spent instead of forgotten. A visitor who chose nothing goes to the
 * dashboard, which is also what happens when nothing in the project sells.
 */
export function afterSetupPath(plan?: string | null): string {
  if (plan && PLAN_REDEEM.length > 0) {
    return withPlan(PLAN_REDEEM[0], plan);
  }
  return "/dashboard";
}

/**
 * Where somebody who just signed IN belongs.
 *
 * Separate from the path above because signing in is not signing up: an
 * existing account has already done the setup, and sending it back through
 * would be asking a question it has answered.
 */
export function afterSignInPath(): string {
  return "/dashboard";
}
`
}

// webDashboardPage is the screen at the end of sign-up.
//
// A real dashboard, and not one invented figure on it. Every tile and every
// row reads something the project knows: whether the email is confirmed, how
// far the profile has got, and, through the two markers, whatever the
// installed plugins know as well. The multitenant plugin puts the team here;
// the Stripe plugin puts the plan here.
//
// A dashboard of fabricated revenue and a chart of users nobody has is the
// fastest way to make a product look like a demo, and all of it has to be
// deleted before the app can be honest. The layout is the part worth shipping.
func webDashboardPage() string {
	return `"use client";

import Link from "next/link";
import { ArrowRight, BadgeCheck, MailWarning, UserCircle } from "lucide-react";
import { AlertTriangle, RefreshCw } from "lucide-react";
import { useMe } from "@/hooks/use-auth";
import { StatTile, StatTileSkeleton } from "@/components/dashboard/stat-tile";
import { Panel } from "@/components/dashboard/panel";
// grit:dashboard-imports

// The signed-in landing page.

export default function DashboardPage() {
  const { data: user, isLoading, isError, refetch, isRefetching } = useMe();

  if (isLoading) {
    return (
      <div className="space-y-8">
        <div className="h-9 w-64 animate-pulse rounded-lg bg-bg-secondary" />
        <div className="grid gap-4 [grid-template-columns:repeat(auto-fit,minmax(12rem,1fr))]">
          <StatTileSkeleton />
          <StatTileSkeleton />
          <StatTileSkeleton />
        </div>
        <div className="h-56 animate-pulse rounded-xl bg-bg-secondary" />
      </div>
    );
  }

  // A failed request is not a fact about the account.
  //
  // useMe returns null for a 401, which the route guard handles, and throws
  // for everything else: a 500, a timeout, a dropped connection. Without this
  // branch the page fell through with user undefined and rendered "Email: Not
  // confirmed" and "Profile: Unfinished", which are two false statements about
  // somebody's account presented as facts, each with a link inviting them to
  // go and fix something that was never broken.
  if (isError) {
    return (
      <div className="space-y-8">
        <header>
          <h1 className="text-2xl font-bold tracking-tight text-foreground">Welcome</h1>
        </header>
        <Panel title="We could not load your account">
          <div className="flex flex-col items-start gap-4">
            <p className="flex items-start gap-2.5 text-sm leading-relaxed text-text-secondary">
              <AlertTriangle
                className="mt-0.5 h-4 w-4 shrink-0 text-warning"
                aria-hidden="true"
              />
              <span>
                Your details did not come back from the server, so nothing on this
                screen is up to date. You are still signed in.
              </span>
            </p>
            <button
              type="button"
              onClick={() => refetch()}
              disabled={isRefetching}
              aria-busy={isRefetching}
              className="inline-flex items-center gap-2 rounded-lg bg-accent px-4 py-2 text-sm font-semibold text-accent-fg transition-colors hover:bg-accent-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40 disabled:cursor-not-allowed"
            >
              <RefreshCw
                className={"h-3.5 w-3.5" + (isRefetching ? " animate-spin" : "")}
                aria-hidden="true"
              />
              {isRefetching ? "Trying again" : "Try again"}
            </button>
          </div>
        </Panel>
      </div>
    );
  }

  const firstName = (user?.first_name ?? "").trim();
  const verified = Boolean(user?.email_verified_at);
  const hasProfile = Boolean((user?.job_title ?? "").trim());

  const steps = [
    {
      done: true,
      label: "Create your account",
      hint: user?.email ?? "",
      href: "",
    },
    {
      done: verified,
      label: "Confirm your email address",
      hint: verified ? "Done" : "Check your inbox for the link we sent",
      href: "/account",
    },
    {
      done: hasProfile,
      label: "Finish your profile",
      hint: hasProfile ? "Done" : "A name and a role help your team recognise you",
      href: "/account/profile",
    },
  ];

  const done = steps.filter((step) => step.done).length;
  const settled = done === steps.length;

  return (
    <div className="space-y-8">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-foreground">
            {firstName ? "Welcome, " + firstName : "Welcome"}
          </h1>
          <p className="mt-1 text-sm text-text-secondary">
            {settled
              ? "Everything is set up. Here is where you left off."
              : "A couple of things left, then you are set up."}
          </p>
        </div>
        {/* grit:dashboard-action */}
      </header>

      <div className="grid gap-4 [grid-template-columns:repeat(auto-fit,minmax(12rem,1fr))]">
        <StatTile
          label="Email"
          value={verified ? "Confirmed" : "Not confirmed"}
          hint={verified ? user?.email : "Some actions stay locked until it is"}
          icon={verified ? BadgeCheck : MailWarning}
          tone={verified ? "good" : "attention"}
          href={verified ? undefined : "/account"}
        />
        <StatTile
          label="Profile"
          value={hasProfile ? "Complete" : "Unfinished"}
          hint={hasProfile ? user?.job_title : "Add your role so your team knows who you are"}
          icon={UserCircle}
          tone={hasProfile ? "good" : "neutral"}
          href="/account/profile"
        />
        {/* grit:dashboard-stats */}
      </div>

      {settled ? null : (
        <Panel
          title="Getting set up"
          action={
            <span className="text-sm text-text-secondary">
              {done} of {steps.length} done
            </span>
          }
        >
          {/* A bar rather than a number alone: three steps is short enough
              that seeing the distance left is worth more than reading it. */}
          <div
            role="progressbar"
            aria-valuenow={done}
            aria-valuemin={0}
            aria-valuemax={steps.length}
            aria-label="Setup progress"
            className="h-1.5 w-full overflow-hidden rounded-full bg-bg-tertiary"
          >
            <div
              className="h-full rounded-full bg-accent transition-[width] duration-500"
              style={{ width: (done / steps.length) * 100 + "%" }}
            />
          </div>

          <ul className="mt-6 space-y-4">
            {steps.map((step) => (
              <li key={step.label} className="flex items-start gap-3">
                <span
                  aria-hidden="true"
                  className={
                    "mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full border text-[0.65rem] font-bold " +
                    (step.done
                      ? "border-success bg-success text-white"
                      : "border-border text-transparent")
                  }
                >
                  {step.done ? "\u2713" : ""}
                </span>
                <span className="min-w-0 flex-1">
                  <span
                    className={
                      "block text-sm font-medium " +
                      (step.done ? "text-text-muted line-through" : "text-foreground")
                    }
                  >
                    {step.label}
                  </span>
                  {step.hint ? (
                    <span className="mt-0.5 block text-sm text-text-secondary">{step.hint}</span>
                  ) : null}
                </span>
                {!step.done && step.href ? (
                  <Link
                    href={step.href}
                    className="inline-flex shrink-0 items-center gap-1 rounded text-sm font-medium text-accent-text underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
                  >
                    Open <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
                  </Link>
                ) : null}
              </li>
            ))}
          </ul>
        </Panel>
      )}

      {/* What the installed plugins put here. One column: a half-width
          panel with nothing beside it reads as a panel that failed to load,
          and an empty grid takes no height at all. */}
      <div className="grid gap-6">
        {/* grit:dashboard-panels */}
      </div>

      {/* The space this screen is really for. Delete the dashes, put the
          product in, and the rest of the page already fits around it. */}
      <section className="rounded-xl border border-dashed border-border px-6 py-14 text-center">
        <h2 className="text-base font-semibold text-foreground">Your product goes here</h2>
        <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed text-text-secondary">
          This panel is app/(app)/dashboard/page.tsx. Generate a resource with a
          customer screen, or write your own, and put it here.
        </p>
      </section>
    </div>
  );
}
`
}
