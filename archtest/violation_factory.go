// Package archtest is the REPORT stage of the pipeline: it turns the violations a rule reported into the
// message a human reads, and a list of them into a pass flag and one report.
//
// It is the only place in the library where a message is built. A violation carries data — the offending
// file, the pattern it broke, the cycle it sits in, the mood the rule was written in — and never a
// sentence about it, so that phrasing, numbering and color are decided once, for every rule family, here.
// An adapter to a test framework asks ResultFactory for a Result and prints it; it does not format, and
// neither does a domain module.
//
// Two doors, and the one a test should reach for is the assert helper. It checks the rule and reports what it
// found in one call, with nothing to register and nothing to configure — AssertPasses for one rule, in any
// framework, and AssertAllPass for a suite of them, one named subtest per rule on the standard library's own
// handle:
//
//	archtest.AssertPasses(t, rule, nil)
//	archtest.AssertAllPass(t, rules, nil)
//
// The other door is the two factories the helpers are written over, for a caller assembling a report of its
// own shape — a summary line, a file of its own, a framework this package has never heard of:
//
//	violation := archtest.NewViolationFactory(nil).Message(oneViolation)
//	result := archtest.NewResultFactory(nil).Result(everyViolation)
//	if !result.Passed {
//		t.Error(result.Message)
//	}
//
// Every message has one shape — the subject that disagreed with the rule, the requirement it broke in the
// words the rule was written in, and what was found instead — because a reader who has learned to read
// one rule family's failure has then learned all of them. Palette names the parts of that shape rather
// than the rule families, for the same reason.
//
// A nil *MessageOptions means the defaults everywhere: plain text, every violation listed. The factories paint
// only with the palette they are given, so what they build is the same on every machine; the assert helpers
// are what decide whether there is a terminal to paint for, and AssertPasses says how.
//
// The package is named archtest and not testing, which is the name the layout table and the sibling ports
// use. A package called testing shadows the stdlib testing in exactly the file that needs both — a test —
// and forces every user to alias one of the two imports. It is the answer AGENTS.md's Go-specifics
// section reaches for, and the same answer common/archerror already took for `error`.
package archtest

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	kernel "github.com/LukasNiessen/ArchUnitGo/common/assertion"
	"github.com/LukasNiessen/ArchUnitGo/common/extraction"
	"github.com/LukasNiessen/ArchUnitGo/common/matching"
	filesassertion "github.com/LukasNiessen/ArchUnitGo/files/assertion"
	layersassertion "github.com/LukasNiessen/ArchUnitGo/layers/assertion"
	metricsassertion "github.com/LukasNiessen/ArchUnitGo/metrics/assertion"
	slicesassertion "github.com/LukasNiessen/ArchUnitGo/slices/assertion"
)

// allowEmptyTests is the opt-out an empty-test violation names, spelled as the Go a reader would type: the
// report is the one place a reader who believes the library is broken looks, and naming the switch, with the
// reasons to leave it alone in front of it, is what turns the report into an answer.
const allowEmptyTests = "archunit.CheckOptions{AllowEmptyTests: true}"

// arrow joins the two ends of a dependency in every line of a report that names one: the file an import was
// written in and the files it reached, or two groups of files and the dependency between them.
const arrow = " → "

// referenceGap separates a reference's two ends from the import it was written as, wide enough to tell the
// import apart from the list of files in front of it at a glance.
const referenceGap = "   "

// cyclesRequirement is the sentence a cycle violation broke. It is spelled out rather than read off the
// violation because `have no cycles` is the one predicate that exists in a single mood: its negation would
// demand that the files be cyclic and could report nothing but the absence of a cycle, so the fluent API
// offers it on `should` alone and there is no other rule this violation could have come from.
const cyclesRequirement = "should, have no cycles"

// diagramRequirement is the sentence a diagram violation broke, spelled out for the reason cyclesRequirement
// is: `adhere to diagram` is offered on `should` alone, because a diagram is a closed statement about a whole
// project and its negation would ask that a project contradict its own documentation somewhere.
//
// It says `adhere to diagram` for the drawing given as text and for the one read out of a file alike. Which of
// the two the user typed is not in the violation, and a reader looking at their own failing test has the path
// in front of them; the requirement's job is to name the rule.
const diagramRequirement = "should, adhere to diagram"

