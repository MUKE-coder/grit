package scaffold

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
)

func writeWebFiles(root string, opts Options) error {
	for path, content := range withoutRemoved(webFileMap(root, opts), root, opts) {
		if deletedRouteFile(path) {
			continue
		}
		if err := writeFile(path, adminHref(content, opts)); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}
	return writeBrandLogo(filepath.Join(webAppRoot(root, opts), "public"), "grit_logo.png")
}

// adminHref fills in where the admin panel lives for this architecture.
//
// A triple project has an admin app on its own port. A double has the panel as a
// route group in the web app, so the link is a path and not a URL: a double used
// to link to http://localhost:3001, where nothing was running.
func adminHref(content string, opts Options) string {
	href := "http://localhost:3001"
	if opts.ShouldEmbedAdmin() {
		href = "/admin/dashboard"
	}
	return strings.ReplaceAll(content, "{{ADMIN_HREF}}", href)
}

// webFileMap is the web app's framework files, by path. Separate from the
// writer so upgrade can compare a project's files with them before writing.
func webFileMap(root string, opts Options) map[string]string {
	webRoot := webAppRoot(root, opts)

	files := map[string]string{
		filepath.Join(webRoot, "package.json"):       webPackageJSON(opts),
		filepath.Join(webRoot, "next.config.ts"):     webNextConfig(opts),
		filepath.Join(webRoot, "postcss.config.js"):  postCSSConfigFor(webRoot),
		filepath.Join(webRoot, "tsconfig.json"):      webTSConfig(),
		filepath.Join(webRoot, "app", "globals.css"): webGlobalCSS(),
		filepath.Join(webRoot, "app", "layout.tsx"):  webRootLayout(opts),
		// The public site. A route group, so the URLs are unchanged: / and /blog.
		filepath.Join(webRoot, "app", "(marketing)", "layout.tsx"):    webMarketingLayout(),
		filepath.Join(webRoot, "app", "(marketing)", "page.tsx"):      webLandingPage(opts, !blogRemoved(root, opts)),
		// The hero's picture of the product. Framework-owned and written
		// here as well as refreshed on upgrade, because the landing page
		// imports it and a landing page refreshed without it does not build.
		filepath.Join(webRoot, "components", "marketing", "hero-preview.tsx"): webHeroPreview(opts),
		// The measurement DESIGN.md section 9 names. Framework-owned and
		// refreshed, unlike DESIGN.md itself: the budgets are the project's
		// to change, but how they are counted is ours to keep correct.
		filepath.Join(webRoot, "public", "design-audit.js"): designAuditJS(),
		filepath.Join(webRoot, "app", "error.tsx"):                    webErrorPage(),
		filepath.Join(webRoot, "app", "not-found.tsx"):                webNotFoundPage(),
		filepath.Join(webRoot, "components", "not-found-view.tsx"):    webNotFoundView(),
		filepath.Join(webRoot, "app", "(marketing)", "not-found.tsx"): webMarketingNotFoundPage(),
		filepath.Join(webRoot, "app", "global-error.tsx"):             webGlobalErrorPage(opts),
		filepath.Join(webRoot, "lib", "utils.ts"):                     webUtils(),
		filepath.Join(webRoot, "components.json"):                     nextComponentsJSON(),
		filepath.Join(webRoot, "components", "navbar.tsx"):            webNavbar(opts),
		// The navbar's entries, and the menu that renders them.
		filepath.Join(webRoot, "lib", "nav-menu.ts"):          webNavMenuConfig(opts, !blogRemoved(root, opts)),
		filepath.Join(webRoot, "components", "mega-menu.tsx"): webMegaMenu(),
		filepath.Join(webRoot, "components", "footer.tsx"):    webFooter(opts),
		// v3.31.49 — DevLinks renders every URL the `grit new` welcome
		// banner prints (API, GORM Studio, Sentinel, Admin, MinIO,
		// Mailhog, ...) on the landing page, dev-only.
		filepath.Join(webRoot, "components", "dev-links.tsx"): webDevLinks(),
		filepath.Join(webRoot, "components", "providers.tsx"): webProvidersFor(opts),
		// UserMenu, web-session marker, auth pages, useAuth, auth shells, the
		// auth-aware navbar and the customer area are opt-in via
		// `grit add web-auth` -- see webAuthFiles() in web_auth.go.
		filepath.Join(webRoot, "lib", "api-core.ts"):   apiCoreTS(opts),
		filepath.Join(webRoot, "lib", "active-org.ts"): activeOrgTS(opts),
		filepath.Join(webRoot, "lib", "api.ts"):        webAPIClient(),
		// The generic every generated resource hook is three lines over.
		// grit#146: the generator used to write ninety-two lines per resource,
		// with Record<string, unknown> inputs, while the typed ones were being
		// generated two directories away in packages/shared.
		filepath.Join(webRoot, "hooks", "use-resource.ts"):               webResourceHooks(),
		filepath.Join(webRoot, "hooks", "use-blogs.ts"):                  webUseBlogsHook(),
		filepath.Join(webRoot, "app", "(marketing)", "blog", "page.tsx"): webBlogListPage(opts),
		filepath.Join(webRoot, "lib", "blog-api.ts"):                     webBlogAPILib(),
		// v3.31.20: public form-share page (Phase 2). The share is read in the
		// server component; public-form.tsx is the interactive half.
		filepath.Join(webRoot, "public", ".gitkeep"): "",
	}

	// The two public pages that had a dynamic segment.
	//
	// A static export has to have a file for every URL it serves, and these two
	// are keyed by a blog slug and a form token: values that live in a database
	// the build never sees. So there they are one page each, reading the
	// identifier from the query string, and the blog's is a client component
	// because a server component cannot exist in an export at all.
	if opts.StaticExport() {
		files[filepath.Join(webRoot, "app", "(marketing)", "blog", "view", "page.tsx")] = webBlogDetailPageStatic()
		files[filepath.Join(webRoot, "app", "forms", "view", "page.tsx")] = webPublicFormPageStatic()
		files[filepath.Join(webRoot, "app", "forms", "view", "public-form.tsx")] = webPublicFormClient()
	} else {
		files[filepath.Join(webRoot, "app", "(marketing)", "blog", "[slug]", "page.tsx")] = webBlogDetailPage()
		files[filepath.Join(webRoot, "app", "forms", "[token]", "page.tsx")] = webPublicFormPage()
		files[filepath.Join(webRoot, "app", "forms", "[token]", "public-form.tsx")] = webPublicFormClient()
	}

	// Only a single project, whose binary embeds the export. A monorepo deploys
	// the Next server and has nothing to copy, so it would be a file that is
	// never run sitting in the repository looking like it is.
	if opts.StaticExport() {
		files[filepath.Join(webRoot, "scripts", "embed-frontend.mjs")] = nextEmbedScript()
	}

	return files
}

// nextBuildScript is what `pnpm build` runs for this project's Next app.
//
// A monorepo stops at next build: the output is a server its own host runs. A
// single project has no second process, so the export has to end up in api/web,
// which is the directory //go:embed reads.
//
// The copy is a script file rather than an inline `node -e`, because the inline
// form needs double quotes inside a JSON string inside a shell argument, and
// the three layers of escaping produced a package.json that was not valid JSON.
func nextBuildScript(opts Options) string {
	if !opts.StaticExport() {
		return "next build"
	}
	return "next build && node scripts/embed-frontend.mjs"
}

// nextEmbedScript copies the export into the directory the binary embeds.
//
// node rather than cp or xcopy: the three platforms spell those differently,
// and a build script that works on one machine is not a build script. The
// destination is emptied first because an export does not remove files from a
// previous build, so a renamed chunk would stay behind and ship inside the
// binary for ever.
func nextEmbedScript() string {
	return `// Put the Next export where the Go binary can embed it.
//
// next build with output: "export" writes ./out. //go:embed cannot read above
// the directory its source file is in, and that file is api/main.go, so the
// build has to end with the export inside api/.
import { cpSync, existsSync, rmSync } from "node:fs";

if (!existsSync("out")) {
  console.error("No ./out directory: did next build run, and is output: \"export\" still set?");
  process.exit(1);
}

rmSync("api/web", { recursive: true, force: true });
cpSync("out", "api/web", { recursive: true });
console.log("Embedded the frontend into api/web");
`
}

func webPackageJSON(opts Options) string {
	return fmt.Sprintf(`{
  "name": "@%s/web",
  "version": "0.1.0",
  "private": true,
  "scripts": {
    "//dev": "--webpack is a workaround for an upstream Turbopack bug: its Google-fonts loader fails to resolve its own @vercel/turbopack-next/internal/font/google/font module, and the app never renders (grit#77). It does not reproduce on every machine, which is why it survived so long. Remove the flag once Turbopack ships the fix and dev gets faster again.",
    "dev": "rm -rf .next && next dev --webpack --port 3000",
    "build": "`+nextBuildScript(opts)+`",
    "start": "next start",
    "lint": "`+biomeLintScript+`",
    "format": "`+biomeFormatScript+`",
    "type-check": "tsc --noEmit",
    "test": "vitest run",
    "test:watch": "vitest",
    "test:ui": "vitest --ui"
  },
  "dependencies": {
    "@repo/shared": "workspace:*",
    "@repo/upload": "workspace:*",
    "@tanstack/react-query": "^5.17.0",
    "axios": "^1.6.0",
    "class-variance-authority": "^0.7.0",
    "clsx": "^2.1.0",
    "lucide-react": "^0.468.0",
    "next": "`+nextVersion+`",
    "react": "`+reactVersionFor(opts)+`",
    "react-dom": "`+reactVersionFor(opts)+`",
    "react-hook-form": "^7.55.0",
    "@hookform/resolvers": "^5.9.0",
    "tailwind-merge": "^2.2.0",
    "tw-animate-css": "^1.4.0"%s
  },
  "devDependencies": {
    "@testing-library/jest-dom": "^6.4.0",
    "@testing-library/react": "^16.0.0",
    "@testing-library/user-event": "^14.5.0",
    "@vitejs/plugin-react": "^5.2.0",
    "@types/node": "^20.0.0",
    "@types/react": "^19.0.0",
    "@types/react-dom": "^19.0.0",
    "@tailwindcss/postcss": "^4.1.13",
    "jsdom": "^25.0.0",
    "postcss": "^8.4.0",
    "tailwindcss": "^4.1.13",
    "typescript": "^5.3.0",
    "vitest": "^4.1.12"
  }
}
`, opts.ProjectName, webAdminDependencies(opts))
}

// webAdminDependencies are the packages the admin screens import, for a project
// whose admin lives inside the web app.
//
// The standalone admin app has its own package.json with these in it. Embedded,
// there is no second package.json: the screens are compiled by the web app, and a
// missing dependency here is an unresolved import in every file that uses the
// editor, a chart, the dropzone or the toaster.
//
// Empty for every other architecture, so a triple project's web app is
// byte-identical to what it was before any of this existed.
func webAdminDependencies(opts Options) string {
	if !opts.ShouldEmbedAdmin() {
		return ""
	}
	return `,
    "@react-pdf/renderer": "^4.1.5",
` + fieldInputDependencyLines("    ") + tiptapDependencyLines("    ") + `    "react-dropzone": "^14.2.0",
    "recharts": "^2.12.0",
    "sonner": "^1.3.0",
    "xlsx": "https://cdn.sheetjs.com/xlsx-0.20.3/xlsx-0.20.3.tgz",
    "zod": "` + zodVersion + `"`
}

// embeddedWebDependencyLines are webAdminDependencies as package.json lines, each
// ending in a comma, for inserting into an existing web app's dependencies.
// Built from the template's own list so the upgrade cannot drift from what a new
// project gets.
func embeddedWebDependencyLines(opts Options) []string {
	var out []string
	for _, line := range strings.Split(webAdminDependencies(opts), "\n") {
		line = strings.TrimRight(strings.TrimSpace(line), ",")
		if line == "" {
			continue
		}
		out = append(out, "    "+line+",")
	}
	return out
}

// nextOutputMode is how this project's Next app is built and served.
//
// A monorepo runs it: output "standalone" produces a server to deploy beside
// the API. A single project does not have a second process to run, so it builds
// to static files the Go binary embeds and serves itself, which is what makes a
// single project one file.
//
// A static export has no server, so it has no image optimizer either: without
// unoptimized, next/image renders URLs pointing at a route that does not exist
// in the output and every image 404s.
func nextOutputMode(opts Options) string {
	if opts.StaticExport() {
		return `  // Static HTML, CSS and JS, which api/main.go embeds. Every byte of data
  // comes from the Go API the same binary serves, so there is nothing for a
  // Node process to do.
  output: "export",
`
	}
	return "  output: \"standalone\",\n"
}

