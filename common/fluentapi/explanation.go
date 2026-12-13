package fluentapi

import (
	"errors"
	"strings"

	"github.com/LukasNiessen/ArchUnitGo/common/matching"
)

// ErrBlankReason is the cause of the UserError a rule's Check returns when its Because was given no
// reason — the empty string, or nothing but white space. A reason is optional, and a rule without one
// is an ordinary rule; a Because with nothing in it is a sentence started and not finished, which is
// reported rather than quietly dropped, the way every other verb of the fluent API treats an argument
// that says nothing.
var ErrBlankReason = errors.New("blank reason")

// Explanation is what a rule says about itself beyond its own sentence: why it was written, and the
// patterns it was written with. A report prints it above the violations of a rule that does not hold —
// the reason as `Because:`, the patterns that were globs beside the regular expressions they became as
// `Compiled:` — so that whoever reads a failure, a person or an agent that ran the suite in the middle
// of a task, has the design decision and the exact selection in front of them before the list of files.
type Explanation struct {
	// Because is the reason the rule was written for, as Because was given it and trimmed, or empty when
	// none was given.
	Because string
	// Patterns are every pattern the rule compiled, in the order its sentence names them: its scope's
	// first, then those of whatever it is checked against. They are the compiled Patterns rather than
	// the strings that were typed, because a report shows how each glob was read, and only a Pattern
	// knows that.
	Patterns []matching.Pattern
}

// Explained is a rule that can explain itself. Every rule the library builds is one; a Checkable of a
// user's own may be, and a report of one that is not simply has no `Because:` and no `Compiled:` line.
// It is a second interface rather than a method on Checkable, so that a rule written before it existed
// still compiles and still runs.
type Explained interface {
	// Explanation is the rule's reason and patterns, as of the chain it was called on.
	Explanation() Explanation
}

// Explain is the Explanation of a rule written with these selectors, for the reason given: the patterns
// of each selector in order — its own and then its exclusions' — which is how every family's terminal
// builds the Explanation it hands back.
func Explain(because string, selectors ...matching.Filter) Explanation {
	var patterns []matching.Pattern
	for _, selector := range selectors {
		patterns = append(patterns, selector.Patterns()...)
	}
	return Explanation{Because: because, Patterns: patterns}
}

// Reason is a reason as Because keeps it, and whether there is one: the text trimmed of the white space
// around it, and false when nothing is left. Every family's Because goes through it, so what counts as
// a blank reason is decided once — and a family that finds none rejects the chain with ErrBlankReason.
func Reason(because string) (string, bool) {
	trimmed := strings.TrimSpace(because)
	return trimmed, trimmed != ""
}
