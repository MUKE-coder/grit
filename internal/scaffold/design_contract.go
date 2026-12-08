package scaffold

import "strings"

// The project's visual contract, written at the root as DESIGN.md.
//
// grit-design-review measures a page against DESIGN.md and refuses to ship one
// that is over budget. Until now no generated project had a DESIGN.md, so that
// skill had nothing to measure against and grit-ui-taste, whose whole output is
// a written direction, had nowhere to write it. The review ran against Grit's
// own docs site and nothing else, which is the one codebase that does not need
// it.
//
// So every project gets one, filled in from the theme it was actually built
// with. It is deliberately a starting point and says so: the decisions are
// real and the budgets are enforced, but a project with its own identity is
// expected to change the values rather than inherit these. A contract nobody
// edited is still better than no contract, because the budgets are what stop a
// page growing forty type styles, and those hold whatever the colours are.
//
// Nine decisions, because a direction with a range instead of a value is not a
// decision. "Somewhere around 8 or 12px" is how four radii end up on one card.

// designContractMD emits DESIGN.md at the project root.
func designContractMD(opts Options) string {
	theme := opts.Theme
	if theme == "" {
		theme = "atlas"
	}
	name := opts.ProjectName
	if name == "" {
		name = "this project"
	}

	return `# DESIGN.md

The visual contract for ` + name + `. ` + "`grit-design-review`" + ` measures a
page against this document, so the numbers here are the ones that decide
whether a screen ships.

**This is a starting point, not a verdict.** It was written from the ` +
		"`" + theme + "`" + ` theme ` + name + ` was generated with. Change any
value in it: what matters is that there is one value rather than four, and
that the page and this document agree. Run ` + "`grit-ui-taste`" + ` when you
want to decide the identity properly, and amend this file rather than deciding
again in each component.

Every value below lives in ` + "`apps/web/app/globals.css`" + ` as a custom
property. **Reference the token, never the literal.** A hard-coded ` +
		"`#2563eb`" + ` is invisible to every check in section 9 and is the single
commonest way a design system stops being one.

---

## 1. One identity

One accent, and it is a token.

| Role | Token | What it is for |
|---|---|---|
| Accent | ` + "`--accent`" + ` | The one action on the screen |
| Accent hover | ` + "`--accent-hover`" + ` | Its hover and active states |
| Accent label | ` + "`--accent-fg`" + ` | Text **on** the accent. Not white: it is near-black on the light themes, and a label hardcoded to white is unreadable there |
| Success | ` + "`--success`" + ` | A thing that worked. Never decoration |
| Danger | ` + "`--danger`" + ` | A thing that failed, or that destroys data |
| Warning | ` + "`--warning`" + ` | A thing that needs attention but is not broken |
| Info | ` + "`--info`" + ` | Neutral emphasis. Rare |

**Three accent-filled elements per viewport, at most.** A wash
(` + "`bg-accent/10`" + `) is not a fill and does not count. If a screen has
four accent buttons it has no primary action.

The neutral ramp is ` + "`--bg-primary`" + `, ` + "`--bg-secondary`" + `,
` + "`--bg-tertiary`" + `, ` + "`--bg-elevated`" + `, ` + "`--bg-hover`" + `,
` + "`--border`" + `, ` + "`--text-primary`" + `, ` + "`--text-secondary`" + `,
` + "`--text-muted`" + `. Nine values, and a tenth grey is a bug.

**` + name + ` wears its own name and theme, never Grit's.** If a customer can
see the word Grit anywhere in this app, that is a defect.

**` + "`apps/web`" + ` and the admin do not share utility names.** The web app
uses ` + "`bg-bg-secondary`" + ` and ` + "`text-text-secondary`" + `; the admin
has its own. An unknown Tailwind utility renders nothing and reports nothing,
so a component moved across that boundary produces an invisible element.

## 2. Type

Two families, no more: ` + "`--font-display`" + ` for everything, and
` + "`--font-mono`" + ` for code, identifiers and figures that need to align.

One scale. One ` + "`h1`" + ` per page. Heading levels do not skip: an
` + "`h2`" + ` followed by an ` + "`h4`" + ` is a bug a screen reader reads out.

**Twelve distinct type styles per page**, counting size and weight together.
Forty is what a page looks like when every component chose for itself.

**Body text stops at 72 characters.** Past that the eye loses the line
return. Measure the rendered text, not the ` + "`ch`" + ` unit.

## 3. Space

A 4px base unit. Every gap, pad and margin is a multiple of it.
` + "`p-[13px]`" + ` is the signature of a value nobody chose.

**Three distinct section paddings per page.** A page with eight different
vertical rhythms reads as eight pages.

## 4. Surface

The radius scale, and nothing between the steps:

| Step | Value | Used for |
|---|---|---|
| ` + "`rounded`" + ` | 4px | Hairline details, focus rings, skeleton bars |
| ` + "`rounded-md`" + ` | 6px | Inputs, small controls |
| ` + "`rounded-lg`" + ` | 8px | Buttons, menu items, inline badges |
| ` + "`rounded-xl`" + ` | 12px | Cards, tiles, panels |
| ` + "`rounded-2xl`" + ` | 16px | The outermost container on a page |
| ` + "`rounded-full`" + ` | — | Avatars, pills, progress bars |

**Nested radii are derived, not chosen.** An inner radius is the outer minus
the padding between them. A 12px card with 12px padding holds an 8px control,
not another 12px one, or the two curves fight and nobody can say why.

**Two distinct shadows.** One for a raised surface, one for something that
floats over the page. A border does most of the work a third shadow would.

## 5. Motion

| Thing | Value |
|---|---|
| Ease, everywhere | ` + "`cubic-bezier(0.17, 0.55, 0.55, 1)`" + ` |
| Feedback (press, hover, toggle) | 120 to 200ms |
| Entrance, exit, layout | 200 to 300ms |
| Storytelling, once per page | 600 to 800ms |
| Movement | 4 to 8px |
| Scale | 0.97 to 1 |

**Animate ` + "`transform`" + ` and ` + "`opacity`" + ` only.** Never
` + "`width`" + `, ` + "`height`" + `, ` + "`top`" + ` or ` + "`left`" + `:
they lay the page out again on every frame.

**Never ` + "`transition-all`" + `.** Name the properties.

**Name the question each animation answers**: did my click land, where did
this come from, is work happening, what changed. If there is no question,
delete the animation.

**` + "`useReducedMotion()`" + ` in the component**, not only the CSS media
query. The query does not reach a JavaScript animation library, and that is
the accessibility failure shipped most confidently.

## 6. States

Eight on everything interactive: default, hover, focus-visible, active,
disabled, loading, error, success. The last two are the ones always missing.

**Busy is not disabled.** While a save is in flight, greyed-out reads as "you
may not", which is a lie. Keep the colour, swap the icon for a spinner, set
` + "`aria-busy`" + `, change the label from Save to Saving.

Four on everything that shows data:

- **Empty, first run.** Say what goes here, why it is worth having, and give
  the one action that fills it. Not "No data".
- **Empty, filtered.** A different message and a different action: the rows
  exist, the filter excluded them. Offer to clear it.
- **Loading, chosen by the wait.** Under 300ms show nothing. A known shape
  gets a skeleton **at the real dimensions and in the real shape**, so
  nothing moves when the answer arrives. An empty pulsing rectangle reads as
  a card that failed.
- **Error, with a way out.** Which request failed, in words, and a retry. A
  tile that fails silently reads as a zero, and a zero is a fact.

## 7. Page shapes

**Twelve sections per marketing page**, and twelve headings. Past that it is
two pages.

A landing page gets four seconds and has to impress. A dashboard gets four
seconds and then four hundred hours and has to stay out of the way. The card
that sells on one is noise on the other, so do not carry a pattern across.

## 8. Accessibility, as a floor

Not a feature, and not negotiable.

- Contrast **computed** against the real token values: 4.5:1 for body, 3:1 for
  large text and for UI boundaries.
- A real ` + "`button`" + `, not a clickable ` + "`div`" + `. A real
  ` + "`form`" + ` with a real submit, so Enter works and a password manager
  can see it.
- A visible focus ring on every stop, and the whole flow operable from the
  keyboard.
- Targets 44x44 on touch. 24x24 is the floor for anything that is not a text
  link.
- Every input has a ` + "`label`" + ` attached to it by ` + "`htmlFor`" + `.
- No horizontal scroll at 375px.

## 9. The budgets

What ` + "`grit-design-review`" + ` counts. A page over budget is not shipped.

| Budget | Limit |
|---|---|
| Distinct type styles (size + weight) | 12 |
| Border radii off the scale in section 4 | 0 |
| Distinct section paddings | 3 |
| Distinct shadows | 2 |
| Sections per marketing page | 12 |
| h1 + h2 per page | 12 |
| Accent-**filled** elements per viewport | 3 |
| Paragraphs over 72 characters | 0 |
| Contrast failures | 0 |
| Heading level skips | 0 |
| Targets under 24x24 that are not text links | 0 |
| Hard-coded colour outside globals.css | 0 |

Measure it rather than reading it. With the app running:

` + "```" + `js
// in the browser console, on the page being reviewed
eval(await (await fetch('/design-audit.js?v=' + Date.now())).text())
` + "```" + `

Run it at **1440x900 and again at 390x844**. Several failures exist only at
one of the two.

## 10. Never

- A number nobody can source: a conversion rate, a user count, a testimonial.
  A fabricated metric is a claim the business has to stand behind.
- A fake brand asset: an emoji as a logo, styled text as a wordmark, a
  placeholder image shipped as final, a div-rectangle standing in for a
  screenshot.
- An em dash in rendered copy. Anywhere: headlines, buttons, body, captions,
  alt text. A colon, a comma or a full stop.
- "John Doe", "Acme", "Lorem ipsum" in anything a customer can reach.
- A hard-coded colour, radius or spacing value in a component.
- A value inlined now and tokenised later. That has never once happened.
`
}

