package main

import (
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// A flag a command's help PROSE names is a flag somebody can find.
//
// grit#320 was filed because `grit routes --help` was read as documenting
// --write in four paragraphs and not listing it under Flags:. It does list it,
// and has since v3.411.14, so that report was about an older binary or a
// trimmed paste. The failure it describes is real all the same, and cheap to
// prevent in the other direction: a flag list is generated and prose is
// hand-written, so the prose is the half that can promise something the list
// does not have. A reader who checks the list and does not find it concludes
// the help is stale rather than that they misread.
//
// The rule is per LINE, not per command, because help text explains a command
// partly by showing neighbouring ones. A line that invokes `grit plugin add
// stripe --yes` is documenting grit plugin add, and the flag has to exist
// there. A line with no invocation in it is documenting the command whose help
// it is.
func TestEveryFlagTheProseNamesIsRegistered(t *testing.T) {
	root := rootCommand()
	var missing []string

	walkCommands(root, "grit", func(path string, cmd *cobra.Command) {
		for _, line := range strings.Split(cmd.Long+"\n"+cmd.Short, "\n") {
			for _, name := range flagsNamedIn(line) {
				target, where := commandDocumentedBy(root, cmd, path, line)
				if target.Flags().Lookup(name) != nil || target.InheritedFlags().Lookup(name) != nil {
					continue
				}
				if proseFlagsAboutAnotherCommand[path+" --"+name] != "" {
					continue
				}
				missing = append(missing, path+": --"+name+"  (the line documents "+where+")")
			}
		}
	})

	if len(missing) > 0 {
		sort.Strings(uniqueStrings(&missing))
		t.Errorf("%d flag(s) are promised by a command's help text and not registered where "+
			"the reader is sent to look:\n  %s\n\n"+
			"    Register the flag, name the subcommand that has it, or take it out of the\n"+
			"    prose. A reader who checks the Flags: list and does not find what the\n"+
			"    paragraphs promised concludes the help is stale (grit#320).",
			len(missing), strings.Join(missing, "\n  "))
	}
}

// The mentions that are prose about how something else was made, rather than
// an instruction to type a flag. Each one has to say which command owns it, or
// it is indistinguishable from the bug above.
var proseFlagsAboutAnotherCommand = map[string]string{
	"grit index --owned-by": "grit generate resource --owned-by: the sentence is about " +
		"what an indexed resource IS, not a flag to pass to grit index",
}

// proseFlag matches --long-name, and deliberately not -x: a single dash in
// prose is as often a dash.
var proseFlag = regexp.MustCompile(`--([a-z][a-z0-9-]{1,})\b`)

func flagsNamedIn(line string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range proseFlag.FindAllStringSubmatch(line, -1) {
		name := strings.TrimSuffix(m[1], "-")
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

// commandDocumentedBy resolves which command a line of help text is about: the
// one it invokes, when it invokes one, and otherwise the command whose help it
// is.
func commandDocumentedBy(root, self *cobra.Command, path, line string) (*cobra.Command, string) {
	at := strings.Index(line, "grit ")
	if at < 0 {
		return self, path
	}
	words := strings.Fields(line[at+len("grit "):])
	cmd, named := root, "grit"
	for _, word := range words {
		if strings.HasPrefix(word, "-") {
			break
		}
		child := childNamed(cmd, word)
		if child == nil {
			// An argument, not a subcommand: `grit new testbed --triple`.
			break
		}
		cmd, named = child, named+" "+word
	}
	if cmd == root {
		return self, path
	}
	return cmd, named
}

func childNamed(cmd *cobra.Command, name string) *cobra.Command {
	for _, child := range cmd.Commands() {
		if child.Name() == name {
			return child
		}
		for _, alias := range child.Aliases {
			if alias == name {
				return child
			}
		}
	}
	return nil
}

// walkCommands visits every command under root, with the path somebody types.
func walkCommands(cmd *cobra.Command, path string, visit func(string, *cobra.Command)) {
	visit(path, cmd)
	for _, child := range cmd.Commands() {
		if child.Hidden || child.Name() == "help" || child.Name() == "completion" {
			continue
		}
		walkCommands(child, path+" "+child.Name(), visit)
	}
}

func uniqueStrings(in *[]string) []string {
	seen := map[string]bool{}
	out := (*in)[:0]
	for _, s := range *in {
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	*in = out
	return *in
}

// An allowlist entry for a mention the prose no longer makes is an entry that
// will one day excuse a real one.
func TestTheProseFlagAllowlistIsNotStale(t *testing.T) {
	root := rootCommand()
	used := map[string]bool{}
	walkCommands(root, "grit", func(path string, cmd *cobra.Command) {
		for _, line := range strings.Split(cmd.Long+"\n"+cmd.Short, "\n") {
			for _, name := range flagsNamedIn(line) {
				used[path+" --"+name] = true
			}
		}
	})
	for key := range proseFlagsAboutAnotherCommand {
		if !used[key] {
			t.Errorf("the allowlist excuses %q and no help text names it any more: remove the line", key)
		}
	}
}

// And the thing grit#320 was actually about, held in place: the flag the
// doctor warning sends a reader to find.
func TestRoutesWriteIsBothDocumentedAndRegistered(t *testing.T) {
	cmd := routesCmd()
	if !strings.Contains(cmd.Long, "--write") {
		t.Error("grit routes no longer explains --write")
	}
	flag := cmd.Flags().Lookup("write")
	if flag == nil {
		t.Fatal("grit routes --write is not registered, so it cannot appear under Flags:")
	}
	if flag.Usage == "" {
		t.Error("--write has no usage text, so Flags: lists it with a blank description")
	}
}

// No flag's help text contains a backquote.
//
// cobra reads a backquoted word in a Usage string as the NAME of the flag's
// value, and prints it where the type would go. So
//
//	cmd.Flags().BoolVar(&adminOnly, "admin", false, "... as `grit new my-app --api --admin`")
//
// rendered as
//
//	--admin grit new my-app --api --admin   The API and the admin in one binary, ...
//
// A boolean flag advertised as taking a four-word value. Two flags had this
// and a third was added while fixing grit#320, which is what the check is
// for: the mistake is invisible in the source, because a backquote around a
// command is exactly how it would be written in prose anywhere else.
func TestNoFlagHelpContainsABackquote(t *testing.T) {
	var offenders []string
	walkCommands(rootCommand(), "grit", func(path string, cmd *cobra.Command) {
		cmd.LocalFlags().VisitAll(func(flag *pflag.Flag) {
			if !strings.Contains(flag.Usage, "`") {
				return
			}
			name, _ := pflag.UnquoteUsage(flag)
			offenders = append(offenders, path+" --"+flag.Name+
				": cobra renders the value as "+name)
		})
	})
	if len(offenders) > 0 {
		sort.Strings(uniqueStrings(&offenders))
		t.Errorf("%d flag(s) have a backquote in their help text, which cobra reads as the "+
			"name of the flag's value:\n  %s\n\n"+
			"    Drop the backquotes. Use them only to NAME a value, which is what the\n"+
			"    feature is for: \"the port to listen on\" with `port` in backquotes.",
			len(offenders), strings.Join(offenders, "\n  "))
	}
}
