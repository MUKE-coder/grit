import Link from 'next/link'
import type { Metadata } from 'next'
import { ArrowRight } from 'lucide-react'

import { SiteHeader } from '@/components/site-header'
import { Button, ButtonArrow } from '@/components/grit/button'
import { Section, SectionHeader, Highlight } from '@/components/grit/section'
import { Reveal } from '@/components/grit/reveal'
import {
  Shot,
  CopiesVersusRecord,
  StranglerDiagram,
  DefenceStack,
  ThroughputChart,
  LatencyChart,
  ChartLegend,
  StatBand,
  type Scenario,
} from '@/components/business-case/art'
import { GRIT_VERSION } from '@/config/site'

export const metadata: Metadata = {
  title: 'The business case for Grit',
  description:
    'The case for building on Grit, written for the people who sign: a company running on spreadsheets and manual books, and a company with an existing application on ageing PHP. Security, the measured numbers, what Grit does not do, and a two-week pilot.',
  alternates: { canonical: 'https://gritframework.dev/business-case' },
}

/*
 * The business case.
 *
 * /pitch is the argument for a developer: the generator, the surfaces, the
 * stack. This page is the argument for the person who signs, and it is a
 * different argument in a different vocabulary. It names no Go package and no
 * command except `grit doctor`, because a managing director does not buy a
 * command.
 *
 * Two rules it is built on, and both are load bearing:
 *
 *   1. Every number carries the command or the run that produced it. The
 *      measured counts at the bottom were taken on the version in the footer,
 *      not estimated, and the benchmark figures come from config/benchmarks.ts
 *      rather than from memory.
 *
 *   2. The limits section is not optional and must not shrink. A pitch with no
 *      limitations in it is a pitch a buyer should read twice, and the
 *      strongest thing on the page is the published advisory against our own
 *      code. Do not remove it to make the page look better. It is the part
 *      that makes the rest believable.
 *
 * The measured figures below are dated in MEASURED_ON. If you change them,
 * change that date, and take them again rather than adjusting them.
 */

const MEASURED_ON = '2 January 2027'

/** The six moments, in order of what each one costs. */
const MOMENTS: { moment: string; answer: string; cost: string }[] = [
  {
    moment: 'A figure is wrong and three people had the file.',
    answer:
      'Nothing. The last save overwrote the evidence. Version history, where it exists, is per file, not per row.',
    cost: 'An argument with no resolution, and a figure nobody trusts afterwards.',
  },
  {
    moment: 'A junior needs to enter orders but must not see payroll.',
    answer:
      'Two files, and a promise. A password on a sheet is a formality, not a permission.',
    cost: 'Either a leak, or the work funnelled through one overloaded person.',
  },
  {
    moment: 'Two people edit the same row at the same time.',
    answer:
      'One of the two edits disappears, silently, with no error and no record.',
    cost: 'Quiet data loss, found weeks later by a customer.',
  },
  {
    moment: 'The laptop dies, or the file is encrypted by ransomware.',
    answer:
      'Whatever the last manual copy held. The question is never whether there is a backup, it is whether anyone has ever restored one.',
    cost: 'The business, for a period measured in days.',
  },
  {
    moment: 'A customer asks what you hold about them, and to delete it.',
    answer:
      'A search across every file anybody ever made. There is no list of the copies.',
    cost: 'A legal deadline you cannot demonstrate you met.',
  },
  {
    moment: 'The person who built the sheet leaves.',
    answer: 'The formulas stay. The reasoning does not.',
    cost: 'Nobody will change it, so the business shapes itself around the file.',
  },
]

/** The three questions only a real system answers, for the spreadsheet case. */
const QUESTIONS: { q: string; a: string }[] = [
  {
    q: 'Who changed this?',
    a: 'Every write is recorded in a log that can only be appended to. The entries are chained with a keyed hash, so an auditor can be shown that the chain holds rather than asked to trust it. Rows cannot be quietly edited after the fact.',
  },
  {
    q: 'Who can see what?',
    a: 'Roles and permissions, then per-record ownership, which is the part that always turns out to be needed. A record can be scoped so only its owner reads it, and a resource can be marked so that even administrators cannot read it, with every privileged read logged.',
  },
  {
    q: 'Is it backed up?',
    a: 'Backup and restore are two commands, so the restore can actually be rehearsed. The restore refuses an archive that claims to hold more than it should, because an archive is written by whoever sent it.',
  },
]

/*
 * The four benchmark scenarios.
 *
 * These are the published figures from config/benchmarks.ts for the laravel
 * pair, each the median of three runs. They are repeated here rather than
 * imported because this page states them in a business vocabulary and rounds
 * nothing: if the source changes, change these and say so.
 */
