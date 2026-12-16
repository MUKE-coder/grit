package scaffold

import (
	"fmt"
	"path/filepath"
)

func writeWebTanStackFiles(root string, opts Options) error {
	webRoot := webAppRoot(root, opts)

	files := map[string]string{
		filepath.Join(webRoot, "package.json"):   webTanStackPackageJSON(opts),
		filepath.Join(webRoot, "vite.config.ts"): webTanStackViteConfig(opts),
		filepath.Join(webRoot, "index.html"):     webTanStackIndexHTML(opts),
		// .cjs (not .js) because package.json sets "type": "module" and PostCSS
		// config still uses CommonJS module.exports.
		filepath.Join(webRoot, "postcss.config.cjs"):          postCSSConfigFor(webRoot),
		filepath.Join(webRoot, "src", "vite-env.d.ts"):        viteEnvTypes(),
		filepath.Join(webRoot, "tsconfig.json"):               webTanStackTSConfig(opts),
		filepath.Join(webRoot, "src", "main.tsx"):             webTanStackMain(),
		filepath.Join(webRoot, "src", "globals.css"):          webGlobalCSS(),
		filepath.Join(webRoot, "src", "routes", "__root.tsx"): webTanStackRootRoute(opts),
		// The public site, as a pathless layout route: the URLs are still / and
		// /blog, and _site.tsx draws the navbar and footer, so a section with its
		// own chrome (the admin panel, the customer area) cannot inherit theirs.
		filepath.Join(webRoot, "src", "routes", "_site.tsx"):                  singleSiteLayoutRoute(),
		filepath.Join(webRoot, "src", "routes", "_site", "index.tsx"):         siteRouteID(webTanStackIndexRoute(opts)),
		filepath.Join(webRoot, "src", "routes", "_site", "blog", "index.tsx"): siteRouteID(webTanStackBlogListRoute()),
		filepath.Join(webRoot, "src", "routes", "_site", "blog", "$slug.tsx"): siteRouteID(webTanStackBlogDetailRoute()),
		filepath.Join(webRoot, "src", "components", "navbar.tsx"):             viteHostNavbar(opts),
		filepath.Join(webRoot, "src", "lib", "nav-menu.ts"):                   nextToTanStack(webNavMenuConfig(opts, !blogRemoved(root, opts))),
		filepath.Join(webRoot, "src", "components", "mega-menu.tsx"):          nextToTanStack(webMegaMenu()),
		filepath.Join(webRoot, "src", "components", "footer.tsx"):             nextToTanStack(webFooter(opts)),
		filepath.Join(webRoot, "src", "components", "providers.tsx"):          webTanStackProviders(),
		filepath.Join(webRoot, "src", "lib", "next-compat.tsx"):               adminNextCompatShim(),
		filepath.Join(webRoot, "src", "lib", "utils.ts"):                      webUtils(),
		filepath.Join(webRoot, "components.json"):                             viteComponentsJSON(),
		filepath.Join(webRoot, "src", "lib", "api.ts"):                        viteAPIClient(),
		filepath.Join(webRoot, "src", "hooks", "use-blogs.ts"):                nextToTanStack(webUseBlogsHook()),
		filepath.Join(webRoot, "public", ".gitkeep"):                          "",
	}

	for path, content := range withoutRemoved(files, root, opts) {
		// adminHref fills in where the panel lives, as writeWebFiles does for the
		// Next.js app. Without it the navbar of every --vite web app carried the
		// literal {{ADMIN_HREF}}: a link to a page called that.
		if err := writeFile(path, adminHref(content, opts)); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}

	return nil
}

