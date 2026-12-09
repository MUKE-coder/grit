// Current Grit CLI version. Single source of truth for every place the
// docs site displays a version string (header badge, install lesson
// example output, verify-install lesson, animated terminal). Bump this
// when the Go CLI releases; keep it in sync with cmd/grit/main.go's
// `var version` and internal/scaffold.DefaultVersion.
export const GRIT_VERSION = '3.617.1'

// The toolchain versions a reader needs installed, in one place.
//
// toolchain-version: historical: the next paragraph quotes the wrong
// numbers the site used to state, which is the point of it.
//
// The site said Go 1.21+ in the README's summary, Go 1.21+ and Node 18+ in the
// install page, and Go 1.26 in the prerequisites, which is three answers to
// the first question anybody asks. These are the real ones, taken from the
// CLI's own constants: REQUIRED_GO is internal/scaffold.GoToolchainPin, the go
// directive a generated go.mod carries, and PINNED_PNPM is the pnpmVersion
// that project's package.json names. REQUIRED_NODE is Next's own floor, from
// its engines field; the generated Dockerfiles build on Node 22.
//
// scripts/check-required-versions.py fails when these drift from the Go
// source, so the pair cannot quietly disagree. Pages outside the guides still
// carry their own copies; moving them onto these is the rest of that job.
export const REQUIRED_GO = '1.26.11'
export const REQUIRED_NODE = '20.9'
export const PINNED_PNPM = '10.33.4'

// What a reader is told to install: "Go 1.26+", "Node 20+".
//
// Derived rather than written down, because the exact versions are already
// above and two constants holding the same fact drift. The drift here would
// be silent and slow: somebody raises REQUIRED_GO on the next Go security
// release, check-toolchain-versions.py passes because it reads that one, and
// twenty-five pages keep promising the old minor.
//
// Only the major and minor belong in prose. A page that says "Go 1.26.11+"
// is telling a reader to match a patch release they do not need to match.
export const GO_MIN = REQUIRED_GO.split('.').slice(0, 2).join('.')
export const NODE_MIN = REQUIRED_NODE.split('.')[0]

/**
 * Which channel the version above belongs to.
 *
 * A release is stable unless its version carries a prerelease suffix, and the
 * suffix is the only thing that decides it: `3.398.0-rc.1` is a release
 * candidate, `3.398.0` is stable. That is not just a naming convention here.
 * The release workflow marks a tag containing -rc, -beta or -alpha as a GitHub
 * prerelease, and `grit update` asks GitHub for the latest release, which by
 * definition excludes prereleases. So a prerelease is something you install on
 * purpose and never something you are moved onto.
 *
 * Derived rather than configured, so the badge cannot disagree with the version
 * it sits next to.
 */
export type ReleaseChannel = 'stable' | 'rc' | 'beta' | 'alpha'

export function releaseChannel(version: string = GRIT_VERSION): ReleaseChannel {
  const suffix = version.split('-')[1]?.toLowerCase() ?? ''
  if (suffix.startsWith('rc')) return 'rc'
  if (suffix.startsWith('beta')) return 'beta'
  if (suffix.startsWith('alpha')) return 'alpha'
  return 'stable'
}

/** What the channel is called where a reader sees it. */
export const RELEASE_CHANNEL_LABEL: Record<ReleaseChannel, string> = {
  stable: 'stable',
  rc: 'release candidate',
  beta: 'beta',
  alpha: 'alpha',
}

export const siteConfig = {
  name: 'Grit',
  // "Go + React Full-Stack Framework" describes the ingredients, which a dozen
  // stacks share. The title is what shows in a search result and a shared link,
  // so it states the thing only this does: one command, the whole vertical slice.
  title: 'Grit: Full-stack Go apps from one command',
  version: GRIT_VERSION,
  description:
    'Describe a resource; Grit writes the Go model, API, migrations, TypeScript types, React hooks and admin screen. Auth, RBAC, jobs, storage, realtime, observability and one-command deploy included.',
  url: 'https://gritframework.dev',
  ogImage: 'https://gritframework.dev/opengraph-image.png',
  creator: 'MUKE-coder',
  author: 'Muke JohnBaptist',
  github: 'https://github.com/MUKE-coder/grit',
  youtube: 'https://www.youtube.com/@GritFramework',
  linkedin: 'https://www.linkedin.com/company/grit-framework',
  // The one place the invite is written. community-cta re-exports it as
  // DISCORD_INVITE_URL for the components, so a new invite is a one-line
  // change here rather than a search for the old code.
  discord: 'https://discord.gg/F4zr2PTNXZ',
  // Same rule as the Discord invite above: written once, here.
  whatsapp: 'https://chat.whatsapp.com/HXsOWlp5W6o9lV4YhsY376',
  website: 'https://jb.desishub.com',
  keywords: [
    'Go framework',
    'React framework',
    'full-stack framework',
    'Grit',
    'Gin',
    'GORM',
    'Next.js',
    'admin panel',
    'code generator',
    'monorepo',
    'Go + React',
    'TypeScript',
    'Tailwind CSS',
    'shadcn/ui',
    'REST API',
    'RBAC',
    'scaffolding',
    'full-stack Go',
    'Go web framework',
    'React admin dashboard',
  ],
}
