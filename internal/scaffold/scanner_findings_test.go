package scaffold

import (
	"strings"
	"testing"
)

// Two findings gosec reports on a generated API, and the two shapes that bring
// them back.
//
// The Scan workflow builds a project and runs gosec over it, which is the only
// check in this repo that reads the emitted Go as Go rather than as a string.
// That makes it the slowest place to learn anything: a shape goes in here and
// comes back as a red nightly on somebody else's morning. These two guards read
// the templates directly, so the same mistake fails in seconds.
//
// Both were real, both shipped, and the Scan job was red for nine days over
// them (fixed in v3.643.1).

// The audit chain's hash is compared in constant time.
//
// gosec G409. A != on two strings returns at the first byte that differs, so
// the comparison takes a measurably different time per matching prefix. The
// attack on this particular call is thin, since the pass runs over rows already
// in the table and anybody who can time it can read the hash column, but a
// keyed chain is the one place a project is entitled to assume the comparisons
// are the careful kind.
func TestTheAuditChainComparesItsHashInConstantTime(t *testing.T) {
	src := apiAuditGo()
	if !strings.Contains(src, "package audit") {
		t.Fatal("apiAuditGo no longer emits the audit package, so this test is not reading what it thinks")
	}

	if !strings.Contains(src, "hmac.Equal([]byte(expected), []byte(e.Hash))") {
		t.Error("the audit chain no longer compares its hash with hmac.Equal: gosec reports G409 and the Scan workflow goes red")
	}
	if strings.Contains(src, "if expected != e.Hash {") {
		t.Error("the audit chain compares its hash with !=, which returns at the first differing byte")
	}
}

// Nothing reads a whole archive entry without a bound.
//
// gosec G110. A zip entry decompresses to whatever it likes, and io.ReadAll
// keeps going until the process dies, so a few kilobytes of archive can be
// gigabytes of memory. The header's own size field is not the bound, because
// the header is written by whoever made the archive: the LimitReader is.
func TestARestoreWillNotReadAnArchiveEntryWithoutABound(t *testing.T) {
	src := backupRestoreGo()
	if !strings.Contains(src, "func Restore(") {
		t.Fatal("backupRestoreGo no longer emits Restore, so this test is not reading what it thinks")
	}

	if !strings.Contains(src, "io.ReadAll(io.LimitReader(rc, allowed+1))") {
		t.Error("the restore no longer bounds what it reads out of an archive entry: gosec reports G110 and a backup file becomes a denial of service")
	}
	if strings.Contains(src, "io.ReadAll(rc)") {
		t.Error("the restore reads an archive entry with an unbounded io.ReadAll")
	}
	// Reading one byte past the limit is how an entry that reached it is told
	// apart from one that happens to be exactly that long. Without it a bomb
	// trimmed to the cap restores as a truncated dump.
	if !strings.Contains(src, "uint64(len(data)) > claimed") {
		t.Error("the restore does not check whether the limit was actually reached, so a truncated entry restores as a short dump")
	}
	// And the header is a claim, not a measurement: it is read to refuse early
	// with a message, never as the limit itself.
	if !strings.Contains(src, "f.UncompressedSize64 > claimed") {
		t.Error("the restore no longer refuses an entry whose header already says it is too big")
	}
}
