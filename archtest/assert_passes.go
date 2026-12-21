package archtest

import (
	"fmt"
	"strings"

	"github.com/LukasNiessen/ArchUnitGo/common/fluentapi"
	"github.com/LukasNiessen/ArchUnitGo/common/matching"
)

// checkFailedPrefix introduces the one failure AssertPasses reports that is not a violation: the check did
// not run at all, so nothing is known about the rule. A project that will not load and a rule that does not
// hold are different problems for the reader, and a report that did not distinguish them would send someone
// looking for an architecture mistake that is not there.
const checkFailedPrefix = "the rule could not be checked: "

// nilRuleMessage is what an assertion about no rule at all reports. It is a mistake in the test rather than
// in the code under it — and it is reported as a failure, not skipped, because an assertion that quietly
// asserted nothing is the one outcome this library treats as worse than any noisy one.
const nilRuleMessage = "there is no rule to check: AssertPasses was given a nil rule"

// The labels of the header a failing rule's report starts with, padded to one column so that what follows
// them lines up, and labelIndent, which lines up under the first what continues it: the second and later
// compiled patterns, and the second and later lines of a value written over several.
const (
	ruleLabel     = "Rule:     "
	becauseLabel  = "Because:  "
	compiledLabel = "Compiled: "
	labelIndent   = "          "
)

// TestingT is the part of a test framework's handle AssertPasses needs: one method, the one that records a
// failure and lets the test carry on. TestingRunner is this interface plus what a suite of rules asks for on
// top, and nothing else in the library asks a framework for anything.
//
// It is the smallest interface that can report anything, and that is the whole point of it. *testing.T and
// *testing.B satisfy it, so does stdlib testing.TB, and so does every third-party framework's handle that
// has ever called itself a drop-in for them — Ginkgo's GinkgoT(), a gocheck *check.C, a mock a user writes
// to test their own suite helper. There is nothing to register and nothing to configure: a framework works
// here by already having the method every framework has.
//
// Helper() is deliberately not part of it. AssertPasses calls it when the handle has it, so a failure is
// reported against the user's own line, and a framework without it gets the report all the same rather than
// being locked out over a convenience.
type TestingT interface {
	// Error records a failure and lets the test continue, which is Go's non-fatal assertion and what an
	// architecture rule wants: a suite that checks several rules should report all of them in one run, not
	// stop at the first. Its signature is the stdlib's, variadic and untyped, so that *testing.T satisfies
	// this interface without an adapter — AssertPasses always passes it exactly one string.
	Error(args ...any)
}

// helper is the optional other half of a test handle: the method that tells the framework the calling frame
// belongs to a helper, so that a failure is attributed to the test that asserted rather than to a line
// inside this library.
type helper interface {
	Helper()
}

// AssertPasses checks the rule and fails the test with the formatted violations when it does not hold. It is
// the library's test-framework glue, and the call an architecture test about one rule ends in — AssertAllPass
// is the same assertion over a suite of them, and is written over this one:
//
//	func TestTheApiDoesNotTouchTheDatabase(t *testing.T) {
//		rule := archunit.ProjectFiles(nil).
//			InFolder("internal/api/**").
//			ShouldNot().
//			DependOnFiles().
//			InFolder("internal/db/**").
//			Because("the API reaches the database only through the services, which check permissions")
//
//		archunit.AssertPasses(t, rule, nil)
//	}
//
// A rule that holds reports nothing at all: a passing test that printed its own success would bury the one
// that did not. A rule that does not hold is one t.Error: a header saying which rule broke, the whole
// report — the count and the violations numbered from one — and the closing note:
//
//	Rule:     project files, path without filename matches "internal/api/**", should not, depend on files, path without filename matches "internal/db/**"
//	Because:  the API reaches the database only through the services, which check permissions
//	Compiled: "internal/api/**" = /^(?:internal/api(?:/.*)?)$/
//	          "internal/db/**" = /^(?:internal/db(?:/.*)?)$/
//
//	1 violation:
//	  1. internal/api/handler.go:6:2 → internal/db/conn.go   import "example.com/app/internal/db"
//
//	Architecture rules record deliberate design decisions, so usually the right fix is to change the code. ...
//
// The header is there because a test that asserts several rules, or asserts one in a loop, otherwise
// reports a list of files with nothing saying which rule they broke — and because whoever reads the failure,
// a person or a coding agent that ran the suite mid-task, should have the rule in front of them before the
// files. `Rule:` is the rule's own sentence, with its patterns as the user wrote them; `Because:` is the
// reason its author gave with Because, when they gave one; `Compiled:` is each glob the rule was written
// with beside the regular expression it was compiled into, which is how it actually matched. A rule that
// cannot describe itself — only ever a Checkable of a caller's own — gets no `Rule:` line, and a report with
// no header at all starts at the count, as it always has. A message with a header starts on a line of its
// own, so that the labels line up under the file and line the testing package prints in front of it.
//
// A nil *AssertOptions means the defaults, which is what makes this helper the documented fallback: it needs
// no configuration, no registration and no framework of its own. AssertOptions is how a suite asks for
// color, a violation limit, or a check that allows an empty selection.
//
// Color is opted into: the report is plain text unless the options choose a palette, DefaultPalette being
// the one to ask for. A palette that was chosen is used only where color is wanted — when standard output is
// a terminal, and not in a CI log, an IDE's test pane or `go test ./...`, which pipes it — with NO_COLOR and
// FORCE_COLOR deciding over the terminal, as in every other ArchUnit port.
//
// Three things it does not do. It does not stop the test — Error and not Fatal, so that a suite reports every
// rule it checked rather than the first that broke. It does not return the violations: a caller who wants the
// data rather than the failure calls Check, which is the layer below and is public for exactly that. And it
// never raises for a rule failure, because a failing rule is a Violation in a list; the only failure it
// reports outside the report is a technical one, and it says so in those words.
//
// t is required: with nowhere to report to there is nothing this helper can do, and a nil handle is a mistake
// in the test rather than something to pass over in silence. A nil rule, on the other hand, is reported as an
// ordinary failure — the test has somewhere to say so.
func AssertPasses(t TestingT, rule fluentapi.Checkable, options *AssertOptions) {
	if marked, ok := t.(helper); ok {
		marked.Helper()
	}
	if failure, _ := judge(rule, options, true); failure != "" {
		t.Error(failure)
	}
}

