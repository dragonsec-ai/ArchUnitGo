package archtest

import (
	"os"
	"strings"
	"testing"

	kernel "github.com/LukasNiessen/ArchUnitGo/common/assertion"
	"github.com/LukasNiessen/ArchUnitGo/common/fluentapi"
)

func TestColorIsDecidedByNoColorThenForceColorThenTheTerminal(t *testing.T) {
	// The precedence every ArchUnit port shares, so that one switch works across a polyglot repository:
	// NO_COLOR turns color off whatever else is set, FORCE_COLOR turns it on unless it is 0 or false, and
	// with neither, a report is painted exactly when it is going to a terminal.
	for _, wanted := range []struct {
		name        string
		environment map[string]string
		terminal    bool
		colored     bool
	}{
		{name: "a terminal", terminal: true, colored: true},
		{name: "a pipe", terminal: false, colored: false},
		{name: "NO_COLOR on a terminal", environment: map[string]string{"NO_COLOR": "1"}, terminal: true},
		{name: "NO_COLOR over FORCE_COLOR", environment: map[string]string{"NO_COLOR": "1", "FORCE_COLOR": "1"}},
		{name: "an empty NO_COLOR", environment: map[string]string{"NO_COLOR": ""}, terminal: true, colored: true},
		{name: "FORCE_COLOR in a pipe", environment: map[string]string{"FORCE_COLOR": "1"}, colored: true},
		{name: "FORCE_COLOR=3", environment: map[string]string{"FORCE_COLOR": "3"}, colored: true},
		{name: "FORCE_COLOR=true", environment: map[string]string{"FORCE_COLOR": "true"}, colored: true},
		{name: "an empty FORCE_COLOR", environment: map[string]string{"FORCE_COLOR": ""}, colored: true},
		{name: "FORCE_COLOR=0 on a terminal", environment: map[string]string{"FORCE_COLOR": "0"}, terminal: true},
		{name: "FORCE_COLOR=false on a terminal", environment: map[string]string{"FORCE_COLOR": "false"}, terminal: true},
	} {
		lookup := func(name string) (string, bool) {
			value, set := wanted.environment[name]
			return value, set
		}
		if colored := colorWanted(lookup, wanted.terminal); colored != wanted.colored {
			t.Errorf("with %s color is wanted: %t, want %t", wanted.name, colored, wanted.colored)
		}
	}
}

func TestAPaletteIsUsedOnlyWhereColorIsWanted(t *testing.T) {
	// The options choose the colors and the environment decides whether there are any: the palette the
	// caller chose where color is wanted, and nothing painted where it is not, whatever was chosen. Color is
	// opted into, so no palette is no color on a terminal too.
	unset := func(string) (string, bool) { return "", false }
	custom := Palette{Failure: ColorMagenta}

	for _, wanted := range []struct {
		name     string
		chosen   Palette
		terminal bool
		palette  Palette
	}{
		{name: "no palette on a terminal", chosen: Palette{}, terminal: true, palette: Palette{}},
		{name: "the default palette on a terminal", chosen: DefaultPalette(), terminal: true, palette: DefaultPalette()},
		{name: "a palette on a terminal", chosen: custom, terminal: true, palette: custom},
		{name: "a palette in a pipe", chosen: custom, terminal: false, palette: Palette{}},
		{name: "no palette in a pipe", chosen: Palette{}, terminal: false, palette: Palette{}},
	} {
		if palette := paletteFor(wanted.chosen, unset, wanted.terminal); palette != wanted.palette {
			t.Errorf("with %s the report is painted in %+v, want %+v", wanted.name, palette, wanted.palette)
		}
	}
}

func TestTheReportOfAPipedTestIsPlainByDefault(t *testing.T) {
	// The ordinary run of a module, `go test ./...`, hands a test its output through a pipe; standard output
	// is a terminal only for a bare `go test` in a package's own directory. Whichever this run is, a palette
	// that was asked for is used exactly when the answer is a terminal, and no palette is no color either way.
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "")
	unsetForTheRestOfTheTest(t, "FORCE_COLOR")

	want := Palette{}
	if standardOutputIsTerminal() {
		want = DefaultPalette()
	}
	if palette := reportPalette(DefaultPalette()); palette != want {
		t.Errorf("with neither variable set the default palette becomes %+v, want %+v", palette, want)
	}
	if palette := reportPalette(Palette{}); palette != (Palette{}) {
		t.Errorf("with no palette chosen the report is painted in %+v, want nothing painted", palette)
	}
}

func TestJudgeLeavesTheClosingNoteToTheSuiteWhenAskedTo(t *testing.T) {
	// AssertAllPass asks for each rule's report without the closing note and prints the note once itself,
	// and it is told which rules reported a violation the note is true of.
	t.Setenv("NO_COLOR", "1")
	rule := judgedRule{violations: []kernel.Violation{kernel.NewEmptyTestViolation("")}}

	withNote, _ := judge(rule, nil, true)
	withoutNote, decisiveEmpty := judge(rule, nil, false)

	if strings.Contains(withoutNote, closingNote) || strings.Contains(withNote, closingNote) {
		t.Errorf("a report of an empty test alone reads\n%s\nwant no closing note", withNote)
	}
	if decisiveEmpty {
		t.Error("an empty test alone counted as a violation of the rule, want it told apart")
	}

	rule.violations = append(rule.violations, customViolation{})
	withNote, decisive := judge(rule, nil, true)
	withoutNote, _ = judge(rule, nil, false)
	if !strings.HasSuffix(withNote, "\n\n"+closingNote) {
		t.Errorf("the report reads\n%s\nwant it to end with the closing note", withNote)
	}
	if strings.Contains(withoutNote, closingNote) {
		t.Errorf("the report the suite asked for reads\n%s\nwant no closing note", withoutNote)
	}
	if !decisive {
		t.Error("a violation of the rule was not counted as one")
	}
}

// judgedRule is a Checkable that answers with the violations a test put in it.
type judgedRule struct {
	violations []kernel.Violation
}

func (r judgedRule) Check(_ *fluentapi.CheckOptions) ([]kernel.Violation, error) {
	return r.violations, nil
}

// customViolation is a violation of a kind this layer has not been taught, which is still a violation of
// the rule that reported it.
type customViolation struct{}

func (customViolation) Kind() kernel.ViolationKind {
	return "custom-kind"
}

// unsetForTheRestOfTheTest removes a variable t.Setenv has already registered the restoring of, which is
// how a test gets a variable that is not set at all rather than set and empty.
func unsetForTheRestOfTheTest(t *testing.T, name string) {
	t.Helper()

	if err := os.Unsetenv(name); err != nil {
		t.Fatalf("unsetting %s failed: %v", name, err)
	}
}