// ViolationFactory phrases one violation: the collection of constructors that turns the data a rule
// reported into the sentence a reader gets.
//
// It knows the library's own violation types by sight, because a message is built from a violation's
// fields — the file, the compiled pattern, the mood, the dependencies actually found — and each family
// has its own. What it does not recognize is phrased from ViolationKind and whatever the violation can
// say about itself, so a rule family in a module written later, or a Checkable of a user's own, still
// reports something a human can read while step 8 of AGENTS.md's "Adding a new rule" is outstanding.
//
// It is immutable and cheap: a palette and nothing else. Build one per report, or keep one for a suite.
type ViolationFactory struct {
	palette Palette
}

// NewViolationFactory returns the factory that phrases violations under these options. A nil
// *MessageOptions means the defaults, so NewViolationFactory(nil) is the ordinary call and gives plain
// text.
func NewViolationFactory(options *MessageOptions) ViolationFactory {
	return ViolationFactory{palette: options.WithDefaults().Palette}
}

// Message is what one violation reads as: what disagreed with the rule, the requirement it broke in the
// words the rule was written in, and what was found instead — or, for a violation a dependency is the whole
// of, the import that is the offense, where it was written.
//
//	common/matching/filter.go: should, filename matches "regex_factory.go"; it does not
//	files/api/handler.go:5:2 → files/db/conn.go, files/db/query.go   import "example.com/app/files/db"
//	files/domain/order.go:7:2 → gorm.io/gorm   import "gorm.io/gorm"
//	common/a.go:3:8 → common/b.go   import "example.com/app/common/b"
//	common/b.go:4:8 → common/a.go   import "example.com/app/common/a"
//	layer "db": may not depend on layers "api"; it depends on api
//	db/conn.go:6:2 → api/handler.go   import "example.com/app/api"
//	component "internal/db": should not, be in zone of pain; it is, at abstractness 0 and instability 0
//	internal/api/handler.go: should, be below 400; it is not, at lines of code 900
//	internal/api.Handler: should, satisfy "be at most 10 methods wide"; it does not, at method count 40
//	slice "api": should not, contain dependency "db"; it depends on db
//	api/handler.go:5:2 → db/conn.go   import "example.com/app/db"
//	component "cache": should, adhere to diagram; the project has no slice for it
//	Empty test: no file matches "common/renamed/**" (the files this rule checks), so it checks nothing.
//	This check is deliberate: a rule that selects no files always passes and protects nothing. ...
//
// A message is one line or several: a dependency-style violation is one line per import that broke the rule
// — a cycle one per step of it, a pair of layers or slices its own sentence and then the imports that
// connect them — and an empty test is the four lines that say why selecting nothing fails. Lines after the
// first carry no indentation of their own; ResultFactory.Result indents them under the first.
//
// An import's line reads `path:line:column → files it reached   the import as written`, because that is
// the line an editor opens, the files a reader would otherwise have to work out from an import path, and
// the text to go and delete. An edge that carries no position — one built by hand — names its two ends and
// nothing else, rather than a position that is not true.
//
// The requirement is always rendered as the rule stated it, never as its negation — `should not, filename
// matches "*_test.go"` and not "filename does not match" — which is what keeps assertion.Mood.Holds the
// one place in the library that inverts anything. The mood is one word of the sentence, and what was
// found follows from the violation existing at all: under `should` the requirement does not hold, under
// `should not` it does.
//
// A violation of a kind this layer has not been taught is phrased from its kind and whatever it can say
// about itself, and a nil violation reads as "(no violation)". Neither is a panic: this layer's whole job
// is to describe somebody else's failing test, and taking their test process down while doing it is the
// one outcome worse than a vague message.
func (f ViolationFactory) Message(violation kernel.Violation) string {
	if violation == nil {
		// A nil in a []Violation is a bug in whatever built the list, and it is reported rather than
		// skipped: a report with a numbered gap is how a reader finds out.
		return "(no violation)"
	}
	switch reported := violation.(type) {
	case kernel.EmptyTestViolation:
		return f.emptyTest(reported)
	case filesassertion.CycleViolation:
		return f.cycle(reported)
	case filesassertion.NamingViolation:
		return f.naming(reported)
	case filesassertion.DependencyViolation:
		return f.dependency(reported)
	case filesassertion.ExternalDependencyViolation:
		return f.externalDependency(reported)
	case filesassertion.AdherenceViolation:
		return f.adherence(reported)
	case layersassertion.DependencyViolation:
		return f.layerDependency(reported)
	case metricsassertion.ZoneViolation:
		return f.metricsZone(reported)
	case metricsassertion.ThresholdViolation:
		return f.metricsThreshold(reported)
	case metricsassertion.SatisfactionViolation:
		return f.metricsSatisfaction(reported)
	case slicesassertion.DependencyViolation:
		return f.sliceDependency(reported)
	case slicesassertion.DiagramViolation:
		return f.sliceDiagram(reported)
	default:
		return f.unphrased(violation)
	}
}

