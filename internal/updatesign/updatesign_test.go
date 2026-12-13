package updatesign

import (
	"crypto/sha256"
	"strings"
	"testing"
)

func keys(t *testing.T) (string, string) {
	t.Helper()
	pub, priv, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func digest(s string) []byte {
	d := sha256.Sum256([]byte(s))
	return d[:]
}

func release(t *testing.T) (File, []byte, string, string) {
	t.Helper()
	pub, privRaw := keys(t)
	priv, err := ParsePrivateKey(privRaw)
	if err != nil {
		t.Fatal(err)
	}
	f := File{App: "ledger", Kind: KindBinary, Target: "windows-amd64", Version: "1.4.0"}
	d := digest("the app binary")
	sig, err := Sign(priv, f, d)
	if err != nil {
		t.Fatal(err)
	}
	return f, d, sig, pub
}

func TestASignatureVerifies(t *testing.T) {
	f, d, sig, pubRaw := release(t)
	pub, err := ParsePublicKey(pubRaw)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(pub, f, d, sig); err != nil {
		t.Fatalf("a signature this package made did not verify: %v", err)
	}
}

// The whole reason the statement exists rather than signing the digest alone.
// Every one of these is a real attack on an updater that checks only the
// bytes: it would accept each of them, because each is genuinely signed.
func TestEveryBoundFieldIsLoadBearing(t *testing.T) {
	f, d, sig, pubRaw := release(t)
	pub, _ := ParsePublicKey(pubRaw)

	cases := map[string]File{
		"an older version, which is a downgrade to a version with the bug this release fixes": {
			App: f.App, Kind: f.Kind, Target: f.Target, Version: "1.3.0"},
		"another platform's build, which on a binary swap is an app that will not start": {
			App: f.App, Kind: f.Kind, Target: "darwin-arm64", Version: f.Version},
		"the installer where the updater expects a binary, so the app is replaced by a setup program": {
			App: f.App, Kind: KindInstaller, Target: f.Target, Version: f.Version},
		"another app signed with the same key": {
			App: "other", Kind: f.Kind, Target: f.Target, Version: f.Version},
	}
	for name, other := range cases {
		if err := Verify(pub, other, d, sig); err == nil {
			t.Errorf("accepted %s, so that field is not really part of what is signed", name)
		}
	}

	// And the bytes, which is the part a bare digest did cover.
	if err := Verify(pub, f, digest("something else"), sig); err == nil {
		t.Error("accepted a different artifact")
	}
}

func TestAnotherKeyDoesNotVerify(t *testing.T) {
	f, d, sig, _ := release(t)
	otherPub, _ := keys(t)
	pub, _ := ParsePublicKey(otherPub)
	if err := Verify(pub, f, d, sig); err == nil {
		t.Fatal("a signature verified against a key that did not make it")
	}
}

// The statement is a contract with every copy of the app already installed, so
// its text is pinned here. A change to it is a change old clients cannot
// follow, and this test is the place that says so out loud.
func TestTheStatementIsPinned(t *testing.T) {
	f := File{App: "ledger", Kind: KindBinary, Target: "windows-amd64", Version: "1.4.0"}
	got := string(Statement(f, digest("x")))
	want := "grit-update-1\napp ledger\nkind binary\ntarget windows-amd64\nversion 1.4.0\nsha256 " +
		"2d711642b726b04401627ca9fbac32f5c8530fb1903cc4db02258717921a4881\n"
	if got != want {
		t.Errorf("the signed statement changed.\n got: %q\nwant: %q\n\nEvery installed copy of every app builds the old one, so changing this makes them refuse a good release. If the change is deliberate, bump StatementFormat and sign both for a release or two.", got, want)
	}
}

// One field per line with its name on it, so no value can forge another
// field's boundary. Without the names, an app called "a" at version "1-b" and
// one called "a-1" at version "b" would produce the same message.
func TestFieldsCannotBeConfusedWithOneAnother(t *testing.T) {
	d := digest("x")
	a := Statement(File{App: "a", Kind: KindBinary, Target: "t", Version: "1-b"}, d)
	b := Statement(File{App: "a-1", Kind: KindBinary, Target: "t", Version: "b"}, d)
	if string(a) == string(b) {
		t.Error("two different releases produced the same signed message")
	}
}

// An empty field would produce a signature that is valid and useless: the app
// fills these in from what it knows about itself, which is never empty, so the
// two statements never match and every client refuses the release. Catching it
// at signing time is the difference between a clear error in CI and a silent
// bad release.
func TestSigningRefusesAnUnnamedArtifact(t *testing.T) {
	_, privRaw := keys(t)
	priv, _ := ParsePrivateKey(privRaw)
	full := File{App: "ledger", Kind: KindBinary, Target: "windows-amd64", Version: "1.4.0"}

	for name, f := range map[string]File{
		"no app":     {Kind: full.Kind, Target: full.Target, Version: full.Version},
		"no target":  {App: full.App, Kind: full.Kind, Version: full.Version},
		"no version": {App: full.App, Kind: full.Kind, Target: full.Target},
		"no kind":    {App: full.App, Target: full.Target, Version: full.Version},
		"nothing":    {},
	} {
		if _, err := Sign(priv, f, digest("x")); err == nil {
			t.Errorf("signed an artifact with %s", name)
		}
	}

	// A kind that is not one of the three is a typo, and a typo in a signed
	// field is a release nothing accepts.
	if _, err := Sign(priv, File{App: "a", Kind: "exe", Target: "t", Version: "1"}, digest("x")); err == nil {
		t.Error("signed with a kind that is not one of the three")
	}
	if _, err := Sign(priv, full, nil); err == nil {
		t.Error("signed an empty digest")
	}
}

// The two keys are both base64 and differ only in length, so handing one where
// the other belongs is the mistake somebody will actually make. The error has
// to name it rather than say "invalid".
func TestSwappingTheKeysSaysSo(t *testing.T) {
	pub, priv := keys(t)

	_, err := ParsePrivateKey(pub)
	if err == nil {
		t.Fatal("a public key was accepted as a private key")
	}
	if !strings.Contains(err.Error(), "wrong way round") {
		t.Errorf("the error does not point at the likely cause: %v", err)
	}

	_, err = ParsePublicKey(priv)
	if err == nil {
		t.Fatal("a private key was accepted as a public key")
	}
	if !strings.Contains(err.Error(), "wrong way round") {
		t.Errorf("the error does not point at the likely cause: %v", err)
	}
}

func TestAnEmptyKeyIsNotAKey(t *testing.T) {
	if _, err := ParsePublicKey("   "); err == nil {
		t.Error("whitespace was accepted as a public key")
	}
	if _, err := ParsePrivateKey(""); err == nil {
		t.Error("an empty string was accepted as a private key")
	}
	if _, err := ParsePublicKey("not base64 !!"); err == nil {
		t.Error("a non-base64 string was accepted as a public key")
	}
}

// PublicFor is what the sign command prints so an operator can see whether the
// pipeline is signing with the key the app carries. If it did not match, that
// check would be worse than none.
func TestPublicForMatchesTheGeneratedPair(t *testing.T) {
	pub, privRaw := keys(t)
	priv, _ := ParsePrivateKey(privRaw)
	if got := PublicFor(priv); got != pub {
		t.Errorf("PublicFor gave %q and the pair's public key is %q", got, pub)
	}
}

// A leading v on a tag is the normal way to write a version and the app
// compares without one, so the two have to agree about it. Sign does not strip
// it, deliberately: the caller does, and this records which side owns that.
func TestTheVersionIsSignedExactlyAsGiven(t *testing.T) {
	if strings.Contains(string(Statement(File{Version: "1.4.0"}, digest("x"))), "version v") {
		t.Error("Statement added a v to the version")
	}
	a := Statement(File{App: "a", Kind: KindBinary, Target: "t", Version: "1.4.0"}, digest("x"))
	b := Statement(File{App: "a", Kind: KindBinary, Target: "t", Version: "v1.4.0"}, digest("x"))
	if string(a) == string(b) {
		t.Error("1.4.0 and v1.4.0 signed the same message, so the caller stripping the v would not matter and it does")
	}
}
