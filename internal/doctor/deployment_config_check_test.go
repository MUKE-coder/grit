package doctor

import (
	"strings"
	"testing"
)

// These five checks read the deployment's configuration rather than its code,
// so every case here goes through the real run() harness instead of building a
// project struct by hand. That costs a little speed and buys the one thing a
// hand-built struct cannot prove: that the check is actually registered in
// checks and therefore actually runs. A check nobody calls passes every unit
// test it has.

// env returns the clean project's .env with one assignment replaced. The
// fixture's .env is a block of real settings, and a test that wrote its own
// would be testing a project no generator produces.
func env(t *testing.T, replacements ...string) string {
	t.Helper()
	if len(replacements)%2 != 0 {
		t.Fatalf("env wants pairs, got %d argument(s)", len(replacements))
	}
	out := cleanProject()[".env"]
	for i := 0; i < len(replacements); i += 2 {
		old, next := replacements[i], replacements[i+1]
		if !strings.Contains(out, old) {
			// Without this the test would quietly assert nothing: the
			// replacement would be a no-op and the project would stay clean.
			t.Fatalf("the clean .env does not contain %q, so this edit changes nothing", old)
		}
		out = strings.Replace(out, old, next, 1)
	}
	return out
}

// deployed is the clean .env turned into a deployment, with everything these
// checks ask about answered correctly. Each case below breaks exactly one of
// those answers, which is how a finding is attributed to the thing it is about.
func deployed(t *testing.T) string {
	t.Helper()
	return env(t,
		"APP_ENV=development", "APP_ENV=production",
		"REDIS_HOST=localhost", "REDIS_URL=redis://default:s3cret@redis:6379",
	) + `RESEND_API_KEY=re_9fQ2mK7xL4pN8vB1cD6hJ3sT5wY0zA2e
STORAGE_DRIVER=s3
S3_BUCKET=shop-uploads
`
}

// queues plants something that needs Redis, as a file under internal/ so it
// reaches p.allGo the way a real project's worker does.
func queues() map[string]string {
	return map[string]string{
		"apps/api/internal/jobs/worker.go": "package jobs\n\n" +
			"func Mount() { asynq.NewServer(redisOpt, asynq.Config{}) }\n",
	}
}

// The half that decides whether anybody leaves these five switched on. A
// deployment that has answered every question must produce nothing.
//
// This is a different test from TestACorrectProjectHasNothingToReport, and the
// difference is the whole reason it exists: the clean fixture is
// APP_ENV=development, so three of these five short-circuit on it and that test
// proves nothing about them.
func TestACorrectDeploymentHasNothingToReport(t *testing.T) {
	changes := queues()
	changes[".env"] = deployed(t)
	report := run(t, changes)

	for _, check := range deploymentChecks {
		if found := fired(report, check); len(found) != 0 {
			t.Errorf("%s fired on a correct deployment: %+v", check, found)
		}
	}
}

// deploymentChecks is the five, named once. Spelled out rather than derived
// from checks, so a renamed check breaks this list instead of silently
// emptying the loop above.
var deploymentChecks = []string{
	"cors-origin-wildcard",
	"redis-off-in-deployment",
	"storage-not-configured",
	"mail-not-configured",
	"plugin-file-missing",
}

// Assert the precondition, because the test above is exactly the shape that
// passes for the wrong reason: if deployed() stopped reading as a deployment,
// three of the five would skip and the loop would find nothing either way.
func TestTheDeployedFixtureReallyReadsAsADeployment(t *testing.T) {
	// Break every answer at once. If the fixture is a deployment, this must
	// produce the three env-gated findings; if it is not, it produces none.
	report := run(t, mergeChanges(queues(), map[string]string{
		".env": strings.NewReplacer(
			"REDIS_URL=redis://default:s3cret@redis:6379", "REDIS_URL=",
			"RESEND_API_KEY=re_9fQ2mK7xL4pN8vB1cD6hJ3sT5wY0zA2e", "RESEND_API_KEY=",
			"S3_BUCKET=shop-uploads", "S3_BUCKET=",
		).Replace(deployed(t)),
	}))

	for _, check := range []string{"redis-off-in-deployment", "mail-not-configured", "storage-not-configured"} {
		if len(fired(report, check)) != 1 {
			t.Errorf("%s did not fire on a deployment with nothing configured, so the fixture "+
				"is not being read as a deployment and the correct-deployment test asserts nothing", check)
		}
	}
}

