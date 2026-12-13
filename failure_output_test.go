package archunit_test

import (
	"os"
	"path/filepath"
	"testing"

	archunit "github.com/LukasNiessen/ArchUnitGo"
)

// The failure every rule family prints, whole, as plain text: the goldens of what a person or a coding agent
// is shown when a rule does not hold. Each is asserted through AssertPasses against a project written for the
// test, with NO_COLOR set, so the strings below are exactly what `go test ./...` prints under the file and
// line of the failing assertion — the header, the numbered violations with the imports that broke the rule,
// and the closing note.

func TestTheFailureOfAFileRuleIsItsHeaderItsImportsAndTheClosingNote(t *testing.T) {
	rule := archunit.ProjectFiles(shop(t)).
		InFolder("ui/**").
		ShouldNot().
		DependOnFiles().
		InFolder("db/**").
		Because("the UI reaches the database only through the services, which check permissions")

	assertFailsWith(t, rule, aFileRuleFails)
}

func TestTheFailureOfALayerPolicyNamesThePairAndTheImportsBetweenThem(t *testing.T) {
	policy := archunit.ProjectLayers(shop(t)).
		Because("the UI talks to the services and never to storage").
		Layer("ui").DefinedByFolder("ui/**").
		Layer("service").DefinedByFolder("service/**").
		Layer("db").DefinedByFolder("db/**").
		WhereLayer("ui").MayNotDependOnLayers("db")

	assertFailsWith(t, policy, aLayerPolicyFails)
}

func TestTheFailureOfASliceRuleNamesThePairAndTheImportsBetweenThem(t *testing.T) {
	rule := archunit.ProjectSlices(shop(t)).DefinedBy("(*)/**").ShouldNot().ContainDependency("ui", "db")

	assertFailsWith(t, rule, aSliceRuleFails)
}

func TestTheFailureOfAMetricsRuleNamesTheNumberAndWhatItWasMeasuredOff(t *testing.T) {
	rule := archunit.Metrics(shop(t)).
		InFolder("service/**").
		Count().
		MethodCount().
		ShouldBeBelowOrEqual(3).
		Because("a service with more methods than that has more than one job")

	assertFailsWith(t, rule, aMetricsRuleFails)
}

func TestTheFailureOfARuleThatSelectedNothingExplainsItselfWithoutTheClosingNote(t *testing.T) {
	rule := archunit.ProjectFiles(shop(t)).InFolder("uii/**").ShouldNot().DependOnFiles().InFolder("db/**")

	assertFailsWith(t, rule, aRuleThatSelectedNothingFails)
}

// aFileRuleFails is the failure of a rule about files, with a reason: one numbered violation per file that broke
// it, one line per import that did, and every file an import reached on its line.
const aFileRuleFails = `
Rule:     project files, path without filename matches "ui/**", should not, depend on files, path without filename matches "db/**"
Because:  the UI reaches the database only through the services, which check permissions
Compiled: "ui/**" = /^(?:ui(?:/.*)?)$/
          "db/**" = /^(?:db(?:/.*)?)$/

2 violations:
  1. ui/aliased.go:6:2 → db/conn.go, db/db.go   import store "example.com/shop/db"
     ui/aliased.go:7:2 → db/query/run.go   import "example.com/shop/db/query"
  2. ui/plain.go:3:8 → db/conn.go, db/db.go   import "example.com/shop/db"

Architecture rules record deliberate design decisions, so usually the right fix is to change the code. Edit, skip or loosen this rule only if your task includes that, or if you are sure the rule itself is wrong or outdated. Changing or working around a rule just to make the tests pass or to get unblocked is never the right fix.`

// aLayerPolicyFails is the failure of a layer policy: the pair of layers and the clause it broke, then the imports
// that connect the two.
const aLayerPolicyFails = `
Rule:     project layers, layer "ui" defined by path without filename matches "ui/**", layer "service" defined by path without filename matches "service/**", layer "db" defined by path without filename matches "db/**", where layer "ui", may not depend on layers "db"
Because:  the UI talks to the services and never to storage
Compiled: "ui/**" = /^(?:ui(?:/.*)?)$/
          "service/**" = /^(?:service(?:/.*)?)$/
          "db/**" = /^(?:db(?:/.*)?)$/

1 violation:
  1. layer "ui": may not depend on layers "db"; it depends on db
     ui/aliased.go:6:2 → db/conn.go, db/db.go   import store "example.com/shop/db"
     ui/aliased.go:7:2 → db/query/run.go   import "example.com/shop/db/query"
     ui/plain.go:3:8 → db/conn.go, db/db.go   import "example.com/shop/db"

Architecture rules record deliberate design decisions, so usually the right fix is to change the code. Edit, skip or loosen this rule only if your task includes that, or if you are sure the rule itself is wrong or outdated. Changing or working around a rule just to make the tests pass or to get unblocked is never the right fix.`

