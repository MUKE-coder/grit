package scaffold

// Admin sources, exported so a plugin's tests can read them.
//
// A plugin that contributes an admin screen agrees with the framework about
// several things it does not own: the markers its injections aim at, the field
// types a form understands, whether the form builder honours a component of
// its own, and how a table renders what the screen declares. Each pair fails
// silently when it breaks. An injection whose marker was renamed fails at
// install time on somebody else's project; a field hook the builder ignores
// leaves a JSON textarea over the column that decides what a paying customer
// can do, with nothing red anywhere.
//
// Read rather than copied, so renaming a marker here fails the plugin's test
// rather than every install of it.

// AdminResourceRegistry is resources/index.ts, which carries the two markers a
// plugin mounts a resource at: grit:resources and grit:resource-list.
func AdminResourceRegistry() string { return adminResourceRegistry() }

// AdminFormBuilder is the form builder, which decides what actually renders.
func AdminFormBuilder() string { return adminFormBuilder() }

// AdminCellRenderers is what a table column declaration turns into on screen.
func AdminCellRenderers() string { return adminCellRenderers() }

// ResourceStatsDispatch and ChartDispatch are the two switches the dashboard
// reads: the first fills a resource's Total and Latest tile, the second its
// Insights charts. Both are whitelists, so a resource a plugin registers in the
// admin is invisible to them until its case is injected, and the dashboard
// answers 500 for it on every load while the resource's own screen works.
func ResourceStatsDispatch() string { return resourceStatsDispatchGo() }

// ChartDispatch is the Insights half of the same pair.
func ChartDispatch() string { return chartDispatchGo() }
