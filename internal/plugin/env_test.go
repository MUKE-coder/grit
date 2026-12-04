package plugin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// envProject is a project root with the two env files a scaffold writes.
func envProject(t *testing.T, env, example string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env.example"), []byte(example), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func readEnv(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

var envPlugin = Plugin{
	Name: "stripe",
	EnvVars: []EnvVar{
		{Key: "STRIPE_SECRET_KEY", Comment: []string{"dashboard.stripe.com/test/apikeys"}},
		{Key: "STRIPE_WEBHOOK_SECRET", Optional: true, Comment: []string{"Optional."}},
	},
}

// The question this exists for: "where do I put the Stripe keys". The answer
// has to be in the project, in both files: .env is what runs, .env.example is
// what the next person clones.
func TestTheKeysLandInBothEnvFiles(t *testing.T) {
	root := envProject(t, "APP_PORT=8080\n", "APP_PORT=8080\n")

	keys, err := writeEnvVars(root, envPlugin)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 {
		t.Errorf("wrote %v, want both keys", keys)
	}

	for _, name := range []string{".env", ".env.example"} {
		content := readEnv(t, root, name)
		if !strings.Contains(content, "\nSTRIPE_SECRET_KEY=\n") {
			t.Errorf("%s has no empty STRIPE_SECRET_KEY to paste into:\n%s", name, content)
		}
		if !strings.Contains(content, "# dashboard.stripe.com/test/apikeys") {
			t.Errorf("%s has the key and not the line saying where to get one", name)
		}
		if !strings.Contains(content, "# Stripe (grit plugin add stripe)") {
			t.Errorf("%s does not say which plugin the block belongs to", name)
		}
		if !strings.Contains(content, "APP_PORT=8080") {
			t.Errorf("%s lost what was already in it", name)
		}
	}
}

// An optional setting is written commented out. A key present and empty reads
// as something that is broken; this one is a thing you may simply not want.
func TestAnOptionalSettingIsWrittenCommentedOut(t *testing.T) {
	root := envProject(t, "APP_PORT=8080\n", "APP_PORT=8080\n")
	if _, err := writeEnvVars(root, envPlugin); err != nil {
		t.Fatal(err)
	}
	content := readEnv(t, root, ".env")
	if !strings.Contains(content, "# STRIPE_WEBHOOK_SECRET=") {
		t.Errorf("the optional setting is not commented out:\n%s", content)
	}
	if strings.Contains(content, "\nSTRIPE_WEBHOOK_SECRET=") {
		t.Error("the optional setting was written as a live empty value")
	}
}

// A value somebody has already pasted in is never touched, and a second write
// adds nothing: this runs on install, and an install can follow a project
// where the keys are already set.
func TestAKeyAlreadyThereIsLeftAlone(t *testing.T) {
	root := envProject(t,
		"STRIPE_SECRET_KEY=sk_test_mine\n",
		"STRIPE_SECRET_KEY=\n")

	keys, err := writeEnvVars(root, envPlugin)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range keys {
		if key == "STRIPE_SECRET_KEY" {
			t.Error("a key that was already set is reported as written")
		}
	}
	content := readEnv(t, root, ".env")
	if !strings.Contains(content, "sk_test_mine") {
		t.Fatal("the value was overwritten")
	}
	if strings.Count(content, "STRIPE_SECRET_KEY") != 1 {
		t.Errorf("one setting, two lines, and the lower one wins:\n%s", content)
	}

	// Twice over changes nothing more.
	before := readEnv(t, root, ".env")
	if _, err := writeEnvVars(root, envPlugin); err != nil {
		t.Fatal(err)
	}
	if readEnv(t, root, ".env") != before {
		t.Error("a second write changed the file")
	}
}

// Commented out counts as present. A setting somebody deliberately turned off
// is not one that went missing.
func TestACommentedKeyCountsAsPresent(t *testing.T) {
	for _, line := range []string{
		"# STRIPE_SECRET_KEY=\n",
		"#STRIPE_SECRET_KEY=sk_test_old\n",
		"  STRIPE_SECRET_KEY = \n",
	} {
		if !envKeyPresent(line, "STRIPE_SECRET_KEY") {
			t.Errorf("%q is not seen as declaring the key", strings.TrimSpace(line))
		}
	}
	if envKeyPresent("# STRIPE_SECRET_KEY is the one you need\n", "STRIPE_SECRET_KEY") {
		t.Error("prose mentioning the key is read as declaring it")
	}
}

// A project without the files is not a failed install: the plugin's own next
// steps still name every key.
func TestMissingEnvFilesAreSkipped(t *testing.T) {
	root := t.TempDir()
	keys, err := writeEnvVars(root, envPlugin)
	if err != nil {
		t.Fatalf("a project with no .env failed the install: %v", err)
	}
	if len(keys) != 0 {
		t.Errorf("reported writing %v with nowhere to write it", keys)
	}
}

// Removal names the settings and does not touch them, because by then the
// value may be a real credential.
func TestRemovalNamesTheSettingsRatherThanDeletingThem(t *testing.T) {
	note := envRemovalNote([]string{"STRIPE_SECRET_KEY", "STRIPE_WEBHOOK_SECRET"})
	for _, want := range []string{"STRIPE_SECRET_KEY", "STRIPE_WEBHOOK_SECRET", ".env"} {
		if !strings.Contains(note, want) {
			t.Errorf("the removal note does not mention %s: %q", want, note)
		}
	}
	if envRemovalNote(nil) != "" {
		t.Error("a plugin with no settings gets a note anyway")
	}
}
