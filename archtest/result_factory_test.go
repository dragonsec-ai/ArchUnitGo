package archtest_test

import (
	"strings"
	"testing"

	"github.com/LukasNiessen/ArchUnitGo/archtest"
	kernel "github.com/LukasNiessen/ArchUnitGo/common/assertion"
	"github.com/LukasNiessen/ArchUnitGo/common/extraction"
	"github.com/LukasNiessen/ArchUnitGo/common/matching"
	filesassertion "github.com/LukasNiessen/ArchUnitGo/files/assertion"
)

// theClosingNote is the line every failing report ends with, written out here rather than read from the
// package, for the reason whyEmptyFilesFail is: it is the same sentence in every ArchUnit port, and a test
// that took it from the code would agree with any rewording of it.
const theClosingNote = "Architecture rules record deliberate design decisions, so usually the right fix is to " +
	"change the code. Edit, skip or loosen this rule only if your task includes that, or if you are sure the " +
	"rule itself is wrong or outdated. Changing or working around a rule just to make the tests pass or to " +
	"get unblocked is never the right fix."

func TestNoViolationsIsThePass(t *testing.T) {
	// An empty result is what a rule that holds returns, and the pass flag is read off it rather than
	// tracked beside it: there is no second answer anywhere in the library to disagree with the list.
	for _, violations := range [][]kernel.Violation{nil, {}} {
		result := archtest.NewResultFactory(nil).Result(violations)

		if !result.Passed {
			t.Errorf("Result(%v) failed, want the pass", violations)
		}
		if result.Message != "no violations" {
			t.Errorf("Result(%v) reads %q, want %q", violations, result.Message, "no violations")
		}
	}
}

func TestOneViolationIsCountedInTheSingular(t *testing.T) {
	// A heading that says "1 violations" is the first thing a reader distrusts, and everything under it
	// with it.
	result := archtest.NewResultFactory(nil).Result(namingViolations(t, "internal/db/conn.go"))

	want := "1 violation:\n" +
		`  1. internal/db/conn.go: should, filename matches "*_service.go"; it does not` + "\n\n" +
		theClosingNote
	if result.Passed {
		t.Error("a rule with a violation passed, want the failure")
	}
	if result.Message != want {
		t.Errorf("the report reads\n%s\nwant\n%s", result.Message, want)
	}
}

func TestAFailingResultCountsItsViolationsAndThenNumbersThem(t *testing.T) {
	// The count first, because it is the number a reader decides what to do next by; then one line per
	// violation, numbered from one, in the order the rule found them; then, once, after a blank line, the
	// note about what kind of fix a failing architecture rule asks for.
	result := archtest.NewResultFactory(nil).Result(namingViolations(t, "a.go", "b.go", "c.go"))

	want := "3 violations:\n" +
		`  1. a.go: should, filename matches "*_service.go"; it does not` + "\n" +
		`  2. b.go: should, filename matches "*_service.go"; it does not` + "\n" +
		`  3. c.go: should, filename matches "*_service.go"; it does not` + "\n\n" +
		theClosingNote
	if result.Message != want {
		t.Errorf("the report reads\n%s\nwant\n%s", result.Message, want)
	}
	if strings.HasSuffix(result.Message, "\n") {
		t.Error("the report ends in a newline, want the caller to decide how its last line ends")
	}
}

func TestAReportThatCutItsListShortSaysSo(t *testing.T) {
	// The truncation is never silent: the count at the top is the whole count, and the line at the bottom
	// says how many were left out and which knob did it. A short list that looked complete would be worse
	// than a long one.
	options := &archtest.MessageOptions{MaxViolations: 2}

	result := archtest.NewResultFactory(options).Result(namingViolations(t, "a.go", "b.go", "c.go", "d.go"))

	want := "4 violations:\n" +
		`  1. a.go: should, filename matches "*_service.go"; it does not` + "\n" +
		`  2. b.go: should, filename matches "*_service.go"; it does not` + "\n" +
		"  ... and 2 violations not listed, because MaxViolations is 2\n\n" +
		theClosingNote
	if result.Message != want {
		t.Errorf("the report reads\n%s\nwant\n%s", result.Message, want)
	}
	if result.Passed {
		t.Error("a truncated report passed, want the failure")
	}
}

