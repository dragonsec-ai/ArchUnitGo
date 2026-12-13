package archtest_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/LukasNiessen/ArchUnitGo/archtest"
	kernel "github.com/LukasNiessen/ArchUnitGo/common/assertion"
	"github.com/LukasNiessen/ArchUnitGo/common/fluentapi"
	"github.com/LukasNiessen/ArchUnitGo/common/matching"
)

// The handles a framework hands a test satisfy the helper's interface, both the stdlib's own and one written
// by hand, which is the whole of what "framework-agnostic" means here. Checked at compile time, because an
// interface that had grown a method *testing.T does not have would fail nowhere else.
var (
	_ archtest.TestingT = (*testing.T)(nil)
	_ archtest.TestingT = (*testing.B)(nil)
	_ archtest.TestingT = testing.TB(nil)
	_ archtest.TestingT = (*recorder)(nil)
	_ archtest.TestingT = (*bareRecorder)(nil)
)

func TestARuleThatHoldsIsReportedNowhereAtAll(t *testing.T) {
	// A passing assertion says nothing: a suite that printed its successes would bury the one failure someone
	// has to read. The pass is the empty violation list, as it is everywhere else in the library.
	framework := &recorder{}
	rule := &stubRule{sentence: "project files, should, have no cycles"}

	archtest.AssertPasses(framework, rule, nil)

	if failures := framework.failures(t); len(failures) != 0 {
		t.Errorf("a rule that holds reported %v, want nothing", failures)
	}
	if rule.checks != 1 {
		t.Errorf("the rule was checked %d times, want exactly once", rule.checks)
	}
}

func TestARuleThatDoesNotHoldIsOneFailureCarryingTheWholeReport(t *testing.T) {
	// One Error call, not one per violation: a framework counts failures, and a rule that names forty files is
	// one thing that is wrong. The rule's own sentence heads the report, and under it is what ResultFactory
	// shaped — so this layer has one idea of how a failure reads, whoever prints it.
	framework := &recorder{}
	rule := &stubRule{
		sentence:   `project files, in folder "common/matching", should, filename matches "regex_factory.go"`,
		violations: namingViolations(t, "common/matching/filter.go", "common/matching/match_target.go"),
	}

	plainOutput(t)

	archtest.AssertPasses(framework, rule, nil)

	// The header on lines of its own — the message starts with a line break, so that the labels line up
	// under the file and line the testing package prints in front of the first line — then the report, and
	// the closing note under it.
	want := "\n" +
		`Rule:     project files, in folder "common/matching", should, filename matches "regex_factory.go"` + "\n" +
		"\n" +
		"2 violations:\n" +
		`  1. common/matching/filter.go: should, filename matches "*_service.go"; it does not` + "\n" +
		`  2. common/matching/match_target.go: should, filename matches "*_service.go"; it does not` + "\n" +
		"\n" +
		theClosingNote
	failures := framework.failures(t)
	if len(failures) != 1 {
		t.Fatalf("a rule that does not hold reported %d failures, want the one report:\n%v", len(failures), failures)
	}
	if failures[0] != want {
		t.Errorf("the failure reads\n%s\nwant\n%s", failures[0], want)
	}
}

func TestTheFailureIsAttributedToTheTestThatAssertedIt(t *testing.T) {
	// Helper() is what puts the file and line of the user's own AssertPasses call on the failure instead of a
	// line inside this file, and it is called whether or not the rule holds — a helper that only marked itself
	// on the way to a failure would be one whose passing calls a framework still counts as frames of its own.
	for _, violations := range [][]kernel.Violation{nil, namingViolations(t, "a.go")} {
		framework := &recorder{}

		archtest.AssertPasses(framework, &stubRule{violations: violations}, nil)

		if framework.helpers != 1 {
			t.Errorf("with %d violations the helper marked itself %d times, want exactly once", len(violations), framework.helpers)
		}
	}
}

