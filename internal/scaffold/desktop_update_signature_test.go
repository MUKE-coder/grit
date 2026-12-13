package scaffold

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/MUKE-coder/grit/v3/internal/updatesign"
)

func signatureSource(t *testing.T) string {
	t.Helper()
	return desktopUpdateSignatureGo(DesktopOptions{ProjectName: "ledger"})
}

// The signer is this repository's CLI and the verifier is source emitted into
// somebody's project. They are compiled at different times by different people
// and nothing links them, so a test on either one alone passes while the pair
// is broken. The failure mode is the expensive one: a release every installed
// copy refuses with "not signed with this app's update key", which reads as a
// compromise rather than as a typo.
func TestTheEmittedVerifierAndTheSignerShareOneDefinition(t *testing.T) {
	src := signatureSource(t)

	// The format line, which is the first line of every signed message.
	wantFormat := `const updateStatementFormat = ` + strconv.Quote(updatesign.StatementFormat)
	if !strings.Contains(src, wantFormat) {
		t.Errorf("the emitted verifier does not carry %s.\nIt must be interpolated from updatesign.StatementFormat, not written out again.", wantFormat)
	}

	// And the field order, which is the rest of it.
	wantPrintf := strconv.Quote(updatesign.StatementPrintf)
	if !strings.Contains(src, wantPrintf) {
		t.Errorf("the emitted verifier does not build its statement with %s.\nIt must be interpolated from updatesign.StatementPrintf.", wantPrintf)
	}

	// The arguments, in the order the format expects. Interpolating the format
	// while passing the fields in another order would still compile and still
	// be wrong, and nothing else here would notice.
	wantArgs := "updateStatementFormat, f.App, f.Kind, f.Target, f.Version, digest"
	if !strings.Contains(src, wantArgs) {
		t.Errorf("the emitted verifier does not pass the statement's fields as %q", wantArgs)
	}
}

