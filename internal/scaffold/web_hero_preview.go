package scaffold

// The picture of the product on the landing page.
//
// The hero shipped as a headline, a paragraph and three buttons on an empty
// white field: at 1440x900 that was about 560 pixels of page with nothing in
// it, and a visitor reached the first section border without having seen the
// product at all. A marketing page needs a picture of the thing being sold,
// and the usual ways of getting one are all worse than this.
//
// Not a screenshot: the scaffold cannot photograph an app that does not exist
// until somebody generates it, and shipping a picture of Grit's own demo would
// put somebody else's product on the client's front page.
//
// Not a drawing of a product either. A div with grey rectangles in it,
// presented as the app, is the thing every marketing-page standard bans, and
// rightly: it is a claim about a screen nobody has built.
//
// So this renders the real dashboard's real chrome, in the project's own
// tokens, showing the three readings that dashboard genuinely shows on the
// first day: whether the email is confirmed, whether the profile is filled in,
// and how far through setup the account is. Every one of those is a state the
// product actually has. There is no revenue figure, no user count, no chart of
// activity nobody has yet, because the moment one of those appears it is a
// number the business has to stand behind.
//
// It is labelled a preview, in text, inside the frame. Captioning an
// illustration as a screenshot is the lie this is designed not to tell.
//
// A server component with no state and no handlers, because the landing page
// is rendered on the server and a test asserts it has no "use client" in it.
// The entrance is CSS, inside a prefers-reduced-motion guard, so no JavaScript
// is needed to make it arrive gently and none is needed to stop it.

// webHeroPreview emits apps/web/components/marketing/hero-preview.tsx.
func webHeroPreview(opts Options) string {
	initial := projectInitial(opts)
	return `import { BadgeCheck, LayoutDashboard, UserCircle, Users } from "lucide-react";

// The product, on the page that sells it. See web_hero_preview.go for why this
// is the app's own chrome rather than a screenshot or a drawing.
//
// Everything here is a state the dashboard really has on day one. Nothing is a
// figure: no revenue, no signups, no chart. Delete the whole component when
// the real product has a screen worth showing instead, and put a screenshot
// of that here.

const readings = [
  {
    label: "Email",
    value: "Confirmed",
    hint: "you@example.com",
    icon: BadgeCheck,
    tone: "bg-success/10 text-success",
  },
  {
    label: "Profile",
    value: "Complete",
    hint: "Operations",
    icon: UserCircle,
    tone: "bg-bg-tertiary text-text-secondary",
  },
  {
    label: "Team",
    value: "3 people",
    hint: "Everyone invited has joined",
    icon: Users,
    tone: "bg-bg-tertiary text-text-secondary",
  },
];

export function HeroPreview() {
  return (
    <div className="relative mx-auto w-full max-w-4xl">
      {/* A pool of accent light under the frame, so it sits on the page
          rather than floating above it. Decorative, and behind everything. */}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute -inset-x-12 -top-6 bottom-0 -z-10 rounded-[2rem] bg-[radial-gradient(60%_60%_at_50%_0%,var(--color-accent)/8%,transparent_75%)]"
      />

      <div className="grit-hero-preview overflow-hidden rounded-2xl border border-border bg-background shadow-[0_24px_60px_-28px_rgb(0_0_0/0.35)]">
        {/* The app's own top bar. No browser chrome: a window frame that
            belongs to no operating system is the tell that gives a mocked
            screenshot away. */}
        <div className="flex items-center justify-between gap-4 border-b border-border px-5 py-3.5">
          <div className="flex items-center gap-2.5">
            <span className="flex h-7 w-7 items-center justify-center rounded-lg border border-accent/20 bg-accent/15 font-mono text-xs font-bold text-accent">
              ` + initial + `
            </span>
            <span className="text-sm font-semibold tracking-tight text-foreground">
              ` + opts.ProjectName + `
            </span>
          </div>
          <span className="rounded-full border border-border px-2.5 py-1 text-[0.6875rem] font-medium text-text-muted">
            Preview
          </span>
        </div>

        <div className="flex">
          {/* The rail, at the width the real one uses, so the proportions
              are the product's rather than invented for this picture. */}
          <div
            aria-hidden="true"
            className="hidden w-44 shrink-0 border-r border-border px-3 py-4 sm:block"
          >
            <div className="flex items-center gap-2.5 rounded-lg bg-accent/10 px-3 py-2">
              <LayoutDashboard className="h-4 w-4 text-accent" />
              <span className="text-sm font-medium text-accent">Dashboard</span>
            </div>
            {["Account", "Profile", "Team"].map((item) => (
              <div key={item} className="flex items-center gap-2.5 px-3 py-2">
                <span className="h-4 w-4 rounded bg-bg-tertiary" />
                <span className="text-sm text-text-muted">{item}</span>
              </div>
            ))}
          </div>

          <div className="min-w-0 flex-1 bg-bg-secondary/40 p-5">
            <p className="text-sm font-semibold text-foreground">Welcome back</p>
            <p className="mt-0.5 text-xs text-text-secondary">Everything is set up.</p>

            <div className="mt-4 grid gap-3 sm:grid-cols-3">
              {readings.map((reading) => (
                <div
                  key={reading.label}
                  className="rounded-xl border border-border bg-background p-3.5"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-medium text-text-secondary">
                      {reading.label}
                    </span>
                    <span
                      className={
                        "flex h-6 w-6 items-center justify-center rounded-md " + reading.tone
                      }
                    >
                      <reading.icon className="h-3.5 w-3.5" aria-hidden="true" />
                    </span>
                  </div>
                  <p className="mt-2.5 text-base font-semibold tracking-tight text-foreground">
                    {reading.value}
                  </p>
                  <p className="mt-0.5 truncate text-xs text-text-secondary">{reading.hint}</p>
                </div>
              ))}
            </div>

            <div className="mt-3 rounded-xl border border-border bg-background p-3.5">
              <div className="flex items-center justify-between gap-3">
                <span className="text-xs font-semibold text-foreground">Getting set up</span>
                <span className="text-xs text-text-secondary">3 of 3 done</span>
              </div>
              <div className="mt-2.5 h-1.5 w-full overflow-hidden rounded-full bg-bg-tertiary">
                <div className="h-full w-full rounded-full bg-accent" />
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
`
}

// webHeroPreviewCSS is appended to globals.css: the frame's entrance.
//
// CSS rather than a motion library, because the landing page is a server
// component and this is the only thing on it that moves. transform and opacity
// only, so it composites, and the whole thing is inside the reduced-motion
// guard rather than relying on a library to read the preference.
const webHeroPreviewCSS = `
/* The hero's product preview arrives once, on load. */
@media (prefers-reduced-motion: no-preference) {
  .grit-hero-preview {
    animation: grit-hero-preview-in 640ms cubic-bezier(0.17, 0.55, 0.55, 1) both;
  }
}

@keyframes grit-hero-preview-in {
  from {
    opacity: 0;
    transform: translate3d(0, 12px, 0) scale(0.985);
  }
  to {
    opacity: 1;
    transform: none;
  }
}
`
