package scaffold

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
)

// Contact-app review M6 to M10. The new text lives here once: templates
// splice it in, and repairDeployHardening puts it into an existing project,
// anchored on what Grit generated before.

// M6: SAML metadata is fetched through the SSRF guard.
const (
	samlFetchOld = "\treturn samlsp.FetchMetadata(ctx, http.DefaultClient, *u)\n"
	samlFetchNew = "\t// An administrator types this URL, so it goes through the SSRF guard like\n" +
		"\t// every other server-side fetch: no loopback, private or metadata addresses.\n" +
		"\treturn samlsp.FetchMetadata(ctx, safefetch.Client, *u)\n"
)

// M7: build contexts leave local state out of images.
const (
	dockerIgnoreOld = "node_modules\n.next\n.turbo\ndist\n*.log\n.env\n.env.local\n.git\n"
	dockerIgnoreNew = `# Everything not listed here is sent to the Docker daemon as the build context,
# and a Dockerfile that copies the context bakes it into the image. The **/
# patterns matter: a bare name only matches at the context root, which is how
# apps/web/.env.local, local databases and dev binaries ended up in images.
**/node_modules
**/.next
**/.turbo
dist
**/tmp
**/*.log
**/.env
**/.env.*
!**/.env.example
**/*.db
**/*.db-shm
**/*.db-wal
**/*.sqlite
**/*.exe
**/coverage
.git
.grit
e2e
`
	// The API image builds from apps/api, which the root file does not cover.
	apiDockerIgnore = `# The API image's build context is apps/api. Keep local state out of it: a dev
# database, the air build output, local .env files and binaries.
tmp
**/*.exe
**/*.db
**/*.db-shm
**/*.db-wal
**/*.sqlite
**/.env
**/.env.*
!**/.env.example
**/*.log
coverage.out
`
)