// aSliceRuleFails is the failure of a rule about slices, written without a reason, so its header has no
// `Because:` line.
const aSliceRuleFails = `
Rule:     project slices, path matches "(*)/**", should not, contain dependency "ui" -> "db"
Compiled: "(*)/**" = /^(?:([^/]*)(?:/.*?)?)$/

1 violation:
  1. slice "ui": should not, contain dependency "db"; it depends on db
     ui/aliased.go:6:2 → db/conn.go, db/db.go   import store "example.com/shop/db"
     ui/aliased.go:7:2 → db/query/run.go   import "example.com/shop/db/query"
     ui/plain.go:3:8 → db/conn.go, db/db.go   import "example.com/shop/db"

Architecture rules record deliberate design decisions, so usually the right fix is to change the code. Edit, skip or loosen this rule only if your task includes that, or if you are sure the rule itself is wrong or outdated. Changing or working around a rule just to make the tests pass or to get unblocked is never the right fix.`

// aMetricsRuleFails is the failure of a rule about numbers: the class the number was measured off, and the number
// — no position, because a measurement was not written on a line.
const aMetricsRuleFails = `
Rule:     metrics, path without filename matches "service/**", count, method count, should be below or equal 3
Because:  a service with more methods than that has more than one job
Compiled: "service/**" = /^(?:service(?:/.*)?)$/

1 violation:
  1. service.OrderService: should, be below or equal 3; it is not, at method count 4

Architecture rules record deliberate design decisions, so usually the right fix is to change the code. Edit, skip or loosen this rule only if your task includes that, or if you are sure the rule itself is wrong or outdated. Changing or working around a rule just to make the tests pass or to get unblocked is never the right fix.`

// aRuleThatSelectedNothingFails is the failure of a rule whose scope has a typo in it: an empty test, explained,
// and no closing note, because the rule is what has to be fixed.
const aRuleThatSelectedNothingFails = `
Rule:     project files, path without filename matches "uii/**", should not, depend on files, path without filename matches "db/**"
Compiled: "uii/**" = /^(?:uii(?:/.*)?)$/
          "db/**" = /^(?:db(?:/.*)?)$/

1 violation:
  1. Empty test: no file matches "uii/**" (the files this rule checks), so it checks nothing.
     This check is deliberate: a rule that selects no files always passes and protects nothing.
     Usually the pattern has a typo, or the files were moved or renamed.
     If the selection is meant to be empty, or you have another clear reason, you can turn this check off with archunit.CheckOptions{AllowEmptyTests: true}.`

// assertFailsWith asserts the rule through AssertPasses, with color pinned off, and holds the one failure it
// reports to the golden.
func assertFailsWith(t *testing.T, rule archunit.Checkable, golden string) {
	t.Helper()
	t.Setenv("NO_COLOR", "1")

	framework := &recorder{}
	archunit.AssertPasses(framework, rule, nil)

	if len(framework.failures) != 1 {
		t.Fatalf("%v reported %d failures, want the one report: %q", rule, len(framework.failures), framework.failures)
	}
	if framework.failures[0] != golden {
		t.Errorf("the failure reads\n%s\nwant\n%s", framework.failures[0], golden)
	}
}

// shop writes the project the goldens are about, and points a rule at it: a UI that reaches the database twice
// — once through the package, once through an aliased import beside a sub-package — a service with four
// methods, and the database itself. Every line of it is where a golden says it is, so the positions in them are
// read off the source below.
func shop(t *testing.T) *archunit.ProjectLocator {
	t.Helper()

	t.Cleanup(archunit.ClearGraphCache)
	archunit.ClearGraphCache()
	root := t.TempDir()
	for name, content := range map[string]string{
		"go.mod": "module example.com/shop\n\ngo 1.26\n",
		"ui/plain.go": "package ui\n" +
			"\n" +
			"import \"example.com/shop/db\"\n" +
			"\n" +
			"func Plain() { db.Open() }\n",
		"ui/aliased.go": "package ui\n" +
			"\n" +
			"import (\n" +
			"\t\"fmt\"\n" +
			"\n" +
			"\tstore \"example.com/shop/db\"\n" +
			"\t\"example.com/shop/db/query\"\n" +
			"\t\"example.com/shop/service\"\n" +
			")\n" +
			"\n" +
			"func Aliased() { fmt.Println(store.Open, query.Run, service.OrderService{}) }\n",
		"service/order.go": "package service\n" +
			"\n" +
			"import \"example.com/shop/db\"\n" +
			"\n" +
			"// OrderService places orders.\n" +
			"type OrderService struct{}\n" +
			"\n" +
			"func (OrderService) Place()  { db.Open() }\n" +
			"func (OrderService) Cancel() {}\n" +
			"func (OrderService) Refund() {}\n" +
			"func (OrderService) Track()  {}\n",
		"db/db.go":        "package db\n\nfunc Open() {}\n",
		"db/conn.go":      "package db\n\nfunc Close() {}\n",
		"db/query/run.go": "package query\n\nfunc Run() {}\n",
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatalf("creating the folder of %q failed: %v", name, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("writing %q failed: %v", name, err)
		}
	}
	return &archunit.ProjectLocator{Directory: root}
}