// Messages phrases every violation of a list, in the order they were reported, which is the order the
// rule found them in. It is what ResultFactory numbers, and what a caller assembling a report of its own
// shape asks for instead.
//
// A nil or empty list is no messages rather than one saying so: an empty result is the pass, and how a
// pass reads is ResultFactory.Result's to say.
func (f ViolationFactory) Messages(violations []kernel.Violation) []string {
	messages := make([]string, 0, len(violations))
	for _, violation := range violations {
		messages = append(messages, f.Message(violation))
	}
	return messages
}

// emptyTest phrases a rule that selected nothing, in the four lines every ArchUnit port says it in: which
// patterns came to nothing, then why that is a failure on purpose, what usually caused it, and the switch for
// a selection that is meant to be empty.
//
//	Empty test: no file matches "internal/apis/**" (the files this rule checks), so it checks nothing.
//	This check is deliberate: a rule that selects no files always passes and protects nothing.
//	Usually the pattern has a typo, or the files were moved or renamed.
//	If the selection is meant to be empty, or you have another clear reason, you can turn this check off with archunit.CheckOptions{AllowEmptyTests: true}.
//
// The patterns are quoted as the user wrote them, joined with `and` as the selectors are combined, because one
// of them is the stale one and they are the words a reader searches their test for. The side of the rule is
// named, as the dependencies a relational rule targets when it is the object that came to nothing, and so is
// the group — `for layer "db"` — of a selection that matched files and none of them in that group. A
// violation carrying no selector says only that there was nothing to check.
//
// The explanation is painted in the palette's quietest color rather than left out, because the alternative is
// a reader who believes the library is broken, and the line that names the patterns in the requirement color,
// because it is the one to act on.
func (f ViolationFactory) emptyTest(violation kernel.EmptyTestViolation) string {
	noun, nouns := selectionNoun(violation)
	group := ""
	if violation.Group != "" {
		group = " for " + violation.Group
	}
	selected := "Empty test: this rule found no " + nouns + " to check" + group + ", so it checks nothing."
	if len(violation.Selectors) > 0 {
		side := "the " + nouns + " this rule checks"
		if violation.Role == kernel.RoleObject {
			side = "the dependencies this rule targets"
		}
		selected = "Empty test: no " + noun + " matches " + patternsAsWritten(violation.Selectors) + group +
			" (" + side + "), so it checks nothing."
	}
	return strings.Join([]string{
		f.palette.Requirement.Paint(selected),
		f.palette.Hint.Paint("This check is deliberate: a rule that selects no " + nouns +
			" always passes and protects nothing."),
		f.palette.Hint.Paint("Usually the pattern has a typo, or the " + nouns + " were moved or renamed."),
		f.palette.Hint.Paint("If the selection is meant to be empty, or you have another clear reason, " +
			"you can turn this check off with " + allowEmptyTests + "."),
	}, "\n")
}

// selectionNoun is what an empty selection was made of, once and counted: the noun the violation carries
// when the rule could say, `class` when every selector reads a classname, and `file` — what nearly every
// selector selects — otherwise.
func selectionNoun(violation kernel.EmptyTestViolation) (string, string) {
	noun := violation.Noun
	if noun == "" {
		noun = "file"
		if len(violation.Selectors) > 0 && !slices.ContainsFunc(violation.Selectors, func(selector matching.Filter) bool {
			return selector.Target() != matching.TargetClassname
		}) {
			noun = "class"
		}
	}
	if strings.HasSuffix(noun, "s") {
		return noun, noun + "es"
	}
	return noun, noun + "s"
}

// patternsAsWritten renders the patterns of a selection the way the user typed them, quoted — each selector's
// own and then the ones its `except` took back out — with `and` between the selectors, which is how a chain
// of them is combined. Which part of an identifier a pattern was read against is left out: the pattern is
// what a reader searches their test for, and the rest of the rule is in the header above.
func patternsAsWritten(selectors []matching.Filter) string {
	phrases := make([]string, 0, len(selectors))
	for _, selector := range selectors {
		patterns := selector.Patterns()
		phrase := quoted(patterns[0].Source())
		if len(patterns) > 1 {
			excepted := make([]string, 0, len(patterns)-1)
			for _, exclusion := range patterns[1:] {
				excepted = append(excepted, quoted(exclusion.Source()))
			}
			phrase += " except " + strings.Join(excepted, ", ")
		}
		phrases = append(phrases, phrase)
	}
	return strings.Join(phrases, " and ")
}