func webTanStackPackageJSON(opts Options) string {
	return fmt.Sprintf(`{
  "name": "@%s/web",
  "version": "0.1.0",
  "private": true,
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "vite build",
    "type-check": "tsr generate && tsc -b",
    "preview": "vite preview",
    "lint": "`+biomeLintScript+`",
    "format": "`+biomeFormatScript+`"
  },
  "dependencies": {
    "@tanstack/react-query": "^5.62.0",
    "@tanstack/react-router": "^1.93.0",
    "axios": "^1.7.9",
    "clsx": "^2.1.1",
    "dompurify": "^3.4.15",
    "lucide-react": "^0.468.0",
    "react": "`+reactVersionFor(opts)+`",
    "react-dom": "`+reactVersionFor(opts)+`",
    "tailwind-merge": "^2.6.0",
    "@repo/shared": "workspace:*",
    "@repo/upload": "workspace:*"`+webAdminDependencies(opts)+viteHostDependencies(opts)+`
  },
  "devDependencies": {
    "vitest": "^4.1.12",
    "jsdom": "^25.0.0",
    "@testing-library/react": "^16.1.0",
    "@testing-library/jest-dom": "^6.4.0",
    "@testing-library/user-event": "^14.5.0",
    "@tanstack/react-router-devtools": "^1.93.0",
    "@tanstack/router-cli": "^1.167.40",
    "@tanstack/router-vite-plugin": "^1.93.0",
    "@types/react": "^19.0.0",
    "@types/node": "^22.0.0",
    "@types/react-dom": "^19.0.0",
    "@tailwindcss/postcss": "^4.1.13",
    "tw-animate-css": "^1.4.0",
    "postcss": "^8.4.49",
    "tailwindcss": "^4.1.13",
    "typescript": "~5.7.0",
    "vite": "^6.4.4",
    "@vitejs/plugin-react": "^5.2.0"
  }
}`, opts.ProjectName)
}

func webTanStackViteConfig(opts Options) string {
	return `import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'
import { TanStackRouterVite } from '@tanstack/router-vite-plugin'
import path from 'node:path'
` + viteSecurityHeaders("path.resolve(__dirname, '../..')") + `
export default defineConfig({
  plugins: [
    TanStackRouterVite(),
    react(),
  ],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),` + viteHostAliases(opts) + `
    },
  },
  // The resolved API address, so the browser bundle calls the host the CSP
  // authorises. See clientEnv above.
  define: clientEnv,
  preview: {
    headers: securityHeaders,
  },
  server: {
    headers: securityHeaders,
    port: 3000,
    proxy: {
      '/api': {
        target: apiTarget,
        changeOrigin: true,
      },
    },
  },
})
`
}

func webTanStackIndexHTML(opts Options) string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
  <head>
    <meta charset="UTF-8" />
    <link rel="icon" type="image/svg+xml" href="/vite.svg" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <!-- The convention technology scanners read. No version: knowing an app is
         a Grit app is fine, knowing its release is a list of that release's
         advisories. Delete this line to opt out. -->
    <meta name="generator" content="Grit" />
    <title>%s</title>
  </head>
  <body class="min-h-screen bg-background text-foreground antialiased">
    <div id="root"></div>
    <script type="module" src="/src/main.tsx"></script>
  </body>
</html>
`, opts.ProjectName)
}

func webTanStackTailwindConfig() string {
	return `import type { Config } from 'tailwindcss'

const config: Config = {
  darkMode: 'class',
  content: [
    './index.html',
    './src/**/*.{ts,tsx}',
  ],
  theme: {
    extend: {
      colors: {
        background: '#0a0a0f',
        foreground: '#e8e8f0',
        border: '#2a2a3a',
        accent: {
          DEFAULT: '#6c5ce7',
          hover: '#7c6cf7',
        },
        muted: {
          DEFAULT: '#1a1a24',
          foreground: '#9090a8',
        },
        card: {
          DEFAULT: '#22222e',
          foreground: '#e8e8f0',
        },
        destructive: {
          DEFAULT: '#ff6b6b',
          foreground: '#e8e8f0',
        },
        success: '#00b894',
        warning: '#fdcb6e',
        info: '#74b9ff',
      },
      fontFamily: {
        sans: ['Onest', 'system-ui', 'sans-serif'],
        mono: ['JetBrains Mono', 'monospace'],
      },
    },
  },
  plugins: [],
}