func TestAFrameworkWithoutHelperStillGetsTheReport(t *testing.T) {
	// The framework-agnostic promise held to the word: Helper() is a convenience the stdlib has and a smaller
	// framework may not, so it is asked for rather than required. Error is the whole interface, and a handle
	// with nothing but Error reports exactly what the stdlib's does.
	framework := &bareRecorder{}
	rule := &stubRule{sentence: "project files, should, have no cycles", violations: namingViolations(t, "a.go")}

	archtest.AssertPasses(framework, rule, nil)

	stdlibShaped := &recorder{}
	archtest.AssertPasses(stdlibShaped, &stubRule{
		sentence:   "project files, should, have no cycles",
		violations: namingViolations(t, "a.go"),
	}, nil)

	failures := framework.failures(t)
	if len(failures) != 1 {
		t.Fatalf("a handle with nothing but Error reported %d failures, want the one report:\n%v", len(failures), failures)
	}
	if want := stdlibShaped.failures(t); failures[0] != want[0] {
		t.Errorf("it reads\n%s\nwant what a handle with Helper() gets\n%s", failures[0], want[0])
	}
}

func TestATechnicalFailureOfTheCheckIsReportedAsOneRatherThanAsAViolation(t *testing.T) {
	// A project that will not load and a rule that does not hold are different problems for whoever reads the
	// output, and the words say which. The violations are not reported at all: Check's contract is that they
	// say nothing when the error is non-nil, so naming a file here would be inventing an architecture mistake.
	framework := &recorder{}
	rule := &stubRule{
		sentence:   "project files, should, have no cycles",
		violations: namingViolations(t, "invented.go"),
		err:        errors.New("no go.mod at or above /tmp/nowhere"),
	}
	plainOutput(t)

	archtest.AssertPasses(framework, rule, nil)

	failures := framework.failures(t)
	if len(failures) != 1 {
		t.Fatalf("a check that failed reported %d failures, want the one:\n%v", len(failures), failures)
	}
	want := "the rule could not be checked: no go.mod at or above /tmp/nowhere"
	if failures[0] != want {
		t.Errorf("the failure reads\n%s\nwant\n%s", failures[0], want)
	}
	if strings.Contains(failures[0], "invented.go") {
		t.Errorf("the failure reads\n%s\nwant nothing said about the violations the failed check returned", failures[0])
	}
}

func TestANilRuleIsReportedRatherThanCrashingTheHostTest(t *testing.T) {
	// A mistake in the test rather than in the code under it — a rule field never assigned, an entry in a list
	// of a suite's rules left empty. It is reported as a failure and not passed over, because an assertion that
	// quietly asserted nothing is what this library treats as the worst outcome there is, and it is reported
	// rather than a panic, because taking somebody's test process down is the second worst.
	framework := &recorder{}
	plainOutput(t)

	archtest.AssertPasses(framework, nil, nil)

	failures := framework.failures(t)
	if len(failures) != 1 {
		t.Fatalf("a nil rule reported %d failures, want the one:\n%v", len(failures), failures)
	}
	if want := "there is no rule to check: AssertPasses was given a nil rule"; failures[0] != want {
		t.Errorf("the failure reads %q, want %q", failures[0], want)
	}
}

func TestTheCheckOptionsReachTheRule(t *testing.T) {
	// Half of what the options bag is for: the knobs that say how the rule is run are the rule's, not the
	// report's, and they arrive at Check as the bag it already takes. A nil bag arrives as the defaults rather
	// than as nothing, so a Checkable never has to answer the nil question twice.
	framework := &recorder{}
	rule := &stubRule{}

	archtest.AssertPasses(framework, rule, &archtest.AssertOptions{
		Check: fluentapi.CheckOptions{AllowEmptyTests: true, IncludeTestFiles: true},
	})

	if rule.options == nil {
		t.Fatal("the rule was checked with a nil options bag, want the resolved one")
	}
	if !rule.options.AllowEmptyTests || !rule.options.IncludeTestFiles {
		t.Errorf("the rule was checked with %+v, want the caller's own knobs", rule.options)
	}

	defaulted := &stubRule{}
	archtest.AssertPasses(framework, defaulted, nil)
	if defaulted.options == nil {
		t.Fatal("with a nil bag the rule was checked with nil, want the resolved defaults")
	}
	if defaulted.options.AllowEmptyTests {
		t.Errorf("with a nil bag the rule was checked with %+v, want the strict defaults", defaulted.options)
	}
}

