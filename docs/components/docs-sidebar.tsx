'use client'

import { SocialLinks } from '@/components/social-links'
import React, { useRef, useEffect, useState } from "react"
import Link from 'next/link'
import { usePathname } from 'next/navigation'
import { cn } from '@/lib/utils'
import {
  DiscordIcon,
  DISCORD_INVITE_URL,
  WhatsAppIcon,
  WHATSAPP_COMMUNITY_URL,
} from '@/components/community-cta'
import {
  ChevronRight,
  Home,
  Megaphone,
  Rocket,
  Box,
  Server,
  Database,
  Shield,
  Palette,
  BookOpen,
  Layers,
  Package,
  Settings,
  Lightbulb,
  Wand2,
  FileText,
  GraduationCap,
  Download,
  Monitor,
  Smartphone,
  Menu,
  TerminalSquare,
  Network,
  Heart,
  ArrowRight,
  Search,
} from 'lucide-react'
// Banners removed for cleaner Tailwind-style sidebar
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from '@/components/ui/sheet'
import { Button } from '@/components/ui/button'

interface NavItem {
  title: string
  href?: string
  icon?: React.ReactNode
  items?: NavItem[]
}

const navItems: NavItem[] = [
  // Top-level entry points (Expo-style), rendered as prominent iconed links.
  { title: 'Home', href: '/docs', icon: <Home className="h-3.5 w-3.5" /> },
  // The ordered route through docs that already existed. A reference organised
  // by subsystem answers "where is X" for someone who knows X exists, and
  // nothing at all for someone who does not know what to ask.
  { title: 'Start here', href: '/docs/start', icon: <Rocket className="h-3.5 w-3.5" /> },
  { title: 'Pitch', href: '/pitch', icon: <Megaphone className="h-3.5 w-3.5" /> },
  { title: 'Tutorials', href: '/docs/tutorials', icon: <GraduationCap className="h-3.5 w-3.5" /> },
  // Courses left the top nav to make room for Grit UI; it needs a home here
  // or the whole course track becomes reachable only from the footer.
  { title: 'Courses', href: '/courses', icon: <GraduationCap className="h-3.5 w-3.5" /> },
  { title: 'Batteries Included', href: '/docs/batteries', icon: <Database className="h-3.5 w-3.5" /> },
  { title: 'Command Explorer', href: '/docs/cli', icon: <TerminalSquare className="h-3.5 w-3.5" /> },
  // How each subsystem is built, one system design page each. A reference
  // organised by subsystem answers "where is X"; these answer "how does X
  // work and why is it shaped that way".
  { title: 'Systems (Design)', href: '/docs/systems', icon: <Network className="h-3.5 w-3.5" /> },
  {
    title: 'Getting Started',
    icon: <Rocket className="h-3.5 w-3.5" />,
    items: [
      { title: 'Create a project', href: '/docs/getting-started/create-a-project' },
      { title: 'grit setup (installer)', href: '/docs/getting-started/setup' },
      { title: 'Coming from Laravel/Django/Next', href: '/docs/getting-started/coming-from' },
      { title: 'Using with an existing project', href: '/docs/getting-started/existing-projects' },
      { title: 'Performance & Benchmarks', href: '/docs/getting-started/performance' },
      { title: 'Prerequisites', href: '/docs/getting-started/prerequisites' },
    ],
  },
  {
    title: 'Core Concepts',
    icon: <Box className="h-3.5 w-3.5" />,
    items: [
      { title: 'Architecture Overview', href: '/docs/concepts/architecture' },
      { title: 'Architecture Style', href: '/docs/concepts/architecture-style' },
      { title: 'Architecture Modes', href: '/docs/concepts/architecture-modes' },
      { title: 'Triple (Web+Admin+API)', href: '/docs/concepts/architecture-modes/triple' },
      { title: 'Double (Web+API)', href: '/docs/concepts/architecture-modes/double' },
      { title: 'Single (One Binary)', href: '/docs/concepts/architecture-modes/single' },
      { title: 'API Only', href: '/docs/concepts/architecture-modes/api-only' },
      { title: 'Mobile (API+Expo)', href: '/docs/concepts/architecture-modes/mobile' },
      { title: 'Multi-Client (+ Desktop)', href: '/docs/concepts/architecture-modes/multi-client' },
      { title: 'CLI Commands', href: '/docs/concepts/cli' },
      { title: 'Offline Sync', href: '/docs/concepts/offline-sync' },
      { title: 'Code Generation', href: '/docs/concepts/code-generation' },
      { title: 'Generated File Map', href: '/docs/concepts/generated-files' },
      { title: 'What you can delete', href: '/docs/concepts/what-you-can-delete' },
      { title: 'Type System', href: '/docs/concepts/type-system' },
      { title: 'Field Types Reference', href: '/docs/concepts/field-types' },
      { title: 'Image & file fields', href: '/docs/concepts/file-fields' },
      { title: 'Money', href: '/docs/concepts/money' },
      { title: 'Relationships & Hierarchies', href: '/docs/admin/relationships#hierarchies' },
      { title: 'Environment variables', href: '/docs/reference/environment' },
      { title: 'Glossary', href: '/docs/glossary' },
      { title: 'Naming Conventions', href: '/docs/concepts/naming-conventions' },
      { title: 'Style Variants', href: '/docs/concepts/styles' },
      { title: 'Performance', href: '/docs/concepts/performance' },
    ],
  },
  {
    title: 'Tech Kits',
    icon: <Box className="h-3.5 w-3.5" />,
    items: [
      { title: 'All Tech Kits', href: '/docs/tech-kits' },
      { title: 'Build with AI', href: '/docs/ai-integration' },
      { title: 'Single (Next.js)', href: '/docs/tech-kits/single' },
      { title: 'Single + Vite', href: '/docs/tech-kits/single-vite' },
      { title: 'Double, Web + API', href: '/docs/tech-kits/double' },
      { title: 'Triple, Web + Admin + API', href: '/docs/tech-kits/triple' },
      { title: 'API only', href: '/docs/tech-kits/api' },
      { title: 'Mobile (Expo)', href: '/docs/tech-kits/mobile' },
      { title: 'Desktop (Wails)', href: '/docs/tech-kits/desktop' },
    ],
  },
  {
    title: 'Backend (Go API)',
    icon: <Server className="h-3.5 w-3.5" />,
    items: [
      { title: 'Models & Database', href: '/docs/backend/models' },
      { title: 'Handlers', href: '/docs/backend/handlers' },
      { title: 'Services', href: '/docs/backend/services' },
      { title: 'The Public Surface', href: '/docs/backend/public-api' },
      { title: 'Middleware', href: '/docs/backend/middleware' },
      { title: 'Authentication', href: '/docs/backend/authentication' },
      { title: 'Social Login (OAuth2)', href: '/docs/backend/oauth' },
      { title: 'Passkeys', href: '/docs/backend/passkeys' },
      { title: 'Account Security', href: '/docs/backend/account-security' },
      { title: 'API Response Format', href: '/docs/backend/response-format' },
      { title: 'Error Codes', href: '/docs/backend/errors' },
      { title: 'The Request Lifecycle', href: '/docs/backend/request-lifecycle' },
      { title: 'Migrations', href: '/docs/backend/migrations' },
      { title: 'Invoices & Line Items', href: '/docs/backend/invoices' },
      { title: 'Word documents', href: '/docs/backend/documents' },
      { title: 'Append-only Records', href: '/docs/backend/append-only' },
      { title: 'Data Retention', href: '/docs/backend/retention' },
      { title: 'Transactional Outbox', href: '/docs/backend/outbox' },
      { title: 'Sagas', href: '/docs/backend/sagas' },
      { title: 'Product Variants', href: '/docs/backend/variants' },
      { title: 'Seeders', href: '/docs/backend/seeders' },
      { title: 'RBAC & Roles', href: '/docs/backend/rbac' },
      { title: 'Workflows (State Machines)', href: '/docs/backend/workflows' },
      { title: 'Filter Expressions', href: '/docs/backend/filtering' },
      { title: 'API Documentation', href: '/docs/backend/api-docs' },
      { title: 'Pulse (Observability)', href: '/docs/backend/pulse' },
      { title: 'Database Callbacks', href: '/docs/backend/db-callbacks' },
      { title: 'Health Checks', href: '/docs/backend/health' },
      { title: 'Feature Flags', href: '/docs/backend/feature-flags' },
      { title: 'Webhooks', href: '/docs/backend/webhooks' },
      { title: 'Realtime (WebSockets)', href: '/docs/backend/realtime' },
    ],
  },
  {
    title: 'Admin Panel',
    icon: <Shield className="h-3.5 w-3.5" />,
    items: [
      { title: 'Admin Overview', href: '/docs/admin/overview' },
      { title: 'Resource Definitions', href: '/docs/admin/resources' },
      { title: 'DataTable', href: '/docs/admin/datatable' },
      { title: 'Custom Pages & Tables', href: '/docs/admin/custom-pages' },
      { title: 'Form Builder', href: '/docs/admin/forms' },
      { title: 'Multi-Step Forms', href: '/docs/admin/multi-step-forms' },
      { title: 'Standalone Usage', href: '/docs/admin/standalone-usage' },
      { title: 'Relationships & Trees', href: '/docs/admin/relationships' },
      { title: 'Dashboard & Widgets', href: '/docs/admin/widgets' },
      { title: 'Roles & Permissions UI', href: '/docs/admin/roles' },
      { title: 'Trash & Deleted Accounts', href: '/docs/admin/trash' },
    ],
  },
  {
    title: 'Web App',
    icon: <Layers className="h-3.5 w-3.5" />,
    items: [
      { title: 'Web App (Next.js)', href: '/docs/frontend/web-app' },
      { title: 'Fetching Data (Products)', href: '/docs/frontend/fetching-data' },
      { title: 'Auth & Protected Pages', href: '/docs/frontend/auth' },
      { title: 'TanStack Router (Vite)', href: '/docs/frontend/tanstack-router' },
      { title: 'React Query Hooks', href: '/docs/frontend/hooks' },
      { title: 'Customer Portal', href: '/docs/frontend/portal' },
      { title: 'Internationalisation', href: '/docs/frontend/i18n' },
      { title: 'UI Components', href: '/docs/frontend/ui-components' },
      { title: 'Shared Package', href: '/docs/frontend/shared-package' },
      { title: 'Citations', href: '/docs/frontend/citations' },
    ],
  },
  {
    title: 'Mobile (Expo)',
    icon: <Smartphone className="h-3.5 w-3.5" />,
    items: [
      { title: 'Overview (API + Expo)', href: '/docs/concepts/architecture-modes/mobile' },
      { title: 'Getting Started', href: '/docs/mobile/getting-started' },
      { title: 'Your First Mobile App', href: '/docs/mobile/first-app' },
      { title: 'Resource Generation', href: '/docs/mobile/resource-generation' },
      { title: 'Building & Publishing', href: '/docs/mobile/building' },
      { title: 'Offline & Sync', href: '/docs/mobile/offline' },
      { title: 'Mobile Tech Kit', href: '/docs/tech-kits/mobile' },
    ],
  },
  {
    title: 'Desktop (Wails)',
    icon: <Monitor className="h-3.5 w-3.5" />,
    items: [
      { title: 'Overview', href: '/docs/desktop' },
      { title: 'Getting Started', href: '/docs/desktop/getting-started' },
      { title: 'Your First Desktop App', href: '/docs/desktop/first-app' },
      { title: 'Build a POS App', href: '/docs/desktop/pos-app' },
      { title: 'Resource Generation', href: '/docs/desktop/resource-generation' },
      { title: 'Offline-First Apps', href: '/docs/desktop/offline' },
      { title: 'Building & Distribution', href: '/docs/desktop/building' },
      { title: 'Auto-Update + Installers', href: '/docs/desktop/auto-update' },
      { title: '20 Project Ideas', href: '/docs/desktop/project-ideas' },
      { title: 'LLM Reference', href: '/docs/desktop/llm-reference' },
    ],
  },
  {
    title: 'Batteries',
    icon: <Database className="h-3.5 w-3.5" />,
    items: [
      { title: 'File Storage', href: '/docs/batteries/storage' },
      { title: 'Image Optimisation', href: '/docs/batteries/media' },
      { title: 'Email System', href: '/docs/batteries/email' },
      { title: 'Background Jobs', href: '/docs/batteries/jobs' },
      { title: 'Cron Scheduler', href: '/docs/batteries/cron' },
      { title: 'Redis Caching', href: '/docs/batteries/caching' },
      { title: 'AI Integration', href: '/docs/batteries/ai' },
      { title: 'Security (Sentinel)', href: '/docs/batteries/security' },
      { title: 'Data & Backup', href: '/docs/batteries/backups' },
      { title: 'Turning modules off', href: '/docs/batteries/modules' },
    ],
  },
  {
    title: 'Plugins',
    icon: <Package className="h-3.5 w-3.5" />,
    items: [
      { title: 'Four ways to extend', href: '/docs/extending' },
      { title: 'Blueprints', href: '/docs/blueprints' },
      { title: 'What are plugins', href: '/docs/plugins/overview' },
      { title: 'Marketplace', href: '/plugins' },
      { title: 'Kanban boards', href: '/docs/plugins/kanban' },
      { title: 'Multi-tenancy', href: '/docs/plugins/multitenant' },
      { title: 'Impersonate', href: '/docs/plugins/impersonate' },
      { title: 'Command palette', href: '/docs/plugins/command-palette' },
      { title: 'Saved views', href: '/docs/plugins/saved-views' },
      { title: 'Device pairing', href: '/docs/plugins/device-pairing' },
      { title: 'Push notifications', href: '/docs/plugins/push' },
      { title: 'Video', href: '/docs/plugins/video' },
      { title: 'Stripe payments', href: '/docs/plugins/stripe' },
      { title: 'Writing a plugin', href: '/docs/plugins/authoring' },
    ],
  },
  {
    title: 'Security & Testing',
    icon: <Shield className="h-3.5 w-3.5" />,
    items: [
      { title: 'Scaling', href: '/docs/scaling' },
      { title: 'Stability & hardening', href: '/docs/stability' },
      { title: 'Upgrading a project', href: '/docs/upgrades' },
      { title: 'Security Guide (OWASP)', href: '/docs/security' },
      { title: 'Roles & Permissions', href: '/docs/security/authorization' },
      { title: 'Row Rules', href: '/docs/security/row-rules' },
      { title: 'Rate Limits', href: '/docs/security/rate-limits' },
      { title: 'Policies (per-record rules)', href: '/docs/security/policies' },
      { title: 'Enterprise SSO', href: '/docs/security/sso' },
      { title: 'Privacy & Compliance (GDPR)', href: '/docs/security/compliance' },
      { title: 'The audit log', href: '/docs/security/audit-log' },
      { title: 'Upload scanning', href: '/docs/security/uploads' },
      { title: "Defender's Handbook ↔ Grit", href: '/docs/security/defenders-handbook' },
      { title: 'Project audit (grit doctor)', href: '/docs/security/doctor' },
      { title: 'Scanning (Scout)', href: '/docs/security/scout' },
      { title: 'Performance & Pentest Testing', href: '/docs/testing' },
      { title: 'Benchmarks overview', href: '/docs/benchmarks' },
      { title: '↳ vs Laravel', href: '/docs/benchmarks/laravel' },
      { title: '↳ vs Node / Express', href: '/docs/benchmarks/express' },
      { title: '↳ vs Next.js', href: '/docs/benchmarks/nextjs' },
      { title: '↳ vs Bun', href: '/docs/benchmarks/bun' },
      { title: '↳ vs Django', href: '/docs/benchmarks/django' },
      { title: '↳ the Grit side', href: '/docs/benchmarks/grit' },
    ],
  },
  {
    title: 'Infrastructure',
    icon: <Settings className="h-3.5 w-3.5" />,
    items: [
      { title: 'Docker Setup', href: '/docs/infrastructure/docker' },
      { title: 'Docker Cheat Sheet', href: '/docs/infrastructure/docker-cheatsheet' },
      { title: 'Database & Migrations', href: '/docs/infrastructure/database' },
      { title: 'Database Browser (GORM Studio)', href: '/docs/infrastructure/studio' },
    ],
  },
  // Deployment is its own top-level section rather than a page under
  // Infrastructure. Nobody looking for "how do I get this on Fly.io" thinks to
  // open something called Infrastructure, and four independent reviews of the
  // site failed to find the deployment docs that already existed.
  // Everything about shipping lives here, including the VPS walkthrough and
  // the deploy command, which used to sit under Infrastructure and split the
  // topic across two places. Infrastructure is now Docker and the database:
  // what runs alongside the app, not how it gets there.
  // Trust questions — versioning, maintainer risk — deliberately in the nav
  // rather than buried. A team evaluating Grit will ask them regardless; the
  // only choice is whether they get our answer or a stranger's.
  {
    title: 'Project',
    icon: <Shield className="h-3.5 w-3.5" />,
    items: [
      { title: 'Versioning & breaking changes', href: '/docs/versioning' },
      { title: 'Governance & risk', href: '/docs/governance' },
      { title: 'Changelog', href: '/docs/changelog' },
    ],
  },
  {
    title: 'Deployment',
    icon: <Rocket className="h-3.5 w-3.5" />,
    items: [
      { title: 'Choosing a host', href: '/docs/deployment' },
      { title: 'Deploy from GitHub', href: '/docs/deployment/from-github' },
      { title: 'Deploy to Railway', href: '/docs/deployment/railway' },
      { title: 'Docker address pools', href: '/docs/deployment/docker-networks' },
      { title: 'Environment variables', href: '/docs/deployment/environment' },
      { title: 'Test the build locally', href: '/docs/deployment/build-locally' },
      { title: 'Go-live checklist', href: '/docs/deployment/checklist' },
      { title: 'More than one instance', href: '/docs/deployment/multiple-instances' },
      { title: 'Kubernetes', href: '/docs/deployment/kubernetes' },
      { title: 'Deploy command', href: '/docs/deployment/deploy-command' },
      { title: 'VPS walkthrough', href: '/docs/deployment/vps' },
      { title: 'Orbita', href: '/docs/deployment/orbita' },
      { title: 'Railway', href: '/docs/deployment/railway' },
      { title: 'Render', href: '/docs/deployment/render' },
      { title: 'Fly.io', href: '/docs/deployment/fly-io' },
      { title: 'Dokploy', href: '/docs/deployment/dokploy' },
      { title: 'Coolify', href: '/docs/deployment/coolify' },
      { title: 'AWS EC2', href: '/docs/deployment/aws-ec2' },
      { title: 'AWS Lightsail', href: '/docs/deployment/aws-lightsail' },
    ],
  },
  {
    title: 'Guides & Tutorials',
    icon: <BookOpen className="h-3.5 w-3.5" />,
    items: [
      { title: 'Your First App', href: '/docs/tutorials/contact-app' },
      { title: 'Contacts: web app', href: '/docs/tutorials/contacts/web' },
      { title: 'Contacts: desktop app', href: '/docs/tutorials/contacts/desktop' },
      { title: 'Contacts: mobile app', href: '/docs/tutorials/contacts/mobile' },
      { title: 'Contacts: API only', href: '/docs/tutorials/contacts/api' },
      { title: 'Contacts: one binary', href: '/docs/tutorials/contacts/single' },
      { title: 'Contacts: everything', href: '/docs/tutorials/contacts/full' },
      { title: 'Learn Grit Step by Step', href: '/docs/tutorials/learn' },
      { title: 'Build a Blog', href: '/docs/tutorials/blog' },
      { title: 'Build a SaaS', href: '/docs/tutorials/saas' },
      { title: 'Custom API Endpoints', href: '/docs/tutorials/custom-endpoints' },
      { title: 'Build an E-Commerce', href: '/docs/tutorials/ecommerce' },
      { title: 'Build a Product Catalog', href: '/docs/tutorials/product-catalog' },
      { title: 'Live Demo App', href: '/docs/demo' },
    ],
  },
  {
    title: 'Deep Dives',
    icon: <Lightbulb className="h-3.5 w-3.5" />,
    items: [
      { title: 'Overview', href: '/docs/learnings' },
      { title: 'Stateless Service + k6 Load Test', href: '/docs/learnings/stateless-service-load-test' },
    ],
  },
  {
    title: 'Go Packages',
    icon: <Layers className="h-3.5 w-3.5" />,
    items: [
      { title: 'Optional Go modules', href: '/docs/plugins/go-modules' },
    ],
  },
  {
    title: 'Design System',
    icon: <Palette className="h-3.5 w-3.5" />,
    items: [
      { title: 'Styles & Themes', href: '/docs/design/styles-and-themes' },
      { title: 'Theme & Colors', href: '/docs/design/theme' },
    ],
  },
  {
    title: 'AI & Agents',
    icon: <Wand2 className="h-3.5 w-3.5" />,
    items: [
      { title: 'Using Grit with Claude', href: '/docs/ai-workflows/claude' },
      { title: 'Using Grit with Antigravity', href: '/docs/ai-workflows/antigravity' },
      { title: 'Your app as an MCP server', href: '/docs/ai-workflows/app-mcp' },
      { title: 'MCP Server', href: '/docs/ai-workflows/mcp' },
      { title: 'llms.txt', href: '/docs/ai-workflows/llms-txt' },
      { title: 'The expert skills', href: '/docs/expert-skills' },
      { title: 'LLM Skill Guide', href: '/docs/ai-skill' },
      { title: 'Complete LLM Reference', href: '/docs/ai-skill/llm-guide' },
    ],
  },
  {
    title: 'Contributing',
    icon: <Heart className="h-3.5 w-3.5" />,
    items: [
      { title: 'Your first contribution', href: '/docs/contributing/first-contribution' },
    ],
  },
  {
    title: 'Changelog',
    icon: <FileText className="h-3.5 w-3.5" />,
    items: [
      { title: 'Release History', href: '/docs/changelog' },
    ],
  },
]