const SCENARIOS: Scenario[] = [
  { label: 'Read one record by id', short: 'Read one record', rival: 275, grit: 7167, ratio: '26.06x', rivalMs: 68.8, gritMs: 5.2 },
  { label: 'Write a record', short: 'Write a record', rival: 318, grit: 4497, ratio: '14.14x', rivalMs: 23.9, gritMs: 8.0 },
  { label: 'Filtered, paginated list', short: 'Filtered list page', rival: 220, grit: 1130, ratio: '5.14x', rivalMs: 71.7, gritMs: 37.6 },
  { label: 'Mixed read and write', short: 'Mixed traffic', rival: 210, grit: 1180, ratio: '5.62x', rivalMs: 78.7, gritMs: 34.7 },
]

/** What the numbers do not say. The honest half, and it stays. */
const CAVEATS: string[] = [
  'The first figures we published were wrong, and in Laravel\u2019s favour to correct: Laravel was opening a fresh Postgres connection per request while every other framework pooled, it was attempting an SSL handshake on each one, and it had development dependencies in its autoloader. Fixed, it went from 113 to 275 requests per second on the single-record read. The published figures are the corrected ones.',
  'The narrowest margin, on filtered list pages, is the one most applications actually live in. Five times is still five times, but it is not twenty-six.',
  'A poorly indexed query is slow in any language. Going faster does not fix a missing index, and moving to Go will not rescue a schema that needs work.',
  'Laravel saturated its own container in all four scenarios, using 428 to 437 percent of a 400 percent allowance, while Postgres sat between 47 and 193 percent. So these are genuine application ceilings rather than a database limit, which is the only reason we consider them fair to publish.',
]

/** The measured counts. Each was taken on the version in the footer. */
const MEASURED: { figure: string; body: string; token: string }[] = [
  {
    figure: '2,663',
    body: 'automated tests over the code generator and the command line tool, across 641 files. They run with race detection on every change.',
    token: '--flow-accent',
  },
  {
    figure: '912',
    body: 'tests are written into your project itself, across 142 files, covering permissions, concurrency, money, files and background work. They are yours, and they run on your build.',
    token: '--flow-blue',
  },
  {
    figure: '45',
    body: 'checks in the offline project audit, covering the security and configuration mistakes that produce no error at all until they matter.',
    token: '--flow-green',
  },
]

/** The band under the hero. Four measured figures, four flow colours. */
const HERO_STATS: { figure: string; label: string; token: string }[] = [
  { figure: '45', label: 'security and configuration checks your own project runs, offline, in your build', token: '--flow-green' },
  { figure: '912', label: 'tests written into your project on the day it is generated', token: '--flow-blue' },
  { figure: '5', label: 'scanners over a freshly generated project every night, across two vulnerability databases', token: '--flow-violet' },
  { figure: '1', label: 'security advisory published against our own code, by us', token: '--flow-amber' },
]

const CLAIMS: { claim: string; backing: React.ReactNode }[] = [
  {
    claim: 'It works on your database',
    backing:
      'The live test suite runs against Postgres 15, 16 and 17, MySQL 8 and SQLite on every release. A real server is started and driven over HTTP, and the database is read directly where it is the only witness.',
  },
  {
    claim: 'The interface is not an afterthought',
    backing:
      'The administrative panel is generated from the same definitions as the database, so a new column appears in the table, the form and the validation together. 32 field types, from money and percentages to file uploads and relationships.',
  },
  {
    claim: 'Errors are consistent',
    backing:
      '106 error codes, each with exactly one status code, verified when the project builds. A code returned with the wrong status fails the build rather than confusing whoever is integrating with you.',
  },
  {
    claim: 'The same data reaches every screen',
    backing:
      'One definition generates the database model, the API, the validation rules, the TypeScript types, the administrative screens and the mobile client. They cannot drift apart, because there is nothing to keep in step by hand.',
  },
  {
    claim: 'You own the code',
    backing:
      'The output is ordinary Go and TypeScript in your own repository, with no licence key and no runtime dependency on us. If this relationship ends, the software keeps running and any competent team can pick it up.',
  },
]

const LIMITS: { title: string; body: string }[] = [
  {
    title: 'It does not convert your PHP',
    body: 'There is no translator that reads your existing application and produces a new one. Each table you are keeping is described once, in a short definition file, and generated from that. For a system of thirty tables this is days, not minutes, and it is the one part of the legacy path that cannot be automated away.',
  },
  {
    title: 'Offline working is real work',
    body: 'Grit ships an offline mode for field use on phones and desktops, with a local copy and a queue of pending changes. Deciding what happens when two people edited the same record on two disconnected devices is a business decision that takes a meeting, not a setting. Anyone who tells you otherwise has not shipped it.',
  },
  {
    title: 'It does not read your existing schema',
    body: 'Grit will connect to your existing database, but it will not inspect it and write the definitions for you. That description is written by a person, which has the side benefit of being the moment somebody finally reads the schema.',
  },
  {
    title: 'Desktop installers are not signed yet',
    body: 'Grit can package a desktop application, but code-signing certificates for Windows and macOS are not something the project owns, so an installer currently shows the operating system\u2019s unknown-publisher warning. If a signed desktop application matters to you, price the certificates in.',
  },
  {
    title: 'It does not run your servers',
    body: 'Deployment is scripted and documented, to a virtual server or a managed platform, but the hosting bill, the domain and the person who gets the alert at 2am are yours. We can be that person under a separate agreement. That is a service, not a feature.',
  },
  {
    title: 'It is not a no-code tool',
    body: 'Grit removes the repetitive nine tenths of a build. The tenth that is your actual business still needs a developer, and the value of that developer is that they are now spending their time on it.',
  },
]

