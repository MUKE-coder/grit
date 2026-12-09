package main

import (
	"strings"
	"testing"
)

// `grit new my-app` run from a folder already called my-app scaffolds into it
// rather than nesting a second my-app inside it. That courtesy used to set
// opts.InPlace and leave the local inPlace alone, and everything that runs
// AFTER the scaffold computes its own root from the local:
//
//	projectRoot := projectName
//	if inPlace { projectRoot = "." }
//
// So the files landed in the current directory and every later step went
// looking in ./my-app, which does not exist. Frontend dependencies were
// installed into nothing. The access table was generated against nothing, and
// accessgen answers "no routes file" with no error at all, so nothing was
// printed: the project shipped without internal/access/registry.go and would
// not compile, on the undefined table its own access.go refers to.
//
// Both halves are read here in one test, because that is how the pair came
// apart: two copies of one answer, and only one of them written to.
func TestTheInPlaceAnswerReachesEverythingAfterTheScaffold(t *testing.T) {
	src := readNewCmdSource(t)

	// The rule has to move the variable the rest of the command reads.
	if strings.Contains(src, "opts.InPlace = true") {
		t.Error("grit new sets opts.InPlace directly. The local inPlace is what the " +
			"project root is computed from after the scaffold, so setting only opts " +
			"leaves those steps pointing at a directory that was never created")
	}
	if !strings.Contains(src, "opts.InPlace = inPlace") {
		t.Error("opts is no longer built from the local inPlace, so the scaffold and the " +
			"steps after it can disagree about where the project is")
	}

	// And the thing that let it ship unnoticed: a generator that found nothing
	// and said nothing.
	if !strings.Contains(src, `case res.Path == "":`) {
		t.Error("grit new no longer reports an access table that was not written. " +
			"accessgen returns no error when it cannot find routes.go, so a wrong " +
			"root is silent and the project does not compile")
	}
}