func mergeChanges(base, extra map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

// A wildcard origin matches nothing, because origins are compared exactly. So
// it is an error, and it is an error on a laptop too: the frontend cannot reach
// its own API there either.
func TestAWildcardOriginIsRefusedInEveryEnvironment(t *testing.T) {
	for _, tc := range []struct {
		name, origins string
	}{
		{"on its own", "CORS_ORIGINS=*"},
		{"at the end of a list", "CORS_ORIGINS=https://app.example.com,*"},
		{"with spaces around it", "CORS_ORIGINS=https://app.example.com, * ,https://admin.example.com"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := run(t, map[string]string{".env": cleanProject()[".env"] + tc.origins + "\n"})
			found := fired(report, "cors-origin-wildcard")
			if len(found) != 1 || found[0].Level != "error" {
				t.Fatalf("want one error, got %+v", found)
			}
			if !strings.Contains(found[0].Fix, "CORS_ORIGINS=https://") {
				t.Errorf("the fix should show the real form, got %q", found[0].Fix)
			}
		})
	}
}

// The near miss: a real origin list, and an origin that merely contains a star.
func TestRealOriginsAreNotFlagged(t *testing.T) {
	for _, origins := range []string{
		"CORS_ORIGINS=https://app.example.com",
		"CORS_ORIGINS=https://app.example.com,https://admin.example.com",
		// Not a wildcard entry: a hostname that happens to carry one. The check
		// must compare the whole entry, not search the string.
		"CORS_ORIGINS=https://*.example.com",
	} {
		t.Run(origins, func(t *testing.T) {
			report := run(t, map[string]string{".env": cleanProject()[".env"] + origins + "\n"})
			if found := fired(report, "cors-origin-wildcard"); len(found) != 0 {
				t.Fatalf("fired on %s: %+v", origins, found)
			}
		})
	}
}

// Redis off in a deployment that queues: nothing errors, so nothing is noticed.
func TestRedisOffInADeploymentThatQueues(t *testing.T) {
	report := run(t, mergeChanges(queues(), map[string]string{
		".env": strings.Replace(deployed(t), "REDIS_URL=redis://default:s3cret@redis:6379", "REDIS_URL=", 1),
	}))

	found := fired(report, "redis-off-in-deployment")
	if len(found) != 1 || found[0].Level != "warning" {
		t.Fatalf("want one warning, got %+v", found)
	}
	if !strings.Contains(found[0].Message, "background jobs") {
		t.Errorf("the finding should name what will not run, got %q", found[0].Message)
	}
}

// A deployment with no jobs, no cron, no cache and no backplane is correct with
// Redis off, and saying otherwise is the kind of finding that gets a linter
// turned off.
func TestRedisOffWithNothingThatNeedsIt(t *testing.T) {
	report := run(t, map[string]string{
		".env": strings.Replace(deployed(t), "REDIS_URL=redis://default:s3cret@redis:6379", "REDIS_URL=", 1),
	})
	if found := fired(report, "redis-off-in-deployment"); len(found) != 0 {
		t.Fatalf("fired on a project with nothing that needs Redis: %+v", found)
	}
}

// Redis off on somebody's laptop is the documented way to run without it.
func TestRedisOffOnALaptopIsFine(t *testing.T) {
	report := run(t, mergeChanges(queues(), map[string]string{
		".env": env(t, "REDIS_HOST=localhost", "REDIS_URL="),
	}))
	if found := fired(report, "redis-off-in-deployment"); len(found) != 0 {
		t.Fatalf("fired on APP_ENV=development: %+v", found)
	}
}