function NavSection({ item }: { item: NavItem }) {
  const pathname = usePathname()

  if (!item.items) {
    return (
      <Link
        href={item.href || '#'}
        data-active={pathname === item.href ? 'true' : undefined}
        className={cn(
          'flex items-center gap-2.5 px-3 py-2 text-sm font-medium rounded-md transition-colors',
          pathname === item.href
            ? 'text-accent bg-accent/[0.07]'
            : 'text-foreground/80 hover:text-foreground hover:bg-surface-2'
        )}
      >
        <span className="text-muted-foreground/70">{item.icon}</span>
        {item.title}
      </Link>
    )
  }

  return (
    <div>
      <h5 className="px-3 mb-2 text-[11px] font-semibold tracking-wider text-foreground/50 uppercase">
        {item.title}
      </h5>
      <div className="space-y-0.5">
        {item.items.map((subItem) => (
          <Link
            key={subItem.href}
            href={subItem.href || '#'}
            data-active={pathname === subItem.href ? 'true' : undefined}
            className={cn(
              'block px-3 py-1.5 text-sm transition-colors border-l-2',
              pathname === subItem.href
                ? 'text-accent font-medium border-accent bg-accent/[0.06] rounded-r-md'
                : 'text-muted-foreground hover:text-foreground border-transparent hover:border-muted-foreground/30 hover:bg-surface-2 rounded-r-md'
            )}
          >
            {subItem.title}
          </Link>
        ))}
      </div>
    </div>
  )
}

