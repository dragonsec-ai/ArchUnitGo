package fluentapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LukasNiessen/ArchUnitGo/common/assertion"
	kernel "github.com/LukasNiessen/ArchUnitGo/common/fluentapi"
	"github.com/LukasNiessen/ArchUnitGo/slices/fluentapi"
)

// Both terminals of this module explain themselves, which is what a report prints the `Because:` and
// `Compiled:` lines of a failure from.
var (
	_ kernel.Explained = fluentapi.SlicesDependencyCondition{}
	_ kernel.Explained = fluentapi.SlicesDiagramCondition{}
)

func TestBothTerminalsOfThisModuleRecordWhyTheyExist(t *testing.T) {
	// The reason is trimmed, survives the modifiers chained after it, and travels with the pattern the slicing
	// was written with — the one a report shows compiled, because a slicing pattern is a glob with a capture.
	slicing := fluentapi.ProjectSlices(nil).DefinedBy("internal/(**)/**")
	const reason = "\tthe api reaches the database through the domain\n"

	for name, explanation := range map[string]kernel.Explanation{
		"contain dependency": slicing.ShouldNot().ContainDependency("api", "db").Because(reason).Explanation(),
		"adhere to diagram": slicing.Should().AdhereToDiagram("[api] --> [domain]").Because(reason).
			IgnoringOrphanSlices().IgnoringExternalSlices().Explanation(),
	} {
		if explanation.Because != "the api reaches the database through the domain" {
			t.Errorf("%s: the reason is %q, want it trimmed and kept", name, explanation.Because)
		}
		if len(explanation.Patterns) != 1 || explanation.Patterns[0].Source() != "internal/(**)/**" ||
			!explanation.Patterns[0].FromGlob() {
			t.Errorf("%s: the rule explains itself with %v, want the slicing's glob", name, explanation.Patterns)
		}
	}
}

func TestABlankReasonForARuleAboutSlicesIsAUserErrorNamingBecause(t *testing.T) {
	slicing := fluentapi.ProjectSlices(nil).DefinedBy("internal/(**)/**")

	for name, rule := range map[string]kernel.Checkable{
		"contain dependency": slicing.ShouldNot().ContainDependency("api", "db").Because("  "),
		"adhere to diagram":  slicing.Should().AdhereToDiagram("[api] --> [domain]").Because(""),
	} {
		violations, err := rule.Check(nil)

		if user := userError(t, err); user.Operation != "because" {
			t.Errorf("%s: the error names the verb %q, want because", name, user.Operation)
		}
		if !errors.Is(err, kernel.ErrBlankReason) {
			t.Errorf("%s: Check error = %v, want it to wrap ErrBlankReason", name, err)
		}
		if violations != nil {
			t.Errorf("%s: Check reports %v beside the error, want nothing said about the rule", name, violations)
		}
	}
}

func TestTheTwoEndsOfARuleAboutSlicesNobodyIsInAreToldApart(t *testing.T) {
	// The slice a rule is about and the slice it targets are two halves of the sentence, and a reader fixing
	// one has to know which: the empty test of each names its slice as its group and its side of the rule.
	root := writeSlicedFixtureProject(t)
	rule := fixtureSlicing(t, root).ShouldNot().ContainDependency("transport", "storage")

	violations, err := rule.Check(nil)
	if err != nil {
		t.Fatalf("checking %s failed: %v", rule, err)
	}

	sides := make([]string, 0, len(violations))
	for _, violation := range violations {
		empty := emptyTestViolation(t, violation)
		side := "subject"
		if empty.Role == assertion.RoleObject {
			side = "object"
		}
		sides = append(sides, empty.Group+" as the "+side)
	}
	if want := []string{`slice "transport" as the subject`, `slice "storage" as the object`}; !slices.Equal(sides, want) {
		t.Errorf("the rule reported the empty slices %v, want %v", sides, want)
	}
	if strings.Contains(rule.String(), "Because") {
		t.Errorf("String() = %q, want no reason in a rule that was given none", rule.String())
	}
}