func webNextConfig(opts Options) string {
	return `import type { NextConfig } from "next";
import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";

// Hoist the project's root .env into process.env. Next.js auto-loads
// .env only from the package's own directory, so without this the THEME
// and SOCIAL_AUTH_ENABLED values set at the root are invisible to the
// web app. Shell env wins — we only fill in unset keys.
//
// ` + envHoistNote(opts) + `
const rootEnv = resolve(process.cwd(), ` + envHoistPath(opts) + `, ".env");
if (existsSync(rootEnv)) {
  for (const line of readFileSync(rootEnv, "utf8").split(/\r?\n/)) {
    const m = line.match(/^([A-Z_][A-Z0-9_]*)=(.*)$/i);
    if (!m) continue;
    if (process.env[m[1]] === undefined) process.env[m[1]] = m[2].trim();
  }
}

` + nextSecurityHeaders() + `
const nextConfig: NextConfig = {
` + nextOutputMode(opts) + `  reactStrictMode: true,
  // packages/shared ships TypeScript source rather than a built bundle,
  // so Next needs to run it through SWC. Otherwise imports of
  // @repo/shared/types fail with "Cannot find module" at build time.
  transpilePackages: ["@repo/shared", "@repo/upload"],
  // Mirror THEME + SOCIAL_AUTH_ENABLED from .env into the NEXT_PUBLIC_*
  // namespace so the active theme is visible to server components and
  // the client bundle. Defaults keep new apps booting without env edits.
  env: {
    NEXT_PUBLIC_THEME: process.env.THEME || "atlas",
    NEXT_PUBLIC_SOCIAL_AUTH_ENABLED: process.env.SOCIAL_AUTH_ENABLED || "true",
    // API_URL is where .env says the API is, and the docker build already
    // passes it through under this name. Outside Docker nothing did, so a
    // project whose API moved off 8080 built a frontend that called 8080.
    NEXT_PUBLIC_API_URL:
      process.env.NEXT_PUBLIC_API_URL || process.env.API_URL || "http://localhost:8080",
  },
` + nextSecurityHeadersConfig(opts) + nextAPIRewrites(opts) + `};

export default nextConfig;
`
}

// nextAPIRewrites bridges the frontend to the Go API in development, for the
// one shape where the browser calls its own origin.
//
// A single Next project ships as one binary: the Go server embeds the built
// frontend and serves it, so window.location.origin is the API's origin and
// api-core.ts is right to use it. In development they are two processes, Next
// on 3000 and the API on APP_PORT, and nothing joined them: every page that
// loaded data got a 404 from Next. The Vite sibling of the same architecture
// has had this proxy since it was written.
//
// A monorepo frontend needs none of this: it calls the API cross-origin by
// its configured URL, which is what the CSP above authorises.
func nextAPIRewrites(opts Options) string {
	if opts.Architecture != ArchSingle {
		return ""
	}
	return `
  // In development the API is a separate process. In production the Go binary
  // serves this frontend from its own origin, so these paths resolve there
  // without a rewrite and this block is inert.
  async rewrites() {
    const api =
      process.env.NEXT_PUBLIC_API_URL ||
      process.env.API_URL ||
      "http://localhost:" + (process.env.APP_PORT || "8080");
    return [
      { source: "/api/:path*", destination: api + "/api/:path*" },
      { source: "/studio/:path*", destination: api + "/studio/:path*" },
      { source: "/docs/:path*", destination: api + "/docs/:path*" },
      { source: "/pulse/:path*", destination: api + "/pulse/:path*" },
      { source: "/sentinel/:path*", destination: api + "/sentinel/:path*" },
      { source: "/files/:path*", destination: api + "/files/:path*" },
    ];
  },
`
}

// envHoistPath is where the project's .env sits relative to the Next app.
//
// A monorepo app runs from apps/web, two directories down. A single project
// runs from the root, and asking for "../../" there reads a file outside the
// project, or nothing: THEME, SOCIAL_AUTH_ENABLED and API_URL were all
// invisible to that shape.
func envHoistPath(opts Options) string {
	if opts.Architecture == ArchSingle {
		return `"."`
	}
	return `"..", ".."`
}

// envHoistNote says which shape the path above is for, in the generated file.
func envHoistNote(opts Options) string {
	if opts.Architecture == ArchSingle {
		return "This project runs from its own root, so .env is right here."
	}
	return "This app runs from apps/web, so the project root is two up."
}

func webTailwindConfig() string {
	return `import type { Config } from "tailwindcss";

const config: Config = {
  darkMode: "class",
  content: [
    "./app/**/*.{ts,tsx}",
    "./components/**/*.{ts,tsx}",
    "./lib/**/*.{ts,tsx}",
  ],
  theme: {
    extend: {
      colors: {
        background: "var(--bg-primary)",
        "bg-secondary": "var(--bg-secondary)",
        "bg-tertiary": "var(--bg-tertiary)",
        "bg-elevated": "var(--bg-elevated)",
        "bg-hover": "var(--bg-hover)",
        border: "var(--border)",
        foreground: "var(--text-primary)",
        "text-secondary": "var(--text-secondary)",
        "text-muted": "var(--text-muted)",
        accent: {
          DEFAULT: "var(--accent)",
          hover: "var(--accent-hover)",
        },
        success: "var(--success)",
        danger: "var(--danger)",
        warning: "var(--warning)",
        info: "var(--info)",
      },
      fontFamily: {
        // v3.28.1: --font-display + --font-mono are set per theme in the
        // root layout (Inter for atlas, Geist for aurora, Onest for pulse).
        sans: ["var(--font-display)", "system-ui", "sans-serif"],
        mono: ["var(--font-mono)", "ui-monospace", "monospace"],
        serif: ["var(--font-serif)", "Georgia", "serif"],
      },
    },
  },
  plugins: [require("tailwindcss-animate")],
};

export default config;
`
}

func webPostCSSConfig() string {
	// v4 is its own PostCSS plugin and prefixes for itself; autoprefixer would
	// re-process the output and can mangle its @property rules.
	return `module.exports = {
  plugins: {
    "@tailwindcss/postcss": {},
  },
};
`
}

func webTSConfig() string {
	return `{
  "compilerOptions": {
    "target": "ES2017",
    "lib": ["dom", "dom.iterable", "esnext"],
    "allowJs": true,
    "skipLibCheck": true,
    "strict": true,
    "noEmit": true,
    "esModuleInterop": true,
    "module": "esnext",
    "moduleResolution": "bundler",
    "resolveJsonModule": true,
    "isolatedModules": true,
    "jsx": "react-jsx",
    "incremental": true,
    "plugins": [{ "name": "next" }],
    "paths": {
      "@/*": ["./*"],
      "@admin/*": ["./admin-panel/*"]
    }
  },
  "include": ["next-env.d.ts", "**/*.ts", "**/*.tsx", ".next/types/**/*.ts", ".next/dev/types/**/*.ts"],
  "exclude": ["node_modules", "vitest.config.ts", "vitest.setup.ts", "playwright.config.ts", "**/__tests__/**", "**/*.test.ts", "**/*.test.tsx", "**/*.spec.ts", "**/*.spec.tsx", "e2e"]
}
`
}

func webGlobalCSS() string {
	return `@import "tailwindcss";
/* Successor to tailwindcss-animate for v4. */
@import "tw-animate-css";

/* The same token mapping the admin uses, so a single THEME=<name> still paints
 * both surfaces. */
` + themeTokenMapCSS() + `
/* v3 parity: v4 defaults the border color to currentColor, and the site relies
 * on the themed border. */
@layer base {
  *,
  ::after,
  ::before {
    border-color: var(--border);
  }
}
` + webHeroPreviewCSS + webLandingCSS + `

/* v3.28.1 — theme-aware CSS variables. Web mirrors admin's variable
 * system so a single THEME=<name> in .env paints both surfaces. */

` + themePaletteCSS() + `
body {
  background-color: var(--bg-primary);
  color: var(--text-primary);
  font-family: var(--font-display), system-ui, sans-serif;
}


::-webkit-scrollbar {
  width: 6px;
  height: 6px;
}

::-webkit-scrollbar-track {
  background: var(--bg-primary);
}

::-webkit-scrollbar-thumb {
  background: var(--bg-hover);
  border-radius: 3px;
}

::-webkit-scrollbar-thumb:hover {
  background: var(--text-muted);
}

/* Blog prose styles for rendered HTML content */
.prose-blog {
  color: var(--text-primary);
  font-size: 1.0625rem;
  line-height: 1.8;
}

.prose-blog h1 {
  font-size: 2rem;
  font-weight: 700;
  margin-top: 2.5rem;
  margin-bottom: 1rem;
  letter-spacing: -0.025em;
  color: var(--text-primary);
}

.prose-blog h2 {
  font-size: 1.5rem;
  font-weight: 700;
  margin-top: 2rem;
  margin-bottom: 0.75rem;
  letter-spacing: -0.025em;
  color: var(--text-primary);
}

.prose-blog h3 {
  font-size: 1.25rem;
  font-weight: 600;
  margin-top: 1.75rem;
  margin-bottom: 0.5rem;
  color: var(--text-primary);
}

.prose-blog h4 {
  font-size: 1.125rem;
  font-weight: 600;
  margin-top: 1.5rem;
  margin-bottom: 0.5rem;
  color: var(--text-primary);
}

.prose-blog p {
  margin-bottom: 1.25rem;
  color: var(--text-secondary);
}

.prose-blog a {
  color: var(--accent);
  text-decoration: underline;
  text-underline-offset: 2px;
  transition: color 0.15s ease;
}

.prose-blog a:hover {
  color: var(--accent-hover);
}

.prose-blog strong {
  font-weight: 600;
  color: var(--text-primary);
}

.prose-blog em {
  font-style: italic;
}

.prose-blog ul {
  list-style: disc;
  padding-left: 1.5rem;
  margin-bottom: 1.25rem;
}

.prose-blog ol {
  list-style: decimal;
  padding-left: 1.5rem;
  margin-bottom: 1.25rem;
}

.prose-blog li {
  margin-bottom: 0.375rem;
  color: var(--text-secondary);
}

.prose-blog li::marker {
  color: var(--text-muted);
}

.prose-blog blockquote {
  border-left: 3px solid var(--accent);
  margin: 1.5rem 0;
  font-style: italic;
  color: var(--text-secondary);
  background: var(--bg-secondary);
  padding: 1rem 1.25rem;
  border-radius: 0 0.5rem 0.5rem 0;
}

.prose-blog pre {
  background: var(--bg-secondary);
  border: 1px solid var(--border);
  border-radius: 0.75rem;
  padding: 1.25rem;
  overflow-x: auto;
  margin: 1.5rem 0;
  font-family: var(--font-jetbrains-mono), ui-monospace, monospace;
  font-size: 0.875rem;
  line-height: 1.7;
}

.prose-blog code {
  font-family: var(--font-jetbrains-mono), ui-monospace, monospace;
  font-size: 0.875em;
  background: var(--bg-elevated);
  padding: 0.15rem 0.4rem;
  border-radius: 0.25rem;
  border: 1px solid var(--border);
  color: var(--accent);
}

.prose-blog pre code {
  background: transparent;
  padding: 0;
  border: none;
  border-radius: 0;
  font-size: inherit;
  color: var(--text-primary);
}

.prose-blog img {
  max-width: 100%;
  height: auto;
  border-radius: 0.75rem;
  margin: 1.5rem 0;
  border: 1px solid var(--border);
}

.prose-blog hr {
  border: none;
  border-top: 1px solid var(--border);
  margin: 2rem 0;
}

.prose-blog table {
  width: 100%;
  border-collapse: collapse;
  margin: 1.5rem 0;
}

.prose-blog th {
  text-align: left;
  padding: 0.75rem 1rem;
  border-bottom: 2px solid var(--border);
  font-weight: 600;
  color: var(--text-primary);
  font-size: 0.875rem;
}

.prose-blog td {
  padding: 0.75rem 1rem;
  border-bottom: 1px solid var(--border);
  color: var(--text-secondary);
  font-size: 0.875rem;
}

.prose-blog tr:last-child td {
  border-bottom: none;
}
` + themeScopedTokenCSS()
}