/**
 * @param variant `fixed` pins the column to the left of the viewport, which
 *   is what the 232 pages that render their own layout expect. `inline`
 *   makes it the first column of DocsShell, so the whole three-column row
 *   centres inside 1440px instead of the navigation sitting a metre from
 *   the text it belongs to on a wide screen.
 */
export function DocsSidebar({
  variant = 'fixed',
}: {
  variant?: 'fixed' | 'inline'
} = {}) {
  const sidebarRef = useRef<HTMLElement>(null)
  const pathname = usePathname()
  const [filter, setFilter] = useState('')

  useEffect(() => {
    const el = sidebarRef.current?.querySelector('[data-active="true"]')
    if (el) {
      el.scrollIntoView({ block: 'nearest', behavior: 'instant' })
    }
  }, [pathname])

  // Filtering is flat on purpose: a query matches a page title or its group
  // title, and a group whose own name matches keeps all of its pages. That
  // is the behaviour somebody typing "auth" expects, rather than a tree that
  // hides the heading they were navigating by.
  const query = filter.trim().toLowerCase()
  const visible = query
    ? navItems
        .map((item) => {
          if (item.title.toLowerCase().includes(query)) return item
          const items = item.items?.filter((sub) =>
            sub.title.toLowerCase().includes(query),
          )
          if (items?.length) return { ...item, items }
          return null
        })
        .filter((item): item is NavItem => item !== null)
    : navItems

  const inline = variant === 'inline'

  return (
    <>
      {/* Shared docs backdrop — a subtle grid that fades downward. Rendered
          here because <DocsSidebar /> is present on every /docs page, so this
          single layer gives the whole documentation a consistent, polished
          texture without touching individual page files. */}
      <div
        aria-hidden
        className="pointer-events-none fixed inset-0 -z-10 bg-grit-grid-sm opacity-70 mask-fade-b"
      />
      {/* Structural column rails (lg+): sidebar │ main, and main │ TOC when the
          right rail is shown. Drawn in foreground so they're visible on the dark base. */}
      {/* The rails are drawn at viewport coordinates, so they only line up
          with a column that is itself pinned to the viewport. The inline
          layout draws its own borders on the columns instead. */}
      {!inline && (
        <div aria-hidden className="pointer-events-none fixed inset-0 -z-10 hidden lg:block">
          <div className="absolute inset-y-0 left-64 w-px bg-foreground/14" />
          <div className="absolute inset-y-0 right-[15.5rem] w-px bg-foreground/10 hidden min-[1340px]:block" />
        </div>
      )}
      <aside
        ref={sidebarRef}
        aria-label="Docs navigation"
        className={cn(
          'hidden shrink-0 overflow-y-auto border-r border-border lg:block',
          inline
            ? 'sticky top-16 max-h-[calc(100vh-4rem)] w-[264px] self-stretch px-4 pb-12 pt-6'
            : 'fixed top-16 z-30 h-[calc(100vh-4rem)] w-64 bg-sidebar-background py-8',
        )}
      >
        {inline && (
          <div className="relative mb-2">
            <Search
              aria-hidden="true"
              className="pointer-events-none absolute left-2.5 top-[11px] h-3.5 w-3.5 text-fg-subtle"
            />
            <input
              type="search"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              placeholder="Filter pages"
              aria-label="Filter pages"
              className="h-9 w-full rounded-btn-sm border border-border bg-surface-1 pl-8 pr-2.5 text-[13px] text-fg placeholder:text-fg-subtle focus-visible:border-border-strong focus-visible:outline-none"
            />
          </div>
        )}
        <nav className={cn('space-y-0.5', inline ? 'px-0' : 'px-2')}>
          {visible.map((item, i) => (
            <div key={item.title}>
              {/* Horizontal divider before each grouped section (not the
                  top-level entry links, not the very first item). */}
              {item.items && i > 0 && (
                <div className="my-3.5 border-t border-border/50" />
              )}
              <NavSection item={item} />
            </div>
          ))}
        </nav>

        {/* Community + sponsor CTAs. They live here rather than in a docs
            layout because there isn't one — <DocsSidebar /> is the only
            component on every /docs page, so these blocks reach all of them.
            Community comes first: someone reading docs is more likely to be
            stuck than to be reaching for their wallet. */}
        {query && visible.length === 0 && (
          <p className="mt-5 px-2 text-[13px] text-fg-subtle">
            No pages match &ldquo;{filter}&rdquo;.
          </p>
        )}

        {!query && (
          <>
            <CommunityNudge />
            <SponsorNudge />
            {/* Every docs page, under the nudges: the five places Grit is. */}
            <SocialLinks size="compact" className="mt-4 justify-start px-2" />
          </>
        )}
      </aside>
    </>
  )
}