// Each object-store driver, and the one key without which it cannot address
// anything. The failure is a 500 on a user picking a file, after a green deploy.
func TestAStorageDriverWithNoBucket(t *testing.T) {
	for driver, key := range map[string]string{
		"s3":    "S3_BUCKET",
		"minio": "MINIO_BUCKET",
		"r2":    "R2_BUCKET",
		"b2":    "B2_BUCKET",
	} {
		t.Run(driver, func(t *testing.T) {
			report := run(t, map[string]string{
				".env": cleanProject()[".env"] + "STORAGE_DRIVER=" + driver + "\n" + key + "=\n",
			})
			found := fired(report, "storage-not-configured")
			if len(found) != 1 || found[0].Level != "error" {
				t.Fatalf("want one error, got %+v", found)
			}
			if !strings.Contains(found[0].Message, key) {
				t.Errorf("the finding should name %s, got %q", key, found[0].Message)
			}
		})
	}
}

// A bucket that is set is a complete answer, in any environment.
func TestAConfiguredStorageDriverIsNotFlagged(t *testing.T) {
	report := run(t, map[string]string{
		".env": cleanProject()[".env"] + "STORAGE_DRIVER=r2\nR2_BUCKET=shop-uploads\n",
	})
	if found := fired(report, "storage-not-configured"); len(found) != 0 {
		t.Fatalf("fired on a configured driver: %+v", found)
	}
}

// A driver that does not exist falls through to the default, so uploads go
// somewhere other than where the setting says.
func TestAnUnknownStorageDriver(t *testing.T) {
	report := run(t, map[string]string{
		".env": cleanProject()[".env"] + "STORAGE_DRIVER=gcs\n",
	})
	found := fired(report, "storage-not-configured")
	if len(found) != 1 || found[0].Level != "error" {
		t.Fatalf("want one error, got %+v", found)
	}
	if !strings.Contains(found[0].Fix, "local, s3, minio, r2, b2") {
		t.Errorf("the fix should list the drivers that exist, got %q", found[0].Fix)
	}
}

// Local disk in a deployment: a redeploy replaces the container and the rows
// still point at files that are gone. A warning, not an error, because a
// mounted volume makes it correct and doctor cannot see the volume.
func TestLocalStorageInADeployment(t *testing.T) {
	report := run(t, map[string]string{".env": deployed(t) + "STORAGE_DRIVER=local\n"})
	found := fired(report, "storage-not-configured")
	if len(found) != 1 || found[0].Level != "warning" {
		t.Fatalf("want one warning, got %+v", found)
	}
	if !strings.Contains(found[0].Fix, "volume") {
		t.Errorf("the fix should mention the volume, got %q", found[0].Fix)
	}
}

// Local disk on a laptop is the documented quick start.
func TestLocalStorageOnALaptopIsFine(t *testing.T) {
	report := run(t, map[string]string{".env": cleanProject()[".env"] + "STORAGE_DRIVER=local\n"})
	if found := fired(report, "storage-not-configured"); len(found) != 0 {
		t.Fatalf("fired on local storage in development: %+v", found)
	}
}

// Password reset and email verification are built in, so a deployment always
// sends mail whether it meant to or not.
func TestMailNotConfiguredInADeployment(t *testing.T) {
	for _, tc := range []struct{ name, key string }{
		{"no key at all", "RESEND_API_KEY="},
		{"the scaffold placeholder", "RESEND_API_KEY=re_your_api_key_here"},
		{"somebody's changeme", "RESEND_API_KEY=changeme"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report := run(t, map[string]string{
				".env": strings.Replace(deployed(t),
					"RESEND_API_KEY=re_9fQ2mK7xL4pN8vB1cD6hJ3sT5wY0zA2e", tc.key, 1),
			})
			found := fired(report, "mail-not-configured")
			if len(found) != 1 || found[0].Level != "warning" {
				t.Fatalf("want one warning, got %+v", found)
			}
			// The credential must never be echoed back, even a placeholder one:
			// the habit is what matters, because the same line prints a real key
			// the day somebody sets one that merely looks wrong.
			if value := strings.TrimPrefix(tc.key, "RESEND_API_KEY="); value != "" &&
				strings.Contains(found[0].Message, value) {
				t.Errorf("the finding printed the key itself: %q", found[0].Message)
			}
		})
	}
}