// webRootLayout is the document and nothing else: fonts, the theme attribute and
// the providers every section needs.
//
// It used to wrap everything in the marketing navbar and footer, with a client
// component removing them again for a hand-kept list of path prefixes. The list
// did not include /admin, so the panel rendered inside the site's chrome. Each
// section owns its layout now: see webMarketingLayout, the admin section's layout,
// and the customer area that grit add web-auth writes.
func webRootLayout(opts Options) string {
	// v3.28.1: per-theme font loading + data-theme attribute. Mirrors the
	// admin layout — see the comment there for the trade-off (build-time
	// font import means switching themes without re-scaffolding loses the
	// matching family; fine for now since runtime theme switching is rare).
	var fontImport, fontVars string
	switch opts.Theme {
	case "aurola", "aurora":
		fontImport = `import { Geist, Geist_Mono } from "next/font/google";

const geist = Geist({ subsets: ["latin"], variable: "--font-display" });
const geistMono = Geist_Mono({ subsets: ["latin"], variable: "--font-mono", preload: false });`
		fontVars = "${geist.variable} ${geistMono.variable}"
	case "pulse":
		fontImport = `import { Onest, JetBrains_Mono } from "next/font/google";

// Pulse is Cloudflare-inspired: a clean sans throughout, no serif display face.
const onest = Onest({ subsets: ["latin"], variable: "--font-display" });
const jetbrainsMono = JetBrains_Mono({ subsets: ["latin"], variable: "--font-mono", preload: false });`
		fontVars = "${onest.variable} ${jetbrainsMono.variable}"
	default: // atlas
		fontImport = `import { Inter, JetBrains_Mono } from "next/font/google";

const inter = Inter({ subsets: ["latin"], variable: "--font-display" });
const jetbrainsMono = JetBrains_Mono({ subsets: ["latin"], variable: "--font-mono", preload: false });`
		fontVars = "${inter.variable} ${jetbrainsMono.variable}"
	}

	return fmt.Sprintf(`import type { Metadata } from "next";
%s
import { Providers } from "@/components/providers";
import "./globals.css";
// Yours, and never written over. Imported last so what it sets wins.
import "./brand.css";

export const metadata: Metadata = {
  title: "%s",
  // Yours to write. This is the sentence a search result and a link preview
  // show under the name, and it shipped for a long time as Grit's description
  // of itself, which described the framework on somebody else's product.
  description: "%s",
  // <meta name="generator" content="Grit">, the convention every static site
  // generator and CMS uses and the one technology scanners read. No version:
  // knowing an app is a Grit app is fine, and knowing which release it is
  // running is a list of that release's advisories. Delete the line to opt out.
  generator: "Grit",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  const dataTheme = process.env.NEXT_PUBLIC_THEME || "atlas";

  return (
    <html lang="en" data-theme={dataTheme} suppressHydrationWarning>
      <body className={`+"`%s "+`font-sans antialiased`+"`"+`}>
        <Providers>{children}</Providers>
      </body>
    </html>
  );
}`, fontImport, opts.ProjectName, webMetaDescription(opts), fontVars)
}

func webUtils() string {
	return `import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}
`
}

// webMetaDescription is the one sentence under the project's name in a search
// result. It names the project and says what it is, because the alternative
// that shipped before it named Grit and said what Grit is.
func webMetaDescription(opts Options) string {
	return opts.ProjectName + ", a web application."
}

func webNavbar(opts Options) string {
	// v3.31.48 -- this is the BASE scaffold navbar, with no auth UI.
	// Web ships without auth by default; operators add it via
	// ` + "`grit add web-auth`" + `, which overwrites this file with the
	// auth-aware version below (webNavbarWithAuth).
	//
	// v3.31.49 -- the Admin CTA is always rendered (auth or no auth)
	// so operators can bounce to /admin from the marketing site.
	return `"use client";

import { useState } from "react";
import Link from "next/link";
import { ArrowRight, Menu, X } from "lucide-react";

import { MegaMenu, MegaMenuMobile } from "@/components/mega-menu";
` + webNavCTAImports(opts) + `// grit:nav:imports

` + webNavAdminConst(opts) + `export function Navbar() {
  const [mobileOpen, setMobileOpen] = useState(false);

  return (
    <nav className="sticky top-0 z-50 border-b border-border bg-background/80 backdrop-blur-lg">
      <div className="grit-frame flex h-16 items-center justify-between px-6">
        {/* Logo */}
        <Link href="/" className="flex items-center gap-2.5">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg border border-accent-line bg-accent-soft">
            <span className="text-accent font-mono font-bold text-sm">` + projectInitial(opts) + `</span>
          </div>
          <span className="text-base font-semibold tracking-tight text-foreground">` + opts.ProjectName + `</span>
        </Link>

        {/* Desktop nav */}
        <div className="hidden md:flex items-center gap-6">
          <MegaMenu />
          {/* grit:nav:account-desktop */}
` + webNavCTAs(opts) + `        </div>

        {/* Mobile hamburger */}
        <button
          onClick={() => setMobileOpen(!mobileOpen)}
          className="md:hidden p-2 text-text-secondary hover:text-foreground transition-colors"
          aria-label="Toggle menu"
        >
          {mobileOpen ? <X className="h-5 w-5" /> : <Menu className="h-5 w-5" />}
        </button>
      </div>

      {/* Mobile menu */}
      {mobileOpen && (
        <div className="md:hidden border-t border-border bg-background/95 backdrop-blur-lg">
          <div className="grit-frame px-6 py-4 flex flex-col gap-3">
            <MegaMenuMobile onNavigate={() => setMobileOpen(false)} />
            {/* grit:nav:account-mobile */}
` + webNavCTAsMobile(opts) + `          </div>
        </div>
      )}
    </nav>
  );
}
`
}

// The navbar's call to action.
//
// It had none: the bar held a logo on the left, three dropdowns in the
// middle, and nothing at all on the right. A marketing page whose navigation
// offers no way to begin is a page that asks the reader to scroll back up and
// find the hero again, and the right-hand end of a navbar is the one place
// every visitor looks for the next step.
//
// Which step depends on what the project is. A SaaS has accounts, so it is
// log in and get started, the two the hero already offers. Everything else
// has no customer sign-up to point at, so the one honest destination is the
// panel the operator actually works in, which on a single-app project is the
// only way in at all.
//
// Navbar scale, not hero scale: h-9 against the hero's h-12. The same button
// at the same size twice on one screen reads as a mistake.
const navPrimaryClass = "inline-flex h-9 items-center justify-center gap-1.5 rounded-lg " +
	"bg-foreground px-4 text-sm font-medium text-background transition-colors " +
	"hover:bg-foreground/[0.86] focus-visible:outline-none focus-visible:ring-2 " +
	"focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background"

const navQuietClass = "text-sm font-medium text-text-secondary transition-colors " +
	"hover:text-foreground focus-visible:outline-none focus-visible:ring-2 " +
	"focus-visible:ring-accent focus-visible:ring-offset-2 " +
	"focus-visible:ring-offset-background rounded-md"

// The bordered one, for an action the hero ranks second.
//
// Worth saying why there are two. The navbar repeats an action the page
// already offers, and it has to repeat it at the same weight: a filled
// button in the bar for what the hero shows as an outline tells the reader
// two different things about which action matters, on one screen, four
// inches apart. On a SaaS the bar's button and the hero's primary are the
// same action, so it is filled. Everywhere else the admin panel is the
// hero's second button, so it is bordered here too.
const navSecondaryClass = "inline-flex h-9 items-center justify-center gap-1.5 rounded-lg " +
	"border border-border-strong px-4 text-sm font-medium text-foreground " +
	"transition-colors hover:bg-bg-tertiary focus-visible:outline-none " +
	"focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 " +
	"focus-visible:ring-offset-background"

func webNavCTAs(opts Options) string {
	if opts.SaaS {
		return `          <div className="flex items-center gap-4">
            <Link href="/login" className="` + navQuietClass + `">
              Log in
            </Link>
            <Link href={signupHref()} className="` + navPrimaryClass + `">
              Get started
              <ArrowRight aria-hidden="true" className="h-3.5 w-3.5" />
            </Link>
          </div>
`
	}
	return `          <a href={ADMIN_URL} className="` + navSecondaryClass + `">
            Admin panel
            <ArrowRight aria-hidden="true" className="h-3.5 w-3.5" />
          </a>
`
}

// The same two, stacked and full width, inside the mobile sheet. A CTA that
// exists only above 768px is a CTA most of the traffic never sees.
func webNavCTAsMobile(opts Options) string {
	if opts.SaaS {
		return `            <div className="mt-2 flex flex-col gap-3 border-t border-border/50 pt-4">
              <Link
                href="/login"
                onClick={() => setMobileOpen(false)}
                className="` + navQuietClass + ` text-left"
              >
                Log in
              </Link>
              <Link
                href={signupHref()}
                onClick={() => setMobileOpen(false)}
                className="` + navPrimaryClass + ` w-full"
              >
                Get started
                <ArrowRight aria-hidden="true" className="h-3.5 w-3.5" />
              </Link>
            </div>
`
	}
	return `            <div className="mt-2 border-t border-border/50 pt-4">
              <a href={ADMIN_URL} className="` + navSecondaryClass + ` w-full">
                Admin panel
                <ArrowRight aria-hidden="true" className="h-3.5 w-3.5" />
              </a>
            </div>
`
}

// webNavCTAImports is what the buttons above need. signupHref only exists in
// a SaaS project, so importing it anywhere else is a build error rather than
// a dead import.
func webNavCTAImports(opts Options) string {
	if opts.SaaS {
		return `import { signupHref } from "@/lib/after-signup";
`
	}
	return ""
}

// webNavAdminConst is the admin's address, declared only where a button uses
// it. Written the same way the landing page writes it, so the two cannot
// point at different places.
func webNavAdminConst(opts Options) string {
	if opts.SaaS {
		return ""
	}
	return `// Where the admin panel is. A triple project runs it on its own port; a
// single or double has it inside this app. NEXT_PUBLIC_ADMIN_URL overrides.
const ADMIN_URL = process.env.NEXT_PUBLIC_ADMIN_URL || "{{ADMIN_HREF}}";

`
}

// v3.31.48 -- webNavbarWithAuth is the auth-aware navbar written by
// `grit add web-auth`. It imports UserMenu (Login/Sign up CTAs when
// signed out, avatar dropdown when signed in) and replaces the
// base scaffold's plain navbar.
func webNavbarWithAuth(opts Options) string {
	return `"use client";

import { useState } from "react";
import Link from "next/link";
import { Menu, X } from "lucide-react";

import { MegaMenu, MegaMenuMobile } from "@/components/mega-menu";
import { UserMenu } from "@/components/UserMenu";
// grit:nav:imports

export function Navbar() {
  const [mobileOpen, setMobileOpen] = useState(false);

  return (
    <nav className="sticky top-0 z-50 border-b border-border bg-background/80 backdrop-blur-lg">
      <div className="grit-frame flex h-16 items-center justify-between px-6">
        <Link href="/" className="flex items-center gap-2.5">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg border border-accent-line bg-accent-soft">
            <span className="text-accent font-mono font-bold text-sm">` + projectInitial(opts) + `</span>
          </div>
          <span className="text-base font-semibold tracking-tight text-foreground">` + opts.ProjectName + `</span>
        </Link>

        <div className="hidden md:flex items-center gap-6">
          <MegaMenu />
          {/* grit:nav:account-desktop */}
          <UserMenu />
        </div>

        <button
          onClick={() => setMobileOpen(!mobileOpen)}
          className="md:hidden p-2 text-text-secondary hover:text-foreground transition-colors"
          aria-label="Toggle menu"
        >
          {mobileOpen ? <X className="h-5 w-5" /> : <Menu className="h-5 w-5" />}
        </button>
      </div>

      {mobileOpen && (
        <div className="md:hidden border-t border-border bg-background/95 backdrop-blur-lg">
          <div className="grit-frame px-6 py-4 flex flex-col gap-3">
            <MegaMenuMobile onNavigate={() => setMobileOpen(false)} />
            {/* grit:nav:account-mobile */}
            <div className="mt-2 border-t border-border/50 pt-3">
              <UserMenu />
            </div>
          </div>
        </div>
      )}
    </nav>
  );
}
`
}