export default config
`
}

func webTanStackTSConfig(opts Options) string {
	return `{
  "compilerOptions": {
    "target": "ES2020",
    "useDefineForClassFields": true,
    "lib": ["ES2020", "DOM", "DOM.Iterable"],
    "module": "ESNext",
    "skipLibCheck": true,
    "moduleResolution": "bundler",
    "allowImportingTsExtensions": true,
    "isolatedModules": true,
    "moduleDetection": "force",
    "noEmit": true,
    "jsx": "react-jsx",
    "strict": true,
    "noUnusedLocals": true,
    "noUnusedParameters": true,
    "noFallthroughCasesInSwitch": true,
    "paths": {
      "@/*": ["./src/*"]` + hostTSConfigPaths(opts) + `
    },
    "baseUrl": "."
  },
  "include": ["src", "src/vite-env.d.ts"]
}
`
}

func webTanStackMain() string {
	return `import React from 'react'
import ReactDOM from 'react-dom/client'
import { RouterProvider, createRouter } from '@tanstack/react-router'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { routeTree } from './routeTree.gen'
import './globals.css'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 5 * 60 * 1000,
      retry: 1,
    },
  },
})

const router = createRouter({ routeTree })

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router
  }
}

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </React.StrictMode>,
)
`
}

// webTanStackRootRoute is the document's outlet and nothing else.
//
// Every section of a Vite app owns its layout: routes/_site draws the navbar and
// footer, routes/admin the panel's chrome, routes/_auth and routes/account their
// own. A root that drew the site chrome would put it above all of them, which is
// what shipped the admin panel inside the marketing navbar.
func webTanStackRootRoute(opts Options) string {
	_ = opts
	return `import { createRootRoute, Outlet } from '@tanstack/react-router'
// grit:web-org-imports

export const Route = createRootRoute({
  component: () => (
    <>
      {/* grit:web-org-switcher */}
      <Outlet />
    </>
  ),
})
`
}

func webTanStackIndexRoute(opts Options) string {
	return fmt.Sprintf(`import { createFileRoute, Link } from '@tanstack/react-router'
import { ArrowRight, ArrowUpRight, Database, LayoutDashboard, Zap } from 'lucide-react'

export const Route = createFileRoute('/')({
  component: HomePage,
})

