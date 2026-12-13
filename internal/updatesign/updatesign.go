// Package updatesign signs and verifies desktop update artifacts.
//
// The design is ported from MyGo (github.com/egoist/mygo, MIT licensed), whose
// internal/update package had already worked out the part that is easy to get
// wrong: a signature over the bare digest of a file says nothing about which
// file it is, so it stays valid for those bytes forever and lets anybody who
// can serve the download URL hand back a genuinely signed artifact that is the
// wrong one. What is signed here is a statement naming the app, the kind of
// file, the platform and the version, with the digest as one of its lines.
//
// This package exists so that the signer and the verifier cannot disagree.
// The verifier is Go source emitted into the generated project, and the signer
// is this CLI; two hand-written copies of the same format drift, and the
// failure when they do is a release that every installed copy of the app
// refuses with "not signed with this app's update key", which reads as a
// compromise rather than as a typo. StatementFormat and Statement are the one
// definition, and the template interpolates them.
package updatesign

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// StatementFormat is the first line of a signed statement.
//
// Versioned, because the rest of the statement is a contract between a release
// pipeline and every copy of the app already installed. Adding a field means
// old copies build a different message from the same artifact and reject a
// release that is perfectly good, so a new field means a new format and a
// release or two signed with both.
const StatementFormat = "grit-update-1"

// Kinds of artifact. The updater swaps a binary into place and cannot swap an
// installer, and a Windows release publishes both side by side, so which one
// this is has to be part of what is signed.
const (
	KindBinary    = "binary"
	KindInstaller = "installer"
	KindArchive   = "archive"
)

// File is the artifact a signature is about.
type File struct {
	// App is the application name, so one key can serve several apps.
	App string
	// Kind is KindBinary, KindInstaller or KindArchive.
	Kind string
	// Target is the platform, as windows-amd64 or darwin-arm64.
	Target string
	// Version is the version this artifact installs, without a leading v.
	Version string
}

// StatementPrintf is the format Statement writes, exported so the generated
// verifier can be emitted from it instead of repeating it.
//
// The argument order is part of the contract and not only the text: it is
// StatementFormat, app, kind, target, version, then the digest as hex.
const StatementPrintf = "%s\napp %s\nkind %s\ntarget %s\nversion %s\nsha256 %x\n"

// Statement is the message a signature signs.
//
// One field per line with its name on the line, so no value can make the
// encoding ambiguous: concatenating the fields would let an app called "a" at
// version "1-b" and one called "a-1" at version "b" produce the same bytes.
func Statement(f File, digest []byte) []byte {
	return fmt.Appendf(nil, StatementPrintf,
		StatementFormat, f.App, f.Kind, f.Target, f.Version, digest)
}

// Validate reports what is missing from f.
//
// Checked before signing rather than only when verifying fails. Every field is
// part of the signed message, so an empty one produces a signature that is
// valid and useless: the app builds its own statement from what it knows about
// itself, which is never empty, and the two never match. Without this the
// mistake surfaces as every client refusing the release.
func Validate(f File) error {
	var missing []string
	if strings.TrimSpace(f.App) == "" {
		missing = append(missing, "app")
	}
	switch f.Kind {
	case KindBinary, KindInstaller, KindArchive:
	case "":
		missing = append(missing, "kind")
	default:
		return fmt.Errorf("kind is %q, and must be one of %s, %s or %s",
			f.Kind, KindBinary, KindInstaller, KindArchive)
	}
	if strings.TrimSpace(f.Target) == "" {
		missing = append(missing, "target")
	}
	if strings.TrimSpace(f.Version) == "" {
		missing = append(missing, "version")
	}
	if len(missing) > 0 {
		return fmt.Errorf("a signature has to name the artifact it is about, and this one has no %s",
			strings.Join(missing, ", no "))
	}
	return nil
}

// GenerateKey makes a new signing pair, returned base64 as the app and the
// pipeline hold them.
func GenerateKey() (publicKey, privateKey string, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", fmt.Errorf("generating an update signing key: %w", err)
	}
	return base64.StdEncoding.EncodeToString(pub),
		base64.StdEncoding.EncodeToString(priv), nil
}

// ParsePublicKey decodes a public key.
func ParsePublicKey(s string) (ed25519.PublicKey, error) {
	b, err := decode(s, ed25519.PublicKeySize, "public")
	if err != nil {
		return nil, err
	}
	return ed25519.PublicKey(b), nil
}

// ParsePrivateKey decodes a private key.
func ParsePrivateKey(s string) (ed25519.PrivateKey, error) {
	b, err := decode(s, ed25519.PrivateKeySize, "private")
	if err != nil {
		return nil, err
	}
	return ed25519.PrivateKey(b), nil
}

func decode(s string, want int, which string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, fmt.Errorf("the update signing %s key is empty", which)
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("the update signing %s key is not valid base64", which)
	}
	if len(b) != want {
		// Says both lengths, because the usual cause is the two keys swapped
		// and the lengths are what tells them apart.
		return nil, fmt.Errorf("the update signing %s key is %d bytes and should be %d: an Ed25519 public key is %d bytes and a private key is %d, so check they are not the wrong way round",
			which, len(b), want, ed25519.PublicKeySize, ed25519.PrivateKeySize)
	}
	return b, nil
}

// PublicFor returns the public half of a private key, so a pipeline can check
// it is signing with the key the app carries.
func PublicFor(priv ed25519.PrivateKey) string {
	return base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey))
}

// Sign signs the statement of f at digest.
func Sign(priv ed25519.PrivateKey, f File, digest []byte) (string, error) {
	if err := Validate(f); err != nil {
		return "", err
	}
	if len(digest) == 0 {
		return "", errors.New("a signature has to be over a digest, and this one is empty")
	}
	return base64.StdEncoding.EncodeToString(ed25519.Sign(priv, Statement(f, digest))), nil
}

// Verify checks a signature, the way the generated app does.
//
// Here as well as in the emitted source so that the repository's own tests can
// check a signature this CLI produced without compiling a generated project.
func Verify(pub ed25519.PublicKey, f File, digest []byte, signature string) error {
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(signature))
	if err != nil {
		return errors.New("the signature is not valid base64")
	}
	if !ed25519.Verify(pub, Statement(f, digest), sig) {
		return errors.New("not signed with this app's update key")
	}
	return nil
}
