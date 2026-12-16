package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// A hand-rolled concurrency cap is a buffered channel of struct{}: send to take
// a slot, receive to give it back. Five of them lived in the emitted templates,
// each with its own acquire and release shape, and one of them (the media
// chain's apply) released with a bare receive after the call instead of a
// defer. A panic in the work therefore kept the slot, and losing as many as the
// cap stops every image operation in the process forever, with no error and no
// log line. See grit#332.
//
// They all go through internal/slots now. These tests are what stops the sixth
// one being written by hand.

// handRolledSemaphore is the call form, not the idea: a guard matching prose
// would also match the paragraph above it.
const handRolledSemaphore = "make(chan struct{}, "

// allowedHandRolled is every place an emitted or framework source may still
// build a buffered struct{} channel, and why. Anything not on this list is a
// test failure, so a sixth cap cannot arrive quietly.
var allowedHandRolled = map[string]string{
	// The one implementation. Everything else calls it.
	"internal/scaffold/api_slots_files.go": "the slots package itself",
	// A wake signal of one, not a cap: it coalesces notifications so a
	// writer never blocks. Nothing waits on it for a permit.
	"internal/plugin/video/video_service.go.tmpl": "a size-1 wake channel",
}

// enclosingFunc is the name of the function a line sits in, read by scanning
// back to the nearest declaration. Emitted code lives in string literals, so
// there is no AST to ask: this is the cheap approximation, and it only has to
// be right about whether the name begins with Test.
//
// It replaced a list of files exempted from the defer rule, which was unsound:
// api_media_files.go emits transform.go AND transform_test.go, so exempting
// the file would have exempted production code along with the test. A mutation
// that moved a production violation into that file passed the old check.
func enclosingFunc(lines []string, i int) string {
	for ; i >= 0; i-- {
		trimmed := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(trimmed, "func ") {
			continue
		}
		name := strings.TrimPrefix(trimmed, "func ")
		// A method: step over the receiver.
		if strings.HasPrefix(name, "(") {
			if end := strings.Index(name, ")"); end >= 0 {
				name = strings.TrimSpace(name[end+1:])
			}
		}
		if open := strings.Index(name, "("); open >= 0 {
			name = name[:open]
		}
		return strings.TrimSpace(name)
	}
	return ""
}

// isTestFunc covers the names `go test` treats as tests. A test of the cap
// itself legitimately holds every slot and gives them all back at the end,
// which is the one place the defer rule does not apply.
func isTestFunc(name string) bool {
	for _, prefix := range []string{"Test", "Benchmark", "Fuzz", "Example"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// capVariables are the emitted caps. Working one as a channel is the old
// hand-rolled shape, and it is what the emitted TESTS still did after the
// production code moved over: go build does not compile tests, so the project
// built and only go test found it.
var capVariables = []string{"transformSlots", "detachedSlots", "uploadSlots"}

// sourcesThatEmit walks every file this repo writes into a project, or writes
// a project from: the scaffold's emitters and their .tmpl files, the
// generator's, and the plugins'.
var (
	emittedOnce    sync.Once
	emittedSources map[string]string
)

// Six tests ask for this and the walk reads about 840 files, so it is read
// once per package run rather than six times. internal/scaffold is already
// the slowest package in the repo and over the default go test timeout on a
// Windows machine; a guard is not worth six passes over the tree.
func sourcesThatEmit(t *testing.T) map[string]string {
	t.Helper()
	emittedOnce.Do(func() { emittedSources = walkEmittedSources(t) })
	if len(emittedSources) == 0 {
		t.Fatal("no emitted sources were read")
	}
	return emittedSources
}

func walkEmittedSources(t *testing.T) map[string]string {
	t.Helper()

	out := map[string]string{}
	for _, dir := range []string{"scaffold", "generate", "plugin"} {
		root := filepath.Join("..", dir)
		err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return err
			}
			ext := filepath.Ext(path)
			if ext != ".go" && ext != ".tmpl" {
				return nil
			}
			// This repo's own tests are not emitted into anything. They are
			// skipped because they quote the shapes these guards look for, in
			// order to assert on them: a guard that reads them finds its own
			// subject written out as a string literal and reports the
			// assertion as the defect.
			//
			// The emitted tests are NOT skipped here. They live inside
			// ordinary .go files as string literals, such as
			// api_media_chain_test_files.go, which is the whole reason
			// TestNoEmittedSourceWorksACapAsAChannel exists.
			if strings.HasSuffix(path, "_test.go") {
				return nil
			}
			b, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			rel := filepath.ToSlash(filepath.Join("internal", strings.TrimPrefix(filepath.ToSlash(path), "../")))
			out[rel] = string(b)
			return nil
		})
		if err != nil {
			t.Fatalf("walking %s: %v", root, err)
		}
	}
	// A sweep that stops matching must not look like a pass.
	if len(out) < 500 {
		t.Fatalf("read only %d sources; the walk is not reaching the templates", len(out))
	}
	return out
}

