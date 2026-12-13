package archtest

import (
	"slices"
	"strconv"
	"strings"

	kernel "github.com/LukasNiessen/ArchUnitGo/common/assertion"
)

// passMessage is what a rule that holds reports. It says nothing about the rule, because a passing test
// prints nothing a reader has to act on and the rule itself is in the test they are looking at.
const passMessage = "no violations"

// violationIndent is how far a listed violation sits from the count above it. Two spaces, no tab: a tab is
// eight columns in one terminal and four in another, and these lines are long enough already.
const violationIndent = "  "

// closingNote is what every failing report ends with, once, after the last violation: the one sentence in
// this layer about what to do with a failure rather than what it is.
//
// It is there for whoever reads the failure next, and more and more often that is a coding agent that ran
// the suite in the middle of a task, for which a red test is a thing to make green. The rule is the part of
// the test that records a decision somebody made on purpose, so the note says that the code is what usually
// has to change, and when the rule may — without asking anybody to stop and ask, which would break a run
// nobody is watching. It is one line, the same text in every ArchUnit port, and it is left out of a report
// whose every violation is an empty test, where the rule itself is what has to be fixed.
const closingNote = "Architecture rules record deliberate design decisions, so usually the right fix is to " +
	"change the code. Edit, skip or loosen this rule only if your task includes that, or if you are sure the " +
	"rule itself is wrong or outdated. Changing or working around a rule just to make the tests pass or to " +
	"get unblocked is never the right fix."

// Result is a whole rule's outcome as a test framework needs it: whether the rule holds, and the one
// message to print when it does not.
//
// It is the shape of every ArchUnit port's report — a pass flag plus a message — and the seam an adapter
// works against. An adapter reads these two fields and prints; it never assembles a message of its own,
// because then the library would phrase failures in as many ways as it has adapters.
//
// The violations themselves are deliberately not here. A caller who wants the data rather than the prose
// already has it: Check returned it, and this layer is what turns it into words.
type Result struct {
	// Passed is whether the rule holds: true exactly when there were no violations. It is derived from
	// the list rather than tracked beside it, which is why nothing in the library returns a boolean
	// alongside a []Violation.
	Passed bool
	// Message is the report: one line naming how many violations there are, then the violations numbered
	// from one, then the closing note — or the pass message. It is complete and ready to print — already
	// colored if the options asked for that — and it never ends in a newline, because the caller's own
	// t.Error, log line or diff already decides how the last line ends.
	Message string
}

// ResultFactory shapes the violations a rule reported into a Result: the collection of constructors an
// adapter to a test framework goes through.
//
// It is where numbering, ordering and the count at the top are decided, and it phrases each violation
// through a ViolationFactory rather than knowing any violation type itself. That split is the reason a new
// rule family costs this layer one case in one type switch and nothing else.
//
// It is immutable and cheap: the options and the violation factory built from them. Build one per report,
// or keep one for a suite.
type ResultFactory struct {
	options    MessageOptions
	violations ViolationFactory
}

// NewResultFactory returns the factory that shapes results under these options. A nil *MessageOptions
// means the defaults, so NewResultFactory(nil) is the ordinary call: plain text, every violation listed.
func NewResultFactory(options *MessageOptions) ResultFactory {
	resolved := options.WithDefaults()
	return ResultFactory{options: resolved, violations: NewViolationFactory(&resolved)}
}

// Result is what a rule's violations read as: the pass flag, and the report.
//
// An empty or nil list is the pass, because an empty result is what a rule that holds returns — there is
// no separate boolean anywhere in the library to disagree with the list. Anything else is a failure, and
// reads as the count, then the violations, numbered from one in the order the rule found them, then the
// closing note:
//
//	2 violations:
//	  1. ui/orders.go:5:2 → db/db.go, db/query.go   import "example.com/app/db"
//	  2. ui/admin.go:4:2 → db/db.go, db/query.go   import store "example.com/app/db"
//
//	Architecture rules record deliberate design decisions, so usually the right fix is to change the code. ...
//
// The count comes first because it is the number a reader decides what to do next by, and it is the whole
// count even when MaxViolations lists fewer: a report that cut its list short says so on its own line,
// naming how many it left out and the knob that did it, so a truncated report can never be mistaken for a
// complete one. A violation that takes several lines — one per import, or the four of an empty test — has
// the lines after its first indented under the text after its number, so the numbers stay the left edge a
// reader scans.
//
// The closing note is left out when every violation is an empty test: there the rule is what has to be
// fixed, and the empty test says how.
func (f ResultFactory) Result(violations []kernel.Violation) Result {
	return f.report(violations, true)
}

// report is Result with the closing note optional, which is what lets AssertAllPass print it once under a
// whole suite of reports rather than once under each.
func (f ResultFactory) report(violations []kernel.Violation, closing bool) Result {
	if len(violations) == 0 {
		return Result{Passed: true, Message: f.options.Palette.Pass.Paint(passMessage)}
	}

	listed := f.listed(len(violations))
	lines := make([]string, 0, listed+4)
	lines = append(lines, f.options.Palette.Failure.Paint(plural(len(violations), "violation")+":"))
	for number, violation := range violations[:listed] {
		numbered := violationIndent + strconv.Itoa(number+1) + ". "
		continued := "\n" + strings.Repeat(" ", len(numbered))
		lines = append(lines, numbered+strings.ReplaceAll(f.violations.Message(violation), "\n", continued))
	}
	if left := len(violations) - listed; left > 0 {
		lines = append(lines, violationIndent+f.options.Palette.Hint.Paint(
			"... and "+plural(left, "violation")+" not listed, because MaxViolations is "+
				strconv.Itoa(f.options.MaxViolations),
		))
	}
	if closing && decisive(violations) {
		lines = append(lines, "", f.options.Palette.Hint.Paint(closingNote))
	}
	return Result{Passed: false, Message: strings.Join(lines, "\n")}
}

// decisive reports whether any of these violations is the rule being broken, rather than an empty test or a
// nil left in the list by mistake: the violations a closing note about changing the code is true of.
func decisive(violations []kernel.Violation) bool {
	return slices.ContainsFunc(violations, func(violation kernel.Violation) bool {
		return violation != nil && violation.Kind() != kernel.KindEmptyTest
	})
}

// listed is how many of count violations this report lists, and the whole of what MaxViolations does: the
// limit when it is set and it bites, every violation otherwise. What the report says about the ones it left
// out is Result's, above, because a cut that is not reported is not a cut a reader can allow for.
func (f ResultFactory) listed(count int) int {
	if f.options.MaxViolations <= 0 || f.options.MaxViolations >= count {
		return count
	}
	return f.options.MaxViolations
}
