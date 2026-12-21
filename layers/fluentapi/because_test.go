package fluentapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LukasNiessen/ArchUnitGo/common/archerror"
	"github.com/LukasNiessen/ArchUnitGo/common/assertion"
	kernel "github.com/LukasNiessen/ArchUnitGo/common/fluentapi"
	"github.com/LukasNiessen/ArchUnitGo/layers/fluentapi"
)

// A policy explains itself, which is what a report prints the `Because:` and `Compiled:` lines of its
// failure from.
var _ kernel.Explained = fluentapi.LayersPolicyCondition{}

func TestAPolicyRecordsWhyItExistsWhereverTheReasonIsGiven(t *testing.T) {
	// The reason belongs to the whole policy, so it can be given before the first layer or on any clause, and
	// every clause and layer chained after it keeps it. The patterns are every layer's, in declaration order.
	const reason = "  the domain is the one layer every other may lean on  "
	declared := fluentapi.ProjectLayers(nil).
		Layer("api").DefinedByFolder("internal/api/**").
		Layer("domain").DefinedByFolder("internal/domain/**").Except("internal/domain/gen/**")

	for _, wanted := range []struct {
		name   string
		policy fluentapi.LayersPolicyCondition
	}{
		{
			name: "before the first layer",
			policy: fluentapi.ProjectLayers(nil).Because(reason).
				Layer("api").DefinedByFolder("internal/api/**").
				Layer("domain").DefinedByFolder("internal/domain/**").Except("internal/domain/gen/**").
				WhereLayer("domain").MayOnlyDependOnLayers().
				WhereLayer("api").MayNotDependOnLayers("db"),
		},
		{
			name: "on the first clause",
			policy: declared.WhereLayer("domain").MayOnlyDependOnLayers().Because(reason).
				WhereLayer("api").MayNotDependOnLayers("db"),
		},
		{
			name: "on the last clause",
			policy: declared.WhereLayer("domain").MayOnlyDependOnLayers().
				WhereLayer("api").MayNotDependOnLayers("db").Because(reason),
		},
	} {
		t.Run(wanted.name, func(t *testing.T) {
			explanation := wanted.policy.Explanation()

			if explanation.Because != "the domain is the one layer every other may lean on" {
				t.Errorf("the reason is %q, want it trimmed and kept", explanation.Because)
			}
			patterns := make([]string, 0, len(explanation.Patterns))
			for _, pattern := range explanation.Patterns {
				patterns = append(patterns, pattern.Source())
			}
			if want := []string{"internal/api/**", "internal/domain/**", "internal/domain/gen/**"}; !slices.Equal(patterns, want) {
				t.Errorf("the policy explains itself with %v, want every layer's patterns: %v", patterns, want)
			}
			if strings.Contains(wanted.policy.String(), "lean on") {
				t.Errorf("String() = %q, want the reason kept out of the policy's sentence", wanted.policy.String())
			}
		})
	}
}

func TestABlankReasonForAPolicyIsAUserErrorNamingBecause(t *testing.T) {
	// Before the first clause and on a clause alike, the blank reason is the user's mistake, reported by the
	// terminal like every other argument the policy could not use.
	for name, policy := range map[string]fluentapi.LayersPolicyCondition{
		"before the first layer": fluentapi.ProjectLayers(nil).Because(" ").
			Layer("api").DefinedByFolder("internal/api/**").WhereLayer("api").MayOnlyDependOnLayers(),
		"on a clause": fluentapi.ProjectLayers(nil).
			Layer("api").DefinedByFolder("internal/api/**").WhereLayer("api").MayOnlyDependOnLayers().Because(""),
	} {
		violations, err := policy.Check(nil)

		var user *archerror.UserError
		if !errors.As(err, &user) || user.Operation != "because" {
			t.Fatalf("%s: Check error = %v, want a *archerror.UserError naming Because", name, err)
		}
		if !errors.Is(err, kernel.ErrBlankReason) {
			t.Errorf("%s: Check error = %v, want it to wrap ErrBlankReason", name, err)
		}
		if violations != nil {
			t.Errorf("%s: Check reports %v beside the error, want nothing said about the policy", name, violations)
		}
	}
}

func TestAnEmptyLayerIsReportedAsTheLayerItIs(t *testing.T) {
	// One population per declared layer, each named as its group, so that an empty-test report can say which
	// layer of a policy came to nothing rather than only which pattern did.
	root := writeLayeredFixtureProject(t)
	policy := fixturePolicy(t, root).
		Layer("cache").DefinedByFolder("internal/cache/**").
		WhereLayer("cache").MayOnlyDependOnLayers()

	violations, err := policy.Check(nil)
	if err != nil {
		t.Fatalf("checking %s failed: %v", policy, err)
	}
	if len(violations) != 1 {
		t.Fatalf("%s reported %v, want the one layer nobody is in", policy, violations)
	}
	empty, ok := violations[0].(assertion.EmptyTestViolation)
	if !ok {
		t.Fatalf("%s reported a %T, want an EmptyTestViolation", policy, violations[0])
	}
	if empty.Group != `layer "cache"` || empty.Role != assertion.RoleSubject {
		t.Errorf("the empty test is of the group %q on the side %d, want the layer nobody is in, as the subject",
			empty.Group, empty.Role)
	}
}
