package scaffold

import (
	"fmt"
	"path/filepath"
)

func writeDesktopFrontendConfig(root string, opts DesktopOptions) error {
	files := map[string]string{
		filepath.Join(root, "frontend", "package.json"):       desktopPackageJSON(opts),
		filepath.Join(root, "frontend", "vite.config.ts"):     desktopViteConfig(),
		filepath.Join(root, "frontend", "tailwind.config.ts"): desktopTailwindConfig(),
		filepath.Join(root, "frontend", "postcss.config.js"):  desktopPostcssConfig(),
		filepath.Join(root, "frontend", "tsconfig.json"):      desktopTSConfig(),
		filepath.Join(root, "frontend", "index.html"):         desktopIndexHTML(),
		filepath.Join(root, "frontend", "src", "main.tsx"):    desktopMainTSX(),
		filepath.Join(root, "frontend", "src", "index.css"):   desktopIndexCSS(),

		// Something for //go:embed all:frontend/dist to match before anybody
		// has built the frontend. Without these two, go build and go vet fail
		// on a fresh scaffold with "pattern all:frontend/dist: no matching
		// files found", which is every Go tool and every editor reporting a
		// broken project nobody has touched yet. The monorepo shape has
		// shipped them for releases; this shape never got them.
		filepath.Join(root, "frontend", "dist", "index.html"): distPlaceholderHTML(opts.ProjectName, "the project root"),
		filepath.Join(root, "frontend", "dist", ".gitkeep"):   desktopDistGitkeep(),
	}

	for path, content := range files {
		if err := writeFile(path, content); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}

	return nil
}

func desktopPackageJSON(opts DesktopOptions) string {
	return fmt.Sprintf(`{
  "name": "%s-frontend",
  "private": true,
  "version": "0.0.0",
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "vite build",
    "preview": "vite preview"
  },
  "dependencies": {
    "react": "19.2.7",
    "react-dom": "19.2.7",
    "@tanstack/react-router": "^1.95.0",
    "@tanstack/react-query": "^5.62.0",
    "react-hook-form": "^7.54.0",
    "@hookform/resolvers": "^4.1.0",
    "zod": "`+zodVersion+`",
    "lucide-react": "^0.468.0",
    "clsx": "^2.1.0",
    "tailwind-merge": "^2.6.0",
    "date-fns": "^4.1.0",
    "sonner": "^1.7.0"
  },
  "devDependencies": {
    "@types/react": "^19.0.0",
    "@types/react-dom": "^19.0.0",
    "@vitejs/plugin-react": "^5.2.0",
    "autoprefixer": "^10.4.0",
    "postcss": "^8.4.0",
    "tailwindcss": "^3.4.0",
    "typescript": "^5.7.0",
    "vite": "^6.4.4",
    "@tanstack/router-plugin": "^1.95.0"
  }
}
`, opts.ProjectName)
}

func desktopViteConfig() string {
	return `import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import { TanStackRouterVite } from "@tanstack/router-plugin/vite";
import path from "path";
import fs from "node:fs";

// Read the Wails config so the React side knows what version it
// is — used by the auto-updater UI ("Update available: v1.2.3").
// scripts/release-desktop.sh bumps wails.json + version.go together,
// so this stays a single source of truth.
const wailsJson = JSON.parse(
  fs.readFileSync(path.resolve(__dirname, "../wails.json"), "utf-8"),
);
const APP_VERSION: string = wailsJson?.info?.productVersion ?? "0.0.0";

export default defineConfig({
  plugins: [TanStackRouterVite(), react()],
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "./src"),
    },
  },
  define: {
    __APP_VERSION__: JSON.stringify(APP_VERSION),
  },
});
`
}

func desktopTailwindConfig() string {
	return `import type { Config } from "tailwindcss";

const config: Config = {
  content: ["./index.html", "./src/**/*.{ts,tsx}"],
  theme: {
    extend: {
      colors: {
        // color-mix, not a bare var(): Tailwind 3 emits no rule at all for
        // bg-accent/10 when the colour is a plain variable, so every tint in
        // the app renders as nothing. See grit#126.
        background: "color-mix(in srgb, var(--background) calc(<alpha-value> * 100%), transparent)",
        "bg-elevated": "color-mix(in srgb, var(--bg-elevated) calc(<alpha-value> * 100%), transparent)",
        "bg-hover": "color-mix(in srgb, var(--bg-hover) calc(<alpha-value> * 100%), transparent)",
        border: "color-mix(in srgb, var(--border) calc(<alpha-value> * 100%), transparent)",
        foreground: "color-mix(in srgb, var(--foreground) calc(<alpha-value> * 100%), transparent)",
        "text-secondary": "color-mix(in srgb, var(--text-secondary) calc(<alpha-value> * 100%), transparent)",
        "text-muted": "color-mix(in srgb, var(--text-muted) calc(<alpha-value> * 100%), transparent)",
        accent: "color-mix(in srgb, var(--accent) calc(<alpha-value> * 100%), transparent)",
        "accent-fg": "var(--accent-fg)",
        // Accent as a text colour. The standalone shape carries its own copy
        // of this map, so the token had to be added here as well as in
        // apps/desktop's: a Tailwind colour that is not declared renders
        // nothing at all (grit#330).
        "accent-text": "var(--accent-text)",
        success: "color-mix(in srgb, var(--success) calc(<alpha-value> * 100%), transparent)",
        danger: "color-mix(in srgb, var(--danger) calc(<alpha-value> * 100%), transparent)",
        // The status colours as text (grit#339). Plain var, like accent-text,
        // because text is painted at full opacity; the color-mix wrappers
        // above exist for the fills that are used at /10 and /20.
        "success-text": "var(--success-text)",
        "warning-text": "var(--warning-text)",
        "danger-text": "var(--danger-text)",
        "info-text": "var(--info-text)",
      },
      fontFamily: {
        sans: ["Onest", "system-ui", "sans-serif"],
        mono: ["JetBrains Mono", "monospace"],
      },
    },
  },
  plugins: [],
};

export default config;
`
}

