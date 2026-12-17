package plugin

// Organization setup, as a step in sign-up rather than a settings screen.
//
// A tenant-scoped project refuses every scoped read until the caller belongs
// to an organization, correctly: answering "no rows" to somebody with no
// scope would be a lie that turns into a leak the day the filter is removed.
// The consequence is that a brand new account cannot use the app at all, and
// until v3.594.0 nothing said so. Registering pushed to "/", the navbar
// offered "Create or join an organization" pointing at a 404, and every page
// that did load answered 400.
//
// So: the account is made, then this, then the dashboard. One field, one
// button, no sidebar, because a sidebar full of links that all 400 is not
// navigation.

// mtWebOnboardingPage is the create-your-organization step.
//
// Its own route rather than a page inside the signed-in shell: the shell's
// sidebar links all lead to screens that cannot work yet, so showing it would
// be offering navigation that does not navigate. One card, centred, the same
// shape as the sign-in screen the person has just come through.
//
// It is not a second copy of the organization settings screen. That one
// manages members, invitations, the logo and ownership, and is reached from
// the sidebar once there is something to manage.
func mtWebOnboardingPage() string {
	return `"use client";

import { Suspense, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { Building2, Loader2 } from "lucide-react";
import { ProtectedWebRoute } from "@/components/ProtectedWebRoute";
import { orgClient } from "@/lib/organization-client";
import { setActiveOrg } from "@/lib/active-org";
import { afterSetupPath } from "@/lib/after-signup";

// Step two of sign-up: name the workspace.
//
// Whoever creates it is its owner, and the owner is the one who can invite
// everybody else. That is decided by the API on insert, not here.

// The Suspense boundary is what lets "next build" prerender this route.
// OnboardingForm reads ?plan= with useSearchParams, and a client component
// that reads the URL with no boundary above it fails the build outright.
export default function OnboardingOrganizationPage() {
  return (
    <ProtectedWebRoute>
      <Suspense fallback={null}>
        <OnboardingForm />
      </Suspense>
    </ProtectedWebRoute>
  );
}

function OnboardingForm() {
  const router = useRouter();
  // The tier chosen on the pricing page, carried through sign-up so the
  // choice survives. Nothing is charged here: billing needs an organization
  // to bill, which is the thing being created.
  const plan = useSearchParams()?.get("plan") ?? null;

  const [name, setName] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function onSubmit(event: React.FormEvent) {
    event.preventDefault();
    const trimmed = name.trim();
    if (!trimmed) {
      setError("Give the organisation a name.");
      return;
    }
    setError("");
    setBusy(true);
    try {
      const { data } = await orgClient.post("/api/organizations", { name: trimmed });
      const organization = data.data;
      // Make it the active one before leaving, or the dashboard arrives with
      // no scope and every request on it answers 400: the state this whole
      // page exists to prevent.
      setActiveOrg(organization.id);
      // afterSetupPath, not the dashboard: on a project that sells
      // something the plan chosen before sign-up is paid for next, and
      // this page is the last step standing between the two.
      router.push(afterSetupPath(plan));
    } catch {
      setError("That did not save. Check your connection and try again.");
      setBusy(false);
    }
  }

  return (
    <main className="flex min-h-screen items-center justify-center bg-bg-secondary px-6 py-16">
      <div className="w-full max-w-md">
        <div className="mb-8 text-center">
          <span className="mx-auto flex h-12 w-12 items-center justify-center rounded-xl bg-accent-soft">
            <Building2 className="h-6 w-6 text-accent" aria-hidden="true" />
          </span>
          <h1 className="mt-5 text-2xl font-bold tracking-tight text-foreground">
            Create your organisation
          </h1>
          <p className="mt-2 text-sm leading-relaxed text-text-secondary">
            Everything in this app belongs to an organisation. Yours is where
            your work and your team live, and you can invite people once it
            exists.
          </p>
        </div>

        <form
          onSubmit={onSubmit}
          className="rounded-2xl border border-border bg-background p-7 shadow-sm"
        >
          <label htmlFor="organization-name" className="block text-sm font-medium text-foreground">
            Organisation name
          </label>
          <input
            id="organization-name"
            autoFocus
            required
            maxLength={160}
            value={name}
            onChange={(event) => setName(event.target.value)}
            placeholder="Acre Studio"
            aria-invalid={error ? "true" : undefined}
            aria-describedby={error ? "organization-error" : "organization-hint"}
            className={
              "mt-2 w-full rounded-lg border bg-background px-3.5 py-2.5 text-sm text-foreground outline-none transition-colors placeholder:text-text-muted focus:ring-2 " +
              (error
                ? "border-danger focus:border-danger focus:ring-danger/25"
                : "border-border focus:border-accent focus:ring-accent/25")
            }
          />
          {error ? (
            <p id="organization-error" role="alert" className="mt-2 text-sm text-danger-text">
              {error}
            </p>
          ) : (
            <p id="organization-hint" className="mt-2 text-sm text-text-secondary">
              Usually your company or team name. You can change it later.
            </p>
          )}

          <button
            type="submit"
            disabled={busy}
            aria-busy={busy}
            className="mt-6 inline-flex h-11 w-full items-center justify-center gap-2 rounded-lg bg-accent px-5 text-sm font-medium text-accent-fg transition-colors hover:bg-accent-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40 focus-visible:ring-offset-2 disabled:opacity-80"
          >
            {busy ? (
              <>
                <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
                Creating
              </>
            ) : (
              "Create organisation"
            )}
          </button>
        </form>

        <p className="mt-6 text-center text-sm text-text-secondary">
          Been invited to one instead?{" "}
          <a
            href="/invitations/accept"
            className="rounded font-medium text-accent-text underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
          >
            Accept your invitation
          </a>
        </p>
      </div>
    </main>
  );
}
`
}