// webFooter emits components/footer.tsx.
//
// Four columns and a bottom bar, inside the same frame as everything above
// it, so the rules running down the page reach the bottom of it.
//
// No subscribe box, although the reference design has one. A form with no
// endpoint behind it is a control that silently does nothing, which is worse
// on a footer than having no form at all: somebody will type their address
// into it. Add one when there is somewhere for it to post.
func webFooter(opts Options) string {
	return `import Link from "next/link";

import { API_URL } from "@/lib/api-core";

// Where the admin panel is. A triple project runs it on its own port; a double
// has it as a route group in this app. NEXT_PUBLIC_ADMIN_URL overrides both.
const ADMIN_URL = process.env.NEXT_PUBLIC_ADMIN_URL || "{{ADMIN_HREF}}";

// The columns. Edit them: these are the links a project has on its first day,
// not the links it should have on its hundredth. An entry with external: true
// opens in a new tab and is announced as doing so.
const COLUMNS: {
  heading: string;
  links: { label: string; href: string; external?: boolean }[];
}[] = [
  {
    heading: "Product",
    links: [
` + footerProductLinks(opts) + `    ],
  },
  {
    heading: "Developers",
    links: [
      { label: "API docs", href: API_URL + "/docs", external: true },
      { label: "Health check", href: API_URL + "/api/v1/health", external: true },
      { label: "Admin panel", href: ADMIN_URL, external: true },
    ],
  },
  {
    heading: "Account",
    links: [
` + footerAccountLinks(opts) + `    ],
  },
  // A Legal column goes here once there are pages for it to point at. It is
  // left out rather than stubbed: a footer link to a 404 is worse than a
  // footer with three columns.
];

export function Footer() {
  return (
    <footer className="relative border-t border-border bg-background">
      <div className="grit-frame px-6 py-14">
        <i aria-hidden="true" className="grit-corner grit-corner-l" />
        <i aria-hidden="true" className="grit-corner grit-corner-r" />
        <div className="grid gap-12 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.6fr)]">
          <div className="max-w-sm">
            <Link
              href="/"
              className="inline-flex items-center gap-2.5 rounded-lg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background"
            >
              <span className="flex h-8 w-8 items-center justify-center rounded-lg border border-accent-line bg-accent-soft font-mono text-sm font-bold text-accent-text">
                ` + projectInitial(opts) + `
              </span>
              <span className="text-base font-semibold tracking-tight text-foreground">
                ` + opts.ProjectName + `
              </span>
            </Link>
            <p className="mt-4 text-sm leading-relaxed text-text-secondary">
              ` + footerTagline(opts) + `
            </p>
          </div>

          <div className="grid grid-cols-2 gap-8 sm:grid-cols-3">
            {COLUMNS.map((column) => (
              <div key={column.heading}>
                <p className="font-mono text-[11px] font-medium uppercase tracking-[0.08em] text-text-muted">
                  {column.heading}
                </p>
                <ul className="mt-4 space-y-2.5">
                  {column.links.map((link) => (
                    <li key={link.label}>
                      {link.external ? (
                        <a
                          href={link.href}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="rounded text-sm text-text-secondary transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background"
                        >
                          {link.label}
                          <span className="sr-only"> (opens in a new tab)</span>
                        </a>
                      ) : (
                        <Link
                          href={link.href}
                          className="rounded text-sm text-text-secondary transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background"
                        >
                          {link.label}
                        </Link>
                      )}
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </div>
        </div>

        <div className="mt-14 flex flex-col items-start justify-between gap-4 border-t border-border pt-6 sm:flex-row sm:items-center">
          <p className="text-xs text-text-muted">
            &copy; {new Date().getFullYear()} ` + opts.ProjectName + `. All rights reserved.
          </p>
          <p className="font-mono text-xs text-text-muted">Built with Grit</p>
        </div>
      </div>
    </footer>
  );
}
`
}

// footerTagline says what this project is, in the project's own words. Not
// Grit's: a generated app that describes the framework on its own footer is
// advertising somebody else's product on the client's site.
func footerTagline(opts Options) string {
	if opts.SaaS {
		return opts.ProjectName + ` is where your team works. One account, one
              place, everything in it.`
	}
	return `A full-stack application on Go, React and the Grit framework.
              Production-ready from day one.`
}

func footerProductLinks(opts Options) string {
	links := "      { label: \"Home\", href: \"/\" },\n"
	// grit remove resource Blog cuts between these markers, so the column
	// loses the entry rather than keeping a link to a 404.
	links += "      // grit:footer:blog-start\n"
	links += "      { label: \"Blog\", href: \"/blog\" },\n"
	links += "      // grit:footer:blog-end\n"
	if opts.SaaSBilling {
		links += "      { label: \"Pricing\", href: \"/pricing\" },\n"
	}
	return links
}

func footerAccountLinks(opts Options) string {
	if !opts.SaaS {
		return "      { label: \"Admin panel\", href: ADMIN_URL, external: true },\n"
	}
	links := "      { label: \"Log in\", href: \"/login\" },\n"
	links += "      { label: \"Sign up\", href: \"/register\" },\n"
	links += "      { label: \"Dashboard\", href: \"/dashboard\" },\n"
	return links
}

// v3.31.49 -- webDevLinks emits the DevLinks component that renders
// every URL printed by the `grit new` welcome banner (API, GORM
// Studio, Sentinel, Pulse, Admin, MinIO, Mailhog, ...) on the
// landing page. Wrapped in a NODE_ENV !== "production" check so
// production deploys never expose the internal port map.
func webDevLinks() string {
	return `"use client";

// v3.31.49 -- DevLinks renders a grid of the local URLs printed by
// ` + "`grit new`" + ` (API, GORM Studio, Sentinel, Admin, MinIO, Mailhog, ...)
// directly on the marketing site, so operators don't have to keep the
// terminal output around to find them.
//
// Only renders in development (NODE_ENV !== "production") so production
// marketing pages never leak the internal port map. The check happens
// at module level so the section disappears entirely from the prod
// bundle -- not just hidden behind a class.

import {
  Server,
  Database,
  Shield,
  Activity,
  HardDrive,
  Mail,
  LayoutDashboard,
  FileText,
  ArrowUpRight,
  EyeOff,
} from "lucide-react";
import { API_URL } from "@/lib/api-core";

// Where the admin panel is.
//
// A triple project runs it as its own app on 3001. A double has no second app:
// the panel is a route group in THIS app at /admin, and a link to
// http://localhost:3001 pointed at nothing, which is what a double's navbar did
// until v3.235.0. NEXT_PUBLIC_ADMIN_URL still overrides both.
const ADMIN_URL = process.env.NEXT_PUBLIC_ADMIN_URL || "{{ADMIN_HREF}}";

interface DevLink {
  title: string;
  description: string;
  href: string;
  icon: React.ComponentType<{ className?: string }>;
  group: "app" | "api" | "data" | "ops";
}

const LINKS: DevLink[] = [
  { title: "Admin panel",   description: "Resource CRUD, system hub, dashboard customisation",  href: ADMIN_URL,             icon: LayoutDashboard, group: "app"  },
  { title: "API root",      description: "Health check + every JSON endpoint",                   href: API_URL,               icon: Server,          group: "api"  },
  { title: "API docs",      description: "OpenAPI / Swagger UI",                                 href: API_URL + "/docs",     icon: FileText,        group: "api"  },
  { title: "GORM Studio",   description: "Visual database browser (your tables, no SQL)",        href: API_URL + "/studio",   icon: Database,        group: "data" },
  { title: "Sentinel",      description: "Security + rate-limit dashboard",                      href: API_URL + "/sentinel/ui", icon: Shield,       group: "ops"  },
  { title: "Pulse",         description: "Observability: traces, slow queries, SLO timelines",   href: API_URL + "/pulse/ui",    icon: Activity,     group: "ops"  },
  { title: "MinIO console", description: "Object storage browser (buckets, uploads)",            href: "http://localhost:9003",  icon: HardDrive,    group: "data" },
  { title: "Mailhog",       description: "Email catcher (dev only; intercepts every outbound)",  href: "http://localhost:8025",  icon: Mail,         group: "ops"  },
];

const groupAccent: Record<DevLink["group"], string> = {
  app:  "text-accent-text bg-accent/10",
  api:  "text-info-text bg-info/10",
  data: "text-success-text bg-success/10",
  ops:  "text-warning-text bg-warning/10",
};

export function DevLinks() {
  if (process.env.NODE_ENV === "production") return null;
  return (
    <section className="relative border-t border-border">
      <div className="grit-frame px-6 py-20 sm:py-24">
        <i aria-hidden="true" className="grit-corner grit-corner-l" />
        <i aria-hidden="true" className="grit-corner grit-corner-r" />
        <div className="flex flex-wrap items-end justify-between gap-6">
          <div>
            <p className="font-mono text-xs font-medium uppercase tracking-[0.08em] text-text-muted">
              {"{ Local development }"}
            </p>
            <h2 className="mt-3 text-3xl font-semibold tracking-[-0.03em] text-foreground sm:text-4xl">
              Developer links
            </h2>
            <p className="mt-2 max-w-prose text-sm text-text-secondary">
              Every dashboard and console your project ships with, wired to
              your local ports.
            </p>
          </div>
          <span className="inline-flex items-center gap-2 rounded-full border border-border bg-bg-secondary px-3 py-1.5 font-mono text-[11px] uppercase tracking-[0.06em] text-text-muted">
            <EyeOff className="h-3.5 w-3.5" aria-hidden="true" />
            Hidden in production
          </span>
        </div>

        {/* A table of addresses rather than a grid of cards. These are
            eight links to the same kind of thing, and eight cards of equal
            weight is how a reader ends up reading none of them. */}
        <div className="mt-10 overflow-hidden rounded-2xl border border-border">
          {LINKS.map((l, index) => {
            const Icon = l.icon;
            return (
              <a
                key={l.href}
                href={l.href}
                target="_blank"
                rel="noopener noreferrer"
                className={
                  "group flex items-center gap-4 bg-bg-elevated px-5 py-4 transition-colors hover:bg-bg-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-accent" +
                  (index > 0 ? " border-t border-border" : "")
                }
              >
                <span
                  className={
                    "inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-lg " +
                    groupAccent[l.group]
                  }
                >
                  <Icon className="h-4 w-4" aria-hidden="true" />
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm font-medium text-foreground">
                    {l.title}
                  </span>
                  <span className="mt-0.5 block truncate text-xs text-text-muted">
                    {l.description}
                  </span>
                </span>
                <span className="hidden shrink-0 font-mono text-xs text-text-secondary sm:block">
                  {l.href.replace(/^https?:\/\//, "")}
                </span>
                <ArrowUpRight
                  aria-hidden="true"
                  className="h-4 w-4 shrink-0 text-text-muted transition-transform duration-150 group-hover:-translate-y-0.5 group-hover:translate-x-0.5"
                />
              </a>
            );
          })}
        </div>
      </div>
    </section>
  );
}
`
}

// webProvidersFor is components/providers.tsx for this project's web app.
//
// In a double the admin panel lives under app/admin, inside the root layout and
// so inside these providers, and it brings a React Query client of its own with
// the admin's defaults. The web client was created for every admin page and
// never used. Contact-app review M24.
func webProvidersFor(opts Options) string {
	if opts.ShouldEmbedAdmin() {
		return webProvidersEmbeddedAdmin
	}
	return webProviders()
}

// webProvidersEmbeddedAdmin provides the web app's client everywhere except the
// admin section. Keyed on the route segment below the root layout rather than on
// the URL: an unmatched /admin/... renders the root not-found page, whose navbar
// can need a client, and its segment is not "admin".
//
// The provider stays in the tree on admin routes with no client in it, so
// crossing between the site and the panel does not remount the pages below.
const webProvidersEmbeddedAdmin = `"use client";

import { QueryClient, QueryClientContext } from "@tanstack/react-query";
import { useSelectedLayoutSegment } from "next/navigation";
import { Suspense, useEffect, useState } from "react";

function makeQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 60 * 1000,
        // A 404 or a 403 is an answer, not a failure worth asking again.
        //
        // retry: 1 asked twice for everything, so the most ordinary state on the
        // dashboard, an account with no subscription, which the API reports as a 404,
        // spent two round trips as a pulsing skeleton before the tile could say "No
        // plan yet". A 5xx or a dropped connection is still worth one retry: that is
        // the case where asking again can genuinely answer differently.
        retry: (failureCount: number, error: unknown) => {
          const status = (error as { response?: { status?: number } })?.response?.status;
          if (typeof status === "number" && status >= 400 && status < 500) {
            return false;
          }
          return failureCount < 1;
        },
      },
    },
  });
}

export function Providers({ children }: { children: React.ReactNode }) {
  // Everything under app/admin renders inside the admin's own providers, with a
  // client of its own. Creating this one there as well would be a second cache
  // nothing reads.
  const inAdmin = useSelectedLayoutSegment() === "admin";

  // Created on the first page that needs it and kept, so the site's cache
  // survives a visit to the panel and back.
  const [queryClient, setQueryClient] = useState<QueryClient | null>(() =>
    inAdmin ? null : makeQueryClient()
  );
  if (!inAdmin && queryClient === null) {
    setQueryClient(makeQueryClient());
  }
  const active = inAdmin ? undefined : (queryClient ?? undefined);

  // What QueryClientProvider does: refetch on focus and reconnect while mounted.
  useEffect(() => {
    if (!active) return;
    active.mount();
    return () => active.unmount();
  }, [active]);

  return (
    <QueryClientContext.Provider value={active}>{children}</QueryClientContext.Provider>
  );
}
`

