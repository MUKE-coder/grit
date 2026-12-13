package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/plugin"
)

// The deployment's own configuration, which is the part no test can see.
//
// Everything else in this package reads the project's code. These five read
// what the deployment was told, because the most expensive mistakes in a Grit
// project are not in the Go: they are a bucket name nobody filled in, a mail
// key that is still the placeholder from `.env.example`, and a Redis that is
// off so background jobs silently never run. Each one builds, starts, serves
// traffic and is wrong.
//
// PHASES.md 7.1 asked for these: Redis, storage, mail, plugin integrity and
// wildcard CORS in production. Offline like the rest, so they read `.env` and
// the lockfile rather than dialling anything. A check that reaches the network
// fails on a build machine for reasons that have nothing to do with the thing
// being checked.

// isDeployed reports whether this configuration describes a deployed
// environment rather than somebody's laptop.
//
// An ABSENT APP_ENV counts as deployed, which is the opposite of what the two
// predicates already in doctor.go do, and they are the ones that are wrong:
// the generated config.Load reads `getEnv("APP_ENV", "production")`, so a
// project that never sets it IS production at runtime. A check that reads a
// missing value as "development" is silent on exactly the deployment most
// likely to have nothing configured.
//
// A missing .env is not a deployment, though, and that distinction is load
// bearing: `.env` is gitignored, so a CI checkout has none, and without this
// every one of these checks would fire on every CI run with nothing to say.
func isDeployed(p *project) bool {
	if _, err := os.Stat(filepath.Join(p.root, ".env")); err != nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(p.env["APP_ENV"])) {
	case "development", "dev", "local", "test", "testing":
		return false
	default:
		// "production", "staging", "prod", anything a deployment names, and
		// the empty string, which config.Load turns into production.
		return true
	}
}

// A `*` in CORS_ORIGINS, which does not do what anybody writing it expects.
//
// PHASES.md asked for "wildcard CORS in production", on the assumption that a
// wildcard is permissive. In a generated project it is not: CORSDynamic
// compares each candidate to the Origin header with `candidate == origin`, and
// no browser ever sends an Origin of `*`. So the entry matches nothing, every
// cross-origin request is refused, and the only symptom is a frontend that
// cannot reach its own API.
//
// Which makes this worth reporting in EVERY environment rather than only in
// production, and as an error rather than a warning. It is not a weakened
// policy, it is a broken one, and the usual reason it is there is somebody
// copying a permissive snippet from another framework where it does work.
func checkCORSWildcard(p *project) []Finding {
	origins := p.env["CORS_ORIGINS"]
	if origins == "" {
		return nil
	}
	for _, candidate := range strings.Split(origins, ",") {
		if strings.TrimSpace(candidate) != "*" {
			continue
		}
		return []Finding{{
			Level:    "error",
			Resource: "CORS_ORIGINS",
			Message: "contains *, and origins are compared exactly, so it matches no request at " +
				"all: a browser never sends an Origin of *. Every cross-origin request is " +
				"refused, including the ones from your own frontend",
			Fix: "list the real origins, scheme and port included: " +
				"CORS_ORIGINS=https://app.example.com,https://admin.example.com. " +
				"Origins can also be edited live in the admin under Security",
		}}
	}
	return nil
}

// Redis off in a deployment that has things which need it.
//
// REDIS_URL present and empty is a deliberate configuration, not a mistake:
// config.resolveRedisURL says so out loud at boot, and cache, jobs, the worker
// and cron all stay off. That is right on a laptop. In a deployment it means
// every email the app queues, every scheduled job and every cron entry does
// nothing, and nothing errors, because the queue was never asked to start.
func checkRedisForDeployment(p *project) []Finding {
	if !isDeployed(p) {
		return nil
	}
	url, declared := p.env["REDIS_URL"]
	if declared && strings.TrimSpace(url) != "" {
		return nil
	}
	if !declared && strings.TrimSpace(p.env["REDIS_HOST"]) != "" {
		return nil
	}

	// Only worth saying when the project actually has something that needs it.
	// A small API with no jobs and no cron is correct with Redis off.
	var wants []string
	for _, w := range []struct{ marker, name string }{
		{"asynq.", "background jobs"},
		{"cron.Schedule", "cron"},
		{"realtime.NewRedisBackplane", "the realtime backplane"},
		{"cache.New", "the response cache"},
	} {
		if strings.Contains(p.allGo, w.marker) {
			wants = append(wants, w.name)
		}
	}
	if len(wants) == 0 {
		return nil
	}

	return []Finding{{
		Level:    "warning",
		Resource: "REDIS_URL",
		Message: fmt.Sprintf("is empty while APP_ENV is %s, so Redis is off and %s will not "+
			"run. Nothing errors: the queue is never started, so a queued email or a scheduled "+
			"job is accepted and then silently dropped",
			envLabel(p), strings.Join(wants, ", ")),
		Fix: "set REDIS_URL to the deployment's Redis, for example " +
			"REDIS_URL=redis://default:<password>@redis:6379. Leave it empty only if you " +
			"mean to run without jobs, cron or cache",
	}}
}