function CommunityNudge() {
  return (
    <div className="mt-6 px-4">
      <div className="border-t border-border/50 pt-5">
        <Link
          href={DISCORD_INVITE_URL}
          target="_blank"
          rel="noreferrer"
          className="group block rounded-xl border border-accent/25 bg-accent/[0.05] p-3.5 transition-colors hover:border-accent/45 hover:bg-accent/[0.10]"
        >
          <div className="flex items-center gap-2">
            <DiscordIcon className="h-3.5 w-3.5 shrink-0 text-accent" />
            <span className="text-[13px] font-semibold text-foreground">
              Ask the community
            </span>
          </div>
          <p className="mt-1.5 text-xs leading-relaxed text-muted-foreground">
            Stuck on something? Get help on Discord from other Grit developers.
          </p>
          <span className="mt-2 inline-flex items-center gap-1 text-xs font-medium text-accent">
            Join the server
            <ArrowRight className="h-3 w-3 transition-transform group-hover:translate-x-0.5" />
          </span>
        </Link>

        {/* The WhatsApp group predates the Discord and people are already in
            it, so it stays, one line below rather than as a second card. */}
        <Link
          href={WHATSAPP_COMMUNITY_URL}
          target="_blank"
          rel="noreferrer"
          className="group mt-2 flex items-center gap-2 px-1 text-xs text-emerald-700 transition-colors hover:text-emerald-800 dark:text-emerald-400 dark:hover:text-emerald-300"
        >
          <WhatsAppIcon className="h-3 w-3 shrink-0" />
          Or the WhatsApp group
        </Link>
      </div>
    </div>
  )
}

