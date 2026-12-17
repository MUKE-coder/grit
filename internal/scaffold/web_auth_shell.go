package scaffold

import "strings"

// The customer's sign-in screen, which is not the operator's.
//
// Until v3.594.0 apps/web was given the admin panel's eight themed auth
// shells, copied file for file. A customer signing up for the product met a
// purple split screen reading "Manage everything in one place. The admin
// dashboard for your application", with "Built with Grit: Go + React
// framework" in the corner. Three sentences, none of them addressed to them,
// one of them advertising somebody else's framework on the page where the
// product asks for a password.
//
// So the web app gets one shell of its own: a single card in the middle of a
// quiet page, in the web app's own tokens rather than the panel's theme
// tokens. One layout, not eight, because a customer never picks between them
// and eight files is eight places for the padding to drift.
//
// The --auth-* custom properties are still published. Every form control in
// the four auth pages is styled against them, and a shell that stops
// publishing one renders an input with no border and no error.

// webAuthShell emits apps/web/components/auth/AuthShell.tsx.
func webAuthShell(opts Options) string {
	initial := "A"
	if opts.ProjectName != "" {
		initial = strings.ToUpper(string([]rune(opts.ProjectName)[0]))
	}
	return `"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { SocialAuthButtons, SocialAuthDivider } from "./SocialAuthButtons";

export type AuthMode = "login" | "sign-up" | "forgot" | "reset";

export interface AuthShellProps {
  mode: AuthMode;
  title: string;
  subtitle?: string;
  children: ReactNode;
  /** Server-side error from the sign-in or sign-up call. */
  errorMessage?: string;
  /** Show the social buttons and their divider. Defaults to true. */
  showSocial?: boolean;
}

// Where each screen sends somebody who is on the wrong one.
const switchLinks: Record<AuthMode, { hint: string; href: string; label: string }> = {
  "login":    { hint: "New here?", href: "/register", label: "Create an account" },
  "sign-up":  { hint: "Already have an account?", href: "/login", label: "Sign in" },
  "forgot":   { hint: "Remembered it?", href: "/login", label: "Back to sign in" },
  "reset":    { hint: "Remembered it?", href: "/login", label: "Back to sign in" },
};

export function AuthShell({
  mode,
  title,
  subtitle,
  children,
  errorMessage,
  showSocial = true,
}: AuthShellProps) {
  const sw = switchLinks[mode];

  return (
    <div
      className="flex min-h-screen flex-col items-center justify-center bg-bg-secondary px-6 py-12"
      style={
        {
          // The form controls inside read these, not Tailwind classes, so the
          // same inputs fit here and in the admin without a second copy.
          ["--auth-bg" as string]: "var(--color-bg-secondary)",
          ["--auth-fg" as string]: "var(--color-foreground)",
          ["--auth-card" as string]: "var(--color-background)",
          ["--auth-border" as string]: "var(--color-border)",
          ["--auth-muted" as string]: "var(--color-text-muted)",
          ["--auth-primary" as string]: "var(--color-accent)",
          ["--auth-primary-fg" as string]: "var(--color-accent-fg)",
          ["--auth-accent" as string]: "var(--color-accent)",
          ["--auth-radius" as string]: "0.5rem",
        } as React.CSSProperties
      }
    >
      <Link
        href="/"
        className="mb-8 flex items-center gap-2.5 rounded focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
      >
        <span className="flex h-9 w-9 items-center justify-center rounded-xl border border-accent/20 bg-accent/15 font-mono text-sm font-bold text-accent-text">
          ` + initial + `
        </span>
        <span className="text-lg font-bold tracking-tight text-foreground">
          ` + opts.ProjectName + `
        </span>
      </Link>

      <main className="w-full max-w-[26rem]">
        <div className="rounded-2xl border border-border bg-background p-8 shadow-sm">
          <h1 className="text-2xl font-bold tracking-tight text-foreground">{title}</h1>
          {subtitle ? (
            <p className="mt-2 text-sm leading-relaxed text-text-secondary">{subtitle}</p>
          ) : null}

          <ErrorBanner message={errorMessage} />

          <div className="mt-7">{children}</div>

          {showSocial ? (
            <div className="mt-7">
              <SocialAuthDivider />
              <SocialAuthButtons />
            </div>
          ) : null}
        </div>

        <p className="mt-7 text-center text-sm text-text-secondary">
          {sw.hint}{" "}
          <Link
            href={sw.href}
            className="rounded font-medium text-accent-text underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
          >
            {sw.label}
          </Link>
        </p>
      </main>
    </div>
  );
}

function ErrorBanner({ message }: { message?: string }) {
  if (!message) {
    return null;
  }
  return (
    <div
      role="alert"
      className="mt-6 rounded-lg border border-danger-line bg-danger-soft px-4 py-3 text-sm text-danger-text"
    >
      {message}
    </div>
  );
}
`
}