// judge checks the rule and says what an assertion of it fails with: the message, or the empty string when
// the rule holds — and whether the rule reported a violation the closing note is true of, rather than only
// empty tests or a failure to check at all, which is what AssertAllPass needs to print that note once under
// a whole suite. The closing note is in the message when closing asks for it.
//
// It reports nothing itself. The helpers call Error in their own frames, the ones marked as helpers, so that
// the failure is filed against the user's line.
func judge(rule fluentapi.Checkable, options *AssertOptions, closing bool) (string, bool) {
	resolved := options.WithDefaults()
	resolved.Message.Palette = reportPalette(resolved.Message.Palette)

	if rule == nil {
		return resolved.Message.Palette.Failure.Paint(nilRuleMessage), false
	}
	violations, err := rule.Check(&resolved.Check)
	if err != nil {
		// The violations say nothing when the error is non-nil, so they are not reported: the check is what
		// did not happen, and naming an architecture mistake here would be inventing one.
		return resolved.Message.Palette.Failure.Paint(checkFailedPrefix + err.Error()), false
	}

	result := NewResultFactory(&resolved.Message).report(violations, closing)
	if result.Passed {
		return "", false
	}
	return headed(header(rule, resolved.Message.Palette), result.Message), decisive(violations)
}

// headed puts the header above the report, on lines of their own, with a blank line between the two — or
// hands the report back as it is when there is no header to put there.
func headed(header []string, report string) string {
	if len(header) == 0 {
		return report
	}
	return "\n" + strings.Join(header, "\n") + "\n\n" + report
}

// header is what a rule says about itself above its report: its sentence, the reason it was written for and
// how its globs were compiled, each on its own labeled line, and only the lines the rule has something for.
// A value written over several lines — a reason with a line break in it — goes on under its label, its
// second and later lines indented to the column the first one starts in:
//
//	Because:  orders are placed through the service,
//	          never straight against the database
//
// The sentence is painted in the requirement color, because that is the role it plays — the rule that was
// broken, above the files that broke it — and the labels and the compiled patterns in the hint color: they
// are what a reader who already knows the rule skips.
func header(rule fluentapi.Checkable, palette Palette) []string {
	var lines []string
	if described, ok := rule.(fmt.Stringer); ok {
		if sentence := described.String(); sentence != "" {
			lines = append(lines, palette.Hint.Paint(ruleLabel)+palette.Requirement.Paint(underLabel(sentence)))
		}
	}
	explained, ok := rule.(fluentapi.Explained)
	if !ok {
		return lines
	}
	explanation := explained.Explanation()
	if explanation.Because != "" {
		lines = append(lines, palette.Hint.Paint(becauseLabel)+underLabel(explanation.Because))
	}
	for index, pattern := range compiledGlobs(explanation.Patterns) {
		label := labelIndent
		if index == 0 {
			label = compiledLabel
		}
		compiled := quoted(pattern.Source()) + " = /" + pattern.Regex() + "/"
		lines = append(lines, palette.Hint.Paint(label+underLabel(compiled)))
	}
	return lines
}

// underLabel is a labeled value with each line after its first indented to the column the value starts in,
// so that it reads as one value under its label rather than as lines of the report back at the margin.
func underLabel(value string) string {
	return strings.ReplaceAll(value, "\n", "\n"+labelIndent)
}

// compiledGlobs are the patterns a `Compiled:` line is printed for: every one the rule wrote as a glob, once,
// in the order the rule names them. A pattern written as a regular expression, or an exact path, is left
// out, because what it matched is what was written.
func compiledGlobs(patterns []matching.Pattern) []matching.Pattern {
	type compiled struct{ source, regex string }
	seen := make(map[compiled]bool, len(patterns))
	globs := make([]matching.Pattern, 0, len(patterns))
	for _, pattern := range patterns {
		key := compiled{source: pattern.Source(), regex: pattern.Regex()}
		if !pattern.FromGlob() || seen[key] {
			continue
		}
		seen[key] = true
		globs = append(globs, pattern)
	}
	return globs
}