// quoted puts a pattern in the double quotes every pattern in a report is shown in, the ones a Go test
// typed it in.
func quoted(pattern string) string {
	return `"` + pattern + `"`
}

// cycle phrases a circular dependency between files as the imports that close it, one line per step in the
// order the cycle runs, starting from the file it closes onto:
//
//	common/a.go:3:8 → common/b.go   import "example.com/app/common/b"
//	common/b.go:4:8 → common/a.go   import "example.com/app/common/a"
//
// Each step is an import somebody wrote, and removing any one of them breaks the cycle, so the lines are the
// list of places to choose from. A step that carries no import of its own — a circuit built by hand — names
// its two files instead.
func (f ViolationFactory) cycle(violation filesassertion.CycleViolation) string {
	steps := violation.Cycle.Edges()
	if len(steps) == 0 {
		// The enumeration cannot produce a circuit of no files; a violation built by hand can, and a
		// report of it says so rather than naming a file that is not there.
		return f.sentence("a cycle through no files", cyclesRequirement, "")
	}
	lines := make([]string, 0, len(steps))
	for _, step := range steps {
		written := step.CumulatedEdges()
		if len(written) == 0 {
			lines = append(lines, f.unwritten(step.SourceLabel(), []string{step.TargetLabel()}))
			continue
		}
		lines = append(lines, f.references(written)...)
	}
	return strings.Join(lines, "\n")
}

// naming phrases a file that is not named, or not placed, the way a rule requires. Which part of the
// identifier was looked at is the filter's own, so `have name`, `be in folder` and `be in path` are one
// phrasing here exactly as they are one violation type and one gather function.
func (f ViolationFactory) naming(violation filesassertion.NamingViolation) string {
	requirement := violation.Mood.String() + ", " + violation.Required.String()
	return f.sentence(violation.File, requirement, broke(violation.Mood))
}

// adherence phrases a file that does not satisfy a predicate the user wrote themselves. The requirement is
// the words they typed beside their function — this is the one rule whose requirement the library could not
// have derived — and it is quoted so that a reader can see where their sentence begins and ends.
func (f ViolationFactory) adherence(violation filesassertion.AdherenceViolation) string {
	requirement := violation.Mood.String() + `, adhere to "` + violation.Requirement + `"`
	return f.sentence(violation.File, requirement, broke(violation.Mood))
}

// dependency phrases a file that depends on the files a rule named where that was forbidden, or on none of
// them where it was required.
//
// Under `should not` the dependencies are the offense, and the message is the imports that made them, one
// line each — the rule they broke is the header above the list. Under `should` their absence is the whole
// of the offense, and there is no import to point at, so the message is the sentence: the file, the
// requirement, and "it depends on none of them". Nothing here branches on the mood to decide which: the
// list is empty exactly when the absence is the offense.
func (f ViolationFactory) dependency(violation filesassertion.DependencyViolation) string {
	if len(violation.Dependencies) == 0 {
		requirement := violation.Mood.String() + ", depend on files"
		if len(violation.Required) > 0 {
			requirement += ", " + clauses(violation.Required)
		}
		return f.sentence(violation.File, requirement, "it depends on none of them")
	}
	return f.imports(violation.File, violation.Dependencies, violation.Edges)
}

// externalDependency phrases a file that depends on the external modules a rule named where that was
// forbidden, or on none of them where it was required.
//
// It is dependency's sentence over the other kind of object, and it is written out beside it rather than
// folded into it — as naming and adherence are — because phrasing is this layer's whole deliverable and the
// two objects are different things to a reader: one names folders of this project, the other names somebody
// else's modules. The selectors are joined with `or` rather than with a comma, which is the difference that
// makes them alternatives, and it is the one thing a report of this family must not blur.
//
// A file that does depend on them is phrased as the imports that did it, exactly as dependency phrases its
// own; the target of each is the import path, which is what an external dependency is known by here.
func (f ViolationFactory) externalDependency(violation filesassertion.ExternalDependencyViolation) string {
	if len(violation.Modules) == 0 {
		requirement := violation.Mood.String() + ", depend on external modules"
		if len(violation.Required) > 0 {
			requirement += ", " + alternatives(violation.Required)
		}
		return f.sentence(violation.File, requirement, "it depends on none of them")
	}
	return f.imports(violation.File, violation.Modules, violation.Edges)
}

