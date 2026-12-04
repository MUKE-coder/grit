package scaffold

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The .env a project gets and the page that explains it have to list the same
// settings.
//
// The explanation used to be in the file, a comment block above every setting,
// where it could not drift from what it described. 421 lines of it around 119
// settings, which is a file nobody scrolls and an agent re-reads on every
// task, so it moved to /docs/reference/environment. The cost of moving it is
// exactly this: two places that can now disagree. This reads both of them in
// one test, because a test per side passes while the pair is broken.
const envReferencePage = "../../docs/app/docs/reference/environment/page.tsx"

var (
	// A setting, live or commented out, at the start of a line. An indented
	// one inside a comment is an example and not a setting.
	envSettingRe = regexp.MustCompile(`(?m)^(# )?([A-Z][A-Z0-9_]{2,})=`)
	// A section heading in .env, and the same name on the page.
	envHeadingRe = regexp.MustCompile(`(?m)^# ─── (.+?) ─+$`)
	pageKeyRe    = regexp.MustCompile(`(?m)^    key: "([A-Z][A-Z0-9_]{2,})",$`)
	pageNameRe   = regexp.MustCompile(`(?m)^    name: "(.+)",$`)
	pageSection  = regexp.MustCompile(`(?m)^    section: "(.+)",$`)
)

// envShapes is one Options per thing that changes what .env carries: the
// admin's URL is a URL in a triple, a comment in a double and absent from an
// API, and MINIO_BIND_ADDRESS moves when there is an Expo app.
func envShapes() []Options {
	return []Options{
		{ProjectName: "app", Architecture: ArchTriple, Frontend: FrontendNext},
		{ProjectName: "app", Architecture: ArchDouble, Frontend: FrontendNext},
		{ProjectName: "app", Architecture: ArchSingle, Frontend: FrontendTanStack},
		{ProjectName: "app", Architecture: ArchAPI},
		{ProjectName: "app", Architecture: ArchTriple, Frontend: FrontendNext, IncludeExpo: true},
	}
}

// settingsInEveryShape is every setting any project writes, from both files.
func settingsInEveryShape() map[string]bool {
	keys := map[string]bool{}
	for _, opts := range envShapes() {
		for _, text := range []string{envFile(opts), envCloudExampleFile(opts)} {
			for _, hit := range envSettingRe.FindAllStringSubmatch(text, -1) {
				keys[hit[2]] = true
			}
		}
	}
	return keys
}

func readReferencePage(t *testing.T) string {
	t.Helper()
	body, err := os.ReadFile(filepath.FromSlash(envReferencePage))
	if err != nil {
		t.Fatalf("reading the environment reference: %v", err)
	}
	return string(body)
}

// settingDoc is what the reference page says about one setting, for the tests
// that care about a particular explanation rather than the whole set. Those
// used to read .env, which no longer carries any.
func settingDoc(t *testing.T, key string) string {
	t.Helper()
	page := readReferencePage(t)
	at := strings.Index(page, "    key: \""+key+"\",\n")
	if at < 0 {
		t.Fatalf("the reference page does not list %s", key)
	}
	doc := regexp.MustCompile(`(?s)    doc: "(.*?)",\n  \},`).FindStringSubmatch(page[at:])
	if doc == nil {
		t.Fatalf("%s has no doc on the reference page", key)
	}
	return doc[1]
}

func TestEverySettingIsDocumented(t *testing.T) {
	page := readReferencePage(t)

	documented := map[string]bool{}
	for _, hit := range pageKeyRe.FindAllStringSubmatch(page, -1) {
		documented[hit[1]] = true
	}
	if len(documented) < 100 {
		t.Fatalf("only %d settings parsed out of the reference page, so this test is not reading it", len(documented))
	}

	var undocumented []string
	for key := range settingsInEveryShape() {
		if !documented[key] {
			undocumented = append(undocumented, key)
		}
	}
	sort.Strings(undocumented)
	if len(undocumented) > 0 {
		t.Errorf(".env writes %d setting(s) the reference page does not explain: %s\n"+
			"Add them to docs/app/docs/reference/environment/page.tsx, which is where the\n"+
			"explanations live now that .env carries none.", len(undocumented), strings.Join(undocumented, ", "))
	}
}

