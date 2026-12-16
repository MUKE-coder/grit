package scaffold

// Themed web auth pages (v3.28.1). Web uses a simpler auth flow than
// admin — direct api.post calls + useRouter, no react-hook-form — but the
// same <AuthShell> shell so all three themes render correctly. Pages stay
// thin: the shell owns the chrome; pages own the form.

func webThemedLoginPage() string {
	return `"use client";

import { Suspense, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { api } from "@/lib/api";
import { getApiErrorMessage } from "@/lib/api-core";
import { AuthShell } from "@/components/auth/AuthShell";
import { setWebSessionMarker } from "@/lib/web-session";
import { afterSignInPath } from "@/lib/after-signup";

const inputBase =
  "w-full rounded-[var(--auth-radius)] border bg-[var(--auth-card)] px-4 py-3 text-[var(--auth-fg)] placeholder:text-[var(--auth-muted)] focus:outline-none focus:ring-2 transition-colors";
const inputOk = inputBase + " border-[var(--auth-border)] focus:border-[var(--auth-primary)] focus:ring-[var(--auth-primary)]/30";

function LoginForm() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  // A login can end in two places: signed in, or holding a short-lived
  // pending token because the account has 2FA on and this device is not
  // trusted. Without this the password was accepted, nothing was signed in,
  // and the person was sent to the home page as a guest (grit#105).
  const [pendingToken, setPendingToken] = useState("");
  const [factorMethod, setFactorMethod] = useState("app");
  const [code, setCode] = useState("");
  const [useBackup, setUseBackup] = useState(false);
  const [trustDevice, setTrustDevice] = useState(false);

  const goHome = () => {
    // The web-origin marker, stamped only once there is really a session.
    // Stamping it beside a pending token told the middleware somebody was
    // signed in when they were not.
    setWebSessionMarker();
    const next = searchParams?.get("next");
    // ?next= wins, because it is the page they were trying to reach when
    // the guard stopped them. Otherwise into the app: somebody who has
    // just signed in asked to be inside, not back on the front page.
    router.push(next && next.startsWith("/") ? next : afterSignInPath());
  };

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      // API sets HttpOnly grit_access + grit_refresh via Set-Cookie.
      // withCredentials on the axios client carries them on subsequent
      // requests automatically.
      const res = await api.post("/api/auth/login", { email, password });
      // 2FA accounts stop here: the API answers with a pending token and no
      // user, and the next step is the code, not the home page.
      const d = res?.data?.data as
        | { totp_required?: boolean; pending_token?: string; method?: string }
        | undefined;
      if (d?.totp_required && d.pending_token) {
        setPendingToken(d.pending_token);
        // Which factor the account uses. Empty means an authenticator, which
        // is what every account meant before codes by email existed.
        setFactorMethod(d.method ?? "app");
        return;
      }
      // v3.31.42: stamp the web-origin marker so the middleware
      // recognises this session as a web-app session and lets
      // protected pages render. The API cookie alone isn't enough
      // because it's scoped to the API origin -- the web middleware
      // can't see it. Honours ?next= so a bounce off a protected page
      // returns the user to where they were headed.
      goHome();
    } catch (err: unknown) {
      setError(getApiErrorMessage(err, "Invalid email or password"));
    } finally {
      setLoading(false);
    }
  };

  const onVerify = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!pendingToken) return;
    setError("");
    setLoading(true);
    try {
      await api.post(
        useBackup ? "/api/auth/totp/backup-codes/verify" : "/api/auth/totp/verify",
        { pending_token: pendingToken, code: code.trim(), trust_device: trustDevice },
      );
      goHome();
    } catch (err: unknown) {
      setError(getApiErrorMessage(err, "That code was not accepted"));
    } finally {
      setLoading(false);
    }
  };

  // Step two, rendered instead of the credentials form rather than beneath
  // it, so there is one obvious thing to do.
  if (pendingToken) {
    return (
      <AuthShell
        mode="login"
        title="Two-factor authentication"
        subtitle={
          useBackup
            ? "Enter one of your backup codes"
            : factorMethod === "email"
              ? "We emailed you a 6-digit code. It expires in a few minutes."
              : "Enter the 6-digit code from your authenticator app"
        }
        errorMessage={error}
      >
        <form onSubmit={onVerify} className="space-y-5">
          <div className="space-y-2">
            <label htmlFor="totp-code" className="block text-sm font-medium" style={{ color: "var(--auth-muted)" }}>
              {useBackup ? "Backup code" : "Authentication code"}
            </label>
            <input
              id="totp-code"
              name="code"
              value={code}
              onChange={(e) => setCode(e.target.value)}
              className={inputOk}
              placeholder={useBackup ? "xxxx-xxxx" : "123456"}
              inputMode={useBackup ? "text" : "numeric"}
              autoComplete="one-time-code"
              autoFocus
              required
            />
          </div>

          <label className="flex items-center gap-2 text-sm" style={{ color: "var(--auth-muted)" }}>
            <input
              type="checkbox"
              checked={trustDevice}
              onChange={(e) => setTrustDevice(e.target.checked)}
            />
            Trust this device for 30 days
          </label>

          <button
            type="submit"
            disabled={loading}
            className="w-full rounded-[var(--auth-radius)] bg-[var(--auth-primary)] px-4 py-3 font-medium text-[var(--auth-primary-fg)] transition-opacity disabled:opacity-60"
          >
            {loading ? "Verifying..." : "Verify"}
          </button>

          <button
            type="button"
            onClick={() => {
              setUseBackup(!useBackup);
              setCode("");
              setError("");
            }}
            className="w-full text-sm underline"
            style={{ color: "var(--auth-muted)" }}
          >
            {useBackup ? "Use your authenticator instead" : "Use a backup code"}
          </button>
        </form>
      </AuthShell>
    );
  }

  return (
    <AuthShell
      mode="login"
      title="Welcome back"
      subtitle="Sign in to your account"
      errorMessage={error}
    >
      <form onSubmit={onSubmit} className="space-y-5">
        <div className="space-y-2">
          <label htmlFor="email" className="block text-sm font-medium" style={{ color: "var(--auth-muted)" }}>
            Email
          </label>
          <input
            id="email"
            type="email"
            autoComplete="username"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            className={inputOk}
            placeholder="you@example.com"
            required
            autoFocus
          />
        </div>

        <div className="space-y-2">
          <label htmlFor="password" className="block text-sm font-medium" style={{ color: "var(--auth-muted)" }}>
            Password
          </label>
          <div className="relative">
            <input
              id="password"
              type={showPassword ? "text" : "password"}
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className={inputOk + " pr-16"}
              placeholder="Enter your password"
              required
            />
            <button
              type="button"
              onClick={() => setShowPassword(!showPassword)}
              className="absolute right-1.5 top-1/2 -translate-y-1/2 rounded px-2 py-1.5 text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--auth-primary)]/40"
              style={{ color: "var(--auth-muted)" }}
            >
              {showPassword ? "Hide" : "Show"}
            </button>
          </div>
          {/* The one link a sign-in screen cannot do without, and the web
              app's had none: the page existed and nothing reached it. */}
          <p className="text-right">
            <a
              href="/forgot-password"
              className="rounded text-sm underline-offset-4 hover:underline"
              style={{ color: "var(--auth-primary-text)" }}
            >
              Forgot your password?
            </a>
          </p>
        </div>

        <button
          type="submit"
          disabled={loading}
          className="w-full rounded-[var(--auth-radius)] py-3 font-medium disabled:opacity-50 transition-colors"
          style={{ background: "var(--auth-primary)", color: "var(--auth-primary-fg)" }}
        >
          {loading ? "Signing in" : "Sign in"}
        </button>
      </form>
    </AuthShell>
  );
}

// useSearchParams reads the URL on the client. Without a Suspense boundary the
// whole route bails out of prerendering and "next build" fails outright.
export default function LoginPage() {
  return (
    <Suspense fallback={null}>
      <LoginForm />
    </Suspense>
  );
}
`
}