// layerDependency phrases one layer of a policy depending on another layer it may not: the pair of layers,
// the clause that forbade it in the words it was written in, and the file dependencies that connect them.
//
// The subject is the depending layer rather than a file, because a layer policy fails per pair of layers and
// the offense is that these two are connected at all — so the sentence names the other layer, and the
// imports that connect them follow it, one line each, which is the order a reader needs them in: what is
// wrong, then where to look. A violation carrying no dependencies is the sentence alone.
//
// The mood is one word of the requirement here as it is everywhere else, but it is `may only`/`may not`
// rather than `should`/`should not`: a layer policy is the one family whose user spells the mood as part of
// the predicate, so `should not, may not depend on layers` would be the sentence nobody typed. Nothing is
// inverted, exactly as in every other phrasing in this file — the requirement is what the clause said.
func (f ViolationFactory) layerDependency(violation layersassertion.DependencyViolation) string {
	sentence := f.sentence(`layer "`+violation.Layer+`"`, layerClause(violation.Mood, violation.Named),
		"it depends on "+violation.DependsOn)
	return strings.Join(append([]string{sentence}, f.references(violation.Dependencies)...), "\n")
}

// metricsZone phrases a package sitting in one of the two corners of the abstractness/instability plane: the
// component, the corner it was told to stay out of, and the two numbers that put it there.
//
// The subject is a component rather than a file, because the rule fails per package and a reader has a folder
// to go and look at rather than a line. It is quoted like a layer, for the same reason: a folder identifier
// and a filename are told apart by the noun in front of them and not by their shape.
//
// The finding names both coordinates, and that is the whole diagnosis this layer can give: "in the zone of
// pain" does not say whether the way out is an interface or fewer dependents, and abstractness and instability
// are which. They are printed with as many digits as it takes to say exactly which number they are, like every
// other number this library reports, so a reader comparing a message against a threshold rule is never shown a
// rounded one.
//
// The auxiliary is `is` rather than broke's `does`, because the requirement's verb is `be`. Nothing is
// inverted: under `should not` the component is in the zone, and under `should` it is not.
func (f ViolationFactory) metricsZone(violation metricsassertion.ZoneViolation) string {
	requirement := violation.Mood.String() + ", be in " + violation.Zone
	finding := stands(violation.Mood) + ", at abstractness " + coordinate(violation.Abstractness) +
		" and instability " + coordinate(violation.Instability)
	return f.sentence(`component "`+violation.Component+`"`, requirement, finding)
}

// metricsThreshold phrases a number that is not on the side of a figure its rule required: the subject it was
// measured off, the comparison in the words the rule was written in, and what the number actually came to.
//
// One phrasing serves all five of the comparing predicates — `should be below`, `should be above`, `should be`,
// `should be below or equal`, `should be above or equal` — exactly as they are one violation type and one gather
// function, because what differs between them is two words of the requirement. The comparison that is the
// equality itself has no words of its own, and the figure then follows `be` directly: `should, be 1`.
//
// The finding names the metric with the number, because a report saying only that a limit was broken leaves a
// reader to measure the project again by hand — and it is the number the rule judged rather than one measured a
// second time. It is printed with as many digits as it takes to say exactly which number it is, so a reader
// comparing the finding against the figure beside it is never shown a rounded one.
//
// The auxiliary is `is` rather than broke's `does`, because the requirement's verb is `be`, and the subject is
// unquoted for the reason metricsSatisfaction's is: which of a file, a class and a folder it names is the
// metric's business rather than this sentence's.
func (f ViolationFactory) metricsThreshold(violation metricsassertion.ThresholdViolation) string {
	requirement := violation.Mood.String() + ", be " + comparison(violation.Comparison, violation.Limit)
	finding := stands(violation.Mood) + ", at " + violation.Metric + " " + coordinate(violation.Value)
	return f.sentence(violation.Subject, requirement, finding)
}

// metricsSatisfaction phrases a number that does not satisfy a predicate the user wrote about it: the subject
// it was measured off, the words they typed beside their function, and what the number actually came to.
//
// The requirement is their prose — this is the one threshold predicate whose comparison the library could not
// have derived — and it is quoted so that a reader can see where their sentence begins and ends, exactly as
// adherence does for the files module's escape hatch.
//
// The finding names the metric with the number, because a report saying only that a rule was broken leaves a
// reader to measure the project again by hand. It is printed with as many digits as it takes to say exactly
// which number it is, like every other number this library reports, so a figure compared against a threshold
// is never shown rounded.
//
// The subject is unquoted, unlike a component's or a layer's: a measurement's subject is a file, a class or a
// folder depending on which metric was read, so there is no one noun to put in front of it — and the metric
// named in the finding is what says which of the three it is.
func (f ViolationFactory) metricsSatisfaction(violation metricsassertion.SatisfactionViolation) string {
	requirement := violation.Mood.String() + `, satisfy "` + violation.Requirement + `"`
	finding := broke(violation.Mood) + ", at " + violation.Metric + " " + coordinate(violation.Value)
	return f.sentence(violation.Subject, requirement, finding)
}

