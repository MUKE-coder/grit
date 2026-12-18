#!/usr/bin/env python3
"""Start a generated app's dev server and prove the page actually renders.

Why this exists
---------------
Every generated project shipped this for twenty months:

    "dev": "rm -rf .next && next dev --webpack --port 3001"

Measured, time from pnpm dev to a rendered /login: 36.3s with both of those,
5.6s with neither. 6.5x. "rm -rf .next" deletes the incremental compilation
cache on every start and arrived in a commit whose message says it was added
"for faster startup on repeated runs". "--webpack" worked around grit#77, an
upstream Turbopack font-loader bug that closed on 2026-09-02.

Nothing caught either one because nothing measured either one. A unit test can
assert the script's text, and one does. It cannot assert that the app still
renders once the workaround is gone, and the workaround's own comment warned
that the bug "does not reproduce on every machine". So this starts the real
server and reads the real page.

It asserts a render, not an HTTP 200, because grit#77's symptom was that the
app served HTML and never rendered.

What it does and does not prove
-------------------------------
Two separate things, deliberately. It reads the dev script's text and refuses
if either marker is back, and it starts "next dev" itself on a port it chooses.
It therefore does not execute the dev script, because the script pins a port
and two apps in one CI job would collide on it. So: "the script is clean" and
"the app renders under Turbopack" are both proven, and "running the script
renders the page" is inferred from the two. A unit test in internal/scaffold
holds the other end, asserting the script's exact content.

Usage:
    python scripts/dev-render-guard.py <app-dir> --route /login --port 3401
"""

import argparse
import os
import re
import signal
import subprocess
import sys
import time
import urllib.request

# Next prints a non-ASCII glyph in its banner and this guard's whole job is to
# show that output when something fails. On a Windows console that is cp1252,
# where writing it raises UnicodeEncodeError and the real failure is replaced
# by a traceback about an arrow.
for stream in (sys.stdout, sys.stderr):
    try:
        stream.reconfigure(encoding="utf-8", errors="replace")
    except Exception:
        pass

# Markers that mean Next served a page but the app is broken. The font-module
# one is grit#77's own signature.
BROKEN = [
    "__next_error__",
    "Failed to compile",
    "Module not found",
    "turbopack-next/internal/font/google",
]


def dev_script(app: str) -> str:
    import json

    with open(os.path.join(app, "package.json"), encoding="utf-8") as fh:
        return json.load(fh).get("scripts", {}).get("dev", "")


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("app")
    ap.add_argument("--route", default="/login")
    ap.add_argument("--port", type=int, default=3401)
    ap.add_argument("--expect", default="password",
                    help="text the rendered page must contain")
    ap.add_argument("--timeout", type=int, default=300)
    ap.add_argument("--budget", type=float, default=0.0,
                    help="fail if the first render takes longer than this many seconds")
    args = ap.parse_args()

    app = os.path.abspath(args.app)

    # Git Bash converts an argument that looks like an absolute POSIX path into
    # a Windows one, so "--route /login" arrives as
    # "C:/Program Files/Git/login" and the guard then fetches a URL that cannot
    # exist. A drive letter in a route is never anything else, so recover the
    # last segment and say so rather than failing with a confusing URL.
    route = args.route
    if ":" in route:
        recovered = "/" + route.rstrip("/").rsplit("/", 1)[-1]
        print(f"note: the shell rewrote the route {route!r}, reading it as {recovered!r}")
        route = recovered
    if not route.startswith("/"):
        route = "/" + route

    # Precondition. Without this the guard passes just as happily against the
    # slow script it exists to keep out, and reports nothing.
    script = dev_script(app)
    if "next dev" not in script:
        print(f"PRECONDITION FAILED: {app} has no next dev script: {script!r}")
        return 2
    for banned, why in (("rm -rf .next", "deletes the incremental cache on every start"),
                        ("--webpack", "opts out of Turbopack")):
        if banned in script:
            print(f"PRECONDITION FAILED: dev script {banned!r} {why}: {script!r}")
            return 2
    print(f"dev script: {script}")

    url = f"http://127.0.0.1:{args.port}{route}"
    logpath = os.path.join(app, ".dev-render-guard.log")
    log = open(logpath, "w", encoding="utf-8", errors="replace")
    # start_new_session so the whole process group can be killed: next dev
    # spawns children and killing only the parent leaves the port held.
    popen_kwargs = {}
    if os.name == "posix":
        popen_kwargs["start_new_session"] = True
    proc = subprocess.Popen(
        ["pnpm", "exec", "next", "dev", "--port", str(args.port)],
        cwd=app, stdout=log, stderr=subprocess.STDOUT,
        shell=(os.name == "nt"), **popen_kwargs,
    )

    body, took, status = "", None, None
    started = time.time()
    try:
        deadline = started + args.timeout
        while time.time() < deadline:
            if proc.poll() is not None:
                break
            try:
                with urllib.request.urlopen(url, timeout=10) as resp:
                    status = resp.status
                    body = resp.read().decode("utf-8", "replace")
                if status == 200 and len(body) > 2000:
                    took = time.time() - started
                    break
            except Exception:
                time.sleep(1)
    finally:
        try:
            if os.name == "posix":
                os.killpg(os.getpgid(proc.pid), signal.SIGTERM)
            else:
                # /T takes the children with it. Without this the server
                # survives, holds the port, and the next run is told that
                # another dev server is already running.
                subprocess.run(["taskkill", "/PID", str(proc.pid), "/T", "/F"],
                               capture_output=True)
            proc.wait(timeout=20)
        except Exception:
            proc.kill()
        log.close()

    def fail(msg: str) -> int:
        print(f"FAIL: {msg}")
        print(f"--- {logpath} ---")
        with open(logpath, encoding="utf-8", errors="replace") as fh:
            sys.stdout.write(fh.read()[-4000:])
        return 1

    if took is None:
        return fail(f"{url} never rendered within {args.timeout}s (status {status}, {len(body)} bytes)")
    for marker in BROKEN:
        if marker in body:
            return fail(f"the page rendered but carries {marker!r}, so the app is broken")
    if args.expect and args.expect not in body:
        return fail(f"the page does not contain {args.expect!r}, so it is not the page we asked for")

    print(f"OK: {url} rendered in {took:.1f}s, {len(body)} bytes, contains {args.expect!r}")
    if args.budget and took > args.budget:
        print(f"FAIL: {took:.1f}s is over the {args.budget:.0f}s budget for a first render")
        return 1
    # A killed child can still hold the handle on Windows for a moment. The
    # log has nothing to say on success, so failing to delete it is not a
    # failure of the check.
    try:
        os.remove(logpath)
    except OSError:
        pass
    return 0


if __name__ == "__main__":
    sys.exit(main())