func webProviders() string {
	return `"use client";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useState } from "react";

export function Providers({ children }: { children: React.ReactNode }) {
  const [queryClient] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            staleTime: 60 * 1000,
            // A 404 or a 403 is an answer, not a failure worth asking again.
            //
            // retry: 1 asked twice for everything, so the most ordinary state on the
            // dashboard, an account with no subscription, which the API reports as a 404,
            // spent two round trips as a pulsing skeleton before the tile could say "No
            // plan yet". A 5xx or a dropped connection is still worth one retry: that is
            // the case where asking again can genuinely answer differently.
            retry: (failureCount: number, error: unknown) => {
              const status = (error as { response?: { status?: number } })?.response?.status;
              if (typeof status === "number" && status >= 400 && status < 500) {
                return false;
              }
              return failureCount < 1;
            },
          },
        },
      })
  );

  return (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
}
`
}

// viteAPIClient is the Vite/TanStack-flavoured API client. It uses
// import.meta.env.VITE_API_URL (the Vite convention) instead of
// process.env.NEXT_PUBLIC_API_URL (which is a Next.js-only prefix and
// undefined in a Vite project). Default is ” so the embedded single-binary
// deploy serves SPA + API from the same origin without configuration.
func viteAPIClient() string {
	return `import axios from "axios";

const API_URL = (import.meta.env.VITE_API_URL as string | undefined) ?? "";

// The API is served under a version prefix (/api/v1/...). Endpoints are
// written as "/api/..." throughout the app and pinned to the version here, so
// moving to v2 is a one-line change instead of a find-and-replace.
export const API_VERSION = "v1";

export const api = axios.create({
  baseURL: API_URL,
  headers: {
    "Content-Type": "application/json",
  },
});

api.interceptors.request.use((config) => {
  const url = config.url ?? "";
  if (
    url.startsWith("/api/") &&
    url !== "/api/ws" &&
    !url.startsWith("/api/" + API_VERSION + "/")
  ) {
    config.url = "/api/" + API_VERSION + url.slice("/api".length);
  }
  return config;
});

// Auto-attach Idempotency-Key on unsafe methods so any mutation gets
// safe-retry semantics for free.
api.interceptors.request.use((config) => {
  const method = (config.method || "get").toUpperCase();
  const unsafe = method === "POST" || method === "PUT" || method === "PATCH" || method === "DELETE";
  if (unsafe && config.headers && !config.headers["Idempotency-Key"]) {
    config.headers["Idempotency-Key"] = crypto.randomUUID();
  }
  return config;
});
`
}

func webAPIClient() string {
	return `// The client. Its address, the /api/v1 rewrite, the CSRF header and the
// idempotency key all live in lib/api-core.ts, which the admin panel uses too,
// so the two clients cannot drift apart again.
import type { AxiosError, InternalAxiosRequestConfig } from "axios";
import { createApiClient } from "@/lib/api-core";

export const api = createApiClient();

// A signed-in session outlives its access token: when a request comes back
// 401, the refresh cookie buys a new one and the request is sent again. The
// web app had no such retry, so every signed-in page failed fifteen minutes
// in, when the access token expired.
//
// Requests that fail together share one refresh. The server rotates refresh
// tokens and treats a second use of the old one as theft, so ten refreshes for
// ten failed requests would sign the person out everywhere.
let refreshing: Promise<void> | null = null;

interface RetriableConfig extends InternalAxiosRequestConfig {
  _retried?: boolean;
}

api.interceptors.response.use(undefined, async (error: AxiosError) => {
  const config = error.config as RetriableConfig | undefined;
  // Sign-in, sign-up, refresh and sign-out answer 401 for reasons a refresh
  // cannot fix.
  const noRetry = /\/auth\/(login|register|refresh|logout)/.test(config?.url ?? "");
  if (error.response?.status !== 401 || !config || config._retried || noRetry) {
    throw error;
  }
  config._retried = true;
  refreshing ??= api
    .post("/api/auth/refresh")
    .then(() => undefined)
    .finally(() => {
      refreshing = null;
    });
  try {
    await refreshing;
  } catch {
    // The session is gone, or the refresh itself failed (no cookie, an expired
    // refresh token). Surface the request's own 401: that is the answer a page
    // can act on, and "No refresh token" is not this caller's story. Without
    // this, an anonymous request showed the refresh error instead.
    throw error;
  }
  return api.request(config);
});

// Re-exported so "@/lib/api" stays the one import a page needs, whether it
// wants the client or just the URL.
export { API_URL, API_VERSION, apiUrl, versionedPath } from "@/lib/api-core";

// v3.31.21: alias kept so generated React Query hooks that import
// { apiClient } from "@/lib/api" resolve symmetrically with apps/admin
// (which exports the same name from its own api-client.ts).
export const apiClient = api;
`
}

func webUseBlogsHook() string {
	return `"use client";

import { useQuery } from "@tanstack/react-query";
import type { Blog, PaginatedResponse } from "@repo/shared/types";
import { api } from "@/lib/api";

// Types live in packages/shared — never inline them in a hook. Reasons:
//   - the same Blog shape is consumed by web, admin, and the Go API (via
//     grit sync's generated counterpart). One source of truth.
//   - editing the model in Go and running 'grit sync' updates ALL
//     consumers in one shot; inline duplicates silently drift.
type BlogMeta = PaginatedResponse<Blog>["meta"];

export function usePublicBlogs(page = 1, pageSize = 20) {
  return useQuery({
    queryKey: ["public-blogs", page, pageSize],
    queryFn: async (): Promise<{ blogs: Blog[]; meta: BlogMeta | undefined }> => {
      const { data } = await api.get<PaginatedResponse<Blog>>(
        ` + "`" + `/api/blogs?page=${page}&page_size=${pageSize}` + "`" + `
      );
      return {
        blogs: data.data ?? [],
        meta: data.meta,
      };
    },
  });
}

export function usePublicBlog(slug: string) {
  return useQuery({
    queryKey: ["public-blog", slug],
    queryFn: async () => {
      const { data } = await api.get(` + "`" + `/api/blogs/${slug}` + "`" + `);
      return data.data as Blog;
    },
    enabled: !!slug,
  });
}

// Vite/TanStack blog routes import { useBlogs, useBlog } from this hook.
// Aliases so a single file works for both Next.js and Vite scaffolds.
export function useBlogs(page = 1, pageSize = 20) {
  const result = usePublicBlogs(page, pageSize);
  return { ...result, data: result.data?.blogs };
}

export const useBlog = usePublicBlog;
`
}

func webErrorPage() string {
	return `"use client";

import { useEffect, useState } from "react";

/*
 * A stale chunk, which is what a deploy does to a tab that was already open.
 *
 * Next splits the app into hashed files. A deploy replaces them, so this tab
 * asks for a name that is gone, gets a 404 and throws. Nothing is wrong with
 * the app, and reset() cannot help: it re-renders the same tree, which asks
 * for the same missing file. Only a reload fetches the new names.
 *
 * Matched on the message rather than the class, because the error has been
 * through a minifier and the name has not survived: webpack says "Loading
 * chunk N failed", native ESM says "Failed to fetch dynamically imported
 * module", Safari says "Importing a module script failed".
 */
function isStaleChunk(error: Error): boolean {
  const text = (error.name + " " + error.message).toLowerCase();
  return (
    text.includes("chunkloaderror") ||
    text.includes("loading chunk") ||
    text.includes("loading css chunk") ||
    text.includes("failed to fetch dynamically imported module") ||
    text.includes("importing a module script failed")
  );
}

// One automatic reload per tab, ever. Without the guard, an error this
// misidentifies becomes an infinite refresh, which is worse than the error.
const RELOAD_GUARD = "grit:reloaded-after-stale-chunk";

function reloadOnceForStaleChunk(error: Error): boolean {
  if (!isStaleChunk(error)) return false;
  try {
    if (window.sessionStorage.getItem(RELOAD_GUARD) !== "1") {
      window.sessionStorage.setItem(RELOAD_GUARD, "1");
      window.location.reload();
    }
  } catch {
    // Storage disabled or private mode. Do not reload without a guard; the
    // button still works.
  }
  return true;
}

export default function ErrorPage({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  const [stale, setStale] = useState(false);

  useEffect(() => {
    console.error(error);
    setStale(reloadOnceForStaleChunk(error));
  }, [error]);

  return (
    <div className="flex min-h-[60vh] items-center justify-center px-4">
      <div className="w-full max-w-md text-center">
        <div className="mx-auto mb-6 flex h-16 w-16 items-center justify-center rounded-full bg-red-500/10 border border-red-500/20">
          <svg className="h-8 w-8 text-red-400" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
            <path strokeLinecap="round" strokeLinejoin="round" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z" />
          </svg>
        </div>
        <h2 className="mb-2 text-2xl font-bold text-foreground">
          {stale ? "A new version was deployed" : "Something went wrong"}
        </h2>
        <p className="mb-6 text-text-muted">
          {stale
            ? "This tab was open while the app was updated, so part of it is no longer where this page expects. Reloading fixes it."
            : "An unexpected error occurred. You can try again or go back."}
        </p>
        {error.digest && (
          <p className="mb-4 text-xs text-text-muted/60 font-mono">Error ID: {error.digest}</p>
        )}
        <div className="flex gap-3 justify-center">
          <button
            onClick={() => window.history.back()}
            className="inline-flex items-center gap-2 rounded-lg border border-border px-4 py-2.5 text-sm font-medium text-foreground hover:bg-bg-hover transition-colors"
          >
            Go Back
          </button>
          <button
            onClick={() => (stale ? window.location.reload() : reset())}
            className="inline-flex items-center gap-2 rounded-lg bg-accent px-4 py-2.5 text-sm font-medium text-accent-fg hover:bg-accent-hover transition-colors"
          >
            {stale ? "Reload" : "Try Again"}
          </button>
        </div>
      </div>
    </div>
  );
}
`
}

// webNotFoundView is the 404 itself, with no chrome of its own.
func webNotFoundView() string {
	return `import Link from "next/link";

export function NotFoundView() {
  return (
    <div className="flex min-h-[60vh] items-center justify-center px-4">
      <div className="w-full max-w-md text-center">
        <p className="mb-4 text-7xl font-bold text-accent">404</p>
        <h2 className="mb-2 text-2xl font-bold text-foreground">Page not found</h2>
        <p className="mb-8 text-text-muted">
          The page you&apos;re looking for doesn&apos;t exist or has been moved.
        </p>
        <div className="flex gap-3 justify-center">
          <Link
            href="/"
            className="inline-flex items-center gap-2 rounded-lg bg-accent px-4 py-2.5 text-sm font-medium text-accent-fg hover:bg-accent-hover transition-colors"
          >
            Home
          </Link>
        </div>
      </div>
    </div>
  );
}
`
}

// webNotFoundPage is app/not-found.tsx: a URL that matched no route at all.
//
// Next renders this one from the app root, outside every route group, so there
// is no section layout above it and it brings the chrome itself.
func webNotFoundPage() string {
	return `import { Navbar } from "@/components/navbar";
import { Footer } from "@/components/footer";
import { NotFoundView } from "@/components/not-found-view";

export default function NotFound() {
  return (
    <>
      <Navbar />
      <NotFoundView />
      <Footer />
    </>
  );
}
`
}

// webMarketingNotFoundPage is app/(marketing)/not-found.tsx.
//
// notFound() called from a page inside the group, which is what a blog post
// with an unknown slug does. Next renders the nearest not-found INSIDE the
// layouts that matched, so the marketing layout has already drawn the navbar
// and the footer. Without this file the root one is used and both appear
// twice, which is what shipped.
func webMarketingNotFoundPage() string {
	return `import { NotFoundView } from "@/components/not-found-view";

export default function NotFound() {
  return <NotFoundView />;
}
`
}