// sliceDependency phrases one slice of a project depending on another where the rule forbade it, or not
// depending on it where the rule required it: the slice, the rule in the words it was written in, and the file
// dependencies that connect the two.
//
// The subject is the depending slice and the requirement names the other one, so the sentence is what the user
// typed without the end the subject already gave — `slice "api": should not, contain dependency "db"`. It is
// the shape a relational rule about files reads in, one vocabulary up.
//
// The imports that connect the two follow the sentence, one line each, as they follow a layer's.
//
// The absent direction is real for this family, and it is phrased without branching on the mood: the
// dependencies are empty exactly when their absence is the offense, which is the reading
// ViolationFactory.dependency takes for the same reason.
func (f ViolationFactory) sliceDependency(violation slicesassertion.DependencyViolation) string {
	requirement := violation.Mood.String() + `, contain dependency "` + violation.DependsOn + `"`
	if len(violation.Dependencies) == 0 {
		return f.sentence(`slice "`+violation.Slice+`"`, requirement, "it does not depend on "+violation.DependsOn)
	}
	sentence := f.sentence(`slice "`+violation.Slice+`"`, requirement, "it depends on "+violation.DependsOn)
	return strings.Join(append([]string{sentence}, f.references(violation.Dependencies)...), "\n")
}

// sliceDiagram phrases one place where a project and the component diagram somebody drew of it disagree: what
// the disagreement is about, the rule in the words it was written in, and which of the three ways they do not
// match this is.
//
// The finding is what the words inside the sentence are picked by, because the three are different things to do
// about: an arrow to draw or an import to delete, a component to add to the drawing, a name in the drawing that
// no longer exists. The subject follows the finding for the same reason — a slice for the two findings about the
// code, a component for the one about the drawing — so that a reader is told which of the two documents to open
// before anything else.
//
// The imports that make an undrawn dependency follow the sentence, one line each, exactly as they do for every
// other family whose subject is a group rather than a file: what is wrong, then where to look. The other two
// findings carry none, which is what they say.
func (f ViolationFactory) sliceDiagram(violation slicesassertion.DiagramViolation) string {
	switch violation.Finding {
	case slicesassertion.FindingUndrawnDependency:
		sentence := f.sentence(`slice "`+violation.Slice+`"`, diagramRequirement,
			"it depends on "+violation.DependsOn+", which the diagram does not draw")
		return strings.Join(append([]string{sentence}, f.references(violation.Dependencies)...), "\n")
	case slicesassertion.FindingUndeclaredSlice:
		return f.sentence(`slice "`+violation.Slice+`"`, diagramRequirement, "the diagram does not declare it")
	case slicesassertion.FindingAbsentComponent:
		return f.sentence(`component "`+violation.Slice+`"`, diagramRequirement, "the project has no slice for it")
	default:
		// A finding this layer has not been taught is a violation built by hand or a value out of range, and it
		// is reported as the vocabulary the violation itself has rather than dropped: a report with a gap in it
		// is how a reader finds out that something else is wrong.
		return f.sentence(`slice "`+violation.Slice+`"`, diagramRequirement, violation.Finding.String())
	}
}

// imports phrases a file whose dependencies are the offense as the imports that made them, and — for a
// violation that carries the dependencies but not the imports, one built by hand — as the file and what it
// depends on, joined by the arrow, rather than as a position that is not true.
func (f ViolationFactory) imports(file string, dependencies []string, written extraction.Graph) string {
	if len(written) == 0 {
		return f.unwritten(file, dependencies)
	}
	return strings.Join(f.references(written), "\n")
}