function SponsorNudge() {
  return (
    <div className="mt-4 px-4">
      <div className="pt-1">
        <Link
          href="/sponsor"
          className="group block rounded-xl border border-accent/25 bg-accent/[0.04] p-3.5 transition-colors hover:border-accent/40 hover:bg-accent/[0.08]"
        >
          <div className="flex items-center gap-2">
            <Heart className="h-3.5 w-3.5 shrink-0 text-accent" />
            <span className="text-[13px] font-semibold text-foreground">
              Sponsor Grit
            </span>
          </div>
          <p className="mt-1.5 text-xs leading-relaxed text-muted-foreground">
            These docs are free and MIT licensed. Sponsors keep them that way.
          </p>
          <span className="mt-2 inline-flex items-center gap-1 text-xs font-medium text-accent">
            See the tiers
            <ArrowRight className="h-3 w-3 transition-transform group-hover:translate-x-0.5" />
          </span>
        </Link>
      </div>
    </div>
  )
}

/* ── Mobile Navigation Sheet ─────────────────────────────────── */

function MobileNavSection({ item, onNavigate }: { item: NavItem; onNavigate: () => void }) {
  const [isOpen, setIsOpen] = useState(true)
  const pathname = usePathname()

  if (!item.items) {
    return (
      <Link
        href={item.href || '#'}
        onClick={onNavigate}
        className={cn(
          'flex items-center gap-2.5 rounded-md px-2.5 py-1.5 text-[13px] transition-all',
          pathname === item.href
            ? 'bg-accent/10 text-accent font-medium'
            : 'text-muted-foreground hover:bg-surface-2 hover:text-foreground'
        )}
      >
        {item.icon}
        {item.title}
      </Link>
    )
  }

  return (
    <div className="mb-1">
      <button
        onClick={() => setIsOpen(!isOpen)}
        className="flex w-full items-center justify-between rounded-md px-2.5 py-1.5 text-[13px] font-medium text-foreground/80 hover:bg-surface-2 transition-colors"
      >
        <div className="flex items-center gap-2.5">
          <span className="text-muted-foreground/60">{item.icon}</span>
          {item.title}
        </div>
        <ChevronRight
          className={cn(
            'h-3 w-3 text-muted-foreground/40 transition-transform duration-200',
            isOpen && 'rotate-90'
          )}
        />
      </button>
      {isOpen && (
        <div className="mt-0.5 space-y-0.5 ml-3 pl-3 border-l border-border/30">
          {item.items.map((subItem) => (
            <Link
              key={subItem.href}
              href={subItem.href || '#'}
              onClick={onNavigate}
              className={cn(
                'block rounded-md px-2.5 py-1.5 text-[13px] transition-all',
                pathname === subItem.href
                  ? 'text-accent font-medium bg-accent/5'
                  : 'text-muted-foreground/70 hover:text-foreground hover:bg-surface-2'
              )}
            >
              {subItem.title}
            </Link>
          ))}
        </div>
      )}
    </div>
  )
}