func webGlobalErrorPage(opts Options) string {
	// This page replaces the document, root layout and stylesheet included, so
	// every colour has to be a value. They came from the midnight palette, which
	// meant a purple button on near-black for a project that had chosen
	// something else entirely.
	t := opts.Theme
	bg := themeColor(t, "bg-primary", "#0a0a0f")
	fg := themeColor(t, "text-primary", "#e8e8f0")
	muted := themeColor(t, "text-secondary", "#9090a8")
	faint := themeColor(t, "text-muted", "#606078")
	accent := themeColor(t, "accent", "#6c5ce7")
	accentFg := themeColor(t, "accent-fg", "#ffffff")
	danger := themeColor(t, "danger", "#ef4444")
	return `"use client";

export default function GlobalError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  return (
    <html lang="en">
      <body style={{ minHeight: "100vh", backgroundColor: "` + bg + `", fontFamily: "system-ui, sans-serif", margin: 0 }}>
        <div style={{ display: "flex", minHeight: "100vh", alignItems: "center", justifyContent: "center", padding: "1rem" }}>
          <div style={{ maxWidth: "28rem", textAlign: "center" }}>
            <div style={{ margin: "0 auto 1.5rem", display: "flex", height: "4rem", width: "4rem", alignItems: "center", justifyContent: "center", borderRadius: "9999px", backgroundColor: "` + rgba(danger, 0.1) + `", border: "1px solid ` + rgba(danger, 0.2) + `" }}>
              <svg style={{ height: "2rem", width: "2rem", color: "` + danger + `" }} fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                <path strokeLinecap="round" strokeLinejoin="round" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z" />
              </svg>
            </div>
            <h2 style={{ marginBottom: "0.5rem", fontSize: "1.5rem", fontWeight: 700, color: "` + fg + `" }}>Application Error</h2>
            <p style={{ marginBottom: "1.5rem", color: "` + muted + `" }}>
              A critical error occurred. Please try refreshing the page.
            </p>
            {error.digest && (
              <p style={{ marginBottom: "1rem", fontSize: "0.75rem", color: "` + faint + `", fontFamily: "monospace" }}>Error ID: {error.digest}</p>
            )}
            <button
              onClick={reset}
              style={{ display: "inline-flex", alignItems: "center", gap: "0.5rem", borderRadius: "0.5rem", backgroundColor: "` + accent + `", padding: "0.625rem 1.25rem", fontSize: "0.875rem", fontWeight: 500, color: "` + accentFg + `", border: "none", cursor: "pointer" }}
            >
              Try Again
            </button>
          </div>
        </div>
      </body>
    </html>
  );
}
`
}

// ---------------------------------------------------------------------------
// Web Auth Pages
// ---------------------------------------------------------------------------

func webAuthLogin(_ Options) string {
	return `"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { api } from "@/lib/api";
import { getApiErrorMessage } from "@/lib/api-core";
import { isSocialAuthEnabled } from "@repo/shared/themes";
import { brand } from "@repo/shared/brand";

const inputClass = "w-full rounded-lg border border-border bg-bg-elevated px-4 py-3 text-foreground placeholder:text-text-muted focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent transition-colors";

export default function LoginPage() {
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      // The API responds with Set-Cookie: grit_access + grit_refresh
      // (HttpOnly). The axios client has withCredentials: true, so the
      // browser stores them automatically. We don't touch tokens in JS.
      await api.post("/api/auth/login", { email, password });
      router.push("/");
    } catch (err: unknown) {
      setError(getApiErrorMessage(err, "Invalid email or password"));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-background px-4">
      <div className="w-full max-w-md space-y-8">
        <div className="text-center">
          <h1 className="text-3xl font-bold text-foreground">Welcome back to {brand.name}</h1>
          <p className="mt-2 text-text-secondary">Sign in to your account</p>
        </div>

        <form onSubmit={onSubmit} className="space-y-5">
          {error && (
            <div className="rounded-lg bg-danger/10 border border-danger/20 px-4 py-3 text-sm text-danger-text">
              {error}
            </div>
          )}

          <div className="space-y-2">
            <label htmlFor="email" className="block text-sm font-medium text-text-secondary">
              Email
            </label>
            <input
              id="email"
              type="email"
              autoComplete="username"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              className={inputClass}
              placeholder="you@example.com"
              required
              autoFocus
            />
          </div>

          <div className="space-y-2">
            <label htmlFor="password" className="block text-sm font-medium text-text-secondary">
              Password
            </label>
            <div className="relative">
              <input
                id="password"
                type={showPassword ? "text" : "password"}
                autoComplete="current-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                className={inputClass + " pr-12"}
                placeholder="Enter your password"
                required
              />
              <button
                type="button"
                onClick={() => setShowPassword(!showPassword)}
                className="absolute right-3 top-1/2 -translate-y-1/2 text-text-muted hover:text-text-secondary transition-colors text-sm"
              >
                {showPassword ? "Hide" : "Show"}
              </button>
            </div>
          </div>

          <div className="flex items-center justify-end">
            <Link href="/forgot-password" className="text-sm text-accent-text hover:text-accent-text-hover transition-colors">
              Forgot password?
            </Link>
          </div>

          <button
            type="submit"
            disabled={loading}
            className="w-full rounded-lg bg-accent py-3 font-medium text-white hover:bg-accent-hover disabled:opacity-50 transition-colors"
          >
            {loading ? "Signing in..." : "Sign In"}
          </button>
        </form>

        {/* Social Login — hidden when SOCIAL_AUTH_ENABLED=false in .env */}
        {isSocialAuthEnabled() && (<>
        <div className="relative my-6">
          <div className="absolute inset-0 flex items-center">
            <div className="w-full border-t border-border" />
          </div>
          <div className="relative flex justify-center text-xs">
            <span className="bg-background px-3 text-text-muted">or continue with</span>
          </div>
        </div>

        <div className="flex gap-3">
          <a
            href={apiUrl("/api/auth/oauth/google")}
            className="flex flex-1 items-center justify-center gap-2 rounded-lg border border-border bg-white px-4 py-2.5 text-sm font-medium text-gray-700 hover:bg-gray-50 transition-colors"
          >
            <svg className="h-5 w-5" viewBox="0 0 24 24">
              <path d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 0 1-2.2 3.32v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.1z" fill="#4285F4" />
              <path d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z" fill="#34A853" />
              <path d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z" fill="#FBBC05" />
              <path d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z" fill="#EA4335" />
            </svg>
            Google
          </a>
          <a
            href={apiUrl("/api/auth/oauth/github")}
            className="flex flex-1 items-center justify-center gap-2 rounded-lg border border-border bg-[#24292f] px-4 py-2.5 text-sm font-medium text-white hover:bg-[#2f363d] transition-colors"
          >
            <svg className="h-5 w-5" fill="currentColor" viewBox="0 0 24 24">
              <path fillRule="evenodd" d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.531 1.032 1.531 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2z" clipRule="evenodd" />
            </svg>
            GitHub
          </a>
        </div>
        </>)}

        <p className="text-center text-sm text-text-secondary">
          Don&apos;t have an account?{" "}
          <Link href="/register" className="text-accent-text hover:text-accent-text-hover font-medium transition-colors">
            Create one
          </Link>
        </p>
      </div>
    </div>
  );
}
`
}

func webAuthRegister(_ Options) string {
	return `"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { api } from "@/lib/api";
import { getApiErrorMessage } from "@/lib/api-core";
import { isSocialAuthEnabled } from "@repo/shared/themes";
import { PasswordStrength } from "@/components/password-strength";

const inputClass = "w-full rounded-lg border border-border bg-bg-elevated px-4 py-3 text-foreground placeholder:text-text-muted focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent transition-colors";

export default function RegisterPage() {
  const router = useRouter();
  const [firstName, setFirstName] = useState("");
  const [lastName, setLastName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");

    if (password !== confirmPassword) {
      setError("Passwords do not match");
      return;
    }

    if (password.length < 8) {
      setError("Password must be at least 8 characters");
      return;
    }

    setLoading(true);
    try {
      // The API sets HttpOnly grit_access + grit_refresh cookies on the
      // response. The browser stores them automatically (axios withCredentials
      // is on). No tokens touched in JS.
      await api.post("/api/auth/register", {
        first_name: firstName,
        last_name: lastName,
        email,
        password,
      });
      router.push("/");
    } catch (err: unknown) {
      setError(getApiErrorMessage(err, "Registration failed. Please try again."));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-background px-4 py-12">
      <div className="w-full max-w-md space-y-8">
        <div className="text-center">
          <h1 className="text-3xl font-bold text-foreground">Create account</h1>
          <p className="mt-2 text-text-secondary">Sign up to get started</p>
        </div>

        <form onSubmit={onSubmit} className="space-y-5">
          {error && (
            <div className="rounded-lg bg-danger/10 border border-danger/20 px-4 py-3 text-sm text-danger-text">
              {error}
            </div>
          )}

          <div className="grid grid-cols-2 gap-4">
            <div className="space-y-2">
              <label htmlFor="firstName" className="block text-sm font-medium text-text-secondary">
                First name
              </label>
              <input
                id="firstName"
                type="text"
                value={firstName}
                onChange={(e) => setFirstName(e.target.value)}
                className={inputClass}
                placeholder="John"
                required
                autoFocus
              />
            </div>
            <div className="space-y-2">
              <label htmlFor="lastName" className="block text-sm font-medium text-text-secondary">
                Last name
              </label>
              <input
                id="lastName"
                type="text"
                value={lastName}
                onChange={(e) => setLastName(e.target.value)}
                className={inputClass}
                placeholder="Doe"
                required
              />
            </div>
          </div>

          <div className="space-y-2">
            <label htmlFor="email" className="block text-sm font-medium text-text-secondary">
              Email
            </label>
            <input
              id="email"
              type="email"
              autoComplete="username"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              className={inputClass}
              placeholder="you@example.com"
              required
            />
          </div>

          <div className="space-y-2">
            <label htmlFor="password" className="block text-sm font-medium text-text-secondary">
              Password
            </label>
            <div className="relative">
              <input
                id="password"
                type={showPassword ? "text" : "password"}
                autoComplete="new-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                className={inputClass + " pr-12"}
                placeholder="Min. 8 characters"
                required
              />
              <button
                type="button"
                onClick={() => setShowPassword(!showPassword)}
                className="absolute right-3 top-1/2 -translate-y-1/2 text-text-muted hover:text-text-secondary transition-colors text-sm"
              >
                {showPassword ? "Hide" : "Show"}
              </button>
            </div>
            <PasswordStrength value={password} about={[email, firstName, lastName]} />
          </div>

          <div className="space-y-2">
            <label htmlFor="confirmPassword" className="block text-sm font-medium text-text-secondary">
              Confirm password
            </label>
            <input
              id="confirmPassword"
              type="password"
              autoComplete="new-password"
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              className={inputClass}
              placeholder="Repeat your password"
              required
            />
          </div>

          <button
            type="submit"
            disabled={loading}
            className="w-full rounded-lg bg-accent py-3 font-medium text-white hover:bg-accent-hover disabled:opacity-50 transition-colors"
          >
            {loading ? "Creating account..." : "Create Account"}
          </button>
        </form>

        {/* Social Login — hidden when SOCIAL_AUTH_ENABLED=false in .env */}
        {isSocialAuthEnabled() && (<>
        <div className="relative my-6">
          <div className="absolute inset-0 flex items-center">
            <div className="w-full border-t border-border" />
          </div>
          <div className="relative flex justify-center text-xs">
            <span className="bg-background px-3 text-text-muted">or continue with</span>
          </div>
        </div>

        <div className="flex gap-3">
          <a
            href={apiUrl("/api/auth/oauth/google")}
            className="flex flex-1 items-center justify-center gap-2 rounded-lg border border-border bg-white px-4 py-2.5 text-sm font-medium text-gray-700 hover:bg-gray-50 transition-colors"
          >
            <svg className="h-5 w-5" viewBox="0 0 24 24">
              <path d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 0 1-2.2 3.32v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.1z" fill="#4285F4" />
              <path d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z" fill="#34A853" />
              <path d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z" fill="#FBBC05" />
              <path d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z" fill="#EA4335" />
            </svg>
            Google
          </a>
          <a
            href={apiUrl("/api/auth/oauth/github")}
            className="flex flex-1 items-center justify-center gap-2 rounded-lg border border-border bg-[#24292f] px-4 py-2.5 text-sm font-medium text-white hover:bg-[#2f363d] transition-colors"
          >
            <svg className="h-5 w-5" fill="currentColor" viewBox="0 0 24 24">
              <path fillRule="evenodd" d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.531 1.032 1.531 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2z" clipRule="evenodd" />
            </svg>
            GitHub
          </a>
        </div>
        </>)}

        <p className="text-center text-sm text-text-secondary">
          Already have an account?{" "}
          <Link href="/login" className="text-accent-text hover:text-accent-text-hover font-medium transition-colors">
            Sign in
          </Link>
        </p>
      </div>
    </div>
  );
}
`
}

