package scaffold

import (
	"regexp"
	"strings"
	"testing"
)

// Every setting reads a variable derived from its key, with no declaration
// having to name one.
//
// grit#325 reported that this was broken, and it was not: Define fills Env in
// from the key, so APP_CURRENCY resolved correctly at v3.622.0, measured
// against a project the released binary scaffolded. The rule is worth a test
// anyway, because the issue is a good description of what breaking it would
// cost: every documented environment override in every project, silently.
func TestSettingEnvNameIsDerivedFromTheKey(t *testing.T) {
	src := apiSettingsRegistryGo()

	if !strings.Contains(src, "func (s Setting) EnvName() string") {
		t.Fatal("there is no EnvName, so a declaration has to spell its variable out " +
			"and none of them do (grit#325)")
	}
	// The derivation itself: dots and dashes to underscores, uppercased.
	if !strings.Contains(src, `strings.NewReplacer(".", "_", "-", "_")`) {
		t.Error("the key is no longer turned into a variable name, so app.currency " +
			"stops reading APP_CURRENCY")
	}
	if !strings.Contains(src, "return envName(s.Key)") {
		t.Error("EnvName has its own copy of the derivation instead of sharing " +
			"envName with Define: two of them will drift")
	}
	if !strings.Contains(src, `case "-":`) {
		t.Error(`Env "-" no longer opts a setting out of reading the environment`)
	}
	// Define is the other half of the rule, and the half that was actually
	// load-bearing all along.
	if !strings.Contains(src, "s.Env = envName(s.Key)") {
		t.Error("Define no longer fills Env in from the key, so a Setting read straight " +
			"out of the registry stops naming its own variable")
	}
	if !strings.Contains(src, "func envName(key string) string") {
		t.Error("the one derivation helper is gone; EnvName and Define have to share it " +
			"or they will drift")
	}
	if !strings.Contains(src, "os.LookupEnv(name)") {
		t.Error("EnvOverride no longer looks up the derived name")
	}
}

// The declarations a project ships with must actually be reachable from the
// environment, which is the thing that was broken. Asserted on the real
// declarations rather than on the mechanism, because the mechanism passed its
// own tests the whole time this was broken.
func TestShippedSettingsReadTheirOwnVariables(t *testing.T) {
	defaults := apiSettingsDefaultsGo()

	keys := regexp.MustCompile(`Key:\s+"([a-z0-9_.]+)"`).FindAllStringSubmatch(defaults, -1)
	if len(keys) < 8 {
		t.Fatalf("expected the eight shipped settings, found %d", len(keys))
	}

	want := map[string]string{
		"app.currency":                "APP_CURRENCY",
		"mcp.instructions":            "MCP_INSTRUCTIONS",
		"cors.origins":                "CORS_ORIGINS",
		"cache.public_ttl_seconds":    "CACHE_PUBLIC_TTL_SECONDS",
		"notifications.email_enabled": "NOTIFICATIONS_EMAIL_ENABLED",
	}
	for _, match := range keys {
		key := match[1]
		expected, interesting := want[key]
		if !interesting {
			continue
		}
		if got := deriveEnvName(key); got != expected {
			t.Errorf("%s would read %s, not %s", key, got, expected)
		}
		delete(want, key)
	}
	for key := range want {
		t.Errorf("%s is no longer declared, so the environment variable behind it is gone", key)
	}
}

// deriveEnvName mirrors the emitted EnvName, so this test checks the rule
// against the real keys without standing up a generated project.
func deriveEnvName(key string) string {
	return strings.ToUpper(strings.NewReplacer(".", "_", "-", "_").Replace(key))
}

// Two settings ship with an empty default and a comment saying the
// environment is their fallback. That only works because a stored value is
// read BEFORE the environment, which is the opposite of what EnvOverride's own
// comment claimed until v3.623.0.
func TestStoredValueWinsUnlessTheSettingSaysOtherwise(t *testing.T) {
	store := apiSettingsStoreGo()

	global := strings.Index(store, `s.cache[cacheKey(key, Global, "")]`)
	// The LAST EnvOverride, deliberately: there are two now, and the first is
	// inside the EnvWins branch that deliberately runs before everything.
	// Taking the first here would have compared the new branch against itself.
	env := strings.LastIndex(store, "declared.EnvOverride(); ok {")
	owned := strings.Index(store, "if declared.EnvWins {")
	if global < 0 || env < 0 || owned < 0 {
		t.Fatalf("the resolution order is not where this test can read it: global=%d env=%d owned=%d",
			global, env, owned)
	}
	if owned > global {
		t.Error("an EnvWins setting is resolved after the stored value, so APP_CURRENCY " +
			"still loses to anything an admin saved (grit#325)")
	}
	if global > env {
		t.Error("the stored global value is now read after the environment, which reverses " +
			"the precedence cors.origins and mcp.instructions are declared for: both ship " +
			"with an empty default and expect a saved value to stick")
	}

	// A write resolution will ignore has to be refused, for the same reason
	// the scope mismatch beside it is.
	if !strings.Contains(store, "ErrEnvOwned{Key: key, Env: declared.EnvName()}") {
		t.Error("Set still stores a value for an environment-owned setting, which " +
			"resolution then ignores: nobody can tell why their change did nothing")
	}
}