// M8: the production stack uses Postgres, a Redis password and pinned images.
const (
	pgbouncerImageOld = "image: edoburu/pgbouncer:latest"
	pgbouncerImageNew = "image: edoburu/pgbouncer:v1.25.2-p0"
	// Both previous homes, because a project can be sitting on either.
	//
	// minio/minio on Docker Hub returns 404: MinIO took it down. The obvious
	// move was quay.io/minio/minio, and that is what Grit shipped until
	// v3.416.0, but Quay now answers 401 for that repository even with an
	// anonymous pull token, so `docker compose up` failed on a fresh machine
	// with no way to tell that the image, not the project, was the problem.
	// Reported as grit#109.
	//
	// alpine/minio is community-maintained rather than MinIO's own, which is
	// a real downgrade and the reason this comment is long. It is the only
	// anonymously pullable image that still tracks upstream releases: it
	// mirrors the RELEASE.* tag scheme, so the version stays legible.
	// chainguard/minio also pulls, but its free tier keeps only `latest`,
	// and an unpinned moving target in a compose file people run for months
	// is worse than a community mirror at a pinned version.
	//
	// None of this is needed for local development: STORAGE_DRIVER=local
	// writes to disk and starts no container at all.
	minioImageOldHub  = "image: minio/minio\n"
	minioImageOldQuay = "image: quay.io/minio/minio:RELEASE.2025-09-07T16-13-09Z\n"
	minioImageNew     = "image: alpine/minio:RELEASE.2025-10-15T17-29-55Z\n"

	// The user MinIO runs as, and the owner its data directory needs. One pair
	// in one place: the image ships /data owned by root while its own process
	// is uid 100, Docker copies that ownership onto a fresh named volume, and
	// MinIO then cannot write to its own backend:
	//
	//	FATAL Unable to initialize backend: file access denied
	//
	// So `docker compose up` failed for anybody who had not already been
	// running MinIO before v3.416.0 pinned this image: an existing volume was
	// made by the old root-running image and kept working, which is why this
	// only ever broke a project starting clean. Reported as grit#185.
	//
	// `user:` is written out rather than left to the image's default so the two
	// halves agree by construction. An image that changes its uid would
	// otherwise take the chown out from under itself, silently, on a fresh
	// volume only. minioRunAsUser and the uid in minioInitService are checked
	// against each other by TestMinioInitClaimsTheUserMinioRunsAs.
	minioRunAsUID  = "100"
	minioRunAsGID  = "101"
	minioRunAsUser = "    user: \"" + minioRunAsUID + ":" + minioRunAsGID + "\"\n"

	// Idempotent, and O(1) on a volume that is already right: -maxdepth 0 tests
	// the directory itself, so the recursive chown runs only when its owner
	// says it has to and a production bucket is not walked on every deploy.
	// Both cases exit 0, which is what depends_on waits for.
	//
	// find rather than a shell test on purpose. `stat -c %u` would be the
	// obvious way to write this, but both compose files are fmt.Sprintf format
	// strings and %u in one renders as %!u(MISSING); escaping it to %%u would
	// then be wrong for the upgrade repair, which splices this same text in
	// directly. This form carries no % and no $, so it is correct in both
	// places. busybox find spells it -user, not -uid.
	minioInitService = "  # Claims the data volume before MinIO starts.\n" +
		"  #\n" +
		"  # The MinIO image runs as uid 100 but ships /data owned by root, and Docker\n" +
		"  # copies that ownership onto a fresh named volume, so MinIO cannot write to\n" +
		"  # its own backend and exits with \"Unable to initialize backend: file access\n" +
		"  # denied\". This hands the directory over first.\n" +
		"  #\n" +
		"  # It runs once, exits, and does nothing to a volume that is already right.\n" +
		"  # The uid here and the `user:` on minio below are one pair: change them\n" +
		"  # together, or MinIO loses the directory again.\n" +
		"  minio-init:\n" +
		"    image: alpine:3\n" +
		"    user: \"0:0\"\n" +
		"    command: [\"find\", \"/data\", \"-maxdepth\", \"0\", \"!\", \"-user\", \"" +
		minioRunAsUID + "\", \"-exec\", \"chown\", \"-R\", \"" +
		minioRunAsUID + ":" + minioRunAsGID + "\", \"{}\", \";\"]\n" +
		"    volumes:\n" +
		"      - minio-data:/data\n" +
		"\n"

	// Nothing starts MinIO until that has exited 0, so a failed chown surfaces
	// as the init service failing rather than as MinIO's stack trace.
	minioInitDependsOn = "    depends_on:\n" +
		"      minio-init:\n" +
		"        condition: service_completed_successfully\n"

	composeDBProviderAnchor = "      APP_ENV: production\n"
	composeDBProvider       = "      APP_ENV: production\n" +
		"      # Postgres, whatever DB_PROVIDER a development .env says. SQLite here lives\n" +
		"      # inside the container, and a redeploy starts from an empty database.\n" +
		"      DB_PROVIDER: postgres\n"
	composeRedisURLOld = "      REDIS_URL: redis://redis:6379\n"
	composeRedisURLNew = "      REDIS_URL: redis://:${REDIS_PASSWORD:?set REDIS_PASSWORD in .env}@redis:6379\n"
	composeRedisAuth   = "    # A password, with no default. Anything on the Docker network could otherwise\n" +
		"    # read the cache and the job queue. REDISCLI_AUTH lets the health check in.\n" +
		"    command: [\"redis-server\", \"--requirepass\", \"${REDIS_PASSWORD:?set REDIS_PASSWORD in .env}\"]\n" +
		"    environment:\n" +
		"      REDISCLI_AUTH: ${REDIS_PASSWORD:?set REDIS_PASSWORD in .env}\n"

	sqliteProductionAnchor = "\t\tcfg.GORMStudioDisableSQL = true\n\t}\n"
	sqliteProductionCheck  = "\t\tcfg.GORMStudioDisableSQL = true\n\n" +
		"\t\t// SQLite in production keeps the database inside the container, and a\n" +
		"\t\t// redeploy replaces the container: every deploy began from an empty\n" +
		"\t\t// database while the Postgres the production compose file starts sat\n" +
		"\t\t// unused. A deployment that does want SQLite, on a volume it backs up,\n" +
		"\t\t// says so.\n" +
		"\t\tif strings.HasPrefix(cfg.DatabaseURL, \"sqlite:\") && getEnv(\"ALLOW_SQLITE_IN_PRODUCTION\", \"false\") != \"true\" {\n" +
		"\t\t\treturn nil, fmt.Errorf(\"APP_ENV=production is using SQLite: set DB_PROVIDER=postgres, or ALLOW_SQLITE_IN_PRODUCTION=true if the database file is on a volume you back up\")\n" +
		"\t\t}\n" +
		"\t}\n"
)

// M10: a marker cookie the web app's middleware can read, and the admin gate.
const (
	// The call, and not the comment above it: a guard that matches the prose
	// explaining a line passes when somebody rewrites the prose and deletes
	// the line.
	signedInCookieSet = "\tc.SetCookie(\"grit_signed_in\", \"1\", refreshSeconds, \"/\", \"\", secure, true)\n"
	signedInCookieClear = "\tc.SetCookie(\"grit_signed_in\", \"\", -1, \"/\", \"\", secure, true)\n"

)

