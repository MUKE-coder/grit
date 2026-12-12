package scaffold

import (
	"path/filepath"
	"strings"

	"github.com/MUKE-coder/grit/v3/internal/manifest"
)

// repairSettingsCurrency declares app.currency in a project that predates it.
//
// Its own pass rather than a line inside another one, because the gate has to
// be this check's own: a repair that has already run for its own reason skips
// everything added to it afterwards.
//
// Why it matters for an upgrade rather than only a new project: an undeclared
// key is not merely absent. settings.String answers "" for it, and
// Setting.EnvOverride is only consulted for a key something declared, so
// APP_CURRENCY did nothing either. Without this, an upgraded project had no way
// at all to say what it bills in, and its imports kept falling back to the
// literal (grit#322).
//
// defaults.go is the developer's file: they are invited to add their own
// settings beside the ones it ships with. So the declaration is INSERTED, the
// rest of the file is left exactly as it is, and a file whose RegisterDefaults
// cannot be found is skipped with a note rather than guessed at.
func repairSettingsCurrency(root string, opts Options) error {
	defaults := filepath.Join(opts.APIRoot(root), "internal", "settings", "defaults.go")
	if !fileExists(defaults) {
		return nil
	}
	m, err := manifest.Load(root)
	if err != nil {
		return err
	}
	return repairSourceFile(root, m, defaults, repairSettingsCurrencySource)
}

func repairSettingsCurrencySource(src string) (string, []string, []string) {
	if strings.Contains(src, `"app.currency"`) {
		return updateSettingsCurrencyDeclaration(src)
	}
	const anchor = "func RegisterDefaults() {\n"
	if strings.Count(src, anchor) != 1 {
		return src, nil, []string{"internal/settings/defaults.go does not declare app.currency, and " +
			"RegisterDefaults is not where it was: add the declaration by hand, or every CSV " +
			"import of an amount with no currency column will keep reading USD"}
	}
	out := strings.Replace(src, anchor, anchor+SettingsCurrencyDefine+"\n", 1)
	return out, []string{"app.currency is declared, so an amount with no currency column takes " +
		"the project's own (APP_CURRENCY, or PUT /api/settings)"}, nil
}

// updateSettingsCurrencyDeclaration brings an existing declaration up to date.
//
// A project that already had app.currency still had two real problems, and
// the v3.622.0 repair returned early whenever the key was present at all, so
// neither could ever be fixed by an upgrade (grit#325): Validate was NotEmpty,
// which takes "shillings" and "UGXX" and lets money.Exponent answer 2 for
// them, and a stored value beat APP_CURRENCY on a setting whose value is the
// scale the ledger is written at.
//
// Edited in place, line by line, rather than replaced with
// SettingsCurrencyDefine wholesale. defaults.go is the developer's file, and
// the first thing a project with one currency does to this declaration is
// change its Default: the report that found this had done exactly that. A
// byte-exact match would have skipped every project that had adopted the
// setting properly.
func updateSettingsCurrencyDeclaration(src string) (string, []string, []string) {
	key := strings.Index(src, `"app.currency"`)
	open := strings.LastIndex(src[:key], "Define(Setting{")
	if open < 0 {
		return src, nil, []string{"app.currency is declared outside a Define(Setting{...}) " +
			"block, so it was left alone: add EnvWins true and Validate CurrencyCode() by " +
			"hand, or a typo in the code stays a silent change of scale"}
	}
	closeRel := strings.Index(src[key:], "\n\t})\n")
	if closeRel < 0 {
		return src, nil, []string{"the app.currency declaration does not end where this " +
			"repair expects, so it was left alone: add EnvWins true and Validate " +
			"CurrencyCode() by hand"}
	}
	end := key + closeRel + len("\n\t})\n")

	block := src[open:end]
	updated := block
	var fixed []string

	// NotEmpty accepted "shillings". This setting picks the SCALE amounts are
	// stored at, so that was three orders of magnitude of silence.
	if strings.Contains(updated, "Validate: NotEmpty(),") {
		updated = strings.Replace(updated, "Validate: NotEmpty(),", "Validate: CurrencyCode(),", 1)
		fixed = append(fixed, "app.currency is validated as an ISO 4217 code rather than "+
			"merely non-empty, so UGXX is refused instead of being stored at USD's scale")
	}

	// The environment owns it. Inserted before Default rather than appended,
	// because Default is in every vintage of this declaration and the field
	// order then matches what the generator writes.
	if !strings.Contains(updated, "EnvWins") {
		marker := "\n\t\tDefault:"
		if i := strings.Index(updated, marker); i >= 0 {
			updated = updated[:i] + "\n\t\t// The environment owns this one. See the note on Setting.EnvWins." +
				"\n\t\tEnvWins: true," + updated[i:]
			fixed = append(fixed, "APP_CURRENCY now wins over a stored value, because the scale "+
				"a ledger is written at is not a preference")
		}
	}

	// The help text explained the scale and never said that changing it
	// converts nothing. Only replaced if it is still the text Grit wrote: a
	// project that has rewritten its own help keeps it.
	const oldHelpTail = `"is stored as 500000 under UGX and 50000000 under USD.",`
	if strings.Contains(updated, oldHelpTail) {
		updated = strings.Replace(updated, oldHelpTail,
			`"is stored as 500000 under UGX and 50000000 under USD. Changing it " +`+"\n"+
				"\t\t\t"+`"converts nothing: rows already written keep the scale they were " +`+"\n"+
				"\t\t\t"+`"written at, so a table can end up holding two. Treat a change as a " +`+"\n"+
				"\t\t\t"+`"migration, not a preference, which is why APP_CURRENCY wins over " +`+"\n"+
				"\t\t\t"+`"anything saved here.",`, 1)
		fixed = append(fixed, "and its help says that changing it converts no existing row")
	}

	if updated == block {
		return src, nil, nil
	}
	return src[:open] + updated + src[end:], fixed, nil
}
