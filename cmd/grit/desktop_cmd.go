package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"

	"github.com/MUKE-coder/grit/v3/internal/scaffold"
	"github.com/MUKE-coder/grit/v3/internal/updatesign"
)

// grit desktop: the commands that belong to the desktop app rather than to the
// API or the frontends.
//
// Two of them today, and they are two halves of one thing. keygen gives the
// app a public key and the release pipeline a private one; sign is what the
// pipeline runs so the app will accept what it publishes. Neither is useful
// without the other, which is why they sit under one verb rather than beside
// grit add and grit generate.
func desktopCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "desktop",
		Short: "Desktop app commands: update signing keys and release signatures",
		Long: "The desktop app's own commands.\n\n" +
			"The in-app updater downloads a new version and runs it, so what it will\n" +
			"accept is the whole of its security. It accepts an artifact only when a\n" +
			"signature published beside it matches the app's own public key, which\n" +
			"these two commands set up and use.",
	}
	cmd.AddCommand(desktopKeygenCmd(), desktopSignCmd())
	return cmd
}

// desktopRoot is the directory the desktop app's files are under.
//
// A monorepo has grit.json at its root and FindProjectRoot answers. A
// standalone desktop project has no grit.json at all, which is how the shape
// is scaffolded, so falling back to the working directory is not a guess: it
// is the only answer available, and desktopSignatureFile then decides whether
// there is really an app there. Without this fallback these commands failed
// with "not inside a Grit project" in the one shape that has an updater.
func desktopRoot() (string, error) {
	if root, err := scaffold.FindProjectRoot(); err == nil {
		return root, nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return cwd, nil
}

// desktopSignatureFile finds the app's update_signature.go in either desktop
// shape.
//
// A standalone desktop project is the app, so the file is at the root. A
// monorepo keeps it under apps/desktop. Looking in both rather than asking
// means the command works wherever in the project somebody runs it from.
func desktopSignatureFile(root string) (string, error) {
	candidates := []string{
		filepath.Join(root, "update_signature.go"),
		filepath.Join(root, "apps", "desktop", "update_signature.go"),
	}
	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}
	return "", fmt.Errorf("no update_signature.go here, so there is no desktop app to key.\nLooked in %s and %s.\nRun this from the desktop project, or from the root of a project with apps/desktop.",
		candidates[0], candidates[1])
}

const keyMarker = "var UpdatePublicKey = "

func desktopKeygenCmd() *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "keygen",
		Short: "Create the update signing key for this desktop app",
		Long: "Creates an Ed25519 pair, writes the public half into the app's\n" +
			"update_signature.go, and prints the private half once.\n\n" +
			"The private key is never written to disk by this command. Put it in the\n" +
			"release pipeline's secrets as UPDATE_SIGNING_KEY and nowhere else: anybody\n" +
			"holding it can publish an update that every installed copy of the app will\n" +
			"accept and run.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			root, err := desktopRoot()
			if err != nil {
				return err
			}
			path, err := desktopSignatureFile(root)
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("reading %s: %w", path, err)
			}
			source := string(data)

			existing, ok := currentPublicKey(source)
			if !ok {
				return fmt.Errorf("%s does not declare UpdatePublicKey the way the template does, so this command will not guess where to put the key.\nSet it by hand, or restore the file with grit upgrade.", path)
			}
			if existing != "" && !force {
				// Rotating is not a routine act and the cost is not obvious,
				// so it is spelled out rather than hidden behind a flag name.
				return errors.New("this app already has an update public key.\n\n" +
					"Replacing it stops every copy already installed from updating: those copies\n" +
					"carry the old public key, they will refuse anything signed with the new private\n" +
					"key, and they cannot be told otherwise by an update, because an update is the\n" +
					"thing they would refuse. Everybody reinstalls by hand.\n\n" +
					"If the private key has leaked, that is the right trade and --force does it.\n" +
					"If you have only lost it, the same applies and there is no way around it.")
			}

			pub, priv, err := updatesign.GenerateKey()
			if err != nil {
				return err
			}

			updated := strings.Replace(source,
				keyMarker+strconvQuoteGo(existing),
				keyMarker+strconvQuoteGo(pub), 1)
			if updated == source {
				return fmt.Errorf("could not write the new key into %s", path)
			}
			if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
				return fmt.Errorf("writing %s: %w", path, err)
			}

			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				rel = path
			}
			green := color.New(color.FgGreen)
			faint := color.New(color.Faint)
			bold := color.New(color.Bold)

			fmt.Println()
			green.Printf("  ✓ Public key written to %s\n", filepath.ToSlash(rel))
			faint.Println("    Commit it. It verifies and cannot sign, so it belongs in the repository.")
			fmt.Println()
			bold.Println("  The private key, shown once and never stored by this command:")
			fmt.Println()
			fmt.Printf("    %s\n", priv)
			fmt.Println()
			faint.Println("    Put it in the release pipeline and nowhere else. For GitHub:")
			fmt.Println()
			fmt.Println("      gh secret set UPDATE_SIGNING_KEY")
			fmt.Println()
			faint.Println("    Anybody holding it can publish an update every installed copy will run.")
			faint.Println("    It is not in your shell history: this command printed it, you did not type it.")
			fmt.Println()
			return nil
		},
	}

	cmd.Flags().BoolVar(&force, "force", false,
		"Replace a key that is already set, accepting that installed copies can no longer update")
	return cmd
}