// adminGateTS is the embedded admin panel's gate, which lives inside the host
// web app's proxy because the panel has no root of its own to put one in.
//
// It reads the panel's own marker on THIS origin, written by the admin
// api-client after any response that carries a session. It used to read the
// API's grit_signed_in and grit_access, which were the wrong cookies twice
// over. They are set on the API's origin, so the gate had to stand aside
// whenever the API was on another host, which is every real deployment. And
// they carry no project, so a browser that had signed in to a different Grit
// project on this machine opened this panel: cookies ignore the port, and the
// gate runs before any JavaScript that might have known better.
//
// The marker names the project and is always on this origin, so both problems
// go with the cookies that caused them, and the hostname check that existed
// only to work around the first one goes too.
func adminGateTS(opts Options) string {
	return `// ── The admin panel ──────────────────────────────────────────────────────
//
// The admin checks the session in the browser, so a visitor who never signed
// in downloaded every admin page before being sent to the login. This stops
// that at the edge.
//
// The marker is not a credential and is not checked against anything. It
// answers "has this browser signed in to the panel here?", which is all that
// is needed to decide whether to send the page. Anyone can write it from the
// console, and all that buys them is the HTML of a panel whose every request
// the API refuses. The API authorises every request either way.
const ADMIN_PUBLIC_PATHS = [
  "/admin/login",
  "/admin/sign-up",
  "/admin/forgot-password",
  "/admin/reset-password",
  "/admin/verify-email",
  "/admin/callback",
];

// Spelled out rather than imported: this gate is also written into a triple's
// web app, which has no admin panel and so no lib to import it from. Both
// copies come from scaffold.SessionCookieName, so they cannot disagree.
const ADMIN_SESSION_MARKER = "` + SessionCookieName(opts.ProjectName, "admin") + `";

function adminGate(request: NextRequest): NextResponse | null {
  const { pathname } = request.nextUrl;
  if (pathname !== "/admin" && !pathname.startsWith("/admin/")) return null;
  if (ADMIN_PUBLIC_PATHS.some((p) => pathname === p || pathname.startsWith(p + "/"))) return null;
  if (request.cookies.has(ADMIN_SESSION_MARKER)) return null;
  const url = request.nextUrl.clone();
  url.pathname = "/admin/login";
  url.search = "";
  return NextResponse.redirect(url);
}
`
}

// webAdminProxyTS is the web app's proxy when only the admin panel needs one.
// grit add web-auth replaces it with webProxyTS, which carries the same gate.
func webAdminProxyTS(opts Options) string {
	return `import { NextResponse, type NextRequest } from "next/server";

` + adminGateTS(opts) + `
export function proxy(request: NextRequest) {
  return adminGate(request) ?? NextResponse.next();
}

export const config = {
  matcher: ["/admin", "/admin/:path*"],
};
`
}

// writeAdminEdgeGuard gives a Next.js web app with the embedded admin its
// proxy, when it has none. An existing one, under either name, is the
// developer's and is never replaced; one without the gate gets a note.
func writeAdminEdgeGuard(root string, opts Options) error {
	if !opts.ShouldEmbedAdmin() || opts.UseTanStack() {
		return nil
	}
	web := webAppRoot(root, opts)
	if !fileExists(filepath.Join(web, "package.json")) {
		return nil
	}
	for _, name := range []string{"middleware.ts", "proxy.ts", "middleware.js", "proxy.js"} {
		if path := filepath.Join(web, name); fileExists(path) {
			if !fileContains(path, "adminGate(") {
				fmt.Printf("  ⚠ apps/web/%s is your own, so the admin panel's sign-in gate was not added to it.\n"+
					"    Copy adminGate from the Grit docs into it to stop signed-out visitors loading admin pages.\n", name)
			}
			return nil
		}
	}
	return writeFile(filepath.Join(web, "proxy.ts"), webAdminProxyTS(opts))
}

var redisServiceHead = regexp.MustCompile(`(?m)^  redis:\r?\n    image: redis:[^\r\n]*\r?\n(?:    container_name: [^\r\n]*\r?\n)?    restart: unless-stopped\r?\n`)