// The currency setting is the one whose value is a scale rather than a label,
// which is why it gets the stricter treatment.
func TestCurrencySettingIsValidatedAndOwnedByTheEnvironment(t *testing.T) {
	if !strings.Contains(SettingsCurrencyDefine, "EnvWins:  true,") {
		t.Error("app.currency is not declared EnvWins, so the scale the ledger is " +
			"written at can be changed by anybody who can reach a settings form, " +
			"while every historical row keeps the old one (grit#325)")
	}
	if !strings.Contains(SettingsCurrencyDefine, "Validate: CurrencyCode(),") {
		t.Error("app.currency is still validated with NotEmpty, which accepts " +
			"\"shillings\" and \"UGXX\": money.Exponent answers 2 for both and every " +
			"amount is stored a hundred times too large")
	}
	if !strings.Contains(SettingsCurrencyDefine, "Changing it ") ||
		!strings.Contains(SettingsCurrencyDefine, "converts nothing") {
		t.Error("the help text still does not say that changing the currency leaves " +
			"existing rows at the scale they were written at")
	}

	registry := apiSettingsRegistryGo()
	if !strings.Contains(registry, "func CurrencyCode() func(string) error") {
		t.Fatal("there is no CurrencyCode validator for the declaration to use")
	}
	if !strings.Contains(registry, "money.Known(v)") {
		t.Error("CurrencyCode no longer checks the code against the known set, so a " +
			"three-letter typo like UGS passes and picks the wrong scale")
	}
}

// An environment variable never goes through Set, so it never goes through
// Parse: without a boot-time pass, nothing validates APP_CURRENCY at all.
func TestEnvironmentOverridesAreCheckedAtBoot(t *testing.T) {
	registry := apiSettingsRegistryGo()
	if !strings.Contains(registry, "func CheckEnv() []error") {
		t.Fatal("there is no CheckEnv, so a typo in an environment override is never " +
			"validated against its own declaration (grit#325)")
	}
	if !strings.Contains(registry, "if err := s.Parse(value); err != nil {") {
		t.Error("CheckEnv does not run the declaration's own Parse over the value")
	}

	routes := apiRoutesGo()
	if !strings.Contains(routes, "settings.CheckEnv()") {
		t.Error("routes.go never calls settings.CheckEnv, so the pass exists and runs " +
			"for nobody")
	}
	// The two writers of this block have to agree: the template here, and the
	// repair that adds it to a project that already exists.
	if !strings.Contains(routes, SettingsCheckEnvBlock) {
		t.Error("routes.go no longer contains SettingsCheckEnvBlock verbatim, so an " +
			"upgraded project and a new one check different things")
	}
	// Declarations first: CheckEnv walks All().
	declare := strings.Index(routes, "settings.RegisterDefaults()")
	check := strings.Index(routes, "settings.CheckEnv()")
	if declare < 0 || check < declare {
		t.Error("CheckEnv runs before RegisterDefaults, so it walks an empty registry")
	}
}

// The registry and the store are machinery, not the developer's files, and a
// fix to them is useless if it reaches only projects created afterwards.
func TestSettingsRegistryTravelsOnUpgrade(t *testing.T) {
	owned := readScaffoldSource(t, "api_framework_owned_files.go")

	for _, want := range []string{
		`"settings", "settings.go"): apiSettingsRegistryGo()`,
		`"settings", "store.go"):    apiSettingsStoreGo()`,
	} {
		if !strings.Contains(owned, want) {
			t.Errorf("writeFrameworkOwnedFiles does not deliver %s, so grit upgrade cannot "+
				"deliver a fix to it and every project that has the bug keeps it (grit#325)", want)
		}
	}
	// defaults.go is the developer's file: they add their own settings to it,
	// it carries {{PROJECT}}, and writeFrameworkOwnedFiles does not
	// substitute that.
	if strings.Contains(owned, `"settings", "defaults.go"`) {
		t.Error("internal/settings/defaults.go is framework-owned, which would overwrite " +
			"the settings a project has declared for itself, and leave {{PROJECT}} " +
			"unsubstituted in app.name")
	}
	// And it must not be written twice: once by the map in api_files.go and
	// once here would be the two-delivery-lists problem in reverse, with the
	// manifest reporting a conflict on a file nobody edited.
	newProject := readScaffoldSource(t, "api_files.go")
	if strings.Contains(newProject, `"settings", "settings.go"`) {
		t.Error("internal/settings/settings.go is still in the new-project map as well " +
			"as the framework-owned list, so it is written twice")
	}
}