func TestTheMessageOptionsShapeTheFailureItReports(t *testing.T) {
	// The other half: how many violations the report lists and what it is painted in are the report's knobs,
	// and they reach the factory that owns them. Color is decoration only, here as everywhere — the painted
	// failure strips to the plain one, header and all.
	plain := &recorder{}
	colored := &recorder{}
	violations := namingViolations(t, "a.go", "b.go", "c.go")

	plainOutput(t)
	archtest.AssertPasses(plain, &stubRule{sentence: "a rule", violations: violations},
		&archtest.AssertOptions{Message: archtest.MessageOptions{MaxViolations: 1, Palette: archtest.DefaultPalette()}})
	coloredOutput(t)
	archtest.AssertPasses(colored, &stubRule{sentence: "a rule", violations: violations},
		&archtest.AssertOptions{Message: archtest.MessageOptions{MaxViolations: 1, Palette: archtest.DefaultPalette()}})

	plainFailure := plain.failures(t)[0]
	coloredFailure := colored.failures(t)[0]
	if !strings.Contains(plainFailure, "... and 2 violations not listed, because MaxViolations is 1") {
		t.Errorf("the limited failure reads\n%s\nwant the two it left out named", plainFailure)
	}
	if strings.Contains(plainFailure, "\x1b") {
		t.Errorf("the failure with color off carries an escape sequence, want plain text:\n%q", plainFailure)
	}
	if plainText(coloredFailure) != plainFailure {
		t.Errorf("the painted failure strips to\n%s\nwant\n%s", plainText(coloredFailure), plainFailure)
	}
	if !strings.HasPrefix(coloredFailure, "\n\x1b[90mRule:     \x1b[0m\x1b[33ma rule\x1b[0m\n") {
		t.Errorf("the painted failure reads\n%q\nwant the label in the hint color and the rule's sentence in "+
			"the requirement color", coloredFailure)
	}
	if !strings.HasSuffix(coloredFailure, "\n\n\x1b[90m"+theClosingNote+"\x1b[0m") {
		t.Errorf("the painted failure reads\n%q\nwant the closing note painted in the hint color", coloredFailure)
	}
}

func TestTheHeaderSaysWhyTheRuleExistsAndHowItsGlobsWereRead(t *testing.T) {
	// `Because:` is the reason the rule's author gave, and `Compiled:` is every glob the rule was written with
	// beside the expression it became — once each, in the order the rule names them, aligned under the first.
	// A pattern written as a regular expression or an exact path is left out: what it matched is what was
	// written.
	framework := &recorder{}
	compiled := compiler(t)
	rule := &stubRule{
		sentence:   `project files, path without filename matches "internal/api/**", should not, depend on files`,
		violations: namingViolations(t, "a.go"),
		explanation: &fluentapi.Explanation{
			Because: "the API reaches the database only through the services",
			Patterns: []matching.Pattern{
				compiled(matching.NewGlobPattern("internal/api/**", nil)),
				compiled(matching.NewRegexPattern("^internal/legacy/.*$", nil)),
				compiled(matching.NewGlobCapturePattern("internal/(**)/**", nil)),
				compiled(matching.NewLiteralPattern("internal/api/main.go", nil)),
				compiled(matching.NewGlobPattern("internal/api/**", nil)),
				compiled(matching.NewGlobPattern("*Service", &matching.PatternOptions{CaseInsensitive: true})),
			},
		},
	}
	plainOutput(t)

	archtest.AssertPasses(framework, rule, nil)

	want := "\n" +
		`Rule:     project files, path without filename matches "internal/api/**", should not, depend on files` + "\n" +
		"Because:  the API reaches the database only through the services\n" +
		`Compiled: "internal/api/**" = /^(?:internal/api(?:/.*)?)$/` + "\n" +
		`          "internal/(**)/**" = /^(?:internal/(.*?)(?:/.*?)?)$/` + "\n" +
		`          "*Service" = /(?i)^(?:[^/]*Service)$/` + "\n" +
		"\n" +
		"1 violation:\n"
	if failure := framework.failures(t)[0]; !strings.HasPrefix(failure, want) {
		t.Errorf("the failure reads\n%s\nwant it to start\n%s", failure, want)
	}
}

