package fluentapi_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/LukasNiessen/ArchUnitGo/common/archerror"
	"github.com/LukasNiessen/ArchUnitGo/common/assertion"
	kernel "github.com/LukasNiessen/ArchUnitGo/common/fluentapi"
	"github.com/LukasNiessen/ArchUnitGo/metrics/calculation"
	metricsextraction "github.com/LukasNiessen/ArchUnitGo/metrics/extraction"
	"github.com/LukasNiessen/ArchUnitGo/metrics/fluentapi"
)

// Every terminal of this module explains itself, which is what a report prints the `Because:` and `Compiled:`
// lines of a failure from.
var (
	_ kernel.Explained = fluentapi.MetricsThresholdCondition{}
	_ kernel.Explained = fluentapi.MetricsSatisfactionCondition{}
	_ kernel.Explained = fluentapi.MetricsZoneCondition{}
)

func TestEveryTerminalOfThisModuleRecordsWhyItExists(t *testing.T) {
	// The reason is trimmed, and it travels with the patterns of the scope verbs, in the order they were
	// chained, exclusions after the selector they qualify.
	scope := fluentapi.Metrics(nil).InFolder("internal/**").Except("internal/gen/**").ForClassesMatching("*Service")
	const reason = "  a service with more methods than this has more than one job "
	wide := func(calculation.Measurement, metricsextraction.ClassInfo) bool { return true }

	for name, explanation := range map[string]kernel.Explanation{
		"should be below": scope.Count().MethodCount().ShouldBeBelow(10).Because(reason).Explanation(),
		"should satisfy":  scope.Count().MethodCount().ShouldSatisfy(wide, "be narrow").Because(reason).Explanation(),
		"should not be in a zone": scope.Distance().ShouldNotBeInZoneOfPain().Because(reason).
			Explanation(),
	} {
		if explanation.Because != "a service with more methods than this has more than one job" {
			t.Errorf("%s: the reason is %q, want it trimmed", name, explanation.Because)
		}
		patterns := make([]string, 0, len(explanation.Patterns))
		for _, pattern := range explanation.Patterns {
			patterns = append(patterns, pattern.Source())
		}
		if want := []string{"internal/**", "internal/gen/**", "*Service"}; !slices.Equal(patterns, want) {
			t.Errorf("%s: the rule explains itself with %v, want %v", name, patterns, want)
		}
	}
}

func TestABlankReasonForARuleAboutNumbersIsAUserErrorNamingBecause(t *testing.T) {
	scope := fluentapi.Metrics(nil).InFolder("internal/**")
	wide := func(calculation.Measurement, metricsextraction.ClassInfo) bool { return true }

	for name, rule := range map[string]kernel.Checkable{
		"should be below":         scope.Count().LinesOfCode().ShouldBeBelow(400).Because(" "),
		"should satisfy":          scope.Count().MethodCount().ShouldSatisfy(wide, "be narrow").Because(""),
		"should not be in a zone": scope.Distance().ShouldNotBeInZoneOfUselessness().Because("\n"),
	} {
		violations, err := rule.Check(nil)

		var user *archerror.UserError
		if !errors.As(err, &user) || user.Operation != "because" {
			t.Fatalf("%s: Check error = %v, want a *archerror.UserError naming Because", name, err)
		}
		if !errors.Is(err, kernel.ErrBlankReason) {
			t.Errorf("%s: Check error = %v, want it to wrap ErrBlankReason", name, err)
		}
		if violations != nil {
			t.Errorf("%s: Check reports %v beside the error, want nothing said about the rule", name, violations)
		}
	}
}

func TestAnEmptyMeasurementNamesWhatItFoundNoneOf(t *testing.T) {
	// The empty test names the selection that came back empty, with the patterns that made it. A scope that
	// selected files of which none declares a class has no class to measure, and says so — `no class matches`
	// — rather than claiming the pattern matched no file, which it did. A class pattern with a typo in it
	// empties the classes of a folder that has files, whatever the metric reads, so the classes and that
	// pattern are what is named; a folder with a typo in it is named as files, without the class pattern that
	// had nothing to choose from. A zone rule is about packages, and says that.
	locator := measuredProject(t)
	wide := func(calculation.Measurement, metricsextraction.ClassInfo) bool { return true }
	classes := fluentapi.Metrics(locator).InFolder("internal/api/**").ForClassesMatching("*Servise")

	for _, wanted := range []struct {
		name     string
		rule     kernel.Checkable
		noun     string
		patterns []string
	}{
		{
			name: "a class metric over files without a class", noun: "class", patterns: []string{"main.go"},
			rule: fluentapi.Metrics(locator).WithName("main.go").Count().MethodCount().ShouldBeBelow(10),
		},
		{
			name: "a predicate over files without a class", noun: "class", patterns: []string{"main.go"},
			rule: fluentapi.Metrics(locator).WithName("main.go").Count().FieldCount().ShouldSatisfy(wide, "be any"),
		},
		{
			name: "a file metric over no file", noun: "", patterns: []string{"internal/apis/**"},
			rule: fluentapi.Metrics(locator).InFolder("internal/apis/**").Count().LinesOfCode().ShouldBeBelow(10),
		},
		{
			name: "a zone over no package", noun: "package", patterns: []string{"internal/apis/**"},
			rule: fluentapi.Metrics(locator).InFolder("internal/apis/**").Distance().ShouldNotBeInZoneOfPain(),
		},
		{
			name: "a class metric whose class pattern has a typo", noun: "class", patterns: []string{"*Servise"},
			rule: classes.Count().MethodCount().ShouldBeBelow(10),
		},
		{
			name: "a file metric whose class pattern has a typo", noun: "class", patterns: []string{"*Servise"},
			rule: classes.Count().LinesOfCode().ShouldBeBelow(10),
		},
		{
			name: "a predicate whose class pattern has a typo", noun: "class", patterns: []string{"*Servise"},
			rule: classes.Count().FieldCount().ShouldSatisfy(wide, "be any"),
		},
		{
			name: "a zone whose class pattern has a typo", noun: "class", patterns: []string{"*Servise"},
			rule: classes.Distance().ShouldNotBeInZoneOfPain(),
		},
		{
			name: "a folder with a typo before a class pattern", noun: "", patterns: []string{"internal/apis/**"},
			rule: fluentapi.Metrics(locator).InFolder("internal/apis/**").ForClassesMatching("*Handler").
				Count().MethodCount().ShouldBeBelow(10),
		},
	} {
		t.Run(wanted.name, func(t *testing.T) {
			violations, err := wanted.rule.Check(nil)
			if err != nil {
				t.Fatalf("checking %s failed: %v", wanted.rule, err)
			}
			if len(violations) != 1 {
				t.Fatalf("%s reported %v, want the one empty test", wanted.rule, violations)
			}
			empty, ok := violations[0].(assertion.EmptyTestViolation)
			if !ok {
				t.Fatalf("%s reported a %T, want an EmptyTestViolation", wanted.rule, violations[0])
			}
			if empty.Noun != wanted.noun {
				t.Errorf("the empty test names its selection %q, want %q", empty.Noun, wanted.noun)
			}
			written := make([]string, 0, len(empty.Selectors))
			for _, selector := range empty.Selectors {
				written = append(written, selector.Patterns()[0].Source())
			}
			if !slices.Equal(written, wanted.patterns) {
				t.Errorf("the empty test names the patterns %q, want %q", written, wanted.patterns)
			}
		})
	}
}