// A real SMTP relay is a complete answer on its own, with no Resend key.
func TestAnSMTPRelayIsEnoughForMail(t *testing.T) {
	report := run(t, map[string]string{
		".env": strings.Replace(deployed(t),
			"RESEND_API_KEY=re_9fQ2mK7xL4pN8vB1cD6hJ3sT5wY0zA2e",
			"RESEND_API_KEY=\nSMTP_HOST=smtp.example.com", 1),
	})
	if found := fired(report, "mail-not-configured"); len(found) != 0 {
		t.Fatalf("fired with a real relay configured: %+v", found)
	}
}

// Mailhog is the local relay the compose file starts, so it is not an answer
// for a deployment: mail "sent" there goes to a web UI nobody is watching.
func TestMailhogIsNotAMailProvider(t *testing.T) {
	for _, host := range []string{"localhost", "127.0.0.1", "mailhog"} {
		t.Run(host, func(t *testing.T) {
			report := run(t, map[string]string{
				".env": strings.Replace(deployed(t),
					"RESEND_API_KEY=re_9fQ2mK7xL4pN8vB1cD6hJ3sT5wY0zA2e",
					"RESEND_API_KEY=\nSMTP_HOST="+host, 1),
			})
			if found := fired(report, "mail-not-configured"); len(found) != 1 {
				t.Fatalf("want one warning for SMTP_HOST=%s, got %+v", host, found)
			}
		})
	}
}

// A lockfile naming a file that is not on disk: the project is somewhere
// between installed and removed, which is a build failure or a blank screen.
func TestAPluginFileIsMissing(t *testing.T) {
	report := run(t, map[string]string{
		".grit/plugins.lock.json": `{"version":1,"plugins":[{"name":"webhooks","version":"1.0.0",` +
			`"files":["apps/api/internal/webhooks/sender.go","apps/admin/app/webhooks/page.tsx"]}]}`,
		// Only one of the two is written.
		"apps/api/internal/webhooks/sender.go": "package webhooks\n",
	})

	found := fired(report, "plugin-file-missing")
	if len(found) != 1 || found[0].Level != "error" {
		t.Fatalf("want one error, got %+v", found)
	}
	if found[0].Resource != "webhooks" {
		t.Errorf("the finding should name the plugin, got %q", found[0].Resource)
	}
	if !strings.Contains(found[0].Message, "apps/admin/app/webhooks/page.tsx") {
		t.Errorf("the finding should name the missing file, got %q", found[0].Message)
	}
	// Naming the file that IS there would send the reader to the wrong place.
	if strings.Contains(found[0].Message, "sender.go") {
		t.Errorf("the finding named a file that is present: %q", found[0].Message)
	}
}

// Every file present is the normal state, and so is no lockfile at all.
func TestAPluginWithAllItsFilesIsNotFlagged(t *testing.T) {
	report := run(t, map[string]string{
		".grit/plugins.lock.json": `{"version":1,"plugins":[{"name":"webhooks","version":"1.0.0",` +
			`"files":["apps/api/internal/webhooks/sender.go"]}]}`,
		"apps/api/internal/webhooks/sender.go": "package webhooks\n",
	})
	if found := fired(report, "plugin-file-missing"); len(found) != 0 {
		t.Fatalf("fired on a complete install: %+v", found)
	}
}

// An EDITED plugin file is not a defect. The hashes exist precisely so
// grit plugin update can tell "you changed this" from "the plugin changed", and
// a doctor that complains about an edit would be arguing with that design.
func TestAnEditedPluginFileIsNotAFinding(t *testing.T) {
	report := run(t, map[string]string{
		".grit/plugins.lock.json": `{"version":1,"plugins":[{"name":"webhooks","version":"1.0.0",` +
			`"files":["apps/api/internal/webhooks/sender.go"],` +
			`"file_hashes":{"apps/api/internal/webhooks/sender.go":"0000000000000000000000000000000000000000000000000000000000000000"}}]}`,
		"apps/api/internal/webhooks/sender.go": "package webhooks\n\n// edited by hand\n",
	})
	if found := fired(report, "plugin-file-missing"); len(found) != 0 {
		t.Fatalf("fired on an edited file: %+v", found)
	}
}