func TestARuleThatExplainsItselfWithoutASentenceGetsTheRestOfTheHeader(t *testing.T) {
	// A Checkable of a caller's own may explain itself without describing itself: it gets no `Rule:` line,
	// and the lines it does have something for.
	framework := &recorder{}
	rule := explainedRule{
		violations:  namingViolations(t, "a.go"),
		explanation: fluentapi.Explanation{Because: "  generated code stays out of the domain  "},
	}
	plainOutput(t)

	archtest.AssertPasses(framework, rule, nil)

	want := "\nBecause:    generated code stays out of the domain  \n\n1 violation:\n"
	if failure := framework.failures(t)[0]; !strings.HasPrefix(failure, want) {
		t.Errorf("the failure reads\n%q\nwant it to start\n%q", failure, want)
	}
}

func TestAValueWrittenOverSeveralLinesStaysUnderItsLabel(t *testing.T) {
	// A reason with a line break in it — or a sentence, from a Checkable of a caller's own — goes on in the
	// column its first line starts in, so that its second line does not read as a line of the report.
	framework := &recorder{}
	rule := &stubRule{
		sentence:    "files in the API\nshould not import the database",
		violations:  namingViolations(t, "a.go"),
		explanation: &fluentapi.Explanation{Because: "first line\nsecond line"},
	}
	plainOutput(t)

	archtest.AssertPasses(framework, rule, nil)

	want := "\n" +
		"Rule:     files in the API\n" +
		"          should not import the database\n" +
		"Because:  first line\n" +
		"          second line\n" +
		"\n" +
		"1 violation:\n"
	if failure := framework.failures(t)[0]; !strings.HasPrefix(failure, want) {
		t.Errorf("the failure reads\n%q\nwant it to start\n%q", failure, want)
	}
}

func TestTheReportIsPaintedOnlyWhereColorIsWanted(t *testing.T) {
	// The environment decides whether a report is painted, as it does in every ArchUnit port: NO_COLOR turns
	// color off whatever else is set, FORCE_COLOR turns it on — unless it is 0 or false — and the palette the
	// options chose is what it is painted in. Color is opted into, so a report with no palette chosen is plain
	// whatever the environment says. Whether standard output is a terminal is the last word, and the one a
	// test cannot pin; color_policy_test.go holds it to that.
	custom := archtest.Palette{Failure: archtest.ColorMagenta}
	for _, wanted := range []struct {
		name    string
		noColor string
		force   string
		palette archtest.Palette
		heading string
	}{
		{name: "NO_COLOR over FORCE_COLOR", noColor: "1", force: "1", palette: custom, heading: "1 violation:"},
		{name: "FORCE_COLOR=0", force: "0", palette: custom, heading: "1 violation:"},
		{name: "FORCE_COLOR=false", force: "false", palette: custom, heading: "1 violation:"},
		{name: "FORCE_COLOR and no palette chosen", force: "1", heading: "1 violation:"},
		{name: "FORCE_COLOR and a palette chosen", force: "1", palette: custom, heading: "\x1b[35m1 violation:\x1b[0m"},
		{name: "FORCE_COLOR and the default palette", force: "1", palette: archtest.DefaultPalette(), heading: "\x1b[31m1 violation:\x1b[0m"},
		{name: "FORCE_COLOR set and empty", force: "", palette: custom, heading: "\x1b[35m1 violation:\x1b[0m"},
	} {
		t.Run(wanted.name, func(t *testing.T) {
			framework := &recorder{}
			t.Setenv("NO_COLOR", wanted.noColor)
			t.Setenv("FORCE_COLOR", wanted.force)

			archtest.AssertPasses(framework, muteRule{violations: namingViolations(t, "a.go")},
				&archtest.AssertOptions{Message: archtest.MessageOptions{Palette: wanted.palette}})

			if failure := framework.failures(t)[0]; !strings.HasPrefix(failure, wanted.heading+"\n") {
				t.Errorf("the failure reads\n%q\nwant it to start with %q", failure, wanted.heading)
			}
		})
	}
}

func TestARuleThatCannotDescribeItselfIsReportedWithoutAHeading(t *testing.T) {
	// A Checkable of a caller's own may be nothing but a Check method, and a rule that renders as nothing is
	// the same case. Either way the report is the violations: a heading saying the rule has no name would cost
	// a line and tell a reader nothing.
	plainOutput(t)
	for name, rule := range map[string]fluentapi.Checkable{
		"a rule with no String":     muteRule{violations: namingViolations(t, "a.go")},
		"a rule that renders empty": &stubRule{violations: namingViolations(t, "a.go")},
	} {
		framework := &recorder{}

		archtest.AssertPasses(framework, rule, nil)

		want := "1 violation:\n" + `  1. a.go: should, filename matches "*_service.go"; it does not` + "\n\n" +
			theClosingNote
		if failure := framework.failures(t)[0]; failure != want {
			t.Errorf("%s reports\n%s\nwant\n%s", name, failure, want)
		}
	}
}