// currentPublicKey reads the key out of the emitted source, and reports
// whether the declaration was found at all.
//
// The two answers are different and the caller treats them differently: an
// empty key is a project that has not been keyed yet, and a missing
// declaration is a file this command must not edit.
func currentPublicKey(source string) (string, bool) {
	i := strings.Index(source, keyMarker)
	if i < 0 {
		return "", false
	}
	rest := source[i+len(keyMarker):]
	if !strings.HasPrefix(rest, `"`) {
		return "", false
	}
	end := strings.Index(rest[1:], `"`)
	if end < 0 {
		return "", false
	}
	return rest[1 : 1+end], true
}

// strconvQuoteGo quotes a base64 key for Go source.
//
// Not strconv.Quote: base64 is ASCII with no escapes, and Quote would be the
// right answer for arbitrary input while making the replacement above depend
// on matching its exact output for the empty string. This keeps both sides of
// that match in one place.
func strconvQuoteGo(s string) string { return `"` + s + `"` }

func desktopSignCmd() *cobra.Command {
	var version, target, kind, app string

	cmd := &cobra.Command{
		Use:   "sign <file>",
		Short: "Sign a release artifact so the in-app updater will accept it",
		Long: "Writes <file>.sig, the detached signature the updater checks before it\n" +
			"installs anything.\n\n" +
			"The private key is read from UPDATE_SIGNING_KEY in the environment, never\n" +
			"from a flag: a flag lands in shell history, in the process list, and in\n" +
			"any CI log that echoes the command it ran.\n\n" +
			"What is signed is not only the bytes. The app, the kind of artifact, the\n" +
			"platform and the version are all part of the signed message, so a\n" +
			"signature cannot be replayed to serve an older version, another\n" +
			"platform's build, or an installer where the updater expects a binary.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := args[0]

			secret := strings.TrimSpace(os.Getenv("UPDATE_SIGNING_KEY"))
			if secret == "" {
				return errors.New("UPDATE_SIGNING_KEY is not set, so there is nothing to sign with.\nIt is the private key grit desktop keygen printed.")
			}
			priv, err := updatesign.ParsePrivateKey(secret)
			if err != nil {
				return err
			}

			file := updatesign.File{App: app, Kind: kind, Target: target, Version: strings.TrimPrefix(version, "v")}
			// Checked before the file is read, so a missing flag is reported
			// without hashing a 200 MB artifact first.
			if err := updatesign.Validate(file); err != nil {
				return err
			}

			digest, err := digestOf(path)
			if err != nil {
				return err
			}
			signature, err := updatesign.Sign(priv, file, digest)
			if err != nil {
				return err
			}

			out := path + ".sig"
			if err := os.WriteFile(out, []byte(signature+"\n"), 0o644); err != nil {
				return fmt.Errorf("writing %s: %w", out, err)
			}

			green := color.New(color.FgGreen)
			faint := color.New(color.Faint)
			green.Printf("  ✓ %s\n", filepath.ToSlash(out))
			faint.Printf("    %s %s %s, sha256 %x\n", file.Kind, file.App, file.Version, digest[:8])
			// So an operator can see at a glance whether this is the key the
			// app carries. Comparing it against UpdatePublicKey is the check
			// that catches a pipeline signing with the wrong secret, which
			// otherwise surfaces only as every client refusing the release.
			faint.Printf("    signed with public key %s\n", updatesign.PublicFor(priv))
			return nil
		},
	}

	cmd.Flags().StringVar(&version, "version", "", "Version this artifact installs, e.g. 1.4.0")
	cmd.Flags().StringVar(&target, "target", "", "Platform, e.g. windows-amd64 or darwin-arm64")
	cmd.Flags().StringVar(&kind, "kind", updatesign.KindBinary,
		"What the artifact is: binary, installer or archive")
	cmd.Flags().StringVar(&app, "app", "", "Application name, as AppName in version.go")
	return cmd
}

// digestOf is the SHA-256 of a file, streamed rather than read into memory: a
// release artifact is hundreds of megabytes and a CI runner is not generous.
func digestOf(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("reading the artifact to sign: %w", err)
	}
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return nil, fmt.Errorf("reading the artifact to sign: %w", err)
	}
	return sum.Sum(nil), nil
}