function HomePage() {
  return (
    <div className="flex flex-col">
      {/* Hero */}
      <section className="relative overflow-x-clip">
        <div aria-hidden="true" className="grit-gridbg" />
        <div className="grit-frame px-6 pb-20 pt-16 text-center sm:pt-24">
          <a
            href="/admin"
            className="group inline-flex items-center gap-2 rounded-full border border-border bg-bg-secondary py-1.5 pl-4 pr-3 text-sm text-text-secondary transition-colors hover:border-border-strong hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background"
          >
            The admin panel ships inside this binary
            <ArrowRight
              aria-hidden="true"
              className="h-3.5 w-3.5 text-text-muted transition-transform duration-150 group-hover:translate-x-0.5"
            />
          </a>

          <h1 className="mx-auto mt-7 max-w-3xl text-[2.75rem] font-semibold leading-[1.05] tracking-[-0.035em] text-foreground sm:text-6xl lg:text-[5rem] lg:tracking-[-0.045em]">
            Build faster with{' '}
            <span className="grit-accent-text">%s</span>
          </h1>

          <p className="mx-auto mt-6 max-w-xl text-base leading-relaxed text-text-secondary sm:text-lg lg:max-w-2xl lg:text-xl">
            A full-stack application powered by Go, React and the Grit framework.
            Production-ready from day one.
          </p>

          <div className="mt-9 flex flex-col items-center justify-center gap-3 sm:flex-row">
            <Link
              to="/blog"
              className="group inline-flex h-12 w-full items-center justify-center gap-2 rounded-xl bg-foreground px-5 text-[15px] font-medium text-background transition-colors hover:bg-foreground/[0.86] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background sm:w-auto"
            >
              Read the blog
              <ArrowRight
                aria-hidden="true"
                className="h-4 w-4 transition-transform duration-150 group-hover:translate-x-0.5"
              />
            </Link>
            <a
              href="/admin"
              className="inline-flex h-12 w-full items-center justify-center rounded-xl border border-border-strong px-5 text-[15px] font-medium text-foreground transition-colors hover:bg-bg-tertiary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background sm:w-auto"
            >
              Open the admin panel
            </a>
          </div>
        </div>
      </section>

      {/* What it is built on */}
      <section className="relative border-t border-border">
        <div className="grit-frame flex flex-wrap items-center justify-center gap-x-4 gap-y-2 px-6 py-5 sm:justify-start">
          <i aria-hidden="true" className="grit-corner grit-corner-l" />
          <i aria-hidden="true" className="grit-corner grit-corner-r" />
          <span className="font-mono text-xs font-medium uppercase tracking-[0.08em] text-text-muted">
            Built on
          </span>
          {['Go', 'Gin', 'GORM', 'React', 'TanStack', 'Tailwind'].map((name, index) => (
            <span key={name} className="flex items-center gap-4">
              {index > 0 && (
                <span aria-hidden="true" className="text-border-strong">
                  /
                </span>
              )}
              <span className="font-mono text-xs text-text-secondary">{name}</span>
            </span>
          ))}
        </div>
      </section>

      {/* What is included */}
      <section className="relative border-t border-border">
        <div className="grit-frame px-6 py-20 sm:py-24">
          <i aria-hidden="true" className="grit-corner grit-corner-l" />
          <i aria-hidden="true" className="grit-corner grit-corner-r" />
          <div className="max-w-2xl">
            <p className="font-mono text-xs font-medium uppercase tracking-[0.08em] text-text-muted">
              {"{ What's included }"}
            </p>
            <h2 className="mt-3 text-3xl font-semibold leading-[1.1] tracking-[-0.03em] text-foreground sm:text-4xl lg:text-[3.25rem] lg:tracking-[-0.04em]">
              One binary,{' '}
              <span className="grit-accent-text">already wired together.</span>
            </h2>
            <p className="mt-4 text-base leading-relaxed text-text-secondary">
              The API, this app and the admin panel share one set of types and
              ship as one file, so a field you add in Go turns up in all three.
            </p>
          </div>

          <div className="mt-12 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {[
              {
                icon: Database,
                title: 'Go API',
                desc: 'Gin and GORM, with JWT auth, roles, file uploads and background jobs.',
                label: '/api/v1',
                href: '/api/v1/health',
              },
              {
                icon: Zap,
                title: 'React frontend',
                desc: 'TanStack Router, React Query and Tailwind, sharing types with the API.',
                label: '/',
                href: '/',
              },
              {
                icon: LayoutDashboard,
                title: 'Admin panel',
                desc: 'A resource-driven dashboard: tables, forms, filters and exports.',
                label: '/admin',
                href: '/admin',
              },
            ].map((item) => {
              const Icon = item.icon
              return (
                <a
                  key={item.title}
                  href={item.href}
                  className="group flex flex-col rounded-2xl border border-border bg-bg-secondary p-6 text-left transition-colors hover:border-border-strong focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background"
                >
                  <span className="inline-flex h-9 w-9 items-center justify-center rounded-lg border border-accent-line bg-accent-soft">
                    <Icon className="h-4 w-4 text-accent" aria-hidden="true" />
                  </span>
                  <h3 className="mt-5 text-base font-semibold text-foreground">{item.title}</h3>
                  <p className="mt-2 flex-1 text-sm leading-relaxed text-text-secondary">
                    {item.desc}
                  </p>
                  <span className="mt-5 inline-flex items-center gap-1.5 font-mono text-xs text-text-muted">
                    {item.label}
                    <ArrowUpRight
                      aria-hidden="true"
                      className="h-3.5 w-3.5 transition-transform duration-150 group-hover:-translate-y-0.5 group-hover:translate-x-0.5"
                    />
                  </span>
                </a>
              )
            })}
          </div>
        </div>
      </section>

      {/* The last word */}
      <section className="relative overflow-x-clip border-t border-border">
        <div aria-hidden="true" className="grit-gridbg" />
        <div className="grit-frame px-6 py-24 text-center sm:py-28">
          <i aria-hidden="true" className="grit-corner grit-corner-l" />
          <i aria-hidden="true" className="grit-corner grit-corner-r" />
          <h2 className="mx-auto max-w-2xl text-3xl font-semibold leading-[1.08] tracking-[-0.03em] text-foreground sm:text-5xl sm:tracking-[-0.04em]">
            Everything is{' '}
            <span className="grit-accent-text">already running.</span>
          </h2>
          <p className="mx-auto mt-5 max-w-md text-base text-text-secondary">
            Generate a resource and it appears in the API, the admin panel and
            the shared types at once.
          </p>
          <div className="mt-9 flex flex-col items-center justify-center gap-3 sm:flex-row">
            <a
              href="/admin"
              className="group inline-flex h-12 w-full items-center justify-center gap-2 rounded-xl bg-foreground px-5 text-[15px] font-medium text-background transition-colors hover:bg-foreground/[0.86] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background sm:w-auto"
            >
              Open the admin panel
              <ArrowRight
                aria-hidden="true"
                className="h-4 w-4 transition-transform duration-150 group-hover:translate-x-0.5"
              />
            </a>
            <a
              href="/docs"
              className="inline-flex h-12 w-full items-center justify-center rounded-xl border border-border-strong px-5 text-[15px] font-medium text-foreground transition-colors hover:bg-bg-tertiary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background sm:w-auto"
            >
              Read the API docs
            </a>
          </div>
        </div>
      </section>
    </div>
  )
}
`, opts.ProjectName)
}

func webTanStackBlogListRoute() string {
	return `import { createFileRoute, Link } from '@tanstack/react-router'