// references renders the imports a violation was broken by, one line per import a file wrote:
//
//	ui/plain.go:3:8 → db/db.go, db/query.go   import "example.com/app/db"
//
// Every edge one import produced is one line, with the files it reached comma-separated, because a Go import
// names a package and reaches every file of it: there is one thing to delete, and a line per file would say
// there were several. The lines are in the order a reader walks the code in — by file, then down the file —
// and none is left out, because each is a place the rule is broken.
//
// It is the one spelling every family whose offense is a dependency shares, so that a reader who has learned
// to read one of them has learned them all — which is what this whole package is for.
func (f ViolationFactory) references(written extraction.Graph) []string {
	reached := make(map[importSite][]string, len(written))
	sites := make([]importSite, 0, len(written))
	for _, edge := range written {
		site := importSite{file: edge.Source, line: edge.Line, column: edge.Column, specifier: edge.Specifier}
		if _, seen := reached[site]; !seen {
			sites = append(sites, site)
		}
		reached[site] = append(reached[site], edge.Target)
	}
	slices.SortFunc(sites, compareSites)

	lines := make([]string, 0, len(sites))
	for _, site := range sites {
		if site.line <= 0 {
			lines = append(lines, f.unwritten(site.file, reached[site]))
			continue
		}
		position := ":" + strconv.Itoa(site.line)
		if site.column > 0 {
			position += ":" + strconv.Itoa(site.column)
		}
		line := f.palette.Subject.Paint(site.file) + f.palette.Hint.Paint(position) + arrow +
			f.palette.Finding.Paint(strings.Join(reached[site], ", "))
		if site.specifier != "" {
			line += referenceGap + f.palette.Hint.Paint(site.specifier)
		}
		lines = append(lines, line)
	}
	return lines
}

// unwritten renders a dependency nothing says where it was written — `ui/plain.go → db/db.go` — which is the
// truth about an edge built by hand, and better than a position invented for it.
func (f ViolationFactory) unwritten(source string, targets []string) string {
	return f.palette.Subject.Paint(source) + arrow + f.palette.Finding.Paint(strings.Join(targets, ", "))
}

// importSite is one import as a file wrote it, which is what one line of references stands for.
type importSite struct {
	file      string
	line      int
	column    int
	specifier string
}

// compareSites orders imports by file, then down the file, so that a reader works through a list top to
// bottom; the specifier is the last word only so that the order is total.
func compareSites(left, right importSite) int {
	return cmp.Or(
		cmp.Compare(left.file, right.file),
		cmp.Compare(left.line, right.line),
		cmp.Compare(left.column, right.column),
		cmp.Compare(left.specifier, right.specifier),
	)
}

// unphrased phrases a violation this layer has not been taught: its kind, and whatever it can say about
// itself.
//
// Every violation type in the library renders itself for a log line, so a family whose phrasing is
// outstanding reports its own String and a reader loses the wording rather than the information. A
// violation that cannot even do that is printed by its simple fields, and the message names what has to be
// taught — which is step 8 of AGENTS.md's "Adding a new rule", and the only reminder a report can give. A
// violation with no kind is named by its Go type, so that a reader is never told only that something
// unknown went wrong.
func (f ViolationFactory) unphrased(violation kernel.Violation) string {
	kind := string(violation.Kind())
	if kind == "" {
		kind = fmt.Sprintf("%T", violation)
	}
	if described, ok := violation.(fmt.Stringer); ok {
		return f.sentence(kind, described.String(), "")
	}
	return f.sentence(kind, simpleFields(violation),
		"archtest.ViolationFactory has not been taught to phrase this kind")
}

// simpleFields is what a violation no phrasing was written for holds, in the shape `%+v` gives it —
// `{File:internal/api/handler.go Line:12}` — with its strings, numbers and bools only, read through a
// pointer that points at one. The rest is left out: a pointer `%+v` would print as an address that differs
// from run to run and means nothing to a reader, and a slice, a map or a struct inside is the shape a
// phrasing has to be written for, which the message asks for in the same breath.
func simpleFields(violation kernel.Violation) string {
	value := reflect.ValueOf(violation)
	if value.Kind() == reflect.Pointer && !value.IsNil() {
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		if simple, ok := simpleValue(value); ok {
			return simple
		}
		return "{}"
	}
	fields := make([]string, 0, value.NumField())
	for index := range value.NumField() {
		if simple, ok := simpleValue(value.Field(index)); ok {
			fields = append(fields, value.Type().Field(index).Name+":"+simple)
		}
	}
	return "{" + strings.Join(fields, " ") + "}"
}

// simpleValue is one value written the way `%v` writes it, when it is a string, a number or a bool, or a
// pointer to one that is not nil. Anything else reports false, and so does a uintptr, which is a number
// that holds an address.
func simpleValue(value reflect.Value) (string, bool) {
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return "", false
		}
		value = value.Elem()
	}
	switch value.Kind() {
	case reflect.String:
		return value.String(), true
	case reflect.Bool:
		return strconv.FormatBool(value.Bool()), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(value.Int(), 10), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(value.Uint(), 10), true
	case reflect.Float32, reflect.Float64:
		return strconv.FormatFloat(value.Float(), 'g', -1, value.Type().Bits()), true
	default:
		return "", false
	}
}