function Eyebrow({ children }: { children: React.ReactNode }) {
  return (
    <p className="g-eyebrow mb-4">
      {'{ '}
      {children}
      {' }'}
    </p>
  )
}

/**
 * A wide table. overflow-x-auto, never hidden: with hidden, the last two
 * columns of the benchmark table are cut off at 375px with nothing to show
 * for it and no way to reach them.
 */
function WideTable({ children }: { children: React.ReactNode }) {
  return (
    <>
      <div className="overflow-x-auto overflow-y-hidden rounded-xl border border-border">
        <table className="w-full min-w-[560px] border-collapse text-body-sm">{children}</table>
      </div>
      <p className="mt-3 text-caption text-fg-subtle sm:hidden">
        Scroll the table sideways to read every column.
      </p>
    </>
  )
}

const TH = 'border-b border-border bg-surface-2 px-4 py-3 text-left font-mono text-[11px] font-medium uppercase tracking-[0.08em] text-fg-subtle'
const TD = 'border-b border-border px-4 py-3.5 align-top last:border-b-0'

export default function BusinessCasePage() {
  return (
    <div className="min-h-screen bg-bg">
      <SiteHeader />

      <main>
        {/* ═══ HERO ═══ */}
        <Section first grid wash="right">
          <div className="max-w-3xl">
            <Eyebrow>A CASE FOR A TECHNICAL DECISION</Eyebrow>
            <h1 className="text-[clamp(2.375rem,6vw,4.5rem)] font-semibold leading-[1.06] tracking-[-0.04em] text-fg">
              Most business software fails for reasons that have{' '}
              <Highlight>nothing to do with features</Highlight>.
            </h1>
            <p className="mt-6 max-w-[56ch] text-lead text-fg-muted">
              It fails because nobody can say who changed a number. Because the one person who
              understood the spreadsheet left. Because the system works until three people use it
              at once. Because an upload endpoint trusted a file extension.
            </p>
            <p className="mt-5 max-w-[60ch] text-body text-fg-muted">
              Grit is a framework for building one business system that answers those questions on
              the first day instead of the second year. This page makes the case in two specific
              situations, and it is as specific about what Grit does not do as about what it does.
            </p>
            <div className="mt-8 flex flex-col gap-3 sm:flex-row">
              <Button href="#pilot" variant="primary" size="lg">
                What a pilot looks like
                <ButtonArrow />
              </Button>
              <Button href="#security" variant="secondary" size="lg">
                Read the security section first
              </Button>
            </div>
            <p className="mt-8 text-body-sm text-fg-subtle">
              Building it yourself?{' '}
              <Link href="/pitch" className="g-link">
                The developer version of this argument
              </Link>{' '}
              is the one to read instead.
            </p>
          </div>

          {/* The most convincing thing on a page shown to a buyer is the real
              product, so it goes near the top, full width, and it is a
              screenshot of a generated project rather than a drawing of one.
              Full width rather than beside the headline because at half the
              column the tiles and the chart labels are too small to read,
              and an illegible product shot argues nothing. */}
          <Reveal delay={80}>
            <div className="mt-14">
              <Shot
                priority
                src="/images/themes/midnight.png"
                alt="The generated administrative dashboard: four statistic tiles, an activity chart over seven days, a severity breakdown and a list of recent sign-in events"
                label="localhost:3001/dashboard"
                caption="A screenshot of a project Grit generated, on the day it was generated. Nothing here was assembled by hand, and it is not a mockup or a design for one."
              />
            </div>
          </Reveal>

          <div className="mt-14">
            <StatBand items={HERO_STATS} />
          </div>
        </Section>

        {/* ═══ THE TWO SITUATIONS ═══ */}
        <Section id="situations">
          <SectionHeader
            align="left"
            eyebrow="WHO THIS IS FOR"
            title="Two situations"
            lead="The argument is different in each. Read the one that is yours."
          />
          <div className="mt-10 grid gap-5 md:grid-cols-2">
            <Reveal>
              <Link href="#spreadsheets" className="g-card h-full">
                <span className="g-badge self-start border border-accent-line font-mono text-[11px] text-accent">
                  Situation one
                </span>
                <h3 className="g-card__title text-h3">The work runs on spreadsheets and paper</h3>
                <p className="g-card__body">
                  Excel, a shared drive, a WhatsApp group and somebody&rsquo;s memory. It works. It
                  is also the largest single point of failure in the business, and nobody has
                  priced it.
                </p>
                <span className="g-card__more">
                  Read this case
                  <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
                </span>
              </Link>
            </Reveal>
            <Reveal delay={60}>
              <Link href="#legacy" className="g-card h-full">
                <span className="g-badge self-start border border-accent-line font-mono text-[11px] text-accent">
                  Situation two
                </span>
                <h3 className="g-card__title text-h3">
                  There is an application, built on ageing technology
                </h3>
                <p className="g-card__body">
                  A PHP application from 2016, or a build whose author has moved on. It runs. Every
                  change is expensive and every security question gets an uncomfortable answer.
                </p>
                <span className="g-card__more">
                  Read this case
                  <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
                </span>
              </Link>
            </Reveal>
          </div>
        </Section>

        {/* ═══ SITUATION ONE: SPREADSHEETS ═══ */}
        <Section id="spreadsheets">
          <SectionHeader
            align="left"
            eyebrow="SITUATION ONE"
            title="Spreadsheets and manual books"
            lead="The honest version of this argument does not start with speed."
          />

          <div className="mt-12">
            <CopiesVersusRecord />
          </div>

          <div className="mt-14 max-w-[68ch]">
            <h3 className="text-h3 text-fg">What is actually wrong, in order of cost</h3>
            <p className="mt-3 text-body text-fg-muted">
              A spreadsheet is a very good tool. It is a bad system of record, and the difference
              only shows up in a specific set of moments. Each of these is a real event, not a
              hypothetical.
            </p>
          </div>

          <div className="mt-8">
            <WideTable>
              <thead>
                <tr>
                  <th className={`${TH} w-[34%]`}>The moment</th>
                  <th className={TH}>What a spreadsheet can answer</th>
                  <th className={`${TH} w-[28%]`}>What it costs you</th>
                </tr>
              </thead>
              <tbody>
                {MOMENTS.map((row) => (
                  <tr key={row.moment}>
                    <td className={TD}>
                      <strong className="font-medium text-fg">{row.moment}</strong>
                    </td>
                    <td className={`${TD} text-fg-muted`}>{row.answer}</td>
                    <td className={`${TD} text-fg-muted`}>{row.cost}</td>
                  </tr>
                ))}
              </tbody>
            </WideTable>
          </div>

          <div className="mt-10 grid gap-5 md:grid-cols-2">
            <div className="rounded-xl border border-border p-6">
              <Eyebrow>WHAT REPLACES IT</Eyebrow>
              <h4 className="text-h4 text-fg">Not a bigger spreadsheet</h4>
              <p className="mt-3 text-body-sm text-fg-muted">
                A Grit project gives you a database with the shape of your business in it, an
                administrative panel over that database from the first day, and an API underneath
                both, so a phone app or a customer portal can be added later without a rewrite.
              </p>
              <p className="mt-3 text-body-sm text-fg-muted">
                The spreadsheet does not stop being useful. It stops being the system of record,
                which is the only job it was bad at.
              </p>
            </div>
            <div className="rounded-xl border border-accent-line bg-accent-soft p-6">
              <Eyebrow>THE FIRST WEEK</Eyebrow>
              <h4 className="text-h4 text-fg">Your existing data goes in, not in the bin</h4>
              <p className="mt-3 text-body-sm text-fg-muted">
                Grit generates a spreadsheet importer for every table it creates: CSV and XLSX,
                with column mapping, so your headers do not have to match. Values can be corrected
                on the way in, such as putting a country code on a phone column.
              </p>
              <p className="mt-3 text-body-sm text-fg-muted">
                Rows that fail are reported with the column that failed, rather than counted as a
                success. Re-importing the same file skips the rows already present instead of
                duplicating them.
              </p>
            </div>
          </div>

          <div className="mt-10">
            <Shot
              src="/images/admin/table.png"
              alt="A generated administrative table with search, column filters, sorting, row selection and pagination"
              label="localhost:3001/users"
              caption="What the spreadsheet becomes: the same rows, with search, filters, sorting and permissions, generated from the same description as the database."
            />
          </div>

          <h3 className="mt-14 text-h3 text-fg">
            The questions that only a real system can answer
          </h3>
          <div className="mt-6 grid gap-4 md:grid-cols-3">
            {QUESTIONS.map((item, i) => (
              <Reveal key={item.q} delay={i * 60}>
                <div className="g-card h-full">
                  <h4 className="g-card__title">{item.q}</h4>
                  <p className="g-card__body">{item.a}</p>
                </div>
              </Reveal>
            ))}
          </div>
        </Section>

        {/* ═══ SITUATION TWO: LEGACY ═══ */}
        <Section id="legacy" wash="left">
          <SectionHeader
            align="left"
            eyebrow="SITUATION TWO"
            title="An application on ageing technology"
            lead="Usually PHP, sometimes an old Java or .NET build. The technology is not the problem. The position it has put you in is."
          />

          <div className="mt-12 max-w-[68ch]">
            <h3 className="text-h3 text-fg">
              The real risk is <Highlight>the rewrite that never lands</Highlight>
            </h3>
            <p className="mt-3 text-body text-fg-muted">
              Most legacy replacements fail the same way: a team is asked to rebuild everything at
              once, the old system keeps changing while they work, and eighteen months later there
              are two systems and no migration date. We do not propose that, and you should refuse
              it from anyone who does.
            </p>
          </div>

          <div className="mt-8 grid gap-5 md:grid-cols-2">
            <div className="rounded-xl border border-border p-6">
              <Eyebrow>WHAT WE DO NOT PROPOSE</Eyebrow>
              <h4 className="text-h4 text-fg">A big-bang rewrite</h4>
              <ul className="mt-4 flex flex-col gap-2.5">
                {[
                  'Freeze the old application while the new one is built.',
                  'Recreate every screen before anything goes live.',
                  'One cutover weekend with no way back.',
                ].map((item) => (
                  <li key={item} className="flex gap-3 text-body-sm text-fg-muted">
                    <span
                      aria-hidden="true"
                      className="mt-[9px] h-[7px] w-[7px] shrink-0 bg-chart-rival"
                    />
                    {item}
                  </li>
                ))}
              </ul>
            </div>
            <div className="rounded-xl border border-accent-line bg-accent-soft p-6">
              <Eyebrow>WHAT WE PROPOSE</Eyebrow>
              <h4 className="text-h4 text-fg">One module at a time, both systems live</h4>
              <ul className="mt-4 flex flex-col gap-2.5">
                {[
                  'Grit points at the database you already have. Postgres, MySQL and SQLite are all supported and all tested on every release.',
                  'You pick the module that hurts most. It is rebuilt and goes live behind the same sign-in.',
                  'The old application keeps serving everything else, unchanged, until its last module is moved.',
                  'If a module does not work out, you have lost one module, not a year.',
                ].map((item) => (
                  <li key={item} className="flex gap-3 text-body-sm text-fg-muted">
                    <span
                      aria-hidden="true"
                      className="mt-[9px] h-[7px] w-[7px] shrink-0 bg-accent"
                    />
                    {item}
                  </li>
                ))}
              </ul>
            </div>
          </div>

          <div className="mt-8">
            <StranglerDiagram />
          </div>

          <div className="mt-14 max-w-[68ch]">
            <h3 className="text-h3 text-fg">On performance, with the caveats</h3>
            <p className="mt-3 text-body text-fg-muted">
              Speed is usually not the reason to move, so it is placed third here. It does matter
              when the complaint is that the system slows down when everyone logs in at nine. These
              are our own published measurements, each the median of three runs, against Laravel 13
              on PHP 8.4 with nginx, php-fpm and OPcache with a tracing JIT.{' '}
              <Link href="/docs/benchmarks" className="g-link">
                The method is published with them
              </Link>
              .
            </p>
          </div>

          <div className="mt-8 rounded-2xl border border-border bg-surface-1 p-6 md:p-8">
            <ThroughputChart scenarios={SCENARIOS} />

            <div className="mt-10 border-t border-border pt-8">
              <LatencyChart scenarios={SCENARIOS} />
            </div>

            <div className="mt-8">
              <ChartLegend />
            </div>

            <hr className="my-7 border-0 border-t border-border" />

            <WideTable>
              <thead>
                <tr>
                  <th className={TH}>Scenario</th>
                  <th className={TH}>Laravel</th>
                  <th className={TH}>Grit</th>
                  <th className={TH}>Ratio</th>
                </tr>
              </thead>
              <tbody>
                {SCENARIOS.map((s) => (
                  <tr key={s.label}>
                    <td className={`${TD} text-fg`}>{s.label}</td>
                    <td className={`${TD} font-mono tabular-nums text-fg`}>
                      {s.rival.toLocaleString('en-GB')} req/s
                    </td>
                    <td className={`${TD} font-mono tabular-nums text-fg`}>
                      {s.grit.toLocaleString('en-GB')} req/s
                    </td>
                    <td className={`${TD} font-mono tabular-nums text-accent`}>{s.ratio}</td>
                  </tr>
                ))}
              </tbody>
            </WideTable>

            <div className="mt-8 max-w-[72ch]">
              <Eyebrow>WHAT THESE NUMBERS DO NOT SAY</Eyebrow>
              <ul className="flex flex-col gap-3">
                {CAVEATS.map((caveat) => (
                  <li key={caveat.slice(0, 40)} className="flex gap-3 text-body-sm text-fg-muted">
                    <span
                      aria-hidden="true"
                      className="mt-[9px] h-[7px] w-[7px] shrink-0 bg-chart-rival"
                    />
                    {caveat}
                  </li>
                ))}
              </ul>
            </div>
          </div>
        </Section>

        {/* ═══ SECURITY ═══ */}
        <Section id="security" wash="right">
          <SectionHeader
            align="left"
            eyebrow="THE LONGEST SECTION"
            title="Security"
            lead="Because this is the part that is promised for phase two on almost every project, and phase two is where it stays."
          />

          <div className="mt-12 max-w-[68ch]">
            <h3 className="text-h3 text-fg">
              The defences are <Highlight>defaults, not a later task</Highlight>
            </h3>
            <p className="mt-3 text-body text-fg-muted">
              Every item below is present in a project on the day it is generated, before anybody
              writes a feature. That is the whole argument. A rate limiter nobody got around to
              installing protects nothing, and every item on this list is one a busy team defers.
            </p>
          </div>

          <div className="mt-8 grid gap-5 md:grid-cols-2">
            <div className="g-card">
              <Eyebrow>GETTING IN</Eyebrow>
              <h4 className="g-card__title text-h4">The sign-in page is the attack surface</h4>
              <ul className="mt-2 flex flex-col gap-2.5">
                {[
                  'Rate limits per route, and brute-force lockouts that answer exactly like a wrong password, so an attacker cannot learn which email addresses exist.',
                  'A second factor by authenticator app, and passkeys, so a leaked password alone is not enough.',
                  'Single sign-on against a corporate identity provider when you have one.',
                  'Every session is a row in the database, not only a token. That is what makes "sign this device out" possible at all.',
                  'Refresh tokens rotate, and a reused one is treated as a theft and ends the session family. Changing a password signs out every device.',
                ].map((item) => (
                  <li key={item} className="flex gap-3 text-body-sm text-fg-muted">
                    <span
                      aria-hidden="true"
                      className="mt-[9px] h-[7px] w-[7px] shrink-0 bg-accent"
                    />
                    {item}
                  </li>
                ))}
              </ul>
            </div>

            <div className="g-card">
              <Eyebrow>ONCE IN</Eyebrow>
              <h4 className="g-card__title text-h4">Who may read which rows</h4>
              <ul className="mt-2 flex flex-col gap-2.5">
                {[
                  'Roles and permissions, then per-record ownership, which is where most homegrown systems leak.',
                  'Where two client companies share one deployment, the default is isolation, applied in the query layer. The one query somebody forgets to scope is the leak, so it is not left to memory.',
                  'A resource can be marked confidential: administrators get an empty list, the owner sees their own records, and a holder of the explicit permission is logged on every read.',
                  'Columns that deserve it are encrypted in the database, so a stolen dump is not a stolen customer list.',
                  'Uploads are checked by reading the beginning of the file, not by trusting its extension.',
                ].map((item) => (
                  <li key={item} className="flex gap-3 text-body-sm text-fg-muted">
                    <span
                      aria-hidden="true"
                      className="mt-[9px] h-[7px] w-[7px] shrink-0 bg-accent"
                    />
                    {item}
                  </li>
                ))}
              </ul>
            </div>
          </div>

          <div className="mt-8">
            <DefenceStack />
          </div>

          <div className="mt-10 grid items-center gap-10 lg:grid-cols-[minmax(0,1.05fr)_minmax(0,1fr)]">
            <Reveal>
              <Shot
                src="/images/system/audit.png"
                alt="The audit log screen, showing a chain integrity check that has found a modified row and names the first bad entry"
                label="localhost:3001/system/audit"
                caption="The chain integrity check, in a generated project, having found a row that was altered. It names the first bad entry and says that everything before it is still trustworthy."
              />
            </Reveal>
            <div>
              <Eyebrow>WHY THIS SCREEN MATTERS</Eyebrow>
              <h4 className="text-h3 text-fg">
                An audit log you can <Highlight>prove was not edited</Highlight>
              </h4>
              <p className="mt-4 text-body text-fg-muted">
                Most systems have a history table, and a history table is only as honest as whoever
                has database access. Here each entry carries a hash of the one before it, so
                removing or changing a row breaks the chain and the check says which entry broke
                it.
              </p>
              <p className="mt-3 text-body text-fg-muted">
                That is the difference between telling an auditor what happened and showing them.
                The screenshot above is the failure case on purpose: a log that cannot report
                tampering is not evidence of anything.
              </p>
            </div>
          </div>

          <h3 className="mt-14 text-h3 text-fg">How we know it is true, rather than claimed</h3>
          <div className="mt-6 grid gap-4 md:grid-cols-3">
            {[
              {
                n: '01',
                title: 'Three scanners, two vulnerability databases',
                body: 'Every night a brand new project is generated and scanned by gosec, govulncheck and Trivy, plus CodeQL and the OpenSSF Scorecard. Two databases, because they disagree: a recent high-severity advisory in a spreadsheet parser was missing from one of them entirely and was only ever reported by the other.',
              },
              {
                n: '02',
                title: 'Your own project audits itself',
                body: 'One command, grit doctor, runs 45 checks over your project for the mistakes that fail silently: an encrypted field with no key, a table nobody scoped, a database browser left on a default password, a wildcard in a cross-origin list. It reads files, never the network, so it runs in your build pipeline and fails it.',
                href: '/docs/security/doctor',
              },
              {
                n: '03',
                title: 'Fixes reach projects already built',
                body: 'When a dependency gets a security release, one upgrade command raises it in projects that already exist, not only in new ones. This is the part that usually does not happen: a template fix protects the next client and leaves the last eleven where they were.',
              },
            ].map((item, i) => (
              <Reveal key={item.n} delay={i * 60}>
                <div className="h-full rounded-xl border border-border p-6">
                  <span className="font-mono text-[12px] tracking-[0.08em] text-accent">
                    {item.n}
                  </span>
                  <h4 className="mt-3 text-h4 text-fg">{item.title}</h4>
                  <p className="mt-2.5 text-body-sm text-fg-muted">{item.body}</p>
                  {item.href && (
                    <Link href={item.href} className="g-link mt-3 inline-block text-body-sm">
                      What it checks
                    </Link>
                  )}
                </div>
              </Reveal>
            ))}
          </div>

          <div className="mt-8 rounded-2xl border border-accent-line bg-surface-1 p-6 md:p-8">
            <Eyebrow>A TRACK RECORD IS BETTER THAN A PROMISE</Eyebrow>
            <h4 className="text-h3 text-fg">
              We have published a security advisory against our own code
            </h4>
            <p className="mt-4 max-w-[72ch] text-body-sm text-fg-muted">
              In the payments plugin, the checkout endpoint read the price and the trial length
              from the request, so a signed-in customer could have asked for a two-year free trial,
              repeatedly, and anyone holding a price identifier could buy a price that was never
              offered to them. It shipped, and for three months nobody looked at it.
            </p>
            <p className="mt-3 max-w-[72ch] text-body-sm text-fg-muted">
              It is now advisory GHSA-xrx8-vg54-33f2: found by us, fixed, publicly disclosed, with
              a new automated check so the same shape cannot return, and with the tutorial page
              that had been teaching the mistake corrected too. We would rather show you that than
              a page claiming nothing has ever been wrong. Ask any vendor for their advisory
              history. The uncomfortable answer is not &ldquo;here is one&rdquo;, it is &ldquo;we
              have never had one&rdquo;.
            </p>
          </div>

          <div className="mt-10 max-w-[68ch]">
            <h3 className="text-h3 text-fg">What stays your responsibility</h3>
            <p className="mt-3 text-body text-fg-muted">
              Security is not a product you buy once. Grit removes the work of building the
              defences and does not remove the work of operating them. Who has an administrator
              account, whether leavers are removed, whether the restore has ever been rehearsed,
              and who holds the encryption key are all yours, and no framework can take them.{' '}
              <Link href="/docs/security" className="g-link">
                The security documentation
              </Link>{' '}
              is specific about where that line runs.
            </p>
          </div>
        </Section>

        {/* ═══ PROOF ═══ */}
        <Section id="proof">
          <SectionHeader
            align="left"
            eyebrow="HOW IT IS PROVEN"
            title="The numbers behind the claims"
            lead={`Measured on version ${GRIT_VERSION}, on ${MEASURED_ON}. Every figure here came from a command, not an estimate.`}
          />

          <div className="mt-10 grid gap-4 md:grid-cols-3">
            {MEASURED.map((item, i) => (
              <Reveal key={item.figure} delay={i * 60}>
                <div className="relative h-full overflow-hidden rounded-xl border border-border p-6">
                  <span
                    aria-hidden="true"
                    className="absolute left-0 top-0 h-full w-[3px]"
                    style={{ background: `var(${item.token})` }}
                  />
                  <div
                    className="text-[44px] font-medium leading-none tracking-[-0.04em] tabular-nums"
                    style={{ color: `var(${item.token})` }}
                  >
                    {item.figure}
                  </div>
                  <p className="mt-4 text-body-sm text-fg-muted">{item.body}</p>
                </div>
              </Reveal>
            ))}
          </div>

          <div className="mt-8">
            <WideTable>
              <thead>
                <tr>
                  <th className={`${TH} w-[36%]`}>Claim</th>
                  <th className={TH}>What backs it</th>
                </tr>
              </thead>
              <tbody>
                {CLAIMS.map((row) => (
                  <tr key={row.claim}>
                    <td className={TD}>
                      <strong className="font-medium text-fg">{row.claim}</strong>
                    </td>
                    <td className={`${TD} text-fg-muted`}>{row.backing}</td>
                  </tr>
                ))}
              </tbody>
            </WideTable>
          </div>

          <p className="mt-6 max-w-[68ch] text-body-sm text-fg-muted">
            <Link href="/docs/stability" className="g-link">
              The stability page
            </Link>{' '}
            goes further and is the one to send to a technical reviewer: it grades every subsystem,
            and a claim only appears under what Grit guarantees if there is a test that would fail
            when it stopped being true.
          </p>
        </Section>

        {/* ═══ LIMITS ═══ */}
        <Section id="limits">
          <SectionHeader
            align="left"
            eyebrow="PLAINLY"
            title="What Grit does not do"
            lead="A pitch with no limitations in it is a pitch you should read twice."
          />
          <div className="mt-10 grid gap-4 md:grid-cols-2">
            {LIMITS.map((item, i) => (
              <Reveal key={item.title} delay={(i % 2) * 60}>
                <div className="h-full rounded-xl border border-border p-6">
                  <h4 className="text-h4 text-fg">{item.title}</h4>
                  <p className="mt-2.5 text-body-sm text-fg-muted">{item.body}</p>
                </div>
              </Reveal>
            ))}
          </div>
        </Section>

        {/* ═══ PILOT ═══ */}
        <Section id="pilot" grid wash="left">
          <SectionHeader
            align="left"
            eyebrow="THE ASK"
            title="What we are proposing"
            lead="Not a contract for a system. A two-week test of whether this is true."
          />

          <p className="mt-10 max-w-[56ch] text-lead text-fg">
            Pick the single process that causes the most arguments. Not the biggest one. The one
            that generates the most email.
          </p>

          {/* Side by side from md, so the two weeks read as a sequence. */}
          <div className="mt-8 grid items-start gap-5 md:grid-cols-2">
            <div className="g-card h-full">
              <span className="font-mono text-[12px] tracking-[0.08em] text-accent">WEEK ONE</span>
              <h3 className="text-h3 text-fg">
                That process, running, with your real data in it
              </h3>
              <ul className="mt-2 flex flex-col gap-2.5">
                {[
                  'The tables it needs, described and generated, with the administrative screens over them.',
                  'Your current spreadsheet or your current tables imported, with the rows that failed listed by name and reason.',
                  'Sign-in, roles, and the change log recording every write from the first minute.',
                  'Deployed somewhere your team can open on a real URL, not a demonstration on a laptop.',
                ].map((item) => (
                  <li key={item} className="flex gap-3 text-body-sm text-fg-muted">
                    <span
                      aria-hidden="true"
                      className="mt-[9px] h-[7px] w-[7px] shrink-0 bg-accent"
                    />
                    {item}
                  </li>
                ))}
              </ul>
            </div>

            <div className="g-card h-full">
              <span className="font-mono text-[12px] tracking-[0.08em] text-accent">WEEK TWO</span>
              <h3 className="text-h3 text-fg">Your own people using it, and an honest report</h3>
              <ul className="mt-2 flex flex-col gap-2.5">
                {[
                  'Three or four of your staff do their actual work in it for a week, in parallel with the old way.',
                  'The project audit is run in front of you and every finding is read out, including the ones we do not like.',
                  'You get a written assessment of what a full build would cost, what it would not solve, and what we got wrong in the pilot.',
                ].map((item) => (
                  <li key={item} className="flex gap-3 text-body-sm text-fg-muted">
                    <span
                      aria-hidden="true"
                      className="mt-[9px] h-[7px] w-[7px] shrink-0 bg-accent"
                    />
                    {item}
                  </li>
                ))}
              </ul>
            </div>
          </div>

          <div className="mt-6 rounded-xl border border-accent-line bg-accent-soft p-6">
            <h4 className="text-h4 text-fg">What makes this a fair test</h4>
            <p className="mt-2.5 max-w-[72ch] text-body-sm text-fg-muted">
              At the end of two weeks you own the code, whatever you decide. If the answer is no,
              you have a working module, a written assessment and a schema description that any
              other supplier can pick up. The cost of being wrong about us is two weeks, and it is
              not a sunk cost.
            </p>
          </div>

          <div className="mt-8 flex flex-col gap-3 sm:flex-row">
            <Button href="/hire" variant="primary" size="lg">
              Name the process
              <ButtonArrow />
            </Button>
            <Button href="/docs/getting-started/quick-start" variant="secondary" size="lg">
              Or try it yourself first
            </Button>
          </div>

          <p className="mt-10 max-w-[72ch] text-body-sm text-fg-subtle">
            Figures on this page were measured on Grit {GRIT_VERSION} on {MEASURED_ON}. Performance
            figures are the median of three runs against Laravel 13 on PHP 8.4, with the
            measurement method and the corrections to an earlier run published alongside them on{' '}
            <Link href="/docs/benchmarks" className="g-link">
              the benchmarks page
            </Link>
            .
          </p>
        </Section>
      </main>
    </div>
  )
}