func desktopPostcssConfig() string {
	return `export default {
  plugins: {
    tailwindcss: {},
    autoprefixer: {},
  },
};
`
}

func desktopTSConfig() string {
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
    "noUnusedLocals": false,
    "noUnusedParameters": false,
    "noFallthroughCasesInSwitch": true,
    "baseUrl": ".",
    "paths": {
      "@/*": ["./src/*"]
    }
  },
  "include": ["src"]
}
`
}

func desktopIndexHTML() string {
	return `<!DOCTYPE html>
<html lang="en" class="dark">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>Grit Desktop</title>
</head>
<body class="bg-background text-foreground antialiased min-h-screen">
  <div id="root"></div>
  <script type="module" src="/src/main.tsx"></script>
</body>
</html>
`
}

func desktopMainTSX() string {
	return `import React from "react";
import ReactDOM from "react-dom/client";
import { RouterProvider, createRouter, createHashHistory } from "@tanstack/react-router";
import { QueryClientProvider } from "@tanstack/react-query";
import { queryClient } from "./lib/query-client";
import { AuthProvider } from "./hooks/use-auth";
import { routeTree } from "./routeTree.gen";
import "./index.css";

const hashHistory = createHashHistory();
const router = createRouter({ routeTree, history: hashHistory });

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <AuthProvider>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </AuthProvider>
  </React.StrictMode>
);
`
}

func desktopIndexCSS() string {
	return `@tailwind base;
@tailwind components;
@tailwind utilities;

:root {
  --background: #0a0a0f;
  --bg-elevated: #22222e;
  --bg-hover: #2a2a38;
  --border: #2a2a3a;
  --foreground: #e8e8f0;
  --text-secondary: #a0a0b4;
  /* Was #606078: 3.24:1 on the page and 2.31:1 on --bg-hover. The admin
     replaced this exact value for this exact reason; this file was never
     read by the test that guards it. */
  --text-muted: #a0a0b6;
  --accent: #6c5ce7;
  --accent-hover: #7d6ff0;
  --accent-fg: #ffffff;
  /* #6c5ce7 as text is 2.40:1 on an accent wash over --bg-hover. */
  --accent-text: #b4a7f9;
  --success: #00b894;
  --danger: #ff6b6b;
  --warning: #fdcb6e;
  /* Each fill as text: #00b894 is 4.05:1 and #ff6b6b 3.76:1 on a /20 wash of
     itself over --bg-hover, and this file has no --info at all (grit#339). */
  --success-text: #6ee7b7;
  --danger-text: #fca5a5;
  --warning-text: #fcd34d;
  --info-text: #7dd3fc;
}

.light {
  --background: #fafafa;
  --bg-elevated: #ffffff;
  --bg-hover: #f0f0f5;
  --border: #e2e2ea;
  --foreground: #1a1a2e;
  --text-secondary: #64648c;
  /* Was #9090a8, which is a dark-mode muted used on a light page: 2.74:1. */
  --text-muted: #64647d;
  --accent: #6c5ce7;
  --accent-hover: #5a4bd6;
  --accent-fg: #ffffff;
  /* #6c5ce7 as text is 3.32:1 on an accent wash over --bg-hover. */
  --accent-text: #4a3bc4;
  --success: #00b894;
  --danger: #ff6b6b;
  --warning: #fdcb6e;
  /* The fills are a dark-mode set used on a light page, the same fault the
     muted text above had: #fdcb6e as words is 1.25:1 here. */
  --success-text: #065f46;
  --danger-text: #991b1b;
  --warning-text: #92400e;
  --info-text: #075985;
}

body {
  font-family: "Onest", system-ui, -apple-system, sans-serif;
  -webkit-font-smoothing: antialiased;
  -moz-osx-font-smoothing: grayscale;
}

/* Custom scrollbar */
::-webkit-scrollbar {
  width: 6px;
  height: 6px;
}

::-webkit-scrollbar-track {
  background: var(--background);
}

::-webkit-scrollbar-thumb {
  background: var(--border);
  border-radius: 3px;
}

::-webkit-scrollbar-thumb:hover {
  background: var(--text-muted);
}
`
}