func webThemedRegisterPage() string {
	return `"use client";

import { Suspense, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { api } from "@/lib/api";
import { getApiErrorMessage } from "@/lib/api-core";
import { AuthShell } from "@/components/auth/AuthShell";
import { setWebSessionMarker } from "@/lib/web-session";
import { afterSignupPath } from "@/lib/after-signup";
import { PasswordStrength } from "@/components/password-strength";

const inputBase =
  "w-full rounded-[var(--auth-radius)] border bg-[var(--auth-card)] px-4 py-3 text-[var(--auth-fg)] placeholder:text-[var(--auth-muted)] focus:outline-none focus:ring-2 transition-colors";
const inputOk = inputBase + " border-[var(--auth-border)] focus:border-[var(--auth-primary)] focus:ring-[var(--auth-primary)]/30";

// "team-plus" reads "Team plus".
//
// Built from the slug rather than fetched, because the reader chose the tier
// on the previous screen and a second request for a word they have just read
// is a spinner where a sentence belongs.
function planLabel(slug: string): string {
  const words = slug.replace(/[-_]+/g, " ").trim();
  return words.charAt(0).toUpperCase() + words.slice(1);
}

// useSearchParams reads the URL on the client. Without a Suspense boundary the
// whole route bails out of prerendering and "next build" fails outright.
export default function RegisterPage() {
  return (
    <Suspense fallback={null}>
      <RegisterForm />
    </Suspense>
  );
}

function RegisterForm() {
  const router = useRouter();
  // The tier chosen on the pricing page, carried as /register?plan=pro so
  // that picking one and then signing up is a single decision rather than
  // two. Absent when somebody came straight here, which is allowed.
  const plan = useSearchParams()?.get("plan") ?? null;
  const [firstName, setFirstName] = useState("");
  const [lastName, setLastName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      await api.post("/api/auth/register", {
        first_name: firstName,
        last_name: lastName,
        email,
        password,
      });
      // v3.31.42: stamp the web-origin marker. See lib/web-session.ts.
      setWebSessionMarker();
      // Not "/" . Sending a new account back to the marketing page it just
      // came from is the flow having no end: nothing says the sign-up
      // worked and there is no way in. afterSignupPath knows what this
      // project needs next, which with organizations is not the dashboard.
      router.push(afterSignupPath(plan));
    } catch (err: unknown) {
      setError(getApiErrorMessage(err, "Registration failed"));
    } finally {
      setLoading(false);
    }
  };

  return (
    <AuthShell
      mode="sign-up"
      title="Create your account"
      subtitle={
        // Say the tier back. A choice made one screen ago and never mentioned
        // again reads as a choice that was not recorded.
        plan ? "Signing up for the " + planLabel(plan) + " plan" : "Sign up to get started"
      }
      errorMessage={error}
    >
      <form onSubmit={onSubmit} className="space-y-5">
        <div className="grid grid-cols-2 gap-4">
          <div className="space-y-2">
            <label htmlFor="firstName" className="block text-sm font-medium" style={{ color: "var(--auth-muted)" }}>
              First name
            </label>
            <input
              id="firstName"
              type="text"
              value={firstName}
              onChange={(e) => setFirstName(e.target.value)}
              className={inputOk}
              placeholder="Ada"
              required
            />
          </div>
          <div className="space-y-2">
            <label htmlFor="lastName" className="block text-sm font-medium" style={{ color: "var(--auth-muted)" }}>
              Last name
            </label>
            <input
              id="lastName"
              type="text"
              value={lastName}
              onChange={(e) => setLastName(e.target.value)}
              className={inputOk}
              placeholder="Lovelace"
              required
            />
          </div>
        </div>

        <div className="space-y-2">
          <label htmlFor="email" className="block text-sm font-medium" style={{ color: "var(--auth-muted)" }}>
            Email
          </label>
          <input
            id="email"
            type="email"
            autoComplete="username"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            className={inputOk}
            placeholder="you@example.com"
            required
          />
        </div>

        <div className="space-y-2">
          <label htmlFor="password" className="block text-sm font-medium" style={{ color: "var(--auth-muted)" }}>
            Password
          </label>
          <input
            id="password"
            type="password"
            autoComplete="new-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            className={inputOk}
            placeholder="At least 8 characters"
            aria-describedby="password-strength"
            minLength={8}
            required
          />
          <PasswordStrength value={password} about={[email, firstName, lastName]} />
        </div>

        <button
          type="submit"
          disabled={loading}
          className="w-full rounded-[var(--auth-radius)] py-3 font-medium disabled:opacity-50 transition-colors"
          style={{ background: "var(--auth-primary)", color: "var(--auth-primary-fg)" }}
        >
          {loading ? "Creating your account" : "Create account"}
        </button>
      </form>
    </AuthShell>
  );
}
`
}