// repairDeployHardening applies M7, M8 and M10 to an existing project. M6 and
// M9 arrive with files upgrade already delivers whole.
func repairDeployHardening(root string, opts Options) error {
	apiRoot := opts.APIRoot(root)
	m, err := manifest.Load(root)
	if err != nil {
		return err
	}

	if path := filepath.Join(root, ".dockerignore"); fileExists(path) {
		if err := repairTextFile(root, m, path, repairDockerIgnoreSource); err != nil {
			return err
		}
	}
	if dockerfile := filepath.Join(apiRoot, "Dockerfile"); fileExists(dockerfile) {
		if path := filepath.Join(apiRoot, ".dockerignore"); !fileExists(path) {
			// writeFile, not a raw write: this is a whole framework-owned file
			// arriving, so it goes through the upgrade guard and the manifest
			// records it. Written raw, it would read as hand-edited from the
			// moment it landed and never receive another fix (review 2.5).
			if err := writeFile(path, apiDockerIgnore); err != nil {
				return err
			}
			fmt.Println("  ✓ apps/api/.dockerignore keeps local databases, .env files and binaries out of the API image")
		}
	}

	for _, name := range []string{"docker-compose.prod.yml", "docker-compose.yml"} {
		if path := filepath.Join(root, name); fileExists(path) {
			if err := repairTextFile(root, m, path, repairComposeHardeningSource); err != nil {
				return err
			}
		}
	}

	// The migrate service, for a project whose production compose file predates
	// it. Only the production file: the development one runs `+"`grit migrate`"+`
	// from the terminal, where the person can read what it did (grit#177).
	if path := filepath.Join(root, "docker-compose.prod.yml"); fileExists(path) {
		if err := repairTextFile(root, m, path, repairComposeMigrateSource); err != nil {
			return err
		}
	}
	if prod := filepath.Join(root, "docker-compose.prod.yml"); fileContains(prod, "REDIS_PASSWORD") && !fileContains(filepath.Join(root, ".env"), "REDIS_PASSWORD=") {
		fmt.Println("  ⚠ docker-compose.prod.yml now gives Redis a password. Add one to .env before the next production deploy:\n" +
			"      REDIS_PASSWORD=<the output of: openssl rand -hex 24>")
	}

	if path := filepath.Join(apiRoot, "internal", "config", "config.go"); fileExists(path) {
		if err := repairSourceFile(root, m, path, repairSQLiteProductionSource); err != nil {
			return err
		}
	}
	return writeAdminEdgeGuard(root, opts)
}

// addMinioInit gives the MinIO service an init container that owns its volume.
//
// The reason is in minioRunAsUID: a fresh named volume arrives root-owned and
// MinIO, which is not root, cannot initialise its backend. This is the half
// that reaches projects that already exist, and it is the half that matters,
// because a project with a MinIO volume already on disk was never broken.
//
// Anchored on `restart: unless-stopped` because both compose templates put it
// directly after these keys, which makes a repaired file byte-for-byte the
// generated one. TestRepairedComposeIsTheGeneratedCompose holds that.
func addMinioInit(src string) (string, string, string) {
	start, end, ok := serviceBlock(src, "minio")
	if !ok || strings.Contains(src, "\n  minio-init:\n") {
		return src, "", ""
	}
	block := src[start:end]
	if strings.Contains(block, "user:") {
		return src, "", ""
	}
	const restart = "    restart: unless-stopped\n"
	if !strings.Contains(block, restart) {
		return src, "", "the minio service is not the one Grit wrote: a fresh named volume arrives owned by root and MinIO does not run as root, so give it `user: \"" +
			minioRunAsUID + ":" + minioRunAsGID + "\"` and a one-shot service that chowns /data first, or it will fail with \"Unable to initialize backend: file access denied\""
	}
	block = strings.Replace(block, restart, minioRunAsUser+minioInitDependsOn+restart, 1)
	// block opens with the newline before "  minio:", which the init service
	// now needs instead.
	out := src[:start] + "\n" + minioInitService + strings.TrimPrefix(block, "\n") + src[end:]
	return out, "MinIO claims its data volume before it starts, so a stack whose volume does not exist yet comes up instead of failing with \"Unable to initialize backend: file access denied\"", ""
}

func repairDockerIgnoreSource(src string) (string, []string, []string) {
	if strings.Contains(src, "**/node_modules") {
		return src, nil, nil
	}
	if strings.ReplaceAll(src, "\r\n", "\n") != dockerIgnoreOld {
		return src, nil, []string{".dockerignore is not the file Grit wrote: use **/ patterns (**/node_modules, **/.env.*, **/*.db, **/*.exe) so nested .env.local files, databases and binaries stay out of images"}
	}
	return dockerIgnoreNew, []string{".dockerignore keeps nested .env files, databases and binaries out of build contexts"}, nil
}