// designAuditJS emits apps/web/public/design-audit.js.
//
// Self-contained on purpose: no imports and no build step, so it can be
// dropped into a browser evaluate call by whatever is driving the page. It
// reads the project's own tokens at runtime rather than carrying a copy of
// them, so it keeps measuring the right thing after the theme changes.
//
// It reports numbers, not opinions. "This page has 40 type styles" is a fact
// somebody can act on; "the typography feels inconsistent" invites an argument
// instead of an edit.
func designAuditJS() string {
	return strings.TrimLeft(`
/**
 * design-audit.js - measures a rendered page against DESIGN.md section 9.
 *
 * In the browser, on the page being reviewed:
 *
 *   eval(await (await fetch('/design-audit.js?v=' + Date.now())).text())
 *
 * Returns { budgets, failures, details }. failures is the list to fix.
 * Run it at 1440x900 and again at 390x844: several failures exist at only
 * one of the two.
 */
(() => {
  const BUDGETS = {
    typeStyles: 12,
    sectionPaddings: 3,
    shadows: 2,
    sections: 12,
    headings: 12,
    accentPerViewport: 3,
    lineLength: 72,
    contrastFailures: 0,
    headingSkips: 0,
    smallTargets: 0,
  };

  // DESIGN.md section 4. 0 is always fine, and so is a fully round pill,
  // which is any radius at or past half the element's smaller side.
  const RADIUS_SCALE = [0, 4, 6, 8, 12, 16];

  const visible = (el) => {
    const s = getComputedStyle(el);
    if (s.display === "none" || s.visibility === "hidden" || s.opacity === "0") return false;
    const r = el.getBoundingClientRect();
    return r.width > 0 && r.height > 0;
  };

  const all = Array.from(document.querySelectorAll("body *")).filter(visible);

  // --- colour, for contrast ------------------------------------------------
  const parse = (c) => {
    const m = (c || "").match(/rgba?\(([^)]+)\)/);
    if (!m) return null;
    const p = m[1].split(",").map((x) => parseFloat(x));
    return { r: p[0], g: p[1], b: p[2], a: p.length > 3 ? p[3] : 1 };
  };

  const composite = (fg, bg) => {
    if (fg.a >= 1) return fg;
    return {
      r: fg.r * fg.a + bg.r * (1 - fg.a),
      g: fg.g * fg.a + bg.g * (1 - fg.a),
      b: fg.b * fg.a + bg.b * (1 - fg.a),
      a: 1,
    };
  };

  const lum = (c) => {
    const f = (v) => {
      v /= 255;
      return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
    };
    return 0.2126 * f(c.r) + 0.7152 * f(c.g) + 0.0722 * f(c.b);
  };

  const ratio = (a, b) => {
    const x = lum(a), y = lum(b);
    return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
  };

  // The first ancestor with a non-transparent background, which is what the
  // text is actually sitting on.
  const backdrop = (el) => {
    let node = el;
    while (node && node !== document.documentElement) {
      const c = parse(getComputedStyle(node).backgroundColor);
      if (c && c.a > 0) return c;
      node = node.parentElement;
    }
    return { r: 255, g: 255, b: 255, a: 1 };
  };

  // --- type styles ---------------------------------------------------------
  const hasText = (el) =>
    Array.from(el.childNodes).some((n) => n.nodeType === 3 && n.textContent.trim().length > 1);

  const textEls = all.filter(hasText);
  const typeStyles = new Set();
  textEls.forEach((el) => {
    const s = getComputedStyle(el);
    typeStyles.add(Math.round(parseFloat(s.fontSize)) + "/" + s.fontWeight);
  });

  // --- contrast ------------------------------------------------------------
  const contrastFailures = [];
  textEls.forEach((el) => {
    const s = getComputedStyle(el);
    const fg = parse(s.color);
    if (!fg || fg.a === 0) return;
    const bg = backdrop(el);
    const r = ratio(composite(fg, bg), bg);
    const size = parseFloat(s.fontSize);
    const bold = parseInt(s.fontWeight, 10) >= 700;
    const large = size >= 24 || (size >= 18.66 && bold);
    const need = large ? 3 : 4.5;
    if (r < need) {
      contrastFailures.push({
        text: (el.textContent || "").trim().slice(0, 48),
        ratio: Math.round(r * 100) / 100,
        need,
        size: Math.round(size),
      });
    }
  });

  // --- radii off the scale -------------------------------------------------
  const offScale = [];
  all.forEach((el) => {
    const s = getComputedStyle(el);
    const r = el.getBoundingClientRect();
    const pill = Math.min(r.width, r.height) / 2;
    ["borderTopLeftRadius", "borderTopRightRadius", "borderBottomLeftRadius", "borderBottomRightRadius"].forEach((k) => {
      const v = parseFloat(s[k]);
      if (!v || Number.isNaN(v)) return;
      if (v >= pill - 0.5) return; // a pill, which is on the scale
      if (RADIUS_SCALE.some((step) => Math.abs(step - v) < 0.6)) return;
      offScale.push({ value: Math.round(v * 10) / 10, el: el.tagName + "." + (el.className || "").toString().slice(0, 40) });
    });
  });

  // --- shadows -------------------------------------------------------------
  const shadows = new Set();
  all.forEach((el) => {
    const s = getComputedStyle(el).boxShadow;
    if (s && s !== "none") shadows.add(s);
  });

  // --- section paddings ----------------------------------------------------
  const sections = Array.from(document.querySelectorAll("section")).filter(visible);
  const paddings = new Set();
  sections.forEach((el) => {
    const s = getComputedStyle(el);
    paddings.add(Math.round(parseFloat(s.paddingTop)) + "/" + Math.round(parseFloat(s.paddingBottom)));
  });

  // --- headings ------------------------------------------------------------
  const headings = Array.from(document.querySelectorAll("h1,h2,h3,h4,h5,h6")).filter(visible);
  const h1s = headings.filter((h) => h.tagName === "H1");
  const h1h2 = headings.filter((h) => h.tagName === "H1" || h.tagName === "H2");

  const headingSkips = [];
  let last = 0;
  headings.forEach((h) => {
    const level = parseInt(h.tagName.slice(1), 10);
    if (last && level > last + 1) {
      headingSkips.push({ from: "h" + last, to: h.tagName.toLowerCase(), text: (h.textContent || "").trim().slice(0, 40) });
    }
    last = level;
  });

  // --- accent fills --------------------------------------------------------
  //
  // A fill, not a wash: alpha is read, so bg-accent/10 is not a call to
  // action. The accent is read from the page's own token rather than a
  // hardcoded hex, so this keeps working when the theme changes.
  const hexToRGB = (hex) => {
    const h = (hex || "").trim().replace(/^#/, "");
    if (h.length === 3) {
      return { r: parseInt(h[0] + h[0], 16), g: parseInt(h[1] + h[1], 16), b: parseInt(h[2] + h[2], 16), a: 1 };
    }
    if (h.length === 6) {
      return { r: parseInt(h.slice(0, 2), 16), g: parseInt(h.slice(2, 4), 16), b: parseInt(h.slice(4, 6), 16), a: 1 };
    }
    return null;
  };

  const accentRaw = getComputedStyle(document.documentElement).getPropertyValue("--accent");
  const accentToken = accentRaw.trim().startsWith("#") ? hexToRGB(accentRaw) : parse(accentRaw);

  const near = (a, b) => a && b && Math.abs(a.r - b.r) < 12 && Math.abs(a.g - b.g) < 12 && Math.abs(a.b - b.b) < 12;

  const inViewport = (el) => {
    const r = el.getBoundingClientRect();
    return r.top < window.innerHeight && r.bottom > 0;
  };

  const accentFills = all.filter((el) => {
    if (!inViewport(el)) return false;
    const c = parse(getComputedStyle(el).backgroundColor);
    return c && c.a > 0.85 && near(c, accentToken);
  });

  // --- line length ---------------------------------------------------------
  //
  // Rendered, not assumed. A sentence is measured in the paragraph's own font
  // and divided, because 0.5em per character is wrong for every real font and
  // ch is the unit that caused the problem in the first place.
  const canvas = document.createElement("canvas");
  const ctx = canvas.getContext("2d");
  const longLines = [];
  Array.from(document.querySelectorAll("p")).filter(visible).forEach((p) => {
    const s = getComputedStyle(p);
    const text = (p.textContent || "").trim();
    if (text.length < 40) return;
    ctx.font = s.fontWeight + " " + s.fontSize + " " + s.fontFamily;
    const sample = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ ";
    const perChar = ctx.measureText(sample).width / sample.length;
    const chars = Math.round(p.getBoundingClientRect().width / perChar);
    if (chars > BUDGETS.lineLength) {
      longLines.push({ chars, text: text.slice(0, 48) });
    }
  });

  // --- small targets -------------------------------------------------------
  const isTextLink = (el) =>
    el.tagName === "A" && el.closest("p,li,td,figcaption,dd,dt,label");

  const smallTargets = Array.from(document.querySelectorAll("button,a,[role=button],input[type=checkbox],input[type=radio]"))
    .filter(visible)
    .filter((el) => !isTextLink(el))
    .map((el) => ({ el, r: el.getBoundingClientRect() }))
    .filter(({ r }) => r.width < 24 || r.height < 24)
    .map(({ el, r }) => ({
      tag: el.tagName,
      label: (el.getAttribute("aria-label") || el.textContent || "").trim().slice(0, 32),
      size: Math.round(r.width) + "x" + Math.round(r.height),
    }));

  // --- horizontal overflow -------------------------------------------------
  const overflowX = document.documentElement.scrollWidth > document.documentElement.clientWidth;

  const measured = {
    typeStyles: typeStyles.size,
    radiiOffScale: offScale.length,
    sectionPaddings: paddings.size,
    shadows: shadows.size,
    sections: sections.length,
    headings: h1h2.length,
    h1Count: h1s.length,
    accentPerViewport: accentFills.length,
    longLines: longLines.length,
    contrastFailures: contrastFailures.length,
    headingSkips: headingSkips.length,
    smallTargets: smallTargets.length,
  };

  const failures = [];
  const over = (name, got, limit, note) => {
    if (got > limit) failures.push(name + ": " + got + " against a budget of " + limit + (note ? " (" + note + ")" : ""));
  };

  over("type styles", measured.typeStyles, BUDGETS.typeStyles);
  over("radii off the scale", measured.radiiOffScale, 0);
  over("section paddings", measured.sectionPaddings, BUDGETS.sectionPaddings);
  over("shadows", measured.shadows, BUDGETS.shadows);
  over("sections", measured.sections, BUDGETS.sections);
  over("h1 + h2", measured.headings, BUDGETS.headings);
  over("accent fills in this viewport", measured.accentPerViewport, BUDGETS.accentPerViewport);
  over("paragraphs over " + BUDGETS.lineLength + " characters", measured.longLines, 0);
  over("contrast failures", measured.contrastFailures, 0);
  over("heading level skips", measured.headingSkips, 0);
  over("targets under 24x24", measured.smallTargets, 0);

  if (measured.h1Count !== 1) {
    failures.push("h1 count: " + measured.h1Count + ", expected exactly 1");
  }
  if (overflowX) {
    failures.push("the page scrolls horizontally at " + document.documentElement.clientWidth + "px");
  }

  const result = {
    viewport: window.innerWidth + "x" + window.innerHeight,
    budgets: measured,
    failures,
    details: {
      typeStyles: Array.from(typeStyles).sort(),
      shadows: Array.from(shadows),
      sectionPaddings: Array.from(paddings),
      radiiOffScale: offScale.slice(0, 12),
      contrastFailures: contrastFailures.slice(0, 12),
      headingSkips,
      longLines: longLines.slice(0, 8),
      smallTargets: smallTargets.slice(0, 12),
    },
  };

  console.log("%cdesign-audit " + result.viewport, "font-weight:bold");
  if (failures.length === 0) {
    console.log("%cwithin budget on every count", "color:#10b981");
  } else {
    failures.forEach((f) => console.log("%c" + f, "color:#ef4444"));
  }
  console.table(measured);
  return result;
})();
`, "\n")
}