// webThemedResetPasswordPage is where the emailed reset link lands when
// OAUTH_FRONTEND_URL points at the web app rather than the admin. Both need the
// page or the flow dead-ends on a 404 depending on how the project is configured.
func webThemedResetPasswordPage() string {
	return `"use client";

import { Suspense, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { api } from "@/lib/api";
import { getApiErrorMessage } from "@/lib/api-core";
import { AuthShell } from "@/components/auth/AuthShell";
import { AuthDone } from "@/components/auth/AuthDone";
import { PasswordStrength } from "@/components/password-strength";

const inputBase =
  "w-full rounded-[var(--auth-radius)] border bg-[var(--auth-card)] px-4 py-3 text-[var(--auth-fg)] placeholder:text-[var(--auth-muted)] focus:outline-none focus:ring-2 transition-colors";
const inputOk = inputBase + " border-[var(--auth-border)] focus:border-[var(--auth-primary)] focus:ring-[var(--auth-primary)]/30";

function ResetPasswordForm() {
  const router = useRouter();
  const token = useSearchParams().get("token") ?? "";
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState("");
  const [done, setDone] = useState(false);
  const [loading, setLoading] = useState(false);

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");

    if (password.length < 8) {
      setError("Password must be at least 8 characters");
      return;
    }
    if (password !== confirm) {
      setError("Passwords do not match");
      return;
    }

    setLoading(true);
    try {
      await api.post("/api/auth/reset-password", { token, password });
      setDone(true);
      // The reset signed every device out, so there is nowhere to go but login.
      setTimeout(() => router.push("/login"), 2500);
    } catch (err: unknown) {
      setError(getApiErrorMessage(err, "Something went wrong. Please try again."));
    } finally {
      setLoading(false);
    }
  };

  // A link with no token was mangled in transit or typed by hand. Say so rather
  // than collecting a password that could never be saved.
  if (!token) {
    return (
      <AuthShell
        mode="reset"
        title="This link is incomplete"
        subtitle="Request a new password reset link and use the most recent email."
        showSocial={false}
      >
        <a
          href="/forgot-password"
          className="block w-full rounded-[var(--auth-radius)] py-3 text-center font-medium transition-colors"
          style={{ background: "var(--auth-primary)", color: "var(--auth-primary-fg)" }}
        >
          Request a new link
        </a>
      </AuthShell>
    );
  }

  return (
    <AuthShell
      mode="reset"
      title={done ? "Password updated" : "Choose a new password"}
      subtitle={
        done
          ? "You have been signed out everywhere, on every device."
          : "Pick something at least 8 characters long. This also signs you out of every device."
      }
      errorMessage={error}
      showSocial={false}
    >
      {done && (
        <AuthDone kind="done">
          <p>Taking you to sign in. Use your new password there.</p>
        </AuthDone>
      )}

      {!done && (
        <form onSubmit={onSubmit} className="space-y-5">
          <div className="space-y-2">
            <label htmlFor="password" className="block text-sm font-medium" style={{ color: "var(--auth-muted)" }}>
              New password
            </label>
            <input
              id="password"
              type="password"
              autoComplete="new-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className={inputOk}
              placeholder="At least 8 characters"
              aria-describedby="password-strength"
              autoFocus
            />
            <PasswordStrength value={password} />
          </div>

          <div className="space-y-2">
            <label htmlFor="confirm" className="block text-sm font-medium" style={{ color: "var(--auth-muted)" }}>
              Confirm password
            </label>
            <input
              id="confirm"
              type="password"
              autoComplete="new-password"
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
              className={inputOk}
              placeholder="Re-enter your password"
            />
          </div>

          <button
            type="submit"
            disabled={loading}
            className="w-full rounded-[var(--auth-radius)] py-3 font-medium disabled:opacity-50 transition-colors"
            style={{ background: "var(--auth-primary)", color: "var(--auth-primary-fg)" }}
          >
            {loading ? "Updating..." : "Update password"}
          </button>
        </form>
      )}
    </AuthShell>
  );
}

// useSearchParams needs a Suspense boundary or the route opts out of static
// rendering and the build warns.
export default function ResetPasswordPage() {
  return (
    <Suspense fallback={null}>
      <ResetPasswordForm />
    </Suspense>
  );
}
`
}