// Some settings the API reads are not in .env, because the default in code is
// what almost every project wants: PORT, DB_LOG_LEVEL, the ClamAV pair and
// twenty more. They are on the page, labelled "not in .env", because a setting
// nobody can find is a setting nobody uses.
//
// The page marks them absent, and this checks that each one is at least named
// in the templates, which is what catches a typo or a setting that was renamed
// in the Go code and left on the page.
func TestNothingIsDocumentedThatNoProjectReads(t *testing.T) {
	page := readReferencePage(t)
	written := settingsInEveryShape()
	templates := templateSources(t)

	var stale []string
	for _, entry := range strings.Split(page, "  {\n")[1:] {
		hit := pageKeyRe.FindStringSubmatch(entry)
		if hit == nil {
			continue
		}
		key := hit[1]
		if written[key] {
			continue
		}
		if !strings.Contains(entry, "absent: true") {
			t.Errorf("%s is on the page but no project writes it: mark it absent if the API\n"+
				"reads it with a default in code, or remove it.", key)
			continue
		}
		if !strings.Contains(templates, `"`+key+`"`) {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Errorf("the reference page explains %d setting(s) nothing in the templates names: %s\n"+
			"Either the Go code stopped reading them, in which case take them off the page,\n"+
			"or the key is misspelt.", len(stale), strings.Join(stale, ", "))
	}
}

// templateSources is every Go file in this package, which is where the code a
// project gets is written down. A setting the API reads appears here as the
// quoted key inside getEnv or os.Getenv.
func templateSources(t *testing.T) string {
	t.Helper()
	names, err := filepath.Glob("*.go")
	if err != nil || len(names) < 50 {
		t.Fatalf("reading the templates: %v (%d files)", err, len(names))
	}
	var all strings.Builder
	for _, name := range names {
		body, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("reading %s: %v", name, err)
		}
		all.Write(body)
	}
	return all.String()
}

// The headings are the only structure .env has left, so they have to be the
// headings the page groups by.
func TestTheSectionsAgree(t *testing.T) {
	page := readReferencePage(t)

	onPage := map[string]bool{}
	for _, hit := range pageNameRe.FindAllStringSubmatch(page, -1) {
		onPage[hit[1]] = true
	}
	for _, hit := range pageSection.FindAllStringSubmatch(page, -1) {
		if !onPage[hit[1]] {
			t.Errorf("a setting is filed under %q, which is not one of the page's sections", hit[1])
		}
	}

	inFile := map[string]bool{}
	for _, opts := range envShapes() {
		for _, hit := range envHeadingRe.FindAllStringSubmatch(envFile(opts), -1) {
			inFile[hit[1]] = true
		}
	}
	if len(inFile) < 20 {
		t.Fatalf("only %d headings found in .env, so this test is not reading it", len(inFile))
	}
	for name := range inFile {
		if !onPage[name] {
			t.Errorf(".env has a %q section the reference page does not", name)
		}
	}
}

// The strip only holds if nothing puts the prose back.
//
// A comment in .env is now one of four things: the two-line banner, a section
// heading, a setting written commented out, or the single warning on
// FIELD_ENCRYPTION_KEY, whose loss is not recoverable. Anything else belongs on
// the reference page, where it can be searched and linked.
func TestEnvCarriesSettingsAndNotProse(t *testing.T) {
	for _, opts := range envShapes() {
		for name, text := range map[string]string{".env": envFile(opts), ".env.example": envExampleFile(opts)} {
			lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
			for i, line := range lines {
				if !strings.HasPrefix(line, "#") {
					continue
				}
				switch {
				case i < 2: // the banner and its link to the reference
				case strings.HasPrefix(line, "# ───"):
				case envSettingRe.MatchString(line):
				case strings.Contains(line, "Losing this locks every two-factor user out"):
				case strings.Contains(line, "needs no servers"): // --db sqlite, --db memory
				default:
					t.Errorf("%s (%s) line %d is prose, which belongs on the reference page:\n  %s",
						name, opts.Architecture, i+1, line)
				}
			}
		}
	}
}