import { useBlogs } from '@/hooks/use-blogs'

export const Route = createFileRoute('/blog/')({
  component: BlogListPage,
})

function BlogListPage() {
  const { data: blogs, isLoading } = useBlogs()

  return (
    <div className="max-w-4xl mx-auto py-16 px-6">
      <h1 className="text-4xl font-bold mb-2">Blog</h1>
      <p className="text-text-muted mb-10">Latest articles and updates.</p>

      {isLoading ? (
        <div className="space-y-4">
          {[1, 2, 3].map((i) => (
            <div key={i} className="h-32 rounded-xl bg-bg-elevated/50 animate-pulse" />
          ))}
        </div>
      ) : !blogs?.length ? (
        <p className="text-text-muted">No posts yet. Check back soon!</p>
      ) : (
        <div className="space-y-6">
          {blogs.map((blog) => (
            <Link
              key={blog.id}
              to="/blog/$slug"
              params={{ slug: blog.slug }}
              className="block rounded-xl border border-border/40 bg-bg-elevated/50 p-6 hover:border-accent/30 transition-colors"
            >
              <h2 className="text-xl font-semibold mb-2">{blog.title}</h2>
              <p className="text-sm text-text-muted line-clamp-2">{blog.excerpt || blog.content?.substring(0, 150)}</p>
              <span className="text-xs text-text-muted/50 mt-3 block">
                {new Date(blog.created_at).toLocaleDateString()}
              </span>
            </Link>
          ))}
        </div>
      )}
    </div>
  )
}
`
}

func webTanStackBlogDetailRoute() string {
	return `import { createFileRoute, Link } from '@tanstack/react-router'
import { useQuery } from '@tanstack/react-query'
import { api } from '@/lib/api'
import { ArrowLeft } from 'lucide-react'
import DOMPurify from 'dompurify'

export const Route = createFileRoute('/blog/$slug')({
  component: BlogDetailPage,
})

