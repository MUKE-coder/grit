import Link from 'next/link'
import { ArrowLeft, ArrowRight } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { DocsShell } from '@/components/docs/shell'
import { CodeBlock } from '@/components/code-block'
import { getDocMetadata } from '@/config/docs-metadata'

export const metadata = getDocMetadata('/docs/design/theme')

export default function ThemePage() {
  return (
    <DocsShell>
            {/* Header */}
            <div className="mb-10">
              <span className="tag-mono text-accent/80 mb-3 block">Design System</span>
              <h1 className="text-4xl font-bold tracking-tight mb-4">
                Theme &amp; Colors
              </h1>
              <p className="text-lg text-muted-foreground leading-relaxed">
                Grit ships with a premium dark theme inspired by Linear, Vercel Dashboard, and Raycast.
                Every component, from login pages to admin tables, is designed to look polished out of the box.
              </p>
            </div>

            <div className="prose-grit">
              {/* Design Philosophy */}
              <div className="mb-12">
                <h2 className="text-2xl font-semibold tracking-tight mb-4">
                  Design Philosophy
                </h2>
                <p className="text-muted-foreground leading-relaxed mb-4">
                  Grit&apos;s visual identity is built on three principles:
                </p>
                <div className="space-y-4">
                  {[
                    {
                      title: 'Dark by Default',
                      desc: 'The dark theme is not an afterthought — it is the primary design surface. Every color, shadow, and border is tuned for dark backgrounds. Light mode is available as an option, but dark mode is the identity of Grit.',
                    },
                    {
                      title: 'Premium CRM Aesthetic',
                      desc: 'Think Linear, Vercel, or Raycast — not generic Bootstrap or Material Design. Subtle gradients, muted borders, careful spacing, and purposeful use of color create a sense of quality.',
                    },
                    {
                      title: 'Functional Beauty',
                      desc: 'Every design choice serves usability. Color contrast meets WCAG guidelines. Spacing provides visual hierarchy. The UI looks good because it works well.',
                    },
                  ].map((item) => (
                    <div key={item.title} className="p-4 rounded-lg border border-border/30 bg-card/30">
                      <h3 className="text-sm font-semibold mb-1.5">{item.title}</h3>
                      <p className="text-xs text-muted-foreground/70 leading-relaxed">{item.desc}</p>
                    </div>
                  ))}
                </div>
              </div>

              {/* Color System */}
              <div className="mb-12">
                <h2 className="text-2xl font-semibold tracking-tight mb-4">
                  Color System
                </h2>
                <p className="text-muted-foreground leading-relaxed mb-4">
                  Grit uses CSS custom properties (design tokens) for all colors. This makes the theme
                  fully customizable and enables dark/light mode switching.
                </p>

                {/* Background Colors */}
                <h3 className="text-lg font-semibold tracking-tight mb-3 mt-6">
                  Background Colors
                </h3>
                <p className="text-muted-foreground leading-relaxed mb-4">
                  Layered backgrounds create depth and visual hierarchy:
                </p>
                <div className="space-y-2 mb-6">
                  {[
                    { token: '--bg-primary', hex: '#0a0a0f', desc: 'Page background, base layer' },
                    { token: '--bg-secondary', hex: '#111118', desc: 'Card backgrounds, sidebar' },
                    { token: '--bg-tertiary', hex: '#1a1a24', desc: 'Elevated cards, modals' },
                    { token: '--bg-elevated', hex: '#22222e', desc: 'Elevated surfaces, dropdowns' },
                    { token: '--bg-hover', hex: '#2a2a38', desc: 'Hover states, active items' },
                    { token: '--border', hex: '#2a2a3a', desc: 'Borders, dividers, separators' },
                  ].map((color) => (
                    <div key={color.token} className="flex items-center gap-4 p-3 rounded-lg border border-border/30 bg-card/30">
                      <div
                        className="h-10 w-10 rounded-lg border border-border/40 shrink-0"
                        style={{ backgroundColor: color.hex }}
                      />
                      <div className="flex-1 min-w-0">
                        <div className="flex items-center gap-2 mb-0.5">
                          <code className="text-xs font-mono text-accent/80">{color.token}</code>
                          <code className="text-[10px] font-mono text-muted-foreground/50">{color.hex}</code>
                        </div>
                        <p className="text-xs text-muted-foreground/60">{color.desc}</p>
                      </div>
                    </div>
                  ))}
                </div>

                {/* Text Colors */}
                <h3 className="text-lg font-semibold tracking-tight mb-3 mt-6">
                  Text Colors
                </h3>
                <p className="text-muted-foreground leading-relaxed mb-4">
                  Three tiers of text prominence:
                </p>
                <div className="space-y-2 mb-6">
                  {[
                    { token: '--text-accent', hex: '#e8e8f0', desc: 'Headings, primary content, important text' },
                    { token: '--text-secondary', hex: '#9090a8', desc: 'Body text, descriptions, labels' },
                    { token: '--text-muted', hex: '#606078', desc: 'Timestamps, placeholders, subtle info' },
                  ].map((color) => (
                    <div key={color.token} className="flex items-center gap-4 p-3 rounded-lg border border-border/30 bg-card/30">
                      <div
                        className="h-10 w-10 rounded-lg border border-border/40 shrink-0 flex items-center justify-center"
                        style={{ backgroundColor: '#0a0a0f' }}
                      >
                        <span className="text-xs font-bold" style={{ color: color.hex }}>Aa</span>
                      </div>
                      <div className="flex-1 min-w-0">
                        <div className="flex items-center gap-2 mb-0.5">
                          <code className="text-xs font-mono text-accent/80">{color.token}</code>
                          <code className="text-[10px] font-mono text-muted-foreground/50">{color.hex}</code>
                        </div>
                        <p className="text-xs text-muted-foreground/60">{color.desc}</p>
                      </div>
                    </div>
                  ))}
                </div>

                {/* Accent Color */}
                <h3 className="text-lg font-semibold tracking-tight mb-3 mt-6">
                  Accent Color
                </h3>
                <p className="text-muted-foreground leading-relaxed mb-4">
                  The accent color is used for interactive elements, links, buttons, and focus rings:
                </p>
                <div className="space-y-2 mb-6">
                  {[
                    { token: '--accent', hex: '#6c5ce7', desc: 'The accent as a FILL: buttons, active backgrounds, focus rings' },
                    { token: '--accent-hover', hex: '#7c6cf7', desc: 'Hover state for accent elements' },
                    { token: '--accent-fg', hex: '#ffffff', desc: 'The label printed ON an accent fill' },
                    { token: '--accent-text', hex: '#4a37c9', desc: 'The accent as TEXT, on a page or an accent wash' },
                  ].map((color) => (
                    <div key={color.token} className="flex items-center gap-4 p-3 rounded-lg border border-border/30 bg-card/30">
                      <div
                        className="h-10 w-10 rounded-lg border border-border/40 shrink-0"
                        style={{ backgroundColor: color.hex }}
                      />
                      <div className="flex-1 min-w-0">
                        <div className="flex items-center gap-2 mb-0.5">
                          <code className="text-xs font-mono text-accent/80">{color.token}</code>
                          <code className="text-[10px] font-mono text-muted-foreground/50">{color.hex}</code>
                        </div>
                        <p className="text-xs text-muted-foreground/60">{color.desc}</p>
                      </div>
                    </div>
                  ))}
                </div>

                {/* Fill versus text */}
                <h3 className="text-lg font-semibold tracking-tight mb-3 mt-8">
                  Why there are two accents
                </h3>
                <p className="text-muted-foreground leading-relaxed mb-4">
                  A fill and a text colour are judged against different things. A
                  fill is measured against the label printed on top of it, so it
                  has to be dark enough for that label to read. The same value
                  used as text is measured against the surface underneath it, so
                  it has to be dark enough to read on the page. On a light theme
                  those pull the same way; on a dark one they pull in opposite
                  directions, and for a mid-tone hue no single value satisfies
                  both.
                </p>
                <p className="text-muted-foreground leading-relaxed mb-4">
                  So <code>--accent</code> is the fill, <code>--accent-fg</code>{' '}
                  is its label, and <code>--accent-text</code> is the accent used
                  as a text colour. Reach for <code>text-accent-text</code> when
                  accent-coloured text sits on a page, a card or a{' '}
                  <code>bg-accent/10</code> wash, which is what an active nav
                  item and a badge are.
                </p>
                <p className="text-muted-foreground leading-relaxed mb-6">
                  <code>--accent-text</code> falls back to <code>--accent</code>,
                  so a theme whose accent already reads as text declares nothing.
                  Three of the ten do: aurora, pulse and mono. The other seven
                  override it, and midnight is the one that overrides it{' '}
                  <em>lighter</em>, because its surfaces are dark.
                </p>

                {/* Semantic Colors */}
                <h3 className="text-lg font-semibold tracking-tight mb-3 mt-6">
                  Semantic Colors
                </h3>
                <p className="text-muted-foreground leading-relaxed mb-4">
                  Used for status indicators, alerts, and feedback:
                </p>
                <div className="space-y-2 mb-6">
                  {[
                    { token: '--success', hex: '#00b894', desc: 'Success states, positive actions, active badges' },
                    { token: '--danger', hex: '#ff6b6b', desc: 'Errors, destructive actions, delete buttons' },
                    { token: '--warning', hex: '#fdcb6e', desc: 'Warnings, caution notices, pending states' },
                    { token: '--info', hex: '#74b9ff', desc: 'Informational messages, tips, neutral badges' },
                  ].map((color) => (
                    <div key={color.token} className="flex items-center gap-4 p-3 rounded-lg border border-border/30 bg-card/30">
                      <div
                        className="h-10 w-10 rounded-lg border border-border/40 shrink-0"
                        style={{ backgroundColor: color.hex }}
                      />
                      <div className="flex-1 min-w-0">
                        <div className="flex items-center gap-2 mb-0.5">
                          <code className="text-xs font-mono text-accent/80">{color.token}</code>
                          <code className="text-[10px] font-mono text-muted-foreground/50">{color.hex}</code>
                        </div>
                        <p className="text-xs text-muted-foreground/60">{color.desc}</p>
                      </div>
                    </div>
                  ))}
                </div>

                {/* Full palette visual */}
                <h3 className="text-lg font-semibold tracking-tight mb-3 mt-6">
                  Full Palette
                </h3>
                <div className="rounded-xl border border-border/40 bg-card/80 overflow-hidden p-5">
                  <div className="grid grid-cols-6 gap-2 mb-4">
                    {[
                      { hex: '#0a0a0f', label: 'bg-primary' },
                      { hex: '#111118', label: 'bg-secondary' },
                      { hex: '#1a1a24', label: 'bg-tertiary' },
                      { hex: '#22222e', label: 'bg-elevated' },
                      { hex: '#2a2a38', label: 'bg-hover' },
                      { hex: '#2a2a3a', label: 'border' },
                    ].map((c) => (
                      <div key={c.label} className="text-center">
                        <div
                          className="h-12 rounded-lg border border-border/40 mb-1.5"
                          style={{ backgroundColor: c.hex }}
                        />
                        <span className="text-[9px] font-mono text-muted-foreground/50 leading-none">{c.label}</span>
                      </div>
                    ))}
                  </div>
                  <div className="grid grid-cols-6 gap-2">
                    {[
                      { hex: '#6c5ce7', label: 'accent' },
                      { hex: '#00b894', label: 'success' },
                      { hex: '#ff6b6b', label: 'danger' },
                      { hex: '#fdcb6e', label: 'warning' },
                      { hex: '#74b9ff', label: 'info' },
                      { hex: '#e8e8f0', label: 'text' },
                    ].map((c) => (
                      <div key={c.label} className="text-center">
                        <div
                          className="h-12 rounded-lg border border-border/40 mb-1.5"
                          style={{ backgroundColor: c.hex }}
                        />
                        <span className="text-[9px] font-mono text-muted-foreground/50 leading-none">{c.label}</span>
                      </div>
                    ))}
                  </div>
                </div>
              </div>

              {/* Typography */}
              <div className="mb-12">
                <h2 className="text-2xl font-semibold tracking-tight mb-4">
                  Typography
                </h2>
                <p className="text-muted-foreground leading-relaxed mb-4">
                  Grit uses two fonts that complement each other:
                </p>
                <div className="rounded-lg border border-border/30 bg-card/30 overflow-hidden mb-6">
                  <table className="w-full text-sm">
                    <thead>
                      <tr className="border-b border-border/30 bg-accent/20">
                        <th className="text-left px-4 py-2.5 font-medium text-foreground/80">Font</th>
                        <th className="text-left px-4 py-2.5 font-medium text-foreground/80">Usage</th>
                        <th className="text-left px-4 py-2.5 font-medium text-foreground/80">Weights</th>
                      </tr>
                    </thead>
                    <tbody className="text-muted-foreground">
                      <tr className="border-b border-border/20">
                        <td className="px-4 py-2.5 font-medium text-foreground/90">Onest</td>
                        <td className="px-4 py-2.5">UI elements: headings, body text, labels, buttons</td>
                        <td className="px-4 py-2.5 font-mono text-xs">400, 500, 600, 700</td>
                      </tr>
                      <tr>
                        <td className="px-4 py-2.5 font-medium text-foreground/90">JetBrains Mono</td>
                        <td className="px-4 py-2.5">Code blocks, terminal output, monospace labels</td>
                        <td className="px-4 py-2.5 font-mono text-xs">400, 500, 600</td>
                      </tr>
                    </tbody>
                  </table>
                </div>

                <h3 className="text-lg font-semibold tracking-tight mb-3 mt-6">
                  Font Loading
                </h3>
                <p className="text-muted-foreground leading-relaxed mb-4">
                  Fonts are loaded via Google Fonts in the root layout. Next.js automatically optimizes
                  font loading with <code className="text-xs font-mono bg-accent/50 px-1.5 py-0.5 rounded">next/font</code>:
                </p>
                <CodeBlock language="tsx" filename="apps/web/app/layout.tsx" code={`import { Onest, JetBrains_Mono } from 'next/font/google'

const onest = Onest({
  subsets: ['latin'],
  variable: '--font-onest',
  weight: ['400', '500', '600', '700'],
})

const jetbrainsMono = JetBrains_Mono({
  subsets: ['latin'],
  variable: '--font-mono',
  weight: ['400', '500', '600'],
})`} />
              </div>

              {/* Using the Theme in CSS */}
              <div className="mb-12">
                <h2 className="text-2xl font-semibold tracking-tight mb-4">
                  Using the Theme
                </h2>
                <p className="text-muted-foreground leading-relaxed mb-4">
                  The theme tokens are available as Tailwind CSS classes via shadcn/ui&apos;s configuration.
                  Use them like any Tailwind utility:
                </p>
                <CodeBlock filename="Tailwind usage examples" code={`{/* Background colors */}
<div className="bg-background">       {/* --bg-primary */}
<div className="bg-card">             {/* --bg-secondary */}
<div className="bg-accent">           {/* --bg-tertiary */}

{/* Text colors */}
<h1 className="text-foreground">      {/* --text-accent */}
<p className="text-muted-foreground"> {/* --text-secondary */}

{/* Accent / primary color */}
<button className="bg-primary text-primary-foreground">
<a className="text-accent hover:text-accent/80">

{/* Borders */}
<div className="border border-border">
<hr className="border-border/30">`} />
              </div>

              {/* The marketing page's frame */}
              <div className="mb-12">
                <h2 className="text-2xl font-semibold tracking-tight mb-4">
                  The marketing page&apos;s frame
                </h2>
                <p className="text-muted-foreground leading-relaxed mb-4">
                  The generated landing page, navbar and footer are built on
                  one structural idea rather than on a set of section styles: a
                  1200px measure with a rule down each side, a top border on
                  every section, and a small accent square where the two cross.
                  Four utilities in{' '}
                  <code className="text-xs font-mono bg-accent/50 px-1.5 py-0.5 rounded">
                    globals.css
                  </code>{' '}
                  carry it, and they are tokenised, so the page is the same
                  layout on every theme in that theme&apos;s own colours.
                </p>
                <CodeBlock filename="apps/web/app/globals.css" code={`.grit-frame      /* the 1200px measure, with its two rules */
.grit-corner     /* the mark where a border crosses a rule */
.grit-gridbg     /* graph paper, masked away before the edges */
.grit-accent-text /* a heading word, filled with a gradient */`} />
                <p className="text-muted-foreground leading-relaxed mt-4 mb-4">
                  The rules are drawn in{' '}
                  <code className="text-xs font-mono bg-accent/50 px-1.5 py-0.5 rounded">
                    --rail
                  </code>
                  , a derived token: the border mixed 55% towards the page. A
                  full{' '}
                  <code className="text-xs font-mono bg-accent/50 px-1.5 py-0.5 rounded">
                    --border
                  </code>{' '}
                  running the whole height of a page draws a box around it; this
                  reads as the edge of the paper. Below 900px the rules and the
                  corner marks are hidden, because there is no room beside the
                  content for either.
                </p>
                <p className="text-muted-foreground leading-relaxed">
                  One rule to keep if you edit the page: the primary button is{' '}
                  <code className="text-xs font-mono bg-accent/50 px-1.5 py-0.5 rounded">
                    bg-foreground text-background
                  </code>
                  , not the accent. The accent is spent on one word in each
                  heading, the corner marks and the focus ring. Fill a 48px
                  button with it as well and there is nothing left for those
                  three to stand out against. A test in{' '}
                  <code className="text-xs font-mono bg-accent/50 px-1.5 py-0.5 rounded">
                    internal/scaffold
                  </code>{' '}
                  fails the build if one of these pages does.
                </p>
              </div>

              {/* Dark/Light Toggle */}
              <div className="mb-12">
                <h2 className="text-2xl font-semibold tracking-tight mb-4">
                  Dark / Light Mode Toggle
                </h2>
                <p className="text-muted-foreground leading-relaxed mb-4">
                  The admin panel includes a theme toggle powered by{' '}
                  <code className="text-xs font-mono bg-accent/50 px-1.5 py-0.5 rounded">next-themes</code>.
                  The toggle switches between dark and light modes by updating the{' '}
                  <code className="text-xs font-mono bg-accent/50 px-1.5 py-0.5 rounded">class</code> attribute
                  on the <code className="text-xs font-mono bg-accent/50 px-1.5 py-0.5 rounded">&lt;html&gt;</code> element.
                </p>
                <CodeBlock filename="Theme toggle component" code={`'use client'

import { useTheme } from 'next-themes'
import { Moon, Sun } from 'lucide-react'
import { Button } from '@/components/ui/button'

export function ThemeToggle() {
  const { theme, setTheme } = useTheme()

  return (
    <Button
      variant="ghost"
      size="icon"
      onClick={() => setTheme(theme === 'dark' ? 'light' : 'dark')}
    >
      <Sun className="h-4 w-4 rotate-0 scale-100 transition-all dark:-rotate-90 dark:scale-0" />
      <Moon className="absolute h-4 w-4 rotate-90 scale-0 transition-all dark:rotate-0 dark:scale-100" />
    </Button>
  )
}`} />
                <p className="text-sm text-muted-foreground/60">
                  The theme preference is stored in <code className="text-xs font-mono bg-accent/50 px-1.5 py-0.5 rounded">localStorage</code> and
                  persists across sessions. The default is <code className="text-xs font-mono bg-accent/50 px-1.5 py-0.5 rounded">dark</code>.
                </p>
              </div>

              {/* Customizing the Theme */}
              <div className="mb-12">
                <h2 className="text-2xl font-semibold tracking-tight mb-4">
                  Customizing the Theme
                </h2>
                <p className="text-muted-foreground leading-relaxed mb-4">
                  All theme tokens are defined in your <code className="text-xs font-mono bg-accent/50 px-1.5 py-0.5 rounded">globals.css</code> file.
                  To customize the theme, update the CSS custom properties:
                </p>
                <CodeBlock language="css" filename="app/globals.css" code={`@layer base {
  :root {
    /* Light mode tokens */
    --background: 0 0% 100%;
    --foreground: 240 10% 3.9%;
    --card: 0 0% 97%;
    --primary: 262 52% 63%;      /* Purple accent */
    --primary-foreground: 0 0% 100%;
    /* ... */
  }

  .dark {
    /* Dark mode tokens (Grit defaults) */
    --background: 240 33% 4%;     /* #0a0a0f */
    --foreground: 240 14% 93%;    /* #e8e8f0 */
    --card: 240 18% 8%;           /* #111118 */
    --primary: 252 75% 63%;       /* #6c5ce7 */
    --primary-foreground: 0 0% 100%;
    --muted: 240 10% 42%;         /* #606078 */
    --muted-foreground: 248 12% 61%; /* #9090a8 */
    --border: 240 17% 20%;        /* #2a2a3a */
    --accent: 240 18% 12%;        /* #1a1a24 */
    /* ... */
  }
}`} />
                <p className="text-muted-foreground leading-relaxed mb-4">
                  To change the accent color from purple to blue, for example, update the{' '}
                  <code className="text-xs font-mono bg-accent/50 px-1.5 py-0.5 rounded">--primary</code> value
                  in both light and dark sections:
                </p>
                <CodeBlock filename="Custom blue accent" code={`.dark {
    --primary: 217 91% 60%;   /* #3b82f6 — Tailwind blue-500 */
}`} />

                <div className="p-4 rounded-lg border border-accent/20 bg-accent/5">
                  <p className="text-sm text-muted-foreground leading-relaxed">
                    <strong className="text-accent/90">Tip:</strong> Use the{' '}
                    <Link href="https://ui.shadcn.com/themes" target="_blank" className="text-accent hover:underline">
                      shadcn/ui theme builder
                    </Link>{' '}
                    to visually design your custom theme, then paste the generated CSS into your{' '}
                    <code className="text-xs font-mono bg-accent/50 px-1.5 py-0.5 rounded">globals.css</code>.
                    Grit is fully compatible with any shadcn/ui theme.
                  </p>
                </div>
              </div>

              {/* brand.css */}
              <div className="mb-10">
                <h2 className="text-2xl font-semibold tracking-tight mb-4">
                  Your own colours: brand.css
                </h2>
                <p className="text-muted-foreground leading-relaxed mb-4">
                  Every frontend has an <code className="font-mono text-xs text-accent">app/brand.css</code>{' '}
                  (or <code className="font-mono text-xs text-accent">src/brand.css</code> on Vite).
                  It is the one stylesheet Grit creates and then never writes
                  again, so anything you set in it survives{' '}
                  <code className="font-mono text-xs text-accent">grit upgrade</code>.
                </p>
                <p className="text-muted-foreground leading-relaxed mb-4">
                  It ships with every rule commented out, and it is imported
                  after <code className="font-mono text-xs text-accent">globals.css</code>, so
                  uncommenting a block is enough. Change the values, not the
                  selectors: they are written to out-specify the theme blocks
                  they override.
                </p>
                <CodeBlock
                  language="css"
                  code={`/* apps/web/app/brand.css */
html[data-theme] {
  --accent: #25d366;
  --accent-hover: #1fb855;
}

html[data-theme][data-theme-mode="dark"],
html[data-theme].dark {
  --accent: #25d366;
}`}
                />
                <p className="text-muted-foreground leading-relaxed mt-4">
                  That is the whole of giving an app its own identity. Before
                  this file existed the only place to put it was{' '}
                  <code className="font-mono text-xs text-accent">globals.css</code>, which
                  Grit owns and replaces: a project that edited it kept its
                  colours and stopped receiving every later fix to the same
                  file, and was told so on every upgrade.
                </p>
              </div>

              {/* Design Tokens Reference */}
              <div className="mb-10">
                <h2 className="text-2xl font-semibold tracking-tight mb-4">
                  Quick Reference
                </h2>
                <div className="rounded-lg border border-border/30 bg-card/30 overflow-hidden">
                  <table className="w-full text-sm">
                    <thead>
                      <tr className="border-b border-border/30 bg-accent/20">
                        <th className="text-left px-4 py-2.5 font-medium text-foreground/80">Token</th>
                        <th className="text-left px-4 py-2.5 font-medium text-foreground/80">Hex</th>
                        <th className="text-left px-4 py-2.5 font-medium text-foreground/80">Tailwind Class</th>
                      </tr>
                    </thead>
                    <tbody className="text-muted-foreground">
                      {[
                        { token: 'Background', hex: '#0a0a0f', tw: 'bg-background' },
                        { token: 'Card', hex: '#111118', tw: 'bg-card' },
                        { token: 'Accent surface', hex: '#1a1a24', tw: 'bg-accent' },
                        { token: 'Primary (purple)', hex: '#6c5ce7', tw: 'bg-primary / text-accent' },
                        { token: 'Foreground', hex: '#e8e8f0', tw: 'text-foreground' },
                        { token: 'Muted foreground', hex: '#9090a8', tw: 'text-muted-foreground' },
                        { token: 'Border', hex: '#2a2a3a', tw: 'border-border' },
                        { token: 'Destructive', hex: '#ff6b6b', tw: 'bg-destructive' },
                      ].map((item) => (
                        <tr key={item.token} className="border-b border-border/20 last:border-b-0">
                          <td className="px-4 py-2.5">{item.token}</td>
                          <td className="px-4 py-2.5">
                            <div className="flex items-center gap-2">
                              <div
                                className="h-3.5 w-3.5 rounded-sm border border-border/40"
                                style={{ backgroundColor: item.hex }}
                              />
                              <code className="font-mono text-xs">{item.hex}</code>
                            </div>
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-accent/70">{item.tw}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>

              {/* Nav */}
              <div className="flex items-center justify-between pt-6 border-t border-border/30">
                <Button variant="ghost" size="sm" asChild className="text-muted-foreground/60 hover:text-foreground">
                  <Link href="/docs/deployment/vps" className="gap-1.5">
                    <ArrowLeft className="h-3.5 w-3.5" />
                    Deployment
                  </Link>
                </Button>
                <Button variant="ghost" size="sm" asChild className="text-muted-foreground/60 hover:text-foreground">
                  <Link href="/docs/tutorials/blog" className="gap-1.5">
                    Tutorials
                    <ArrowRight className="h-3.5 w-3.5" />
                  </Link>
                </Button>
              </div>
            </div>
    </DocsShell>
  )
}