func TestNoTemplateRollsItsOwnSemaphore(t *testing.T) {
	for rel, src := range sourcesThatEmit(t) {
		if !strings.Contains(src, handRolledSemaphore) {
			continue
		}
		if _, ok := allowedHandRolled[rel]; ok {
			continue
		}
		for i, line := range strings.Split(src, "\n") {
			if strings.Contains(line, handRolledSemaphore) {
				t.Errorf("%s:%d caps concurrency with its own channel:\n\t%s\n"+
					"Use slots.New(n) and defer the release it hands back. A cap "+
					"released anywhere but a defer keeps its slot when the work "+
					"panics, and enough of those stop every caller forever "+
					"(grit#332). If this one is genuinely not a cap, add it to "+
					"allowedHandRolled with the reason.",
					rel, i+1, strings.TrimSpace(line))
			}
		}
	}
}

// Every allowlist entry must still be reachable, or it is describing a file
// that has moved and the guard has a hole where it thinks it has an exemption.
func TestEveryHandRolledExemptionIsStillThere(t *testing.T) {
	sources := sourcesThatEmit(t)
	for rel, why := range allowedHandRolled {
		src, ok := sources[rel]
		if !ok {
			t.Errorf("%s is exempted as %q but no longer exists; drop the exemption", rel, why)
			continue
		}
		if !strings.Contains(src, handRolledSemaphore) {
			t.Errorf("%s is exempted as %q but no longer builds one; drop the exemption", rel, why)
		}
	}
}

// Hold() blocks and hands back a release. Taking one without deferring it is
// the exact defect in grit#332, so the shape is checked rather than trusted.
func TestEveryHeldSlotIsReleasedInADefer(t *testing.T) {
	checked := 0
	for rel, src := range sourcesThatEmit(t) {
		lines := strings.Split(src, "\n")
		for i, line := range lines {
			if !strings.Contains(line, ".Hold()") {
				continue
			}
			// A wrapper returning the call (return x.Hold()) hands the
			// obligation to its caller, which is where the defer belongs.
			if strings.Contains(line, "return ") {
				continue
			}
			// A test of the cap holds every slot on purpose and releases them
			// together at the end. Read from the enclosing function rather
			// than the file, because one emitter writes both a production
			// file and the test beside it.
			if isTestFunc(enclosingFunc(lines, i)) {
				continue
			}
			checked++
			next := ""
			if i+1 < len(lines) {
				next = lines[i+1]
			}
			if !strings.Contains(next, "defer release()") {
				t.Errorf("%s:%d takes a slot without deferring the release:\n\t%s\n\t%s\n"+
					"A slot given back anywhere but a defer is kept when the "+
					"work panics (grit#332).",
					rel, i+1, strings.TrimSpace(line), strings.TrimSpace(next))
			}
		}
	}
	// The five sites this was written for: if the emitters stop producing
	// Hold() at all, the loop above passes by reading nothing.
	if checked < 5 {
		t.Errorf("found only %d Hold() calls in the templates; expected the five capped sites", checked)
	}
}