export function MobileNav() {
  const [open, setOpen] = useState(false)

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger asChild>
        <Button
          variant="ghost"
          size="icon"
          className="h-8 w-8 text-muted-foreground hover:text-foreground lg:hidden"
        >
          <Menu className="h-4 w-4" />
          <span className="sr-only">Toggle navigation menu</span>
        </Button>
      </SheetTrigger>
      <SheetContent side="left" className="w-72 p-0 bg-background border-border/30">
        <SheetHeader className="px-4 py-3 border-b border-border/30">
          <SheetTitle className="flex items-center gap-2 text-left">
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src="/grit_logo.png" alt="Grit" className="h-6 w-6 rounded-md" />
            <span className="text-sm font-semibold tracking-tight">Grit Docs</span>
          </SheetTitle>
        </SheetHeader>
        <div className="overflow-y-auto h-[calc(100vh-3.5rem)] py-4">
          {/* Top-level nav links (Docs, Showcase, etc.) */}
          <div className="px-4 mb-4 space-y-1">
            {[
              { label: 'Docs', href: '/docs' },
              { label: 'Courses', href: '/courses' },
              { label: 'Blog', href: '/blog' },
              { label: 'Pitch', href: '/pitch' },
              { label: 'Showcase', href: '/showcase' },
              { label: 'Contributors', href: '/contributors' },
              { label: 'GritCMS', href: 'https://gritcms.com' },
              { label: 'Hire Us', href: '/hire' },
            ].map((item) => (
              <Link
                key={item.label}
                href={item.href}
                onClick={() => setOpen(false)}
                className="block rounded-md px-2.5 py-1.5 text-sm text-muted-foreground hover:text-foreground hover:bg-surface-2 transition-colors"
              >
                {item.label}
              </Link>
            ))}
          </div>
          <div className="mx-4 mb-3 border-t border-border/30" />
          {/* Full sidebar nav */}
          <nav className="space-y-1 px-4">
            {navItems.map((item) => (
              <MobileNavSection key={item.title} item={item} onNavigate={() => setOpen(false)} />
            ))}
          </nav>
          {/* Handbook download */}
          <div className="px-4 mt-4 mb-2">
            <a
              href="https://14j7oh8kso.ufs.sh/f/HLxTbDBCDLwfeHHJl34ZKSqNhOvVj6p9rg3Icmo05TAEwQ4a"
              target="_blank"
              rel="noopener noreferrer"
            >
              <div className="flex items-center gap-2 rounded-lg border border-accent/25 bg-accent/8 px-3 py-2.5 text-xs font-medium text-accent/80 hover:bg-surface-2 hover:text-accent transition-colors cursor-pointer">
                <Download className="h-3.5 w-3.5 shrink-0" />
                <span>Download Handbook PDF</span>
              </div>
            </a>
          </div>
        </div>
      </SheetContent>
    </Sheet>
  )
}