function BlogDetailPage() {
  const { slug } = Route.useParams()
  const { data: blog, isLoading, error } = useQuery({
    queryKey: ['blog', slug],
    queryFn: async () => {
      const res = await api.get("/api/blogs/" + slug)
      return res.data.data
    },
  })

  if (isLoading) {
    return (
      <div className="max-w-3xl mx-auto py-16 px-6">
        <div className="h-8 w-48 bg-bg-elevated/50 animate-pulse rounded mb-4" />
        <div className="h-4 w-full bg-bg-elevated/50 animate-pulse rounded mb-2" />
        <div className="h-4 w-3/4 bg-bg-elevated/50 animate-pulse rounded" />
      </div>
    )
  }

  if (error || !blog) {
    return (
      <div className="max-w-3xl mx-auto py-16 px-6 text-center">
        <h1 className="text-2xl font-bold mb-4">Post not found</h1>
        <Link to="/blog" className="text-accent-text hover:underline">Back to blog</Link>
      </div>
    )
  }

  return (
    <div className="max-w-3xl mx-auto py-16 px-6">
      <Link to="/blog" className="inline-flex items-center gap-1.5 text-sm text-text-muted hover:text-foreground mb-8">
        <ArrowLeft className="h-4 w-4" /> Back to blog
      </Link>
      <h1 className="text-4xl font-bold mb-4">{blog.title}</h1>
      <span className="text-sm text-text-muted/50 block mb-8">
        {new Date(blog.created_at).toLocaleDateString()}
      </span>
      {/* biome-ignore lint/security/noDangerouslySetInnerHtml: sanitised by DOMPurify on this line. */}
      <div className="prose prose-invert max-w-none" dangerouslySetInnerHTML={{ __html: DOMPurify.sanitize(blog.content, { USE_PROFILES: { html: true }, ADD_ATTR: ['target'] }) }} />
    </div>
  )
}
`
}

func webTanStackProviders() string {
	return `import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { type ReactNode, useState } from 'react'

export function Providers({ children }: { children: ReactNode }) {
  const [queryClient] = useState(() => new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 5 * 60 * 1000,
        retry: 1,
      },
    },
  }))

  return (
    <QueryClientProvider client={queryClient}>
      {children}
    </QueryClientProvider>
  )
}
`
}

// viteEnvTypes emits src/vite-env.d.ts.
//
// Without the vite/client reference, import.meta.env is untyped and any file
// reading it fails to compile with "Property 'env' does not exist on type
// 'ImportMeta'". The api client reads VITE_API_URL, so this is required, not
// cosmetic.
func viteEnvTypes() string {
	return `/// <reference types="vite/client" />

interface ImportMetaEnv {
	readonly VITE_API_URL?: string
	readonly VITE_THEME?: string
}

interface ImportMeta {
	readonly env: ImportMetaEnv
}
`
}

// viteHostAliases are the extra aliases a Vite app needs when the admin panel
// lives inside it.
//
// Vite resolves imports itself and does not read tsconfig paths, so both files
// have to be told. @repo/upload is aliased to its source because the package
// ships raw TypeScript: the Next.js apps list it in transpilePackages for the
// same reason.
func viteHostAliases(opts Options) string {
	if !opts.ShouldEmbedAdminInSPA() {
		return ""
	}
	// A single project has no workspace, so its copy of the shared package is
	// mirrored into the SPA and aliased there instead; see singleFrontendViteConfig.
	if opts.Architecture == ArchSingle {
		return ""
	}
	return `
      // The admin panel's own code, which lives in this app under src/admin-panel.
      '@admin': path.resolve(__dirname, './src/admin-panel'),
      // The upload package ships raw TypeScript, so Vite compiles it as source
      // rather than resolving a build. The panel's api-client builds its uploader
      // from it.
      '@repo/upload/web': path.resolve(__dirname, '../../packages/upload/src/web.ts'),
      '@repo/upload': path.resolve(__dirname, '../../packages/upload/src/index.ts'),`
}

// hostTSConfigPaths is the same set for the typechecker.
func hostTSConfigPaths(opts Options) string {
	if !opts.ShouldEmbedAdminInSPA() || opts.Architecture == ArchSingle {
		return ""
	}
	return `,
      "@admin/*": ["./src/admin-panel/*"],
      "@repo/upload/web": ["../../packages/upload/src/web.ts"],
      "@repo/upload": ["../../packages/upload/src/index.ts"]`
}

// viteHostDependencies is what the panel needs that the Next.js web app already
// had and this one did not.
//
// webAdminDependencies is the set the two web apps share; react-hook-form and its
// resolvers sit in the Next app's own dependency list rather than in there, so the
// first build of a --double --vite panel failed on its login screen importing
// react-hook-form.
func viteHostDependencies(opts Options) string {
	if !opts.ShouldEmbedAdminInSPA() || opts.Architecture == ArchSingle {
		return ""
	}
	return `,
    "@hookform/resolvers": "^5.9.0",
    "react-hook-form": "^7.55.0"`
}
