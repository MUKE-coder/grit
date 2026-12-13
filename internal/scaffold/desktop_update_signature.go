package scaffold

import (
	"strconv"

	"github.com/MUKE-coder/grit/v3/internal/updatesign"
)

// Signed desktop updates.
//
// The updater downloaded a binary over HTTPS and ran it. That is the whole of
// the trust: anybody who can put a file at the download URL gets code
// execution as the user, and there are more of them than the phrase "over
// HTTPS" suggests. A stolen token with contents:write on the release repo. A
// compromised GitHub Action in the release job. And the one this project put
// there on purpose: UPDATER_GITHUB_OWNER and UPDATER_GITHUB_REPO are read from
// the environment "so the same binary can point at a fork without a
// recompile", which without a signature is an arbitrary-code-execution switch
// that needs no compromise at all.
//
// So the app carries a public key and refuses anything not signed by its
// private half, which never leaves the release pipeline.
//
// The design is ported from MyGo (github.com/egoist/mygo, MIT licensed), whose
// internal/update/update.go had already found the part that is easy to get
// wrong. It is recorded in updateSignatureGo's own comment, because the
// subtlety belongs next to the code and not in this file.

// desktopUpdateSignatureGo emits update_signature.go: the key, the statement
// and the check.
//
// Separate from updater.go deliberately. updater.go is 600 lines of download
// progress, binary swapping and Wails events that somebody will reasonably
// edit; this is the part that must not be edited casually, and keeping it in
// its own file means the manifest reports an edit to it on its own rather than
// buried in a diff to the updater's UI plumbing.
func desktopUpdateSignatureGo(opts DesktopOptions) string {
	_ = opts
	// The format line and the statement's field order are interpolated from
	// internal/updatesign rather than written out here, because grit desktop
	// sign builds the message from that package and the app checks it with
	// this one. Two hand-written copies drift, and the day they do, every
	// installed copy refuses a perfectly good release with a message that
	// reads like a compromise.
	return `package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// UpdatePublicKey is the base64 Ed25519 public key that signs this app's
// updates. Empty until ` + "`grit desktop keygen`" + ` writes one.
//
// Public, so it belongs in the repository: it verifies and cannot sign. The
// private half lives in the release pipeline's secrets and nowhere else, and
// in particular not in this project.
//
// An empty key means the updater refuses every update rather than installing
// an unverified one. That is the fail-closed half of the decision and it is
// deliberate: an app that silently stops updating is a bug somebody notices
// and fixes, and an app that installs whatever the network hands it is a bug
// nobody notices until it matters.
var UpdatePublicKey = ""

// updateStatementFormat is the first line of what a signature signs, and it
// carries a version because the rest of the statement is a contract between
// a release pipeline and every copy of the app already installed.
//
// Add a field to UpdateFile and old clients would verify the new statement
// against a message they build differently, and reject a release that is
// perfectly good. Bump this instead, and sign both formats for a release or
// two while the old copies catch up.
const updateStatementFormat = "` + updatesign.StatementFormat + `"

// UpdateFile is what is being signed, rather than only its bytes.
//
// This is the part worth understanding before changing anything here. Signing
// the bare SHA-256 digest proves that the release pipeline produced these
// bytes at some point. It does not say which release they are, which platform
// they are for, or what kind of file they are, so a signature stays valid for
// its bytes forever and anybody who can serve the download URL can hand back
// a genuinely signed file that is the wrong one:
//
//   - an older version, with the vulnerability this release fixes, which is a
//     downgrade attack and the reason a version field is here;
//   - the build for another platform, which on a binary swap is an app that
//     no longer starts;
//   - the NSIS installer in place of the raw .exe the swap expects, which
//     this project ships side by side in every Windows release, so the
//     updater would replace the running app with an installer;
//   - the artifact of a different app, where one key signs several.
//
// Binding all of it into the signed message is what makes a signature mean
// "this exact file, for this app, for this platform, at this version" instead
// of "these bytes came from us once".
type UpdateFile struct {
	// App is this application's name, so one signing key can serve several.
	App string
	// Kind is what the file is: binary, installer or archive. The updater
	// swaps a binary and cannot swap an installer.
	Kind string
	// Target is the platform, as windows-amd64 or darwin-arm64.
	Target string
	// Version is the version this file installs, without a leading v.
	Version string
}

// Statement is the message a signature signs: the format line, then one line
// per field, then the digest.
//
// One field per line with a name on each, so the encoding cannot be made
// ambiguous by a value that contains the separator. Concatenating the fields
// instead would let an app called "a" at version "1-b" and one called "a-1" at
// version "b" produce the same message.
func (f UpdateFile) Statement(digest []byte) []byte {
	return fmt.Appendf(nil, ` + strconv.Quote(updatesign.StatementPrintf) + `,
		updateStatementFormat, f.App, f.Kind, f.Target, f.Version, digest)
}

// Describe names the file the way an error message should.
func (f UpdateFile) Describe() string {
	return fmt.Sprintf("the %s of %s %s for %s", f.Kind, f.App, f.Version, f.Target)
}

// ParseUpdatePublicKey decodes the app's public key.
func ParseUpdatePublicKey(s string) (ed25519.PublicKey, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("this app has no update public key, so it cannot check that an update came from you: run grit desktop keygen")
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, errors.New("the update public key is not valid base64")
	}
	if len(b) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("the update public key is %d bytes, and an Ed25519 public key is %d", len(b), ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(b), nil
}

// VerifyUpdateFile checks that signature is this app's signature over f at
// digest.
//
// Returns an error rather than a bool so that a caller cannot treat the
// zero value as success, which is the shape of mistake that turns a
// verification function into a decoration.
func VerifyUpdateFile(key ed25519.PublicKey, f UpdateFile, digest []byte, signature string) error {
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(signature))
	if err != nil {
		return fmt.Errorf("the signature published for %s is not valid base64", f.Describe())
	}
	if !ed25519.Verify(key, f.Statement(digest), sig) {
		// Deliberately does not say which part failed. The digest, the
		// version, the platform and the kind are all in the signed message,
		// and an error naming the one that did not match would help somebody
		// searching for a combination that does.
		return fmt.Errorf("%s is not signed with this app's update key, so it was not installed", f.Describe())
	}
	return nil
}

// UpdateTarget is the platform string for the running build, matching what the
// release pipeline signs.
func UpdateTarget(goos, goarch string) string { return goos + "-" + goarch }
`
}