// The miss that this guard was extended for. The production code moved to
// slots and the emitted TESTS kept sending to the cap as a channel. go build
// does not compile test files, so the generated project built cleanly and only
// go test in a real project found it: two emitted test files, in a third
// emitter nobody thought to grep.
func TestNoEmittedSourceWorksACapAsAChannel(t *testing.T) {
	for rel, src := range sourcesThatEmit(t) {
		if rel == "internal/scaffold/api_slots_files.go" {
			continue // the implementation, where the channel is the point
		}
		lines := strings.Split(src, "\n")
		for i, line := range lines {
			for _, name := range capVariables {
				send := name + " <- struct{}{}"
				recv := "<-" + name
				if !strings.Contains(line, send) && !strings.Contains(line, recv) {
					continue
				}
				t.Errorf("%s:%d works the %s cap as a channel:\n\t%s\n"+
					"Take it with Hold, TryHold or Acquire and call the release "+
					"it returns. This is the shape that kept a slot on panic "+
					"(grit#332), and an emitted test doing it does not fail "+
					"go build, only go test in a real project.",
					rel, i+1, name, strings.TrimSpace(line))
			}
		}
	}
}

// enclosingFunc is what decides whether the defer rule applies, so it is
// checked directly rather than only through the sweep that uses it.
func TestEnclosingFuncNamesTheRightFunction(t *testing.T) {
	lines := strings.Split(`func Transform(r io.Reader) error {
	release := transformSlots.Hold()
	defer release()
}

func (i *Image) apply(op string, fn func() error) *Image {
	release := transformSlots.Hold()
}

func TestTheChainWaitsForATransformSlot(t *testing.T) {
	held = append(held, transformSlots.Hold())
}`, "\n")

	for _, c := range []struct {
		line int
		want string
		test bool
	}{
		{1, "Transform", false},
		{6, "apply", false}, // a method: the receiver is stepped over
		{10, "TestTheChainWaitsForATransformSlot", true},
	} {
		got := enclosingFunc(lines, c.line)
		if got != c.want {
			t.Errorf("line %d is in %q, want %q", c.line, got, c.want)
		}
		if isTestFunc(got) != c.test {
			t.Errorf("isTestFunc(%q) = %v, want %v", got, isTestFunc(got), c.test)
		}
	}
	// A line with no declaration above it at all, such as one in a package
	// doc comment, belongs to no function and must not inherit one.
	preamble := strings.Split("// Package slots caps concurrency.\n//\n//\trelease := s.Hold()\npackage slots", "\n")
	if got := enclosingFunc(preamble, 2); got != "" {
		t.Errorf("a line before any declaration is in %q, want no function", got)
	}
}

// A framework-owned package needs the new-project map AND the upgrade writer.
// One without the other means new projects get it and existing ones do not, or
// the reverse, and both read as working on whichever machine you tried.
func TestTheSlotsPackageIsOnBothDeliveryLists(t *testing.T) {
	newProject, err := os.ReadFile("api_files.go")
	if err != nil {
		t.Fatalf("reading api_files.go: %v", err)
	}
	if !strings.Contains(string(newProject), `"internal", "slots", "slots.go"`) {
		t.Error("api_files.go does not write internal/slots, so a new project has no slots package")
	}

	upgrade, err := os.ReadFile("upgrade.go")
	if err != nil {
		t.Fatalf("reading upgrade.go: %v", err)
	}
	if !strings.Contains(string(upgrade), "WriteSlotsPackage(") {
		t.Error("upgrade.go does not call WriteSlotsPackage, so an existing project " +
			"gets templates that import a package it does not have")
	}
}

// The media chain is where the bug was. Four call sites in one emitted file
// used the cap and three of them deferred, which is why it went unnoticed.
func TestTheMediaChainDefersEveryTransformSlot(t *testing.T) {
	src := mediaImageGo()
	if got := strings.Count(src, "transformSlots.Hold()"); got != 4 {
		t.Fatalf("the chain takes %d transform slots, expected 4; a call site was "+
			"added or removed and this guard no longer covers it", got)
	}
	if strings.Contains(src, "<-transformSlots") || strings.Contains(src, "transformSlots <-") {
		t.Error("the chain still works the cap channel directly, which is the shape " +
			"that kept a slot on panic (grit#332)")
	}
	if got := strings.Count(src, "defer release()"); got != 4 {
		t.Errorf("%d of the chain's 4 transform slots are deferred", got)
	}
}