func webAuthForgotPassword(_ Options) string {
	return `"use client";

import { useState } from "react";
import Link from "next/link";
import { api } from "@/lib/api";

const inputClass = "w-full rounded-lg border border-border bg-bg-elevated px-4 py-3 text-foreground placeholder:text-text-muted focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent transition-colors";

export default function ForgotPasswordPage() {
  const [email, setEmail] = useState("");
  const [sent, setSent] = useState(false);
  const [loading, setLoading] = useState(false);

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoading(true);
    try {
      await api.post("/api/auth/forgot-password", { email });
      setSent(true);
    } catch {
      setSent(true); // Always show success for security
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-background px-4">
      <div className="w-full max-w-md space-y-8">
        <div className="text-center">
          <h1 className="text-3xl font-bold text-foreground">Reset password</h1>
          <p className="mt-2 text-text-secondary">
            Enter your email and we&apos;ll send you a reset link
          </p>
        </div>

        {sent ? (
          <div className="space-y-6">
            <div className="rounded-lg bg-success/10 border border-success/20 px-4 py-4 text-center">
              <p className="text-sm text-success-text font-medium">Check your email</p>
              <p className="mt-1 text-xs text-text-secondary">
                If an account exists with that email, we&apos;ve sent a password reset link.
              </p>
            </div>
            <Link
              href="/login"
              className="block w-full rounded-lg border border-border py-3 text-center font-medium text-foreground hover:bg-bg-hover transition-colors"
            >
              Back to sign in
            </Link>
          </div>
        ) : (
          <form onSubmit={onSubmit} className="space-y-5">
            <div className="space-y-2">
              <label htmlFor="email" className="block text-sm font-medium text-text-secondary">
                Email
              </label>
              <input
                id="email"
                type="email"
                autoComplete="username"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                className={inputClass}
                placeholder="you@example.com"
                required
                autoFocus
              />
            </div>

            <button
              type="submit"
              disabled={loading}
              className="w-full rounded-lg bg-accent py-3 font-medium text-white hover:bg-accent-hover disabled:opacity-50 transition-colors"
            >
              {loading ? "Sending..." : "Send Reset Link"}
            </button>
          </form>
        )}

        <p className="text-center text-sm text-text-secondary">
          Remember your password?{" "}
          <Link href="/login" className="text-accent-text hover:text-accent-text-hover font-medium transition-colors">
            Sign in
          </Link>
        </p>
      </div>
    </div>
  );
}
`
}

func webAuthCallback() string {
	return `"use client";

import { Suspense, useEffect, useRef } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { setWebSessionMarker } from "@/lib/web-session";

// useSearchParams forces a client bailout during prerender unless it's
// wrapped in a Suspense boundary. The inner component does the work;
// the page export just provides the boundary.
export default function AuthCallbackPage() {
  return (
    <Suspense fallback={<CallbackSpinner />}>
      <CallbackInner />
    </Suspense>
  );
}

function CallbackInner() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const processed = useRef(false);

  useEffect(() => {
    if (processed.current) return;
    processed.current = true;

    // No tokens in the URL, by design. The API's OAuth callback sets the
    // HttpOnly cookies itself and redirects here with no query parameters,
    // so the only thing this page can learn from the URL is a failure.
    //
    // It used to read access_token and refresh_token from the query string,
    // which meant a successful sign-in fell through to the failure branch
    // and reported "Authentication failed" (grit#106). The branch that
    // handled those tokens stored them with Cookies.set, in the URL and
    // readable by JavaScript, which is the opposite of the policy the rest
    // of this app follows. Removed rather than left unreachable: dead code
    // that leaks is a leak waiting for somebody to make it reachable again.
    const error = searchParams.get("error");
    if (error) {
      router.push("/login?error=" + encodeURIComponent(error));
      return;
    }

    // The cookies are already set. All that is left is the web-origin
    // marker, without which proxy.ts bounces the next protected page
    // straight back to /login.
    setWebSessionMarker();
    router.push("/");
  }, [searchParams, router]);

  return <CallbackSpinner />;
}

function CallbackSpinner() {
  return (
    <div className="flex min-h-screen items-center justify-center bg-background">
      <div className="text-center">
        <div className="inline-flex h-10 w-10 animate-spin items-center justify-center rounded-full border-2 border-accent border-t-transparent" />
        <p className="mt-4 text-sm text-text-secondary">Signing you in...</p>
      </div>
    </div>
  );
}
`
}

func webUseAuth() string {
	return `import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import type {
  User,
  LoginRequest,
  RegisterRequest,
  AuthResponse,
  ApiResponse,
} from "@repo/shared/types";
import { api } from "@/lib/api";
import { setWebSessionMarker, clearWebSessionMarker } from "@/lib/web-session";

// Token storage policy (Grit 3.26+):
//   - The API issues HttpOnly cookies (grit_access + grit_refresh) on
//     login/register/refresh and clears them on logout. The browser
//     handles them automatically — JS never reads or writes the access
//     token, so XSS can't exfiltrate it.
//   - The axios client uses withCredentials: true so the browser
//     attaches the cookies on every request.
//   - There is no Bearer-header path here. Mobile/desktop bearer
//     clients live in their own apps; the web app is cookie-only.
//
// Types live in packages/shared/types/user.ts — they're consumed by
// web, admin, and the Go API (via grit sync). Never inline them.

export function useMe() {
  return useQuery<User | null>({
    queryKey: ["me"],
    queryFn: async () => {
      try {
        const { data } = await api.get<ApiResponse<User>>("/api/auth/me");
        return data.data;
      } catch (err: unknown) {
        // 401 is the canonical "not logged in" — return null instead
        // of throwing so guarded pages can read user === null cleanly.
        const e = err as { response?: { status?: number } };
        if (e.response?.status === 401) {
          // The marker claims a session and the API says there is none, so
          // the marker is stale: an expired session, or another project that
          // used this port last. Left in place it deadlocks the two gates
          // against each other, the edge sending /login to /dashboard while
          // the page guard sends /dashboard back to /login.
          clearWebSessionMarker();
          return null;
        }
        throw err;
      }
    },
    retry: false,
    staleTime: 10 * 60 * 1000,
  });
}

export function useAuth() {
  const { data: user, isLoading, isError } = useMe();
  return {
    user: user ?? null,
    isAuthenticated: !!user,
    isLoading,
    isError,
  };
}

// A login can end in two places: signed in, or holding a short-lived pending
// token because the account has 2FA on and this device is not trusted. The
// admin has handled this for some time; the web template did not, so a 2FA
// account had ["me"] set to undefined, the session marker stamped, and was
// sent to the home page without being signed in (grit#105).
export interface TOTPChallenge {
  totp_required: true;
  pending_token: string;
  method?: string;
}

function isChallenge(d: AuthResponse | TOTPChallenge): d is TOTPChallenge {
  return (d as TOTPChallenge).totp_required === true;
}

export function useLogin() {
  const router = useRouter();
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (credentials: LoginRequest) => {
      // POST is enough — the API sets HttpOnly cookies on the response.
      // The 'tokens' field is still in the JSON body so native bearer
      // clients work too, but the browser ignores it.
      const { data } = await api.post<ApiResponse<AuthResponse | TOTPChallenge>>(
        "/api/auth/login",
        credentials
      );
      return data;
    },
    onSuccess: (data) => {
      // Reading data.data.user without this guard is the bug: on a 2FA
      // account it is undefined, and stamping the marker beside a pending
      // token tells the middleware somebody is signed in when they are not.
      if (isChallenge(data.data)) return;
      queryClient.setQueryData(["me"], data.data.user);
      // v3.31.42: stamp the web-origin marker so the middleware
      // doesn't bounce signed-in web users to /login on the next
      // navigation. See lib/web-session.ts for the rationale.
      setWebSessionMarker();
      router.push("/");
    },
  });
}

// Completes a login that stopped at the 2FA prompt. Same shape for an
// authenticator code and a backup code, only the endpoint differs, so a form
// can offer both without branching.
export function useVerifyTOTP() {
  const router = useRouter();
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (payload: {
      pending_token: string;
      code: string;
      trust_device?: boolean;
      backup?: boolean;
    }) => {
      const path = payload.backup
        ? "/api/auth/totp/backup-codes/verify"
        : "/api/auth/totp/verify";
      const { data } = await api.post<ApiResponse<AuthResponse>>(path, {
        pending_token: payload.pending_token,
        code: payload.code.trim(),
        trust_device: payload.trust_device ?? false,
      });
      return data;
    },
    onSuccess: (data) => {
      queryClient.setQueryData(["me"], data.data.user);
      setWebSessionMarker();
      router.push("/");
    },
  });
}

export function useRegister() {
  const router = useRouter();
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (payload: RegisterRequest) => {
      const { data } = await api.post<ApiResponse<AuthResponse>>(
        "/api/auth/register",
        payload
      );
      return data;
    },
    onSuccess: (data) => {
      queryClient.setQueryData(["me"], data.data.user);
      // v3.31.42: same web-origin marker as useLogin.
      setWebSessionMarker();
      router.push("/");
    },
  });
}

export function useLogout() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async () => {
      try {
        await api.post("/api/auth/logout");
      } catch {
        // The cookies are already cleared by the API's Set-Cookie even
        // on a 4xx; just make sure local state is wiped either way.
      }
    },
    onSettled: () => {
      queryClient.clear();
      // v3.31.42: clear the marker so middleware no longer sees
      // a session on the next request.
      clearWebSessionMarker();
      if (typeof window !== "undefined") {
        window.location.href = "/login";
      }
    },
  });
}
`
}

func webAuthProvider() string {
	return `"use client";

import { createContext, useContext } from "react";
import type { User } from "@repo/shared/types";
import { useMe } from "@/hooks/use-auth";

// User shape comes from packages/shared/types/user.ts — same shape the
// Go API serialises, same shape the admin imports. Never inline it.

interface AuthContextValue {
  user: User | null;
  isAuthenticated: boolean;
  isLoading: boolean;
}

const AuthContext = createContext<AuthContextValue>({
  user: null,
  isAuthenticated: false,
  isLoading: true,
});

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const { data: user, isLoading } = useMe();

  return (
    <AuthContext.Provider
      value={{
        user: user ?? null,
        isAuthenticated: !!user,
        isLoading,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}

export function useAuthContext() {
  return useContext(AuthContext);
}
`
}

// webPublicFormPage — the public page at /forms/[token].
//
// Contact-app review M27: this page used to be a client component that asked
// for the share in a useEffect with a raw axios call, so a visitor on a link
// somebody sent them waited for the JS bundle and then for a round trip before
// the form existed, and saw a spinner for both. The share is read on the server
// now and the form arrives rendered.
//
// The share is fetched with cache: "no-store" because a link that has been
// disabled has to stop working when it is disabled, not when a cache expires.
//
// The form itself is whatever the resource's struct tags expose: the API builds
// the field list in services.PublicFields, and the operator's custom title,
// description and hidden-field list are applied there too.
// webPublicFormPageStatic — app/forms/view/page.tsx for a static export.
//
// A share token is a value in a database, so an export cannot have a file per
// token: one page, and the token in the query string. The fetch moves into the
// browser for the same reason, which is also what it already was doing in
// effect, because the page was force-dynamic and never cached.
func webPublicFormPageStatic() string {
	return `"use client";

import { Suspense, useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";

import { apiUrl } from "@/lib/api-core";

import { PublicForm, type ShareInfo } from "./public-form";

// loadShare asks the API about the link. A 404 or a disabled share is a normal
// answer here, not an exception: it renders the "link unavailable" card.
async function loadShare(token: string): Promise<{ info?: ShareInfo; error?: string }> {
  try {
    const res = await fetch(
      apiUrl("/api/public/forms/" + encodeURIComponent(token)),
      { cache: "no-store", headers: { Accept: "application/json" } },
    );
    const body = await res.json().catch(() => null);
    if (!res.ok) {
      return { error: body?.error?.message ?? "Link not found or disabled" };
    }
    if (!body?.data) {
      return { error: "Link not found or disabled" };
    }
    return { info: body.data as ShareInfo };
  } catch {
    // The API being unreachable is the operator's problem, not the visitor's,
    // so they get a sentence rather than a stack.
    return { error: "This form could not be loaded. Try again in a moment." };
  }
}

// useSearchParams cannot be read while prerendering: the params are not
// known until a browser has a URL. Suspense gives React something to render
// until then, and without it the export fails the whole build.
export default function PublicFormPage() {
  return (
    <Suspense fallback={<main className="flex min-h-screen items-center justify-center bg-slate-50 p-4"><p className="text-sm text-slate-500">Loading...</p></main>}>
      <PublicFormView />
    </Suspense>
  );
}

function PublicFormView() {
  const token = useSearchParams().get("token") ?? "";
  const [state, setState] = useState<{ info?: ShareInfo; error?: string; loading: boolean }>({
    loading: true,
  });

  useEffect(() => {
    let live = true;
    if (!token) {
      setState({ error: "Link not found or disabled", loading: false });
      return;
    }
    loadShare(token).then((r) => {
      if (live) setState({ ...r, loading: false });
    });
    return () => {
      live = false;
    };
  }, [token]);

  if (state.loading) {
    return (
      <main className="flex min-h-screen items-center justify-center bg-slate-50 p-4">
        <p className="text-sm text-slate-500">Loading...</p>
      </main>
    );
  }

  const info = state.info;
  if (!info) {
    return (
      <main className="flex min-h-screen items-center justify-center bg-slate-50 p-4">
        <div className="w-full max-w-md rounded-2xl border border-slate-200 bg-white p-8 text-center shadow-sm">
          <h1 className="text-xl font-semibold text-slate-900">Link unavailable</h1>
          <p className="mt-2 text-sm text-slate-500">{state.error ?? "Unknown error"}</p>
        </div>
      </main>
    );
  }

  // Title falls back through three sources:
  //   1. operator-set custom_title (best)
  //   2. operator-set label (legacy — pre-v3.31.50 shares)
  //   3. resource name (worst — bare default)
  const title =
    info.custom_title?.trim() ||
    info.label?.trim() ||
    info.resource_name + " submission";
  const description =
    info.custom_description?.trim() ||
    "Fill out the form below to submit a new " + info.resource_name + ".";

  return (
    <main className="flex min-h-screen items-center justify-center bg-slate-50 p-4">
      <div className="w-full max-w-md rounded-2xl border border-slate-200 bg-white p-8 shadow-sm">
        <h1 className="text-2xl font-semibold text-slate-900">{title}</h1>
        <p className="mt-1 text-sm text-slate-500">{description}</p>

        <PublicForm token={token} info={info} />
      </div>
    </main>
  );
}
`
}

