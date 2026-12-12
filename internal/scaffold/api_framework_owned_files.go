package scaffold

import (
	"fmt"
	"path/filepath"
	"strings"
)

// writeFrameworkOwnedFiles writes the code the framework owns.
//
// These are not your files. Nothing generates them, nothing in a resource
// definition describes them, and they only make sense as a set: the webhook
// model, the receiver that fills it and the dispatch package all read the same
// columns by name.
//
// They live in their own function because they have to travel on upgrade. A
// framework fix that changes a constraint or a field type is useless if half
// the cluster stays at the version the project was scaffolded with,
// and the failure is quiet: the code compiles, the migration reports nothing
// to do, and the constraint everything assumes is simply absent. That is
// exactly how webhook deduplication spent several versions being decoration.
//
// Your own models, in the same package, are never touched by this. So is
// models/user.go, which holds the registry people add to. The API key model
// is not here either: it travels with its seeder in writeMigrateSeedFiles,
// because the two break each other when they drift apart.
//
// writeFile is manifest-guarded, so a file someone has edited is reported as a
// conflict rather than overwritten.
func writeFrameworkOwnedFiles(root string, opts Options) error {
	apiRoot := opts.APIRoot(root)
	module := opts.Module()

	files := map[string]string{
		// The password rules. Framework-owned: the four rules, their wording and
		// the checklist the admin draws are all Grit's, and a project that edits
		// them is editing the wrong file.
		//
		// It was written at scaffold time only, so when the rules gained bcrypt's
		// 72-byte ceiling every existing project kept answering 500 for a long
		// passphrase, which is the error the ceiling exists to prevent.
		// The uploads table. Here, and not in writeAPIFiles, because its derived
		// column is read by internal/files and by models/erasable.go, which
		// both DO travel on upgrade: leaving the model behind gave an upgraded
		// project a lifecycle package referring to a field its own model does
		// not declare, which is a build failure rather than a missing fix.
		//
		// Columns only. The registry people add to is models/user.go.
		filepath.Join(apiRoot, "internal", "models", "upload.go"): apiUploadModelGo(),

		filepath.Join(apiRoot, "internal", "password", "password.go"): apiPasswordRulesGo(),
		filepath.Join(apiRoot, "internal", "password", "breach.go"):   apiPasswordBreachGo(),
		filepath.Join(apiRoot, "internal", "services", "jwtkeys.go"):  apiJWTKeysGo(),
		filepath.Join(apiRoot, "internal", "handlers", "jwks.go"):     apiJWKSHandlerGo(),

		// The webhook cluster. The model, the receiver that builds it and the
		// dispatch package all read the same columns, so upgrading one without
		// the others gives a project that does not compile: the receiver
		// assigning a string to a *string is how this was found.
		filepath.Join(apiRoot, "internal", "models", "webhook_event.go"): apiWebhookEventModelGo(),
		filepath.Join(apiRoot, "internal", "handlers", "webhooks.go"):    apiWebhooksHandlerGo(),
		filepath.Join(apiRoot, "internal", "webhooks", "webhooks.go"):    apiWebhooksGo(),
		// Public form sharing: the handler, its service and the two models, as one
		// set. Written once at scaffold time until v3.345.0, so the submission
		// count that lost a submission whenever two visitors posted together would
		// have been fixed for new projects only.
		filepath.Join(apiRoot, "internal", "models", "form_share.go"):      formShareModelGo(),
		filepath.Join(apiRoot, "internal", "models", "form_submission.go"): formSubmissionModelGo(),
		filepath.Join(apiRoot, "internal", "handlers", "form_share.go"):    formShareHandlerGo(),
		filepath.Join(apiRoot, "internal", "services", "form_share.go"):    apiFormShareServiceGo(),

		// Starting up: binding the port before anything else runs, and taking
		// it back in development from a previous build that should have exited
		// and did not. On Windows that is not air's to fix (grit#110).
		filepath.Join(apiRoot, "internal", "devserver", "devserver.go"): apiDevServerGo(),

		// Test factories for the framework's own models. `grit generate
		// resource X --fields "...:belongs_to:User"` emits
		// `factory.CreateUser(t, db)`, and factories are generated per
		// resource, so User's and Upload's were never written by anything:
		// every such resource produced a test package that refused to build.
		filepath.Join(apiRoot, "internal", "factory", "factory.go"): apiFactoryCounterGo(),
		filepath.Join(apiRoot, "internal", "factory", "user.go"):    apiUserFactoryGo(),
		filepath.Join(apiRoot, "internal", "factory", "upload.go"):  apiUploadFactoryGo(),

		// The audit tables' read side: the request log, the semantic feed and the
		// OCSF export a collector polls, which had a query each in three handlers.
		// Writing to them stays with the LogX functions.
		filepath.Join(apiRoot, "internal", "services", "activity_reads.go"): apiActivityReadsServiceGo(),
		filepath.Join(apiRoot, "internal", "handlers", "activity.go"):       apiActivityHandlerGo(),
		filepath.Join(apiRoot, "internal", "handlers", "user_activity.go"):  userActivityHandlerGo(),
		filepath.Join(apiRoot, "internal", "handlers", "ocsf.go"):           apiOCSFHandlerGo(),

		// The auth endpoints that read or write one account: the provider callback,
		// the password reset, the verification resend and the recovery contacts.
		// Here since v3.347.0, when they stopped running those queries themselves,
		// because a fix in any of them reached new projects only.
		filepath.Join(apiRoot, "internal", "handlers", "auth_oauth.go"):              apiAuthOAuthGo(),
		filepath.Join(apiRoot, "internal", "handlers", "auth_password_reset.go"):     apiAuthPasswordResetGo(),
		filepath.Join(apiRoot, "internal", "handlers", "auth_email_verification.go"): apiAuthEmailVerificationGo(),
		filepath.Join(apiRoot, "internal", "handlers", "recovery.go"):                recoveryHandlerGo(),

		// Failed-login counting and the admin unlock. Here since v3.346.0, when the
		// counters became AuthService's: an existing project that kept this file
		// would keep its own copy of the three writes the second factor shares.
		filepath.Join(apiRoot, "internal", "handlers", "auth_lockout.go"): apiAuthLockoutGo(),

		// The offline sync protocol's row store, which its handler stopped
		// querying directly in v3.346.0.
		filepath.Join(apiRoot, "internal", "services", "sync.go"): apiSyncServiceGo(),

		// And the push/pull handler itself. The store was owned here and the
		// handler was not, so a correctness fix in the protocol reached new
		// projects only: every sync update left the row's version unchanged,
		// which made conflict detection inert, and no existing project would
		// ever have got the fix. The tests beside it are the regression.
		filepath.Join(apiRoot, "internal", "handlers", "sync.go"): apiSyncHandlerGo(),

		// The sync package the handler above calls into, in the same set and
		// for that reason alone.
		//
		// It was written to new projects only. The handler travels, so adding
		// Policy.Writable() for read_only would have delivered a handler
		// calling a method the project's own package does not declare, and
		// every upgraded project with offline sync would have stopped
		// compiling (grit#210). The policy constants and the handler that
		// reads them are one cluster.
		//
		// TestEveryOwnedImportIsDeliveredToo did not catch it, because
		// "internal/sync" was on its allowlist as a package every project
		// already has. True, and not the question: an owned file calling into
		// a package needs that package REFRESHED, not merely present.
		filepath.Join(apiRoot, "internal", "sync", "registry.go"):              apiSyncRegistryGo(),
		filepath.Join(apiRoot, "internal", "sync", "policy.go"):                apiSyncPolicyGo(),
		filepath.Join(apiRoot, "internal", "sync", "softdelete.go"):            syncSoftDeleteGo(),
		filepath.Join(apiRoot, "internal", "handlers", "sync_version_test.go"): apiSyncVersionTestGo(),
		filepath.Join(apiRoot, "internal", "handlers", "sync_pull_test.go"):    apiSyncPullTestGo(),

		// The four states /api/health answers in, and the registry a plugin adds
		// its own probe to. Here rather than in the API map because routes.go is
		// repaired in place on upgrade, and a repair that writes health.OK into a
		// project without the package is a project that does not compile.
		// Running something at most once for a key, and the table that records
		// it. Framework-owned because the failure it prevents is the same in
		// every project, and because a fix to the claim-then-release order has
		// to reach a project that already has a sweep built on it.
		filepath.Join(apiRoot, "internal", "notify", "notify.go"):             apiNotifyGo(),
		filepath.Join(apiRoot, "internal", "notify", "notify_test.go"):        apiNotifyTestGo(),
		filepath.Join(apiRoot, "internal", "models", "notification_claim.go"): apiNotificationClaimModelGo(),

		filepath.Join(apiRoot, "internal", "health", "health.go"):      apiHealthGo(),
		filepath.Join(apiRoot, "internal", "health", "health_test.go"): apiHealthTestGo(),

		// /healthz and /readyz, which are not /api/health. That one is a
		// dashboard for a person; these two are a machine deciding what to do
		// with this replica, several times a minute, and the right answers
		// differ: liveness touches no dependency, because the response to a
		// failed liveness probe is to kill the container, and readiness gates
		// on the database alone, because taking the last replica out of
		// rotation over a Redis blip turns a degraded service into an outage.
		// Framework-owned, so the rule travels and an upgraded project does not
		// keep a readiness probe from before anybody thought about it.
		filepath.Join(apiRoot, "internal", "routes", "probes_routes.go"):      tmpl("api/routes/probes_routes.go"),
		filepath.Join(apiRoot, "internal", "routes", "probes_routes_test.go"): tmpl("api/routes/probes_routes_test.go"),

		// llms.txt and llms-full.txt, which an agent pointed at a running service
		// reads before it calls anything. Here for the reason health is: routes.go
		// is repaired in place, and a repair that mounts a package the project has
		// not got is a project that does not compile.
		filepath.Join(apiRoot, "internal", "llms", "llms.go"):      apiLLMSGo(),
		filepath.Join(apiRoot, "internal", "llms", "llms_test.go"): apiLLMSTestGo(),

		// What each route demands of a caller. The table beside this is
		// generated from routes.go after the files are written, because the
		// running process cannot work it out: gin's RouteInfo carries a route's
		// last handler and nothing about the middleware in front of it.
		filepath.Join(apiRoot, "internal", "access", "access.go"): apiAccessGo(),

		// The shared test setup and assertions. Framework-owned so an upgrade
		// delivers a new assertion to a project that already has tests, and so a
		// generated resource's test can rely on it existing.
		// Policies: rules about a record and a user together, which neither
		// the permission catalogue nor the owner column can express.
		// OpenTelemetry. Inert until OTEL_EXPORTER_OTLP_ENDPOINT is set, and
		// framework-owned so an existing project gets it from an upgrade.
		filepath.Join(apiRoot, "internal", "tracing", "tracing.go"):    apiTracingGo(),
		filepath.Join(apiRoot, "internal", "tracing", "middleware.go"): apiTracingMiddlewareGo(),

		// The SSE fallback for platforms that do not pass a WebSocket upgrade
		// through. Framework-owned so an upgrade delivers it.
		filepath.Join(apiRoot, "internal", "handlers", "realtime_sse.go"): apiRealtimeSSEGo(),

		// The realtime origin rule and connection caps, which realtime_sse.go
		// above calls into. One set with it: the SSE handler is rewritten on
		// every upgrade, so a guard.go left at the version the project was
		// scaffolded with is a file that does not compile. It was written at
		// scaffold time only until v3.479.0, and moving the origin list onto the
		// hub is what found that: the new SSE handler called a method the old
		// guard.go did not have, and `grit upgrade` ended on
		// "h.Hub.CheckOrigin undefined".
		filepath.Join(apiRoot, "internal", "realtime", "guard.go"):      apiRealtimeGuardGo(),
		filepath.Join(apiRoot, "internal", "realtime", "guard_test.go"): apiRealtimeGuardTestGo(),

		// Refresh, rotation replay, the grace window and Logout in both its
		// shapes. Framework-owned and in this set rather than written once at
		// scaffold time, because every one of these paths has had a bug fixed
		// in it since and an existing project is where those bugs live
		// (grit#163).
		filepath.Join(apiRoot, "internal", "handlers", "auth_session_test.go"): apiAuthSessionTestGo(),
		filepath.Join(apiRoot, "internal", "middleware", "auth_test.go"):       apiAuthMiddlewareTestGo(),

		filepath.Join(apiRoot, "internal", "authz", "gate.go"):      apiGateGo(),
		filepath.Join(apiRoot, "internal", "authz", "gate_test.go"): apiGateTestGo(),

		filepath.Join(apiRoot, "internal", "testkit", "testkit.go"): apiTestKitGo(),
		filepath.Join(apiRoot, "internal", "testkit", "http.go"):    apiTestKitHTTPGo(),

		// The settings registry and its store. Here since v3.623.0, and they
		// had to move because grit#325 put new code in both: CurrencyCode,
		// CheckEnv and the EnvWins branch of the resolution order. Without
		// this an upgraded project would have had a defaults.go declaring
		// Validate: CurrencyCode() against a registry that does not define
		// it, which is a build failure rather than a missing fix.
		//
		// internal/settings/defaults.go is deliberately NOT here. That one is
		// the developer's file, they are invited to add their own settings to
		// it, and repairSettingsCurrency edits it surgically instead. It also
		// uses {{PROJECT}}, which this writer does not substitute.
		filepath.Join(apiRoot, "internal", "settings", "settings.go"): apiSettingsRegistryGo(),
		filepath.Join(apiRoot, "internal", "settings", "store.go"):    apiSettingsStoreGo(),

		filepath.Join(apiRoot, "internal", "services", "webhook_event.go"):            apiWebhookEventServiceGo(),
		filepath.Join(apiRoot, "internal", "services", "webhook_event_test.go"):       apiWebhookEventServiceTestGo(),
		filepath.Join(apiRoot, "internal", "webhooks", "dedup_test.go"):               apiWebhookDedupTestGo(),
		filepath.Join(apiRoot, "internal", "webhooks", "secret_test.go"):              apiWebhookSecretTestGo(),
		filepath.Join(apiRoot, "internal", "handlers", "webhooks_redelivery_test.go"): apiWebhookRedeliveryTestGo(),
		filepath.Join(apiRoot, "internal", "services", "oauth_hooks.go"):              apiOAuthHooksGo(),
		filepath.Join(apiRoot, "internal", "services", "sso_hooks.go"):                apiSSOHooksGo(),
		filepath.Join(apiRoot, "internal", "services", "oauth_hooks_test.go"):         apiOAuthHooksTestGo(),
		filepath.Join(apiRoot, "internal", "services", "sso_hooks_test.go"):           apiSSOHooksTestGo(),

		filepath.Join(apiRoot, "internal", "models", "outbox_message.go"): apiOutboxModelGo(),

		// Sagas: the engine, its tests, and the two tables. A set like the
		// webhook cluster, and here rather than in the API map for the reason
		// the outbox model is: a fix to the engine that reached new projects
		// only would be no fix at all for the one app that has money moving
		// through it.
		filepath.Join(apiRoot, "internal", "saga", "saga.go"):                apiSagaGo(),
		filepath.Join(apiRoot, "internal", "saga", "saga_test.go"):           apiSagaTestGo(),
		filepath.Join(apiRoot, "internal", "models", "saga_run.go"):          apiSagaModelsGo(),
		filepath.Join(apiRoot, "internal", "services", "saga.go"):            apiSagaServiceGo(),
		filepath.Join(apiRoot, "internal", "services", "saga_test.go"):       apiSagaServiceTestGo(),
		filepath.Join(apiRoot, "internal", "handlers", "saga.go"):            apiSagaHandlerGo(),
		filepath.Join(apiRoot, "internal", "handlers", "routes_explorer.go"): apiRouteExplorerHandlerGo(),

		// The migration history, and the rollback computed from it. Here rather
		// than with cmd/migrate because an existing project needs the package
		// before its rewritten cmd/migrate can import it: split across the two
		// sets, grit upgrade would deliver a main.go importing a package that
		// never arrived.
		filepath.Join(apiRoot, "internal", "migrate", "history.go"):      apiMigrateHistoryGo(),
		filepath.Join(apiRoot, "internal", "migrate", "history_test.go"): apiMigrateHistoryTestGo(),

		// The plan: what AutoMigrate would change, worked out without changing
		// anything. Beside history.go because it reuses Snapshot and Diff from
		// it, so a plan and the run it describes cannot disagree about what
		// counts as a change.
		filepath.Join(apiRoot, "internal", "migrate", "plan.go"):      apiMigratePlanGo(),
		filepath.Join(apiRoot, "internal", "migrate", "plan_test.go"): apiMigratePlanTestGo(),

		// Checked-in SQL pairs, for the five changes AutoMigrate cannot make
		// (grit#162). One set with cmd/migrate, which imports the embedded
		// directory: deliver the runner without the package and the tool does
		// not compile.
		filepath.Join(apiRoot, "internal", "migrate", "sql.go"):      apiMigrateSQLGo(),
		filepath.Join(apiRoot, "internal", "migrate", "sql_test.go"): apiMigrateSQLTestGo(),
		filepath.Join(apiRoot, "migrations", "migrations.go"):        apiMigrationsPackageGo(),
		filepath.Join(apiRoot, "migrations", "README.md"):            apiMigrationsReadme(),

		// The actor on the context, which generated services scope owned rows
		// by. A new file beside authz.go, so a project whose authz.go was
		// edited still gets it.
		filepath.Join(apiRoot, "internal", "authz", "actor.go"):      authzActorGo(),
		filepath.Join(apiRoot, "internal", "authz", "actor_test.go"): authzActorTestGo(),

		// The registry actor.go imports, in the same set as actor.go and for
		// that reason alone. In v3.504.0 it was written by the generator only,
		// so `grit upgrade` delivered an actor.go importing a package the
		// project had never been given and left it not compiling: exactly one
		// file referenced it and nothing provided it (grit#204).
		//
		// TestEveryOwnedImportIsDeliveredToo keeps the pair together: a file
		// in this map may not import an internal package this map does not
		// also write.
		filepath.Join(apiRoot, "internal", "confidential", "confidential.go"): apiConfidentialGo(),

		// Feature flags: the rules model and the engine that reads it, a
		// set like the webhook cluster. In the API map they were written once
		// and never again, so no flag fix reached an existing project.
		filepath.Join(apiRoot, "internal", "models", "feature_flag.go"): apiFeatureFlagModelGo(),
		filepath.Join(apiRoot, "internal", "flags", "flags.go"):         apiFlagsGo(),
		filepath.Join(apiRoot, "internal", "flags", "flags_test.go"):    apiFlagsTestGo(),
		// The flag and access-review endpoints, whose handlers joined this set in
		// v3.344.0 for the reason user.go did: a fix in one of them used to reach
		// new projects only, and the access-review list ran four counts per
		// campaign with every error dropped.
		filepath.Join(apiRoot, "internal", "handlers", "flags.go"):              apiFlagsHandlerGo(),
		filepath.Join(apiRoot, "internal", "handlers", "access_review.go"):      apiAccessReviewHandlerGo(),
		filepath.Join(apiRoot, "internal", "services", "access_review.go"):      apiAccessReviewServiceGo(),
		filepath.Join(apiRoot, "internal", "services", "access_review_test.go"): apiAccessReviewTestGo(),
		filepath.Join(apiRoot, "internal", "services", "feature_flag.go"):       apiFeatureFlagServiceGo(),
		filepath.Join(apiRoot, "internal", "services", "trash.go"):              apiTrashServiceGo(),
		filepath.Join(apiRoot, "internal", "services", "trash_test.go"):         apiTrashServiceTestGo(),
		filepath.Join(apiRoot, "internal", "handlers", "trash.go"):              apiTrashHandlerGo(),
		filepath.Join(apiRoot, "internal", "services", "feature_flag_test.go"):  apiFeatureFlagServiceTestGo(),

		// Per-resource retention (grit#260). Beside trash.go because the sweep
		// is TrashService.purge, so the two have to arrive together: a sweep
		// newer than the purge it calls is a project that does not compile.
		// The registry is here too, not only written by the generator, because
		// the sweep imports it whether or not any resource has a window yet.
		filepath.Join(apiRoot, "internal", "services", "retention.go"):       apiRetentionServiceGo(),
		filepath.Join(apiRoot, "internal", "services", "retention_test.go"):  apiRetentionServiceTestGo(),
		filepath.Join(apiRoot, "internal", "retention", "retention.go"):      apiRetentionGo(),
		filepath.Join(apiRoot, "internal", "retention", "retention_test.go"): apiRetentionTestGo(),

		// The one insert of a user row, which registration and the admin's
		// Create User both call. Here because the handlers that call it are
		// repaired in place on upgrade, and a repair that calls a function the
		// project has not got is a project that does not compile.
		filepath.Join(apiRoot, "internal", "services", "user_write.go"):      apiUserWriteServiceGo(),
		filepath.Join(apiRoot, "internal", "services", "user_write_test.go"): apiUserWriteServiceTestGo(),

		// The user endpoints: the handler, the service behind it and the
		// service's tests, as one set.
		//
		// The handler moved here from the scaffold-only map in v3.340.0, which is
		// the release that gave it a service. Before that, a fix to it reached new
		// projects and no existing one, so the hand-rolled list that read none of
		// the admin's filters had to be repaired into place with text
		// substitutions, three separate times. writeFile is manifest-guarded: a
		// user.go somebody has edited is reported as a conflict and kept, and the
		// repairs below are still there for it.
		filepath.Join(apiRoot, "internal", "handlers", "user.go"):      apiUserHandlerGo(),
		filepath.Join(apiRoot, "internal", "services", "user.go"):      apiUserServiceGo(),
		filepath.Join(apiRoot, "internal", "services", "user_test.go"): apiUserServiceTestGo(),

		// The roles API, the same way, since v3.341.0: the handler, its test and
		// the service its queries moved to, which have to arrive together.
		filepath.Join(apiRoot, "internal", "handlers", "role.go"):      roleHandlerGo(),
		filepath.Join(apiRoot, "internal", "handlers", "role_test.go"): roleHandlerTestGo(),
		filepath.Join(apiRoot, "internal", "services", "role.go"):      apiRoleServiceGo(),
		filepath.Join(apiRoot, "internal", "services", "role_test.go"): apiRoleServiceTestGo(),
	}

	for path, content := range files {
		content = strings.ReplaceAll(content, "{{MODULE}}", module)
		if err := writeFile(path, content); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}
	return nil
}