// composeNamedNetwork matches the network a Grit stack used to declare, and
// the lines attaching services to it.
//
// Docker slices bridge subnets out of 172.17.0.0/12 in /16 blocks, about
// sixteen for the whole daemon, and does not release them when a deploy fails
// or a project is deleted. A stack that declares its own network takes one it
// does not need: Compose's implicit <project>_default gives the same
// service-name DNS and the same isolation.
var (
	composeNetworkDecl   = regexp.MustCompile(`(\r?\n)networks:\r?\n  [a-z0-9][a-z0-9_.-]*:\r?\n    driver: bridge\r?\n`)
	composeNetworkAttach = regexp.MustCompile(`(?m)^    networks:\r?\n      - [a-z0-9][a-z0-9_.-]*\r?\n`)
	composeContainerName = regexp.MustCompile(`(?m)^    container_name: [^\r\n]*\r?\n`)
)

func repairComposeHardeningSource(src string) (string, []string, []string) {
	out := strings.ReplaceAll(src, pgbouncerImageOld, pgbouncerImageNew)
	out = strings.ReplaceAll(out, minioImageOldHub, minioImageNew)
	out = strings.ReplaceAll(out, minioImageOldQuay, minioImageNew)
	var changes, warnings []string

	// Only when the file still declares one of its own: a project that has
	// already been moved onto an external network keeps it.
	if composeNetworkDecl.MatchString(out) && !strings.Contains(out, "external: true") {
		out = composeNetworkDecl.ReplaceAllString(out, "${1}")
		out = composeNetworkAttach.ReplaceAllString(out, "")
		changes = append(changes, "the stack no longer declares a network of its own, which is a subnet the daemon only has about sixteen of")
	}
	// Names are global to the daemon, so a second copy of the stack, staging
	// beside production, cannot start while these are pinned.
	if composeContainerName.MatchString(out) {
		out = composeContainerName.ReplaceAllString(out, "")
		changes = append(changes, "container names are Compose's to choose, so a second copy of the stack can run beside the first")
	}
	if out != src {
		changes = append(changes, "pgbouncer and MinIO run pinned image versions, and MinIO comes from an image that still pulls without a login")
	}
	out, minioChange, minioWarning := addMinioInit(out)
	if minioChange != "" {
		changes = append(changes, minioChange)
	}
	if minioWarning != "" {
		warnings = append(warnings, minioWarning)
	}
	if start, end, ok := serviceBlock(out, "api"); ok && strings.Contains(out[start:end], composeRedisURLOld) {
		block := out[start:end]
		if !strings.Contains(block, "DB_PROVIDER:") && strings.Count(block, composeDBProviderAnchor) == 1 {
			block = strings.Replace(block, composeDBProviderAnchor, composeDBProvider, 1)
		}
		block = strings.Replace(block, composeRedisURLOld, composeRedisURLNew, 1)
		loc := redisServiceHead.FindStringIndex(out[end:])
		if loc == nil {
			warnings = append(warnings, "the redis service is not the one Grit wrote: start it with --requirepass ${REDIS_PASSWORD} before the API's REDIS_URL carries that password")
			return out, changes, warnings
		}
		redisEnd := end + loc[1]
		out = out[:start] + block + out[end:redisEnd] + composeRedisAuth + out[redisEnd:]
		changes = append(changes, "production uses Postgres, and Redis takes REDIS_PASSWORD")
	}
	return out, changes, warnings
}

func repairSQLiteProductionSource(src string) (string, []string, []string) {
	if strings.Contains(src, "ALLOW_SQLITE_IN_PRODUCTION") || !strings.Contains(src, "cfg.GORMStudioDisableSQL = true") {
		return src, nil, nil
	}
	if strings.Count(src, sqliteProductionAnchor) != 1 {
		return src, nil, []string{"config.go is not the file Grit wrote: refuse to start with APP_ENV=production and a sqlite: DATABASE_URL, or a redeploy loses the database"}
	}
	out := strings.Replace(src, sqliteProductionAnchor, sqliteProductionCheck, 1)
	out, ok := withImports(out, "strings", "fmt")
	if !ok {
		return src, nil, []string{"could not add imports to config.go"}
	}
	return out, []string{"a production API refuses to start on SQLite unless ALLOW_SQLITE_IN_PRODUCTION=true"}, nil
}