func webPublicFormPage() string {
	return `import type { Metadata } from "next";

import { apiUrl } from "@/lib/api-core";

import { PublicForm, type ShareInfo } from "./public-form";

export const metadata: Metadata = {
  title: "Submit a form",
  robots: { index: false, follow: false },
};

// A share can be revoked at any moment, so nothing about this page is
// prerendered or revalidated.
export const dynamic = "force-dynamic";

interface PageProps {
  params: Promise<{ token: string }>;
}

interface LoadResult {
  info?: ShareInfo;
  error?: string;
}

// loadShare asks the API about the link. A 404 or a disabled share is a normal
// answer here, not an exception: it renders the "link unavailable" card.
async function loadShare(token: string): Promise<LoadResult> {
  try {
    const res = await fetch(
      apiUrl("/api/public/forms/" + encodeURIComponent(token)),
      { cache: "no-store", headers: { Accept: "application/json" } },
    );
    const body = await res.json().catch(() => null);
    if (!res.ok) {
      return { error: body?.error?.message ?? "Link not found or disabled" };
    }
    if (!body?.data) {
      return { error: "Link not found or disabled" };
    }
    return { info: body.data as ShareInfo };
  } catch {
    // The API being unreachable is the operator's problem, not the visitor's,
    // so they get a sentence rather than a stack.
    return { error: "This form could not be loaded. Try again in a moment." };
  }
}

export default async function PublicFormPage({ params }: PageProps) {
  const { token } = await params;
  const { info, error } = await loadShare(token);

  if (!info) {
    return (
      <main className="flex min-h-screen items-center justify-center bg-slate-50 p-4">
        <div className="w-full max-w-md rounded-2xl border border-slate-200 bg-white p-8 text-center shadow-sm">
          <h1 className="text-xl font-semibold text-slate-900">Link unavailable</h1>
          <p className="mt-2 text-sm text-slate-500">{error ?? "Unknown error"}</p>
        </div>
      </main>
    );
  }

  // Title falls back through three sources:
  //   1. operator-set custom_title (best)
  //   2. operator-set label (legacy — pre-v3.31.50 shares)
  //   3. resource name (worst — bare default)
  const title =
    info.custom_title?.trim() ||
    info.label?.trim() ||
    info.resource_name + " submission";
  const description =
    info.custom_description?.trim() ||
    "Fill out the form below to submit a new " + info.resource_name + ".";

  return (
    <main className="flex min-h-screen items-center justify-center bg-slate-50 p-4">
      <div className="w-full max-w-md rounded-2xl border border-slate-200 bg-white p-8 shadow-sm">
        <h1 className="text-2xl font-semibold text-slate-900">{title}</h1>
        <p className="mt-1 text-sm text-slate-500">{description}</p>

        <PublicForm token={token} info={info} />
      </div>
    </main>
  );
}
`
}

// webPublicFormClient — app/forms/[token]/public-form.tsx.
//
// The interactive half of the public share page: the fields the server told it
// about, the password gate, and the submit. It posts through the web app's own
// api client rather than a bare axios import, so it picks up the version prefix
// and the CSRF header the rest of the app uses.
func webPublicFormClient() string {
	return `"use client";

import { useState } from "react";
import { api } from "@/lib/api";

export type PublicFieldType =
  | "text"
  | "email"
  | "tel"
  | "textarea"
  | "number"
  | "checkbox"
  | "date"
  | "datetime"
  | "file";

export interface PublicField {
  key: string;
  label: string;
  type: PublicFieldType;
  required: boolean;
}

export interface ShareInfo {
  resource_name: string;
  has_password: boolean;
  label: string;
  custom_title: string;
  custom_description: string;
  fields: PublicField[];
}

interface PublicFormProps {
  token: string;
  info: ShareInfo;
}

export function PublicForm({ token, info }: PublicFormProps) {
  const [password, setPassword] = useState("");
  // Mixed value types so checkbox + number fields can survive the
  // round-trip without coercion ceremony at submit time.
  const [fields, setFields] = useState<Record<string, string | number | boolean>>(() => {
    const initial: Record<string, string | number | boolean> = {};
    for (const f of info.fields) {
      initial[f.key] = f.type === "checkbox" ? false : "";
    }
    return initial;
  });
  const [submitting, setSubmitting] = useState(false);
  const [done, setDone] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const update = (key: string, value: string | number | boolean) => {
    setFields((prev) => ({ ...prev, [key]: value }));
  };

  const onSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      // Strip file fields — not supported on public shares yet
      // (auth-gated /api/uploads endpoint). Sending them would
      // confuse the dispatcher's typed unmarshal.
      const payload: Record<string, string | number | boolean> = {};
      for (const f of info.fields) {
        if (f.type === "file") continue;
        payload[f.key] = fields[f.key];
      }
      await api.post("/api/public/forms/" + token + "/submit", {
        _password: password,
        fields: payload,
      });
      setDone(true);
    } catch (err) {
      const e = err as { response?: { data?: { error?: { message?: string } } } };
      setError(e?.response?.data?.error?.message || "Submission failed");
    } finally {
      setSubmitting(false);
    }
  };

  if (done) {
    return (
      <div className="mt-6 rounded-xl border border-emerald-200 bg-emerald-50 p-4 text-sm text-emerald-700">
        <p className="font-medium">Thank you</p>
        <p className="mt-1">Your submission was received.</p>
      </div>
    );
  }

  return (
    <form onSubmit={onSubmit} className="mt-6 space-y-4">
      {info.has_password && (
        <Field
          field={{ key: "_password", label: "Password", type: "text", required: true }}
          inputType="password"
          value={password}
          onChange={(v) => setPassword(String(v))}
          hint="This form is password-protected. Ask whoever shared the link."
        />
      )}

      {info.fields.length === 0 && (
        <div className="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-sm text-amber-700">
          This resource has no public-form fields registered on the API.
          Ask the operator to re-generate the resource so the form-share
          dispatcher picks up the field schema.
        </div>
      )}

      {info.fields.map((f) => (
        <Field
          key={f.key}
          field={f}
          value={fields[f.key] ?? (f.type === "checkbox" ? false : "")}
          onChange={(v) => update(f.key, v)}
        />
      ))}

      {error && (
        <div className="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700">
          {error}
        </div>
      )}

      <button
        type="submit"
        disabled={submitting}
        className="w-full rounded-lg bg-slate-900 px-4 py-2.5 text-sm font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
      >
        {submitting ? "Sending…" : "Submit"}
      </button>
    </form>
  );
}

interface FieldProps {
  field: PublicField;
  value: string | number | boolean;
  onChange: (v: string | number | boolean) => void;
  inputType?: string;
  hint?: string;
}

function Field({ field, value, onChange, inputType, hint }: FieldProps) {
  const labelClass = "block text-sm font-medium text-slate-700";
  const inputClass =
    "block w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900 placeholder-slate-400 focus:border-slate-900 focus:outline-none focus:ring-2 focus:ring-slate-900/10";
  const fieldId = "public-field-" + field.key;

  if (field.type === "file") {
    return (
      <div className="space-y-1.5">
        <label className={labelClass} htmlFor={fieldId}>{field.label}</label>
        <div id={fieldId} className="rounded-lg border border-dashed border-slate-300 bg-slate-50 px-3 py-3 text-xs text-slate-500">
          File uploads aren&apos;t supported on public-share forms.
          {field.required
            ? " The operator must collect this file through a different channel."
            : " You can leave this blank."}
        </div>
      </div>
    );
  }

  if (field.type === "textarea") {
    return (
      <div className="space-y-1.5">
        <label className={labelClass} htmlFor={fieldId}>
          {field.label}
          {field.required && <span className="ml-1 text-red-500">*</span>}
        </label>
        <textarea
          id={fieldId}
          value={String(value)}
          onChange={(e) => onChange(e.target.value)}
          required={field.required}
          rows={4}
          className={inputClass}
        />
        {hint && <p className="text-xs text-slate-500">{hint}</p>}
      </div>
    );
  }

  if (field.type === "checkbox") {
    return (
      <div className="space-y-1.5">
        <label className="flex items-center gap-2 text-sm font-medium text-slate-700" htmlFor={fieldId}>
          <input
            id={fieldId}
            type="checkbox"
            checked={Boolean(value)}
            onChange={(e) => onChange(e.target.checked)}
            className="h-4 w-4 rounded border-slate-300"
          />
          {field.label}
          {field.required && <span className="ml-1 text-red-500">*</span>}
        </label>
        {hint && <p className="text-xs text-slate-500">{hint}</p>}
      </div>
    );
  }

  if (field.type === "number") {
    return (
      <div className="space-y-1.5">
        <label className={labelClass} htmlFor={fieldId}>
          {field.label}
          {field.required && <span className="ml-1 text-red-500">*</span>}
        </label>
        <input
          id={fieldId}
          type="number"
          value={value === "" ? "" : String(value)}
          onChange={(e) => onChange(e.target.value === "" ? "" : Number(e.target.value))}
          required={field.required}
          className={inputClass}
        />
        {hint && <p className="text-xs text-slate-500">{hint}</p>}
      </div>
    );
  }

  const htmlType =
    inputType ??
    (field.type === "email"
      ? "email"
      : field.type === "tel"
        ? "tel"
        : field.type === "date"
          ? "date"
          : field.type === "datetime"
            ? "datetime-local"
            : "text");

  return (
    <div className="space-y-1.5">
      <label className={labelClass} htmlFor={fieldId}>
        {field.label}
        {field.required && <span className="ml-1 text-red-500">*</span>}
      </label>
      <input
        id={fieldId}
        type={htmlType}
        value={String(value)}
        onChange={(e) => onChange(e.target.value)}
        required={field.required}
        className={inputClass}
      />
      {hint && <p className="text-xs text-slate-500">{hint}</p>}
    </div>
  );
}
`
}

// deletedRouteFile reports whether path is a page Grit wrote and the project
// has since deleted, in which case an upgrade must leave it deleted.
//
// A deleted page is a routing decision. A shop replaces the scaffold's
// (marketing) group with its own, because the landing page and the shop
// homepage are both "/" and only one of them can be; Next.js then refuses to
// build two route groups that resolve to the same path, so putting the file
// back does not add an unused page, it stops the project starting.
//
// Only under an app's app/ directory, and only for files the manifest says
// Grit wrote and are now missing. Everything else an upgrade still restores: a
// deleted lib/utils.ts is damage, and repairing damage is what an upgrade is
// for. A file nobody has deleted takes this path not at all.
func deletedRouteFile(path string) bool {
	slashed := filepath.ToSlash(path)
	if !strings.Contains(slashed, "/app/") {
		return false
	}
	if fileExists(path) {
		return false
	}
	// Missing, rather than merely absent: a project that never had the file,
	// or one upgrading from before the manifest existed, is not a project that
	// deleted it, and it should get the file.
	return manifest.StatusOfPath(path) == manifest.Missing
}