// stubRule is a rule as this layer sees one: a Checkable that answers with what the test put in it, and
// records how it was asked. A real terminal would extract the project first, which is exactly what a test of
// the report layer has no business doing.
type stubRule struct {
	sentence    string
	violations  []kernel.Violation
	err         error
	options     *fluentapi.CheckOptions
	checks      int
	explanation *fluentapi.Explanation
}

func (r *stubRule) Check(options *fluentapi.CheckOptions) ([]kernel.Violation, error) {
	r.checks++
	r.options = options
	return r.violations, r.err
}

func (r *stubRule) String() string {
	return r.sentence
}

func (r *stubRule) Explanation() fluentapi.Explanation {
	if r.explanation == nil {
		return fluentapi.Explanation{}
	}
	return *r.explanation
}

// explainedRule is a Checkable of a caller's own that explains itself and has no sentence.
type explainedRule struct {
	violations  []kernel.Violation
	explanation fluentapi.Explanation
}

func (r explainedRule) Check(_ *fluentapi.CheckOptions) ([]kernel.Violation, error) {
	return r.violations, nil
}

func (r explainedRule) Explanation() fluentapi.Explanation {
	return r.explanation
}

// compiler hands a compiled pattern through, or fails the test when it did not compile — shaped to take a
// pattern constructor's two results as they come.
func compiler(t *testing.T) func(matching.Pattern, error) matching.Pattern {
	t.Helper()

	return func(compiled matching.Pattern, err error) matching.Pattern {
		t.Helper()

		if err != nil {
			t.Fatalf("compiling a pattern failed: %v", err)
		}
		return compiled
	}
}

// plainOutput pins the environment the assert helpers decide color by to plain text, wherever the test
// runs: `go test` in a package's own directory hands a test the terminal, where a report this test pins as
// plain text would otherwise be painted.
func plainOutput(t *testing.T) {
	t.Helper()

	t.Setenv("NO_COLOR", "1")
}

// coloredOutput pins it to a painted report, wherever the test runs.
func coloredOutput(t *testing.T) {
	t.Helper()

	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "1")
}

// muteRule is the same rule without a String: the shape a Checkable of a user's own is allowed to have, since
// Check is the whole of the interface.
type muteRule struct {
	violations []kernel.Violation
}

func (r muteRule) Check(_ *fluentapi.CheckOptions) ([]kernel.Violation, error) {
	return r.violations, nil
}

// recorder is a test framework's handle as the assert helper sees one: it records the failures instead of
// failing, so that a test can read what a user's test would have been shown. It has Helper() because the
// stdlib's handle does.
type recorder struct {
	calls   [][]any
	helpers int
}

func (r *recorder) Error(args ...any) {
	r.calls = append(r.calls, args)
}

func (r *recorder) Helper() {
	r.helpers++
}

// failures are the messages the helper reported, one per Error call, and the promise that each call carried
// exactly one string: a framework prints what it is handed, and a helper that passed it two arguments would
// report a rule as `a rule 1 violation:` in one framework and something else in the next.
func (r *recorder) failures(t *testing.T) []string {
	t.Helper()

	messages := make([]string, 0, len(r.calls))
	for _, args := range r.calls {
		if len(args) != 1 {
			t.Fatalf("Error was called with %d arguments, %v, want the one message", len(args), args)
		}
		message, ok := args[0].(string)
		if !ok {
			t.Fatalf("Error was called with a %T, want the message as a string", args[0])
		}
		messages = append(messages, message)
	}
	return messages
}

// bareRecorder is a handle with nothing but Error: the smaller framework the helper must not lock out, and
// the reason Helper() is asked for rather than required.
type bareRecorder struct {
	calls [][]any
}

func (r *bareRecorder) Error(args ...any) {
	r.calls = append(r.calls, args)
}

func (r *bareRecorder) failures(t *testing.T) []string {
	t.Helper()

	return (&recorder{calls: r.calls}).failures(t)
}
