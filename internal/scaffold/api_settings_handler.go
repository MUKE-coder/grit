package scaffold

// apiSettingsHandlerGo emits internal/handlers/settings.go.
func apiSettingsHandlerGo() string { return tmpl("api/handlers/settings.go") }

// SettingsCurrencyDefine declares app.currency.
//
// Its own constant because two writers need the identical text: this template,
// for a new project, and repairSettingsCurrency, which adds it to a project
// generated before it existed. Without the declaration the key is undeclared,
// so settings.String answers "" for it AND the APP_CURRENCY override does
// nothing, which left an upgraded project with no way to say what it bills in
// (grit#322).
//
// Three things here come from grit#325, and all three are because this
// setting's value is a SCALE rather than a label. Note that the issue's own
// diagnosis was wrong: Define has always derived APP_CURRENCY from the key, so
// the override worked. These are the parts that did not.
//
//   - EnvWins, so APP_CURRENCY is the end of the argument rather than a
//     default a stored row overrides. The alternative is that the scale the
//     ledger is written at can be changed by anybody who can reach a settings
//     form, while every historical row keeps the old one.
//   - CurrencyCode instead of NotEmpty, because NotEmpty accepted "shillings"
//     and "UGXX" and money.Exponent answers 2 for anything it does not
//     recognise. A typo was every amount stored a hundred times too large.
//   - The last sentence of Help, because the old text explained the scale
//     beautifully and never said that changing it converts nothing.
const SettingsCurrencyDefine = `	Define(Setting{
		Key:   "app.currency",
		Type:  TypeString,
		Label: "Default currency",
		Help: "An ISO 4217 code, for example UGX or USD. Used wherever a figure " +
			"arrives with no currency beside it, which is every CSV import a " +
			"person exports from a spreadsheet. It decides the SCALE as well as " +
			"the label: UGX has no minor unit and USD has two, so the same cell " +
			"is stored as 500000 under UGX and 50000000 under USD. Changing it " +
			"converts nothing: rows already written keep the scale they were " +
			"written at, so a table can end up holding two. Treat a change as a " +
			"migration, not a preference, which is why APP_CURRENCY wins over " +
			"anything saved here.",
		Group: "General",
		// The environment owns this one. See the note on Setting.EnvWins.
		EnvWins:  true,
		Default:  "USD",
		Validate: CurrencyCode(),
		Order:    4,
	})
`

// apiSettingsDefaultsGo emits internal/settings/defaults.go: the declarations
// every project starts with.
//
// Real ones rather than a commented-out example, because a settings page with
// nothing on it teaches nobody the shape, and these four are wanted by
// essentially every application.
func apiSettingsDefaultsGo() string {
	return `package settings

// RegisterDefaults declares the settings every Grit project starts with.
//
// Called once at boot, before Init. Add your own beside these, or in the
// package that reads them, which is usually the better home: a setting
// declared next to its only caller cannot be orphaned by a refactor.
func RegisterDefaults() {
	Define(Setting{
		Key:      "app.name",
		Type:     TypeString,
		Label:    "Application name",
		Help:     "Shown in the browser title, emails and the admin header.",
		Group:    "General",
		Default:  "{{PROJECT}}",
		Validate: NotEmpty(),
		Order:    1,
	})

	Define(Setting{
		Key:     "app.support_email",
		Type:    TypeString,
		Label:   "Support email",
		Help:    "Where users are told to write when something goes wrong.",
		Group:   "General",
		Default: "",
		Order:   2,
	})

	Define(Setting{
		Key:   "app.timezone",
		Type:  TypeString,
		Label: "Default timezone",
		Help:  "An IANA name, for example Africa/Kampala. Used when a user has not chosen one.",
		Group: "General",
		// Per user, because a distributed team is the normal case and a single
		// global timezone quietly shows everybody else the wrong times.
		Scope:   User,
		Default: "UTC",
		Order:   3,
	})

` + SettingsCurrencyDefine + `
	Define(Setting{
		Key:   "mcp.instructions",
		Type:  TypeText,
		Label: "What connected agents are told",
		Help: "Sent to every agent on connect, and to the Ask panel with every " +
			"question. Say what this system is for and how your team uses it: " +
			"an agent told your vocabulary stops guessing at it. The difference " +
			"between \"a customer is a company, never a person\" being written " +
			"down and not is an afternoon of wrong records.",
		Group: "AI and agents",
		// Empty, so MCP_INSTRUCTIONS keeps working as the fallback: the
		// resolution order prefers a stored value over the environment, which
		// is exactly the behaviour wanted here. Writing the env value in as a
		// default would give a fresh install a stored copy that then stopped
		// tracking the environment.
		Default: "",
		Order:   1,
	})

	Define(Setting{
		Key:   "cors.origins",
		Type:  TypeText,
		Label: "Allowed browser origins",
		Help: "One per line. Sites whose browser JavaScript may call this API. " +
			"Add your storefront's domain here. Does not affect servers, mobile " +
			"apps or curl, none of which enforce CORS.",
		Group: "Security",
		// Empty by default, because the value that ships is whatever
		// CORS_ORIGINS says and the resolution order already prefers a stored
		// value over the environment. Writing the env value in as a default
		// here would mean a fresh install had a stored copy that then stopped
		// tracking the environment.
		Default: "",
		Order:   1,
	})

	Define(Setting{
		Key:   "cache.public_ttl_seconds",
		Type:  TypeNumber,
		Label: "Public response cache (seconds)",
		Help: "How long a public endpoint's response is reused. Read at startup, " +
			"so a change here needs a restart. 0 uses the 60 second default.",
		Group:    "Performance",
		Default:  "60",
		Validate: Between(0, 86400),
		Order:    1,
	})

	Define(Setting{
		Key:     "notifications.email_enabled",
		Type:    TypeBool,
		Label:   "Send notification emails",
		Help:    "Turn off to suppress all outbound notification mail without changing any code.",
		Group:   "Notifications",
		Default: "true",
		Order:   1,
	})
}
`
}
