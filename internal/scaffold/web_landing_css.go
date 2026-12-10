package scaffold

// The marketing page's four structural utilities.
//
// Everything else on that page is a Tailwind utility over a theme token, and
// should stay that way. These four are here because none of them can be
// written as one: a frame with rules down both sides that corner marks can be
// positioned against, a masked grid, the marks themselves, and a heading word
// filled with a gradient rather than a colour.
//
// They are tokenised, so a project on any of the nine themes gets the same
// page in its own colours. The alternative, a layout that only works on
// aurola, would be a theme that is secretly a different website.
const webLandingCSS = `
/* The page's frame: one measure, with a rule down each side.
 *
 * The rules are --rail rather than --border because they run the whole height
 * of the page. At --border they draw a box around the content; at --rail they
 * read as the edge of the paper, which is the job. They go at 900px, where
 * the frame stops being narrower than the viewport and the rules would sit
 * against the window edge. */
.grit-frame {
  position: relative;
  width: 100%;
  max-width: 1200px;
  margin-inline: auto;
  box-sizing: border-box;
}

@media (min-width: 900px) {
  .grit-frame {
    border-left: 1px solid var(--rail);
    border-right: 1px solid var(--rail);
  }
}

/* The mark where a section's top border crosses the frame's rule.
 *
 * Four pixels out on both axes so the 7px square is centred on the crossing.
 * Decorative: every use carries aria-hidden. */
.grit-corner {
  position: absolute;
  top: -4px;
  width: 7px;
  height: 7px;
  background: var(--accent);
  z-index: 2;
  display: none;
}

.grit-corner-l {
  left: -4px;
}

.grit-corner-r {
  right: -4px;
}

@media (min-width: 900px) {
  .grit-corner {
    display: block;
  }
}

/* Graph paper behind a section, faded out before it reaches the edges.
 *
 * Masked from the top rather than evenly: the grid is there to give the
 * headline something to sit on, and a grid that runs to the bottom of the
 * section competes with the thing underneath it. */
.grit-gridbg {
  position: absolute;
  inset: 0;
  background-image:
    linear-gradient(var(--bg-tertiary) 1px, transparent 1px),
    linear-gradient(90deg, var(--bg-tertiary) 1px, transparent 1px);
  background-size: 56px 56px;
  -webkit-mask-image: radial-gradient(70% 70% at 50% 0%, #000 20%, transparent 72%);
  mask-image: radial-gradient(70% 70% at 50% 0%, #000 20%, transparent 72%);
  pointer-events: none;
}

/* The accented word in a heading.
 *
 * A gradient rather than a flat --accent, mixed from --accent itself so every
 * theme gets its own. background-clip: text needs a colour behind it for the
 * browsers that do not support it, hence the two declarations in this order:
 * an unsupporting browser keeps the accent and loses the gradient, which is
 * the right way round.
 *
 * It runs towards --text-primary rather than towards black, and never away
 * from it. On a light theme that means the word gets darker as it goes, which
 * is the direction that helps: amber's accent on white is a weak reading at
 * the best of times. On a dark theme the same mix runs towards near-white, so
 * the gradient improves contrast there too instead of destroying it.
 *
 * It does not fix amber on white, which is a property of that theme's accent
 * and shows anywhere --accent carries text. */
.grit-accent-text {
  color: var(--accent);
}

@supports (background-clip: text) or (-webkit-background-clip: text) {
  .grit-accent-text {
    background-image: linear-gradient(
      95deg,
      color-mix(in oklab, var(--accent) 92%, var(--text-primary)) 0%,
      color-mix(in oklab, var(--accent) 80%, var(--text-primary)) 55%,
      color-mix(in oklab, var(--accent) 62%, var(--text-primary)) 100%
    );
    -webkit-background-clip: text;
    background-clip: text;
    color: transparent;
  }
}
`