func TestOneViolationLeftOutIsSaidInTheSingularToo(t *testing.T) {
	options := &archtest.MessageOptions{MaxViolations: 1}

	result := archtest.NewResultFactory(options).Result(namingViolations(t, "a.go", "b.go"))

	if !strings.Contains(result.Message, "\n  ... and 1 violation not listed, because MaxViolations is 1\n") {
		t.Errorf("the report reads\n%s\nwant the one left-out violation counted in the singular", result.Message)
	}
}

func TestAListThatFitsIsNotCutShort(t *testing.T) {
	// A limit that does not bite says nothing at all, so a suite that sets one does not get a note on every
	// report it reads.
	for _, limit := range []int{-1, 0, 2, 3} {
		options := &archtest.MessageOptions{MaxViolations: limit}

		result := archtest.NewResultFactory(options).Result(namingViolations(t, "a.go", "b.go"))

		if strings.Contains(result.Message, "not listed") {
			t.Errorf("with MaxViolations %d the report reads\n%s\nwant every violation listed and no note", limit, result.Message)
		}
		listed, _, _ := strings.Cut(result.Message, "\n\n")
		if lines := strings.Count(listed, "\n"); lines != 2 {
			t.Errorf("with MaxViolations %d the report has %d lines under its count, want 2", limit, lines)
		}
	}
}

func TestAColoredReportIsThePlainOneWithItsPartsPainted(t *testing.T) {
	// The same promise the violation messages keep: color is decoration, never content.
	options := &archtest.MessageOptions{Palette: archtest.DefaultPalette(), MaxViolations: 1}
	violations := namingViolations(t, "a.go", "b.go")

	colored := archtest.NewResultFactory(options).Result(violations)
	plain := archtest.NewResultFactory(&archtest.MessageOptions{MaxViolations: 1}).Result(violations)

	if plainText(colored.Message) != plain.Message {
		t.Errorf("the colored report strips to\n%s\nwant\n%s", plainText(colored.Message), plain.Message)
	}
	if !strings.HasPrefix(colored.Message, "\x1b[31m2 violations:\x1b[0m") {
		t.Errorf("the colored report reads\n%s\nwant the count painted in the failure color", colored.Message)
	}
	// The listed violations are painted too, and by the factory's own options: a report whose heading and
	// note are colored but whose violations are plain would still strip to the plain report, so the line
	// itself is what says the options reached the ViolationFactory this factory phrases through.
	line := "  1. \x1b[36ma.go\x1b[0m: \x1b[33mshould, filename matches \"*_service.go\"\x1b[0m; " +
		"\x1b[31mit does not\x1b[0m"
	if !strings.Contains(colored.Message, line) {
		t.Errorf("the colored report reads\n%s\nwant the listed violation painted as\n%s", colored.Message, line)
	}
	if !strings.Contains(colored.Message, "\x1b[90m... and 1 violation not listed") {
		t.Errorf("the colored report reads\n%s\nwant the note painted in the hint color", colored.Message)
	}
	if !strings.HasSuffix(colored.Message, "\n\n\x1b[90m"+theClosingNote+"\x1b[0m") {
		t.Errorf("the colored report reads\n%s\nwant the closing note painted in the hint color", colored.Message)
	}
	if colored.Passed != plain.Passed {
		t.Error("the colored report and the plain one disagree about the pass, want color to be decoration only")
	}
}

func TestAPassingReportIsPaintedToo(t *testing.T) {
	options := &archtest.MessageOptions{Palette: archtest.DefaultPalette()}

	result := archtest.NewResultFactory(options).Result(nil)

	if result.Message != "\x1b[32mno violations\x1b[0m" {
		t.Errorf("the passing report reads %q, want it painted in the pass color", result.Message)
	}
	if plainText(result.Message) != "no violations" {
		t.Errorf("the passing report strips to %q, want the plain one", plainText(result.Message))
	}
}