// The CI case, and the reason isDeployed stats .env first. The file is
// gitignored, so a checkout has none, and without the guard every one of these
// would fire on every CI run with nothing to say.
func TestAProjectWithNoEnvFileIsSilent(t *testing.T) {
	report := run(t, mergeChanges(queues(), map[string]string{
		".env": "", // an empty body deletes the file
	}))
	for _, check := range []string{"redis-off-in-deployment", "mail-not-configured"} {
		if found := fired(report, check); len(found) != 0 {
			t.Errorf("%s fired on a checkout with no .env: %+v", check, found)
		}
	}
}

// The deliberate departure, and the reason it is worth a test of its own: an
// ABSENT APP_ENV counts as deployed, because the generated config.Load reads
// getEnv("APP_ENV", "production"). A project that never sets it IS production
// at runtime, so reading the gap as "development" would be silent on exactly
// the deployment most likely to have nothing configured.
func TestAnAbsentAppEnvCountsAsDeployed(t *testing.T) {
	withoutAppEnv := strings.Replace(deployed(t), "APP_ENV=production\n", "", 1)
	if strings.Contains(withoutAppEnv, "APP_ENV") {
		t.Fatal("APP_ENV is still in the fixture, so this case tests nothing")
	}

	report := run(t, mergeChanges(queues(), map[string]string{
		".env": strings.Replace(withoutAppEnv, "REDIS_URL=redis://default:s3cret@redis:6379", "REDIS_URL=", 1),
	}))

	found := fired(report, "redis-off-in-deployment")
	if len(found) != 1 {
		t.Fatalf("want one warning with APP_ENV absent, got %+v", found)
	}
	// And it must say so, rather than quoting an empty value back at the reader.
	if !strings.Contains(found[0].Message, "unset") {
		t.Errorf("the finding should say APP_ENV is unset, got %q", found[0].Message)
	}
}

// The three predicates that were already here read APP_ENV the other way, and
// this is what that cost. checkDatabaseProvider returned nil unless APP_ENV was
// exactly "production", so a deployment that never set it, or set it to
// staging, kept every row in RAM and doctor said nothing. Studio and the
// default credentials graded the same finding a warning instead of an error for
// the same reason.
//
// Each case here failed before the predicates moved to isDeployed.
func TestTheProductionPredicatesReachEveryDeployment(t *testing.T) {
	memory := func(appEnv string) map[string]string {
		body := cleanProject()[".env"]
		if appEnv == "" {
			body = strings.Replace(body, "APP_ENV=development\n", "", 1)
		} else {
			body = strings.Replace(body, "APP_ENV=development", "APP_ENV="+appEnv, 1)
		}
		return map[string]string{".env": body + "DB_PROVIDER=memory\n"}
	}

	for _, tc := range []struct{ name, appEnv string }{
		{"absent, which config.Load reads as production", ""},
		{"staging", "staging"},
		{"production", "production"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			found := fired(run(t, memory(tc.appEnv)), "database-not-durable")
			if len(found) != 1 || found[0].Level != "error" {
				t.Fatalf("want one error for an in-memory database, got %+v", found)
			}
		})
	}

	// And still quiet on a laptop, which is where memory is the right answer.
	if found := fired(run(t, memory("development")), "database-not-durable"); len(found) != 0 {
		t.Fatalf("fired in development: %+v", found)
	}
}

// The grading half of the same fix: a deployment that never set APP_ENV got a
// warning where it should have had an error, on a dashboard that can edit every
// table.
func TestStudioDefaultPasswordIsAnErrorWithAppEnvAbsent(t *testing.T) {
	body := strings.Replace(cleanProject()[".env"], "APP_ENV=development\n", "", 1)
	body = strings.Replace(body, "GORM_STUDIO_PASSWORD=9d2b7e6053f1a8c4", "GORM_STUDIO_PASSWORD=studio", 1)

	found := fired(run(t, map[string]string{".env": body}), "studio-unprotected")
	if len(found) != 1 || found[0].Level != "error" {
		t.Fatalf("want one error with APP_ENV absent, got %+v", found)
	}
}
