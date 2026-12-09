package scaffold

import (
	"path/filepath"
	"strings"
	"testing"
)

// No emitted TypeScript file may end a line inside a quoted string.
//
// A Go raw string carries a newline happily, so a template written as
//
//	lines.join("
//	")
//
// compiles here and produces TypeScript that does not compile at all:
// "Unterminated string constant", and the admin will not build. It shipped
// that way in v3.609.0, in the one page the release was about, and survived
// two more releases: every check in CI reads the generator, and the generator
// was fine.
//
// TypeScript cannot span a line with a quoted string - that is what backticks
// are for - so "a line that ends inside one" is exact rather than a heuristic.
func TestNoEmittedStringRunsOffTheEndOfItsLine(t *testing.T) {
	root := t.TempDir()

	for path, body := range adminFileMap(root, tripleOptions()) {
		if !strings.HasSuffix(path, ".ts") && !strings.HasSuffix(path, ".tsx") {
			continue
		}
		if line, text := unterminatedLine(body); line > 0 {
			rel, _ := filepath.Rel(root, path)
			t.Errorf("%s:%d ends inside a string, so the project will not compile:\n  %s\n"+
				"A newline inside an emitted string literal is almost always a backslash "+
				"that something ate: write it as an escape.", rel, line, text)
		}
	}
}

// unterminatedLine returns the first line that ends inside a quoted string,
// and that line's text.
//
// Template literals are tracked across lines, because they are allowed to
// span them and everything inside one is somebody else's business. Comments
// are skipped for the same reason: an apostrophe in prose is not a string.
func unterminatedLine(src string) (int, string) {
	inTemplate := false
	inBlockComment := false

	for number, line := range strings.Split(src, "\n") {
		quote := byte(0)
		escaped := false

		for i := 0; i < len(line); i++ {
			ch := line[i]

			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' && (quote != 0 || inTemplate) {
				escaped = true
				continue
			}

			if inBlockComment {
				if ch == '*' && i+1 < len(line) && line[i+1] == '/' {
					inBlockComment = false
					i++
				}
				continue
			}
			if inTemplate {
				if ch == '`' {
					inTemplate = false
				}
				continue
			}
			if quote != 0 {
				if ch == quote {
					quote = 0
				}
				continue
			}

			switch {
			case ch == '/' && i+1 < len(line) && line[i+1] == '/':
				i = len(line)
			case ch == '/' && i+1 < len(line) && line[i+1] == '*':
				inBlockComment = true
				i++
			case ch == '`':
				inTemplate = true
			// Double quotes only. An apostrophe in JSX text ("You're all caught
			// up") is a character, not a string, and telling them apart properly
			// would mean parsing JSX. Every emitted string literal in these
			// templates uses double quotes, so this catches the bug without
			// inventing one.
			case ch == '"':
				quote = ch
			}
		}

		if quote != 0 {
			return number + 1, strings.TrimSpace(line)
		}
	}
	return 0, ""
}