// The emitted text matching updatesign today is not the same as the template
// reading updatesign, and only the second survives somebody bumping the
// constant. A hard-coded "grit-update-1" passes every test above, because
// today it produces identical output, and then silently stops matching the
// signer the day StatementFormat moves.
//
// So this reads the template's own source off disk and requires the
// interpolation. Same reason the Go toolchain pin is swept out of the
// workflow files rather than compared with a copy.
func TestTheTemplateReadsTheConstantRatherThanRepeatingIt(t *testing.T) {
	data, err := os.ReadFile("desktop_update_signature.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(data)

	for _, want := range []string{
		"updatesign.StatementFormat",
		"strconv.Quote(updatesign.StatementPrintf)",
	} {
		if !strings.Contains(source, want) {
			t.Errorf("desktop_update_signature.go does not interpolate %s.\nWriting the value out by hand compiles and matches today, and stops matching the signer the day the constant moves.", want)
		}
	}
	// And the literal must not be written out beside it, which is how a
	// well-meaning edit reintroduces the copy.
	if strings.Contains(source, `+ strconv.Quote(updatesign.StatementFormat)`) {
		return // an equivalent spelling, fine
	}
	if strings.Count(source, updatesign.StatementFormat) > 0 {
		t.Errorf("desktop_update_signature.go contains the literal %q. It must come from the constant.", updatesign.StatementFormat)
	}
}

// Every field updatesign binds has to exist on the emitted side too. A field
// the signer includes and the verifier does not build is a signature that
// never matches.
func TestTheEmittedFileCarriesEveryBoundField(t *testing.T) {
	src := signatureSource(t)
	for _, field := range []string{"App", "Kind", "Target", "Version"} {
		if !strings.Contains(src, "\t"+field+" string") {
			t.Errorf("UpdateFile in the emitted verifier has no %s field", field)
		}
	}
	for _, kind := range []string{updatesign.KindBinary, updatesign.KindInstaller, updatesign.KindArchive} {
		if !strings.Contains(src, kind) {
			t.Errorf("the emitted verifier never mentions the %q kind, which the signer can produce", kind)
		}
	}
}

// Fail closed. An app with no key must refuse rather than install something it
// cannot check, and the refusal has to say what to run: an updater that stops
// working silently is a support ticket nobody can answer.
func TestAnAppWithNoKeyRefusesRatherThanTrusts(t *testing.T) {
	src := signatureSource(t)
	if !strings.Contains(src, `var UpdatePublicKey = ""`) {
		t.Fatal("the emitted app does not start with an empty key, so grit desktop keygen has nothing to fill in")
	}
	if !strings.Contains(src, "grit desktop keygen") {
		t.Error("the empty-key error does not name the command that fixes it")
	}
}

// The updater has to verify before the downloaded file can reach the path
// InstallAndRestart runs. Checking that it calls VerifyUpdateFile somewhere is
// not enough: calling it after the rename would pass that check and still
// leave an unverified binary at the name the installer uses.
func TestTheUpdaterVerifiesBeforeTheFileIsInstallable(t *testing.T) {
	src := desktopUpdaterGo(DesktopOptions{ProjectName: "ledger"})

	verify := strings.Index(src, "VerifyUpdateFile(")
	if verify < 0 {
		t.Fatal("the updater never verifies the download")
	}
	rename := strings.Index(src, "os.Rename(partial, final)")
	if rename < 0 {
		t.Fatal("the updater no longer renames the partial download, so this guard cannot tell where verification has to happen")
	}
	if verify > rename {
		t.Error("the updater renames the download into place before verifying it, so an unverified binary reaches the path InstallAndRestart runs")
	}

	// And a failed check must delete it rather than leave it in the temp
	// directory for a later run to find.
	tail := src[verify:]
	if cut := strings.Index(tail, "os.Rename"); cut > 0 {
		tail = tail[:cut]
	}
	if !strings.Contains(src[:verify+len(tail)], "_ = os.Remove(partial)") {
		t.Error("a download that fails verification is not deleted")
	}
}

// The updater decides what the download has to be from what the app knows
// about itself. Taking any of it from the response would let the server talk
// the app into accepting another version or another platform's build, which is
// the whole thing the signature is for.
func TestTheExpectedFileComesFromTheAppAndNotTheResponse(t *testing.T) {
	src := desktopUpdaterGo(DesktopOptions{ProjectName: "ledger"})
	want := []string{
		"App:     AppName",
		"Target:  UpdateTarget(runtime.GOOS, runtime.GOARCH)",
	}
	for _, line := range want {
		if !strings.Contains(src, line) {
			t.Errorf("the updater does not build its expected file with %q", line)
		}
	}
	// The key is parsed before the artifact is fetched, so a project with no
	// key does not download hundreds of megabytes to then refuse it.
	//
	// Scoped to downloadWorker. Reading the whole file instead compares
	// against the first client.Do in it, which belongs to CheckForUpdates and
	// is textually earlier, so the guard failed on correct code the first time
	// it ran. A guard has to be anchored to the function it is about.
	worker := src[strings.Index(src, "func (u *Updater) downloadWorker("):]
	if cut := strings.Index(worker, "\nfunc "); cut > 0 {
		worker = worker[:cut]
	}
	key := strings.Index(worker, "ParseUpdatePublicKey(UpdatePublicKey)")
	fetch := strings.Index(worker, "client.Do(req)")
	if key < 0 || fetch < 0 {
		t.Fatal("downloadWorker no longer parses a key or no longer downloads, so this guard is stale")
	}
	if key > fetch {
		t.Error("the updater downloads the artifact before checking it has a key to verify with")
	}
	// The signature too, for the same reason: a release published without one
	// should fail in a second, not after the whole artifact.
	sig := strings.Index(worker, "fetchUpdateSignature(")
	if sig < 0 || sig > fetch {
		t.Error("the updater downloads the artifact before fetching the signature it will be checked against")
	}
}

// Both shapes have to get the file, or the shape that misses it has an updater
// that cannot compile: updater.go calls into it.
func TestTheSignatureFileIsWrittenWithTheUpdater(t *testing.T) {
	root := t.TempDir()
	if err := writeDesktopUpdaterFiles(root, DesktopOptions{ProjectName: "ledger"}); err != nil {
		t.Fatal(err)
	}
	if !fileExists(filepath.Join(root, "update_signature.go")) {
		t.Error("writeDesktopUpdaterFiles does not write update_signature.go, so updater.go will not compile")
	}
}

// The release script uploads the assets and the release script signs the
// assets, and those are two lists in one file. A release that publishes an
// asset it never signed is a release the updater refuses, which is discovered
// by the first user to open the app and not by anything here, so read both
// lists and compare them.
func TestEveryPublishedAssetIsSigned(t *testing.T) {
	script := desktopReleaseScript(DesktopOptions{ProjectName: "ledger"})

	signed := map[string]bool{}
	for _, line := range strings.Split(script, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "sign_asset ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			t.Fatalf("sign_asset needs the file and the kind: %q", line)
		}
		signed[strings.Trim(fields[1], `"`)] = true
	}
	if len(signed) == 0 {
		t.Fatal("the release script signs nothing, so the updater will refuse every release it publishes")
	}

	// The upload is one command spanning several continued lines. Anchored on
	// the call and not on the words, because the script's own header comment
	// describes the step in the same words.
	start := strings.Index(script, `gh release create "${TAG}"`)
	if start < 0 {
		t.Fatal("the release script does not publish a release")
	}
	upload := script[start:]
	if end := strings.Index(upload, "\n\n"); end > 0 {
		upload = upload[:end]
	}

	var uploaded []string
	for _, field := range strings.Fields(upload) {
		field = strings.Trim(field, `"\`)
		// ${TAG} is the release being created and its title, not an asset.
		if strings.HasPrefix(field, "${") && field != "${TAG}" {
			uploaded = append(uploaded, field)
		}
	}
	if len(uploaded) == 0 {
		t.Fatal("found no assets in the gh release create call")
	}

	for _, asset := range uploaded {
		if strings.HasSuffix(asset, ".sig") {
			// A signature is uploaded for an asset, so the asset it belongs to
			// has to be uploaded too. Otherwise the feed carries a signature
			// over something nobody can download.
			continue
		}
		if !signed[asset] {
			t.Errorf("%s is published but never signed: the updater will refuse it", asset)
		}
	}

	for asset := range signed {
		if !strings.Contains(upload, asset+".sig") {
			t.Errorf("%s is signed but its .sig is never uploaded, so the updater cannot fetch it", asset)
		}
	}
}

// Every asset is published beside its signature, and the Windows matcher is a
// substring test on ".exe", which "ledger-v1.2.3.exe.sig" satisfies. Nothing
// but the order GitHub happens to return assets in keeps the updater from
// downloading a 90-byte signature file and running it as the application.
func TestTheUpdaterDoesNotMistakeASignatureForTheApp(t *testing.T) {
	src := desktopUpdaterGo(DesktopOptions{ProjectName: "ledger"})
	start := strings.Index(src, "func pickAsset(")
	if start < 0 {
		t.Fatal("pickAsset is gone from the emitted updater")
	}
	body := src[start:]
	if n := strings.Count(body, `HasSuffix(`); n < 2 {
		t.Errorf("pickAsset checks for a .sig sidecar %d times, and it has two passes over the asset list", n)
	}
	if !strings.Contains(body, `".sig"`) {
		t.Error("pickAsset does not exclude .sig assets, so it can return a signature file as the download")
	}
}

// The signer passes --app and --target on the command line; the app builds the
// same two values from AppName and its own runtime. Nothing links the two, and
// a disagreement is invisible until a user's app refuses an update that the
// release reported as published, so compare them here.
func TestTheSignerAndTheAppNameTheSameArtifact(t *testing.T) {
	opts := DesktopOptions{ProjectName: "ledger"}
	script := desktopReleaseScript(opts)
	version := desktopVersionGo(opts)

	if !strings.Contains(version, `AppName    = "ledger"`) &&
		!strings.Contains(version, `AppName = "ledger"`) {
		t.Fatal("version.go does not declare AppName as the project name")
	}
	if !strings.Contains(script, `PROJECT="ledger"`) {
		t.Error("the release script signs under a name that is not the app's AppName, so every signature it writes will be refused")
	}

	// windows/amd64 is the only platform this script builds, and the app
	// composes its own target the same way.
	sig := desktopUpdateSignatureGo(opts)
	if !strings.Contains(sig, `goos + "-" + goarch`) {
		t.Fatal("UpdateTarget no longer composes <goos>-<goarch>")
	}
	if !strings.Contains(script, "--target windows-amd64") {
		t.Error("the release script signs for a target the Windows app will not build, so every signature it writes will be refused")
	}
}