// A storage driver naming a backend it has no credentials for.
//
// The upload path does not fail at boot: the driver is selected from
// STORAGE_DRIVER and the first upload is what discovers the bucket is "". So
// the symptom is a user picking a file and getting a 500, after the deploy
// went out green.
func checkStorageConfigured(p *project) []Finding {
	driver := strings.ToLower(strings.TrimSpace(p.env["STORAGE_DRIVER"]))
	if driver == "" {
		return nil
	}

	// Each driver, and the one key without which it cannot address anything.
	buckets := map[string]string{
		"s3":    "S3_BUCKET",
		"minio": "MINIO_BUCKET",
		"r2":    "R2_BUCKET",
		"b2":    "B2_BUCKET",
	}

	if driver == "local" {
		if !isDeployed(p) {
			return nil
		}
		return []Finding{{
			Level:    "warning",
			Resource: "STORAGE_DRIVER",
			Message: fmt.Sprintf("is local while APP_ENV is %s, so uploads are written to the "+
				"container filesystem. A redeploy replaces the container, and every file "+
				"uploaded since the last one is gone, with the database rows still pointing "+
				"at them", envLabel(p)),
			Fix: "either point STORAGE_DRIVER at an object store (s3, r2, b2, minio) or mount " +
				"a volume at the upload path and keep it across deploys",
		}}
	}

	key, known := buckets[driver]
	if !known {
		return []Finding{{
			Level:    "error",
			Resource: "STORAGE_DRIVER",
			Message: fmt.Sprintf("is %q, which is not a driver this project has. It falls "+
				"through to the default, so uploads do not go where the setting says", driver),
			Fix: "set STORAGE_DRIVER to one of: local, s3, minio, r2, b2",
		}}
	}
	if strings.TrimSpace(p.env[key]) != "" {
		return nil
	}
	return []Finding{{
		Level:    "error",
		Resource: "STORAGE_DRIVER",
		Message: fmt.Sprintf("is %s while %s is empty. Nothing fails at boot: the driver is "+
			"chosen from the environment and the first upload is what discovers there is no "+
			"bucket, so this ships green and 500s on somebody picking a file", driver, key),
		Fix: fmt.Sprintf("set %s, and the access key and secret beside it", key),
	}}
}

// The mail placeholder, still in place in a deployment.
//
// Every Grit project sends mail whether it meant to or not: password reset and
// email verification are built in. A Resend key that is still the example
// value means each of those is accepted by the API, queued, and fails in the
// worker, where nobody is looking. The user sees "check your email" and waits.
func checkMailConfigured(p *project) []Finding {
	if !isDeployed(p) {
		return nil
	}
	key := strings.TrimSpace(p.env["RESEND_API_KEY"])
	smtp := strings.TrimSpace(p.env["SMTP_HOST"])

	// A real SMTP host is a complete answer on its own.
	if smtp != "" && smtp != "localhost" && smtp != "127.0.0.1" && smtp != "mailhog" {
		return nil
	}
	// The placeholders the scaffold and .env.example ship.
	placeholder := key == "" ||
		strings.HasPrefix(key, "re_your") ||
		strings.Contains(strings.ToLower(key), "your_api_key") ||
		strings.Contains(strings.ToLower(key), "changeme")
	if !placeholder {
		return nil
	}

	return []Finding{{
		Level:    "warning",
		Resource: "mail",
		Message: fmt.Sprintf("has no provider configured while APP_ENV is %s: RESEND_API_KEY "+
			"is %s and SMTP_HOST is %s. Password reset and email verification are built in, so "+
			"each one is accepted by the API, queued, and fails in the worker where nobody is "+
			"watching. The person sees \"check your email\" and waits",
			envLabel(p), describeKey(key), describeHost(smtp)),
		Fix: "set RESEND_API_KEY to a real key, or point SMTP_HOST at your own relay. " +
			"grit mail preview renders the templates without sending anything",
	}}
}

// A plugin whose files are not all there.
//
// The lockfile is the record of exactly what an install wrote, and it is what
// `grit plugin remove` replays backwards. A file in it that is no longer on
// disk means the project is somewhere between installed and removed: a route
// the plugin mounted may reference a handler that is gone, which is a build
// failure, or a component may be missing, which is a blank screen.
//
// Only a MISSING file is reported. An edited one is not a defect: the hashes
// exist so `grit plugin update` can tell "you changed this" from "the plugin
// changed", and editing a plugin's file is allowed.
func checkPluginFilesPresent(p *project) []Finding {
	lock, err := plugin.LoadLock(p.root)
	if err != nil || lock == nil {
		return nil
	}

	var out []Finding
	for _, installed := range lock.Plugins {
		var missing []string
		for _, rel := range installed.Files {
			if _, statErr := os.Stat(filepath.Join(p.root, filepath.FromSlash(rel))); statErr != nil {
				missing = append(missing, rel)
			}
		}
		if len(missing) == 0 {
			continue
		}
		out = append(out, Finding{
			Level:    "error",
			Resource: installed.Name,
			Message: fmt.Sprintf("has %d file(s) in its lockfile that are not on disk, so this "+
				"project is halfway between installed and removed: %s",
				len(missing), listSome(missing, 3)),
			Fix: fmt.Sprintf("run grit plugin update %s to rewrite them, or grit plugin remove %s "+
				"to undo the install properly. Deleting a plugin's files by hand leaves its "+
				"injections behind", installed.Name, installed.Name),
		})
	}
	return out
}

// envLabel is APP_ENV as it should be quoted back to the reader, including
// when it is absent, which is the case that matters most.
func envLabel(p *project) string {
	if v := strings.TrimSpace(p.env["APP_ENV"]); v != "" {
		return v
	}
	return "unset (which config.Load reads as production)"
}

// describeKey says what is in a credential without printing it.
func describeKey(key string) string {
	if key == "" {
		return "empty"
	}
	return "still the placeholder"
}

func describeHost(host string) string {
	if host == "" {
		return "empty"
	}
	return host
}

// listSome names up to n items and counts the rest, so a finding about forty
// files is still one line.
func listSome(items []string, n int) string {
	if len(items) <= n {
		return strings.Join(items, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(items[:n], ", "), len(items)-n)
}
