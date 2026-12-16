# AGENTS.md

Start here if you are an AI agent, or a person, about to change this
repository. Grit is a full-stack meta-framework: a Go CLI that writes Go (Gin,
GORM) and Next.js or TanStack projects.

The one thing to understand before anything else: **almost nothing in
`internal/` is code that runs for a user. It is code that writes code.** A
change here compiles cleanly and reaches people as a file in their project that
is wrong, missing, or subtly different from the file next to it. That is why the
verification steps below are not optional, and why every directory has its own
rules.

## Read in this order

| Document | What it gives you |
|---|---|
| [TERMINOLOGY.md](TERMINOLOGY.md) | One name per thing. Settles the words with two meanings here, and the predicate traps that cost the most. |
| [API_DESIGN.md](API_DESIGN.md) | The HTTP contract the generated API honours, as a contract. |
| [docs/](docs/) | The documentation site, which is the specification a user reads. What Grit is, every feature, every command: `cd docs && pnpm dev`, or read it at gritframework.dev. |
| [the changelog](docs/app/docs/changelog/page.tsx) | Why each change was made, newest first. The fastest way to understand a piece of this codebase is usually to find the release that introduced it. |

The master specification and the phase list are kept out of this repository on
purpose, so they are not linked here: they carry positioning and planning that
is not a contributor's business. Nothing in them is needed to make a change
safely. What is needed is this file, the directory file below, and the docs
site, which is the same specification written for the people who use Grit.

Then the file for the directory you are editing:

| File | Covers |
|---|---|
| [internal/scaffold/AGENTS.md](internal/scaffold/AGENTS.md) | The project writer. Delivery's two lists, the path helpers, string templates. |
| [internal/generate/AGENTS.md](internal/generate/AGENTS.md) | The resource generator. Injection anchors, and why every injection needs a removal. |
| [cmd/grit/AGENTS.md](cmd/grit/AGENTS.md) | The CLI surface, the three version spots, and the release ritual. |
| [internal/ui/AGENTS.md](internal/ui/AGENTS.md) | The CLI design system: seven colour roles, ANSI fallbacks, `NO_COLOR`. |
| [docs/AGENTS.md](docs/AGENTS.md) | The docs site. Generated tutorials, the changelog, no em dashes. |
| [examples/AGENTS.md](examples/AGENTS.md) | The checked-in applications. They are output: fix the template, not the example. |

## The rules that hold everywhere

1. **Delivery has two lists.** A framework-owned file needs the new-project map
   *and* the upgrade writer. A file in only one reaches half the projects, and
   the failure is silent. Prefer one `writeXFiles(root, opts)` writer called
   from both.

2. **Compilation is not verification.** `go build` passing says nothing about
   whether the generated app runs. Scaffold a project, install it, stand it up,
   and open the page you changed.

3. **Rebuild the binary before testing a template change.** There are three
   copies of `grit.exe` on this machine, and `go build ./...` updates none of
   the ones on your PATH. Check with `grit version`.

4. **Stage new files explicitly** and verify with `git diff --cached --stat`
   before committing. A ` M` in `git status` means *unstaged*, and that shipped
   one release empty.

5. **No em dashes** in anything a person reads: docs, UI copy, commit messages,
   comments.

6. **Bugs in GORM Studio, Sentinel or Pulse get an issue on their repository**,
   not a workaround here. They are separate projects of ours.

7. **Comments explain why, not what.** The codebase is dense with the reasons
   behind decisions, because the decisions are mostly about failures that were
   invisible. Keep that up: a comment saying what a line does is noise, one
   saying which bug it prevents is the only record of that bug.

## Red lines for a template you write or change

An independent review of a scaffolded project found 109 issues, 3 of them
Critical and 26 High (Phase 8 in PHASES.md, all fixed). Every line below is one
of those findings, with its id, so none of it is invented: it is the list of
mistakes this framework has actually shipped. A template that crosses one of
these does not get merged, because the template is multiplied by every project.

**Authorization is per row, not per route.**

- Never `First(&x, id)` with an id straight off the request. It is both SQL
  injection and IDOR in one line (C2). Bind the id and scope the query by its
  owner.
- A second way into a table needs the same scope as the first. A comment
  claiming it has one is not the same as having one (C1, M4).
- A route guarded only in the browser is not guarded (M10). The edge gate and
  the API check are two different answers to two different questions, and both
  are required.
- A resource in the sync registry is a write path. It needs a field allowlist
  and an owner gate, or `/sync/push` promotes people (C1).

**Auth tokens and secrets.**

- A refresh token is not an access token, and a token with a valid signature is
  not a live session: check the session row (H5).
- Rate limits key on the path as mounted, version prefix included (H7).
- Never a real secret in `.env.example`, and never a writable SQL browser
  reachable in production (H8, H9).

**Every error is handled, and the caller is checked, not asserted.**

- A DB write whose error is dropped is a silent data loss, and auth, TOTP and
  session paths had three of them (H13).
- `userID.(string)` on a context value panics on the request where it matters
  (L29). Use the `authz` helper.
- A 500 is logged, and the raw error never reaches the client. Write through
  `respond`, never a hand-built envelope (H26, M28).

**Anything unbounded will be handed something large.**

- Decode images under a pixel cap, or the thumbnail worker OOM-loops on one
  file (H12).
- Export and import stream. Building the whole table in memory is a limit
  somebody will find (H17), and a query per row in an import is a bug, not a
  slow path (H19).
- Never `KEYS` in a health check (H15). Never `%x%` as a search (H18).
- A list query needs the index it implies, and a `COUNT` on every page is a
  choice to defend, not a default (H18).

**The request context is not optional.** A DB call without it cannot be
cancelled, so a client that hung up is still being served (M11).

**The frontend ships what the first paint needs, and nothing else.**

- Gzip middleware breaks SSE (H16). Public pages that render only in the
  browser are invisible to a crawler (H22).
- `xlsx` and `recharts` do not belong in a first-load chunk (H24).
- A label must be attached to its control, and every interactive element has to
  be reachable by keyboard. Twelve of thirteen form fields shipped with a label
  attached to nothing, and nobody noticed for months, because the people it
  fails are not in the room when it is demonstrated.

The standing consolidated version of this is the `grit-reviewer` skill, which
also knows the failures that do not show up in a diff at all. Run it on the
diff before you say a change is finished.

## Before you say you are done

```bash
go build ./... && go test ./... -timeout 20m
cd docs && npx next build        # if you touched docs/
```

Then the project-level check appropriate to what you changed, as described in
the directory's own AGENTS.md. For anything user-facing, that means a generated
project you actually looked at.