func TestTheReportPhrasesEveryKindOfViolationInOneList(t *testing.T) {
	// A suite's rules are of every family, and one report of one rule can already mix them: the empty-test
	// guard reports its own violation beside nothing else, but a reader looking at a list wants the same
	// shape whatever kind each line is.
	violations := []kernel.Violation{
		kernel.NewEmptyTestViolation("files", folderMatcher(t, "internal/renamed/**")),
		filesassertion.NewCycleViolation(cycle(t, "a.go", "b.go")),
		filesassertion.NewAdherenceViolation("c.go", "be short", kernel.ShouldNot),
		nil,
	}

	result := archtest.NewResultFactory(nil).Result(violations)

	// A violation of several lines has the lines after its first indented under the text after its number,
	// so that the numbers stay the edge a reader scans down.
	want := "4 violations:\n" +
		`  1. Empty test: no file matches "internal/renamed/**" (the files this rule checks), so it checks nothing.` + "\n" +
		"     This check is deliberate: a rule that selects no files always passes and protects nothing.\n" +
		"     Usually the pattern has a typo, or the files were moved or renamed.\n" +
		"     If the selection is meant to be empty, or you have another clear reason, " +
		"you can turn this check off with archunit.CheckOptions{AllowEmptyTests: true}.\n" +
		"  2. a.go → b.go\n" +
		"     b.go → a.go\n" +
		`  3. c.go: should not, adhere to "be short"; it does` + "\n" +
		"  4. (no violation)\n\n" +
		theClosingNote
	if result.Message != want {
		t.Errorf("the report reads\n%s\nwant\n%s", result.Message, want)
	}
}

func TestTheLinesOfAViolationLineUpUnderItsNumberWhateverItsWidth(t *testing.T) {
	// The tenth violation's number is a column wider than the ninth's, and its second line follows it.
	violations := namingViolations(t, "1.go", "2.go", "3.go", "4.go", "5.go", "6.go", "7.go", "8.go", "9.go")
	twoImports := filesassertion.NewDependencyViolation(
		"api/handler.go", []matching.Filter{folderMatcher(t, "db/**")}, []string{"db/a.go", "db/b.go"}, kernel.ShouldNot)
	twoImports.Edges = extraction.NewGraph(
		at(extraction.NewEdge("api/handler.go", "db/a.go", false), 3, 2, `import "example.com/app/db"`),
		at(extraction.NewEdge("api/handler.go", "db/b.go", false), 4, 2, `import "example.com/app/db/b"`),
	)

	result := archtest.NewResultFactory(nil).Result(append(violations, twoImports))

	want := "\n  10. api/handler.go:3:2 → db/a.go   import \"example.com/app/db\"\n" +
		"      api/handler.go:4:2 → db/b.go   import \"example.com/app/db/b\"\n\n"
	if !strings.Contains(result.Message, want) {
		t.Errorf("the report reads\n%s\nwant the tenth violation as\n%s", result.Message, want)
	}
}

func TestAReportOfEmptyTestsAloneEndsWithoutTheClosingNote(t *testing.T) {
	// An empty test is the rule being wrong, not the code, and the four lines it is reported in already say
	// what to do about it: the note about changing the code instead of the rule would point the wrong way.
	violations := []kernel.Violation{
		kernel.NewEmptyTestViolation("files", folderMatcher(t, "internal/renamed/**")),
		kernel.NewEmptyTestViolation("files", folderMatcher(t, "internal/moved/**")),
	}

	result := archtest.NewResultFactory(nil).Result(violations)

	if strings.Contains(result.Message, "Architecture rules record") {
		t.Errorf("the report reads\n%s\nwant no closing note under empty tests alone", result.Message)
	}
	if strings.HasSuffix(result.Message, "\n") {
		t.Errorf("the report reads %q, want it to end at its last violation", result.Message)
	}

	mixed := archtest.NewResultFactory(nil).Result(append(violations, namingViolations(t, "a.go")...))
	if !strings.HasSuffix(mixed.Message, "\n\n"+theClosingNote) || strings.Count(mixed.Message, theClosingNote) != 1 {
		t.Errorf("the report reads\n%s\nwant the closing note once, at the end", mixed.Message)
	}
}

// namingViolations are one violation per file, all of the same rule: the fixture a report's shape is tested
// with, because the shape is what these tests are about and one family is enough to see it.
func namingViolations(t *testing.T, files ...string) []kernel.Violation {
	t.Helper()

	required := filenameMatcher(t, "*_service.go")
	violations := make([]kernel.Violation, 0, len(files))
	for _, file := range files {
		violations = append(violations, filesassertion.NewNamingViolation(file, required, kernel.Should))
	}
	return violations
}
