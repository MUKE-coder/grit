package scaffold

// The screen you get after an auth form succeeds.
//
// Both pages that have one rendered nothing at all. forgot-password and
// reset-password wrap their form in {!submitted && ...}, so once the form had
// been sent the AuthShell got an empty children slot: a card with a heading, a
// sentence, and then sixty pixels of nothing where the form used to be. It
// read as a page that had half finished rather than one that had succeeded.
//
// It also said less than it needed to. A screen that ends in "we sent you
// something" has three jobs, and that card did none of them: say which address
// it went to, say what to look for and when, and say what to do if it does not
// arrive. Somebody who mistypes their email otherwise waits forever for a
// message that was never going to come, and the commonest support question in
// any product is "I did not get the email".
//
// Saying the address back is safe. It is the address they typed, so it tells
// an attacker nothing they did not already submit, and it is the only way a
// typo is ever noticed. The wording still refuses to confirm that an account
// exists, which is the one thing that would leak.

// webAuthDone emits apps/web/components/auth/AuthDone.tsx.
func webAuthDone() string {
	return `"use client";

import type { ReactNode } from "react";
import { CheckCircle2, MailCheck } from "lucide-react";

export interface AuthDoneProps {
  /** "sent" for a message on its way, "done" for something that has happened. */
  kind?: "sent" | "done";
  /** The address it went to. Shown back so a typo is visible. */
  address?: string;
  /** What to look for, and when. */
  children?: ReactNode;
  /** The way on, if there is one. */
  action?: ReactNode;
}

// The body of a successful auth screen. The heading and the sentence above it
// belong to AuthShell; this is what goes where the form was.
export function AuthDone({ kind = "sent", address, children, action }: AuthDoneProps) {
  const Icon = kind === "sent" ? MailCheck : CheckCircle2;

  return (
    <div className="text-center">
      <span className="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-success/10">
        <Icon className="h-6 w-6 text-success" aria-hidden="true" />
      </span>

      {address ? (
        <p className="mt-5 text-sm text-text-secondary">
          Sent to{" "}
          <span className="font-medium text-foreground">{address}</span>
        </p>
      ) : null}

      {children ? (
        <div className="mt-3 text-sm leading-relaxed text-text-secondary">{children}</div>
      ) : null}

      {action ? <div className="mt-6">{action}</div> : null}
    </div>
  );
}
`
}
