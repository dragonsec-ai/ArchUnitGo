package fluentapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LukasNiessen/ArchUnitGo/common/archerror"
	kernel "github.com/LukasNiessen/ArchUnitGo/common/fluentapi"
	"github.com/LukasNiessen/ArchUnitGo/common/matching"
	filesextraction "github.com/LukasNiessen/ArchUnitGo/files/extraction"
	"github.com/LukasNiessen/ArchUnitGo/files/fluentapi"
)

// Every terminal of this module explains itself, which is what a report prints the `Because:` and `Compiled:`
// lines of a failure from. Checked at compile time, because an interface a terminal had stopped satisfying
// would fail nowhere else: a report of it would simply lose those lines.
var (
	_ kernel.Explained = fluentapi.FilesCyclesCondition{}
	_ kernel.Explained = fluentapi.FilesNamingCondition{}
	_ kernel.Explained = fluentapi.FilesAdherenceCondition{}
	_ kernel.Explained = fluentapi.FilesDependencyCondition{}
	_ kernel.Explained = fluentapi.FilesExternalDependencyCondition{}
)

func TestEveryTerminalOfThisModuleRecordsWhyItExists(t *testing.T) {
	// The reason is trimmed, and it travels with the patterns the rule was written with, in the order its
	// sentence names them: the scope's, then those of whatever the files are checked against — the object of a
	// dependency rule, the modules of an external one, the name or folder a naming rule requires.
	scope := fluentapi.ProjectFiles(nil).InFolder("internal/**")
	const reason = "  the domain is the one place a business rule lives \n"
	anything := func(filesextraction.FileInfo) bool { return true }

	for _, wanted := range []struct {
		name        string
		explanation kernel.Explanation
		patterns    []string
	}{
		{
			name:        "have no cycles",
			explanation: scope.Should().HaveNoCycles().Because(reason).Explanation(),
			patterns:    []string{"internal/**"},
		},
		{
			name:        "have name",
			explanation: scope.ShouldNot().HaveName("*_impl.go").Because(reason).Explanation(),
			patterns:    []string{"internal/**", "*_impl.go"},
		},
		{
			name:        "be in folder",
			explanation: scope.Should().BeInFolder("internal/domain/**").Because(reason).Explanation(),
			patterns:    []string{"internal/**", "internal/domain/**"},
		},
		{
			name:        "be in path",
			explanation: scope.Should().BeInPath("internal/**/*.go").Because(reason).Explanation(),
			patterns:    []string{"internal/**", "internal/**/*.go"},
		},
		{
			name:        "adhere to",
			explanation: scope.Should().AdhereTo(anything, "be anything at all").Because(reason).Explanation(),
			patterns:    []string{"internal/**"},
		},
		{
			name: "depend on files",
			explanation: scope.ShouldNot().DependOnFiles().InFolder("internal/db/**").Except("internal/db/model/**").
				Because(reason).Explanation(),
			patterns: []string{"internal/**", "internal/db/**", "internal/db/model/**"},
		},
		{
			name: "depend on external modules",
			explanation: scope.ShouldNot().DependOnExternalModules().Matching("gorm.io/**").Matching("database/sql").
				Because(reason).Explanation(),
			patterns: []string{"internal/**", "gorm.io/**", "database/sql"},
		},
	} {
		t.Run(wanted.name, func(t *testing.T) {
			if wanted.explanation.Because != "the domain is the one place a business rule lives" {
				t.Errorf("the reason is %q, want it trimmed", wanted.explanation.Because)
			}
			if patterns := sources(wanted.explanation.Patterns); !slices.Equal(patterns, wanted.patterns) {
				t.Errorf("the rule explains itself with %v, want %v", patterns, wanted.patterns)
			}
		})
	}
}

func TestAReasonSurvivesEveryVerbChainedAfterIt(t *testing.T) {
	// A builder is a value, so a reason given in the middle of a chain has to be carried by every value the
	// chain goes on to hand back — and a later Because is the reason, the way a later word is the sentence.
	rule := fluentapi.ProjectFiles(nil).InFolder("internal/api/**").ShouldNot().DependOnFiles().
		Because("the API reaches the database through the services").
		InFolder("internal/db/**").
		ExceptWithName("*_test.go")

	if explanation := rule.Explanation(); explanation.Because != "the API reaches the database through the services" {
		t.Errorf("after two more verbs the reason is %q, want the one given before them", explanation.Because)
	}
	if patterns := sources(rule.Explanation().Patterns); !slices.Equal(patterns,
		[]string{"internal/api/**", "internal/db/**", "*_test.go"}) {
		t.Errorf("the rule explains itself with %v, want every pattern of the chain", patterns)
	}

	replaced := rule.Because("the services check permissions")
	if explanation := replaced.Explanation(); explanation.Because != "the services check permissions" {
		t.Errorf("a second Because left the reason %q, want the later one", explanation.Because)
	}
	if explanation := rule.Explanation(); explanation.Because != "the API reaches the database through the services" {
		t.Errorf("a second Because changed the rule it was called on to %q, want a new value", explanation.Because)
	}
	if strings.Contains(rule.String(), "Because") || strings.Contains(rule.String(), "services") {
		t.Errorf("String() = %q, want the reason kept out of the rule's sentence", rule.String())
	}
}

func TestARuleWithoutAReasonExplainsItsPatternsAlone(t *testing.T) {
	// A reason is optional, and a rule without one is an ordinary rule: its report has no `Because:` line.
	explanation := fluentapi.ProjectFiles(nil).InFolder("internal/**").Should().HaveNoCycles().Explanation()

	if explanation.Because != "" {
		t.Errorf("a rule nobody gave a reason has the reason %q, want none", explanation.Because)
	}
}

func TestABlankReasonIsAUserErrorNamingBecause(t *testing.T) {
	// A Because with nothing in it is a sentence started and not finished: reported at the terminal, like every
	// argument the fluent API cannot use, rather than dropped.
	for _, reason := range []string{"", "   ", "\t\n"} {
		rule := fluentapi.ProjectFiles(nil).InFolder("internal/**").Should().HaveNoCycles().Because(reason)

		violations, err := rule.Check(nil)

		var user *archerror.UserError
		if !errors.As(err, &user) {
			t.Fatalf("Because(%q): Check error = %v, want a *archerror.UserError", reason, err)
		}
		if user.Operation != "because" || user.Subject != reason {
			t.Errorf("Because(%q): the error names %q %q, want the verb and the reason as given", reason, user.Operation, user.Subject)
		}
		if !errors.Is(err, kernel.ErrBlankReason) {
			t.Errorf("Because(%q): Check error = %v, want it to wrap ErrBlankReason", reason, err)
		}
		if violations != nil {
			t.Errorf("Because(%q): Check reports %v beside the error, want nothing said about the rule", reason, violations)
		}
		if !strings.Contains(rule.String(), "rejected") {
			t.Errorf("Because(%q): String() = %q, want the rejection visible in a test failure", reason, rule.String())
		}
	}
}

// sources are the patterns of an explanation as the user wrote them.
func sources(patterns []matching.Pattern) []string {
	written := make([]string, 0, len(patterns))
	for _, pattern := range patterns {
		written = append(written, pattern.Source())
	}
	return written
}
