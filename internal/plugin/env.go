package plugin

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// EnvVar is a setting the plugin's code reads.
//
// Plugins used to say where their keys go in NextSteps, which is terminal
// output: it is correct, it is printed once, and by the time somebody is
// looking for it, it has scrolled away. The question that followed was
// reasonably "where do I put the Stripe keys", about a plugin whose first
// next step is the answer.
//
// So the keys go into the project's own env files, where a person looking for
// a setting looks. Values are left empty on purpose: a key the plugin filled
// in with something plausible is a key nobody notices is fake.
type EnvVar struct {
	// Key is the variable's name, such as STRIPE_SECRET_KEY.
	Key string
	// Value is what to write after the =, usually empty. A credential never
	// has one.
	Value string
	// Comment is the lines written above the key: what it is for, and where to
	// get a value. Written without the leading #.
	Comment []string
	// Optional marks a setting the plugin works without. It is written
	// commented out, because a key present and empty reads as a thing that is
	// broken, and this one is a thing you may simply not want.
	Optional bool
}

// envFiles is where a project's settings live: the one the app reads, and the
// one that goes into git for everybody else.
//
// Both at the project root, because that is where `grit new` writes them and
// where the frontends' next.config.ts hoists from. The API finds one by
// walking up (".env", "../.env", "../../.env"), so a key written to
// apps/api/.env would be read by the API and by nothing else, and invisible to
// the billing page that needs the publishable half of the same pair.
func envFiles(root string) []string {
	return []string{
		filepath.Join(root, ".env"),
		filepath.Join(root, ".env.example"),
	}
}

// envKeyPresent reports whether a file already declares the key, set or
// commented out.
//
// Commented out counts. A key somebody deliberately turned off is not a key
// that went missing, and writing it again below their comment gives one
// setting two lines, which is the shape where the lower one silently wins.
func envKeyPresent(content, key string) bool {
	re := regexp.MustCompile(`(?m)^\s*#?\s*` + regexp.QuoteMeta(key) + `\s*=`)
	return re.MatchString(content)
}

// envBlock is the text appended to an env file: a header naming the plugin,
// then each setting under its own explanation.
func envBlock(p Plugin, vars []EnvVar) string {
	var b strings.Builder
	b.WriteString("\n# " + strings.ToUpper(p.Name[:1]) + p.Name[1:] +
		" (grit plugin add " + p.Name + ")\n")
	for _, v := range vars {
		for _, line := range v.Comment {
			b.WriteString("# " + line + "\n")
		}
		if v.Optional {
			b.WriteString("# " + v.Key + "=" + v.Value + "\n")
		} else {
			b.WriteString(v.Key + "=" + v.Value + "\n")
		}
	}
	return b.String()
}

// writeEnvVars appends the plugin's settings to the project's env files and
// returns the keys it wrote.
//
// Nothing is overwritten and nothing is reordered: a key already in the file
// is left exactly as it is, which is what makes running an install twice, or
// installing over a project where somebody has already pasted a real key,
// safe.
func writeEnvVars(root string, p Plugin) ([]string, error) {
	if len(p.EnvVars) == 0 {
		return nil, nil
	}

	written := map[string]bool{}
	for _, path := range envFiles(root) {
		data, err := os.ReadFile(path)
		if err != nil {
			// A project without one of the two files is not a failed install.
			// An --api project has both; a hand-trimmed one may not, and the
			// plugin's own next steps still name every key.
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("reading %s: %w", filepath.Base(path), err)
		}
		content := string(data)

		missing := make([]EnvVar, 0, len(p.EnvVars))
		for _, v := range p.EnvVars {
			if !envKeyPresent(content, v.Key) {
				missing = append(missing, v)
			}
		}
		if len(missing) == 0 {
			continue
		}

		updated := strings.TrimRight(content, "\r\n") + "\n" + envBlock(p, missing)
		if err := os.WriteFile(path, []byte(updated), 0o600); err != nil {
			return nil, fmt.Errorf("writing %s: %w", filepath.Base(path), err)
		}
		for _, v := range missing {
			written[v.Key] = true
		}
		fmt.Printf("  ✓ %s: %d settings\n", filepath.Base(path), len(missing))
	}

	keys := make([]string, 0, len(written))
	for _, v := range p.EnvVars {
		if written[v.Key] {
			keys = append(keys, v.Key)
		}
	}
	return keys, nil
}

// envRemovalNote is what `grit plugin remove` says about the settings instead
// of deleting them.
//
// Deliberately a note. By the time a plugin is removed its keys may hold real
// credentials somebody pasted in, and a command that edits .env to tidy up is
// a command that can take a live secret out of a running deployment. Files and
// injections are Grit's to take back because Grit wrote every byte of them;
// the value beside STRIPE_SECRET_KEY is not.
func envRemovalNote(keys []string) string {
	if len(keys) == 0 {
		return ""
	}
	return "left in .env and .env.example, in case the values are yours: " +
		strings.Join(keys, ", ")
}