func webThemedForgotPasswordPage() string {
	return `"use client";

import { useState } from "react";
import { api } from "@/lib/api";
import { getApiErrorMessage } from "@/lib/api-core";
import { AuthShell } from "@/components/auth/AuthShell";
import { AuthDone } from "@/components/auth/AuthDone";

const inputBase =
  "w-full rounded-[var(--auth-radius)] border bg-[var(--auth-card)] px-4 py-3 text-[var(--auth-fg)] placeholder:text-[var(--auth-muted)] focus:outline-none focus:ring-2 transition-colors";
const inputOk = inputBase + " border-[var(--auth-border)] focus:border-[var(--auth-primary)] focus:ring-[var(--auth-primary)]/30";

export default function ForgotPasswordPage() {
  const [email, setEmail] = useState("");
  const [submitted, setSubmitted] = useState(false);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      await api.post("/api/auth/forgot-password", { email });
      setSubmitted(true);
    } catch (err: unknown) {
      setError(getApiErrorMessage(err, "Something went wrong. Please try again."));
    } finally {
      setLoading(false);
    }
  };

  return (
    <AuthShell
      mode="forgot"
      title={submitted ? "Check your email" : "Reset your password"}
      subtitle={
        submitted
          ? "If an account exists for that email, a reset link is on its way."
          : "Enter your email and we'll send you a link to reset your password."
      }
      errorMessage={error}
      showSocial={false}
    >
      {submitted && (
        <AuthDone address={email}>
          <p>It should arrive within a minute. Look in your spam folder if it does not.</p>
          <p className="mt-2">
            Wrong address?{" "}
            <button
              type="button"
              onClick={() => setSubmitted(false)}
              className="rounded font-medium text-accent-text underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
            >
              Try a different one
            </button>
          </p>
        </AuthDone>
      )}

      {!submitted && (
        <form onSubmit={onSubmit} className="space-y-5">
          <div className="space-y-2">
            <label htmlFor="email" className="block text-sm font-medium" style={{ color: "var(--auth-muted)" }}>
              Email
            </label>
            <input
              id="email"
              type="email"
              autoComplete="username"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              className={inputOk}
              placeholder="you@example.com"
              required
              autoFocus
            />
          </div>

          <button
            type="submit"
            disabled={loading}
            className="w-full rounded-[var(--auth-radius)] py-3 font-medium disabled:opacity-50 transition-colors"
            style={{ background: "var(--auth-primary)", color: "var(--auth-primary-fg)" }}
          >
            {loading ? "Sending..." : "Send reset link"}
          </button>
        </form>
      )}
    </AuthShell>
  );
}
`
}