// sentence assembles the one shape every message in this layer has: the subject that disagreed with the
// rule, the requirement it broke, and what was found instead when there is anything to add.
//
// It is the reason Palette names roles instead of rule families. A reader learns the shape once — cyan is
// the thing to open, yellow is the rule, red is what it actually does — and then reads every family of
// violation the library will ever grow.
func (f ViolationFactory) sentence(subject, requirement, finding string) string {
	message := f.palette.Subject.Paint(subject) + ": " + f.palette.Requirement.Paint(requirement)
	if finding == "" {
		return message
	}
	return message + "; " + f.palette.Finding.Paint(finding)
}

// broke is what a violation of this mood found, given that it exists: the requirement does not hold where
// `should` demanded it, and does hold where `should not` forbade it.
//
// The mood picks a word here; it does not invert a requirement. That is Mood.Holds's job, one layer down,
// and the reason a report says `should not, filename matches "*_test.go"; it does` rather than claiming
// the rule asked for a name that does not match.
func broke(mood kernel.Mood) string {
	if mood.Negated() {
		return "it does"
	}
	return "it does not"
}

// stands is broke's counterpart for the requirements whose verb is `be` — a corner of a plane, a side of a
// figure: what a violation of this mood found, given that it exists. The requirement does not hold where
// `should` demanded it, and does hold where `should not` forbade it.
//
// The mood picks a word here as it does in broke, and inverts nothing.
func stands(mood kernel.Mood) string {
	if mood.Negated() {
		return "it is"
	}
	return "it is not"
}

// comparison renders what a number had to be: the words of the comparison and the figure it was held to —
// `below 400`, `above or equal 0.2` — or the figure alone for the comparison that is the equality itself, which
// has no words of its own because the equality is the whole of it.
func comparison(words string, limit float64) string {
	figure := coordinate(limit)
	if words == "" {
		return figure
	}
	return words + " " + figure
}

// layerClause renders the requirement a layer policy's clause stated: the mood as its own verb, then the
// layers it named, quoted and comma-separated — `may only depend on layers "domain", "db"` — or `may only
// depend on no layers`, which is the sealed layer and the one reading of an empty list that is still English.
//
// It is spelled here and not read off the clause for the reason this whole package exists: how a failure
// reads is one layer's decision, and a domain module's own String is for a log line. The layers are quoted
// like a filter's pattern, because they are the words a reader has to go and find in their own test.
func layerClause(mood kernel.Mood, named []string) string {
	verb := "may only depend on"
	if mood.Negated() {
		verb = "may not depend on"
	}
	if len(named) == 0 {
		return verb + " no layers"
	}
	quoted := make([]string, 0, len(named))
	for _, layer := range named {
		quoted = append(quoted, `"`+layer+`"`)
	}
	return verb + " layers " + strings.Join(quoted, ", ")
}

// clauses renders the selectors that described a population, in the order the user chained them onto the
// rule. They are combined with AND, and the comma is how the library's own types already spell that, from
// matching.Filter.String up through a violation's own rendering.
func clauses(selectors []matching.Filter) string {
	rendered := make([]string, 0, len(selectors))
	for _, selector := range selectors {
		rendered = append(rendered, selector.String())
	}
	return strings.Join(rendered, ", ")
}

// alternatives renders the selectors that described a set of external modules, in the order the user chained
// them onto the rule. They are combined with OR — a module cannot be two modules at once — and `or` is how the
// library's own types already spell that, from the condition's rendering down to the violation's.
func alternatives(selectors []matching.Filter) string {
	rendered := make([]string, 0, len(selectors))
	for _, selector := range selectors {
		rendered = append(rendered, selector.String())
	}
	return strings.Join(rendered, " or ")
}

// coordinate renders one of the numbers a report states — a coordinate on the plane, a measurement, the figure
// it was held to — the shortest way that still says exactly which float64 it is, so that a whole number reads as
// `0` rather than as `0.000000` and a ratio is never quietly rounded into a different number in a message
// somebody is comparing against a threshold rule.
func coordinate(value float64) string {
	return strconv.FormatFloat(value, 'g', -1, 64)
}

// plural counts a noun the way a report needs it — `1 violation`, `3 violations` — because a heading that
// says "1 violations" is the first thing a reader distrusts. Every noun this layer counts takes a plain
// `s`, and one that does not would be a phrasing decision belonging in this package anyway.
func plural(count int, noun string) string {
	counted := strconv.Itoa(count) + " " + noun
	if count == 1 {
		return counted
	}
	return counted + "s"
}
