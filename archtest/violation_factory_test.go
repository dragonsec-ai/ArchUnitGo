package archtest_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/LukasNiessen/ArchUnitGo/archtest"
	kernel "github.com/LukasNiessen/ArchUnitGo/common/assertion"
	"github.com/LukasNiessen/ArchUnitGo/common/extraction"
	"github.com/LukasNiessen/ArchUnitGo/common/matching"
	"github.com/LukasNiessen/ArchUnitGo/common/projection"
	"github.com/LukasNiessen/ArchUnitGo/common/projection/cycles"
	filesassertion "github.com/LukasNiessen/ArchUnitGo/files/assertion"
	layersassertion "github.com/LukasNiessen/ArchUnitGo/layers/assertion"
	metricsassertion "github.com/LukasNiessen/ArchUnitGo/metrics/assertion"
	slicesassertion "github.com/LukasNiessen/ArchUnitGo/slices/assertion"
)

// whyEmptyFilesFail is what a report says under the first line of an empty test whose selection is made of
// files, written out here rather than read from the package: the wording is the deliverable — the same in
// every ArchUnit port — so a test that took it from the code it tests would agree with any rewording of it.
const whyEmptyFilesFail = "\nThis check is deliberate: a rule that selects no files always passes and protects nothing." +
	"\nUsually the pattern has a typo, or the files were moved or renamed." +
	"\nIf the selection is meant to be empty, or you have another clear reason, " +
	"you can turn this check off with archunit.CheckOptions{AllowEmptyTests: true}."

func TestEveryViolationTheLibraryReportsIsPhrasedFromItsOwnData(t *testing.T) {
	// The whole message policy of the library, pinned one violation at a time: the subject that disagreed
	// with the rule, the requirement it broke in the words the rule was written in, and what was found
	// instead. Exact strings, because the phrasing is what this layer exists to decide.
	for _, wanted := range []struct {
		name      string
		violation kernel.Violation
		message   string
	}{
		{
			name:      "a name a file should have and does not",
			violation: filesassertion.NewNamingViolation("internal/db/conn.go", filenameMatcher(t, "*_service.go"), kernel.Should),
			message:   `internal/db/conn.go: should, filename matches "*_service.go"; it does not`,
		},
		{
			name:      "a name a file should not have and does",
			violation: filesassertion.NewNamingViolation("internal/db/conn_test.go", filenameMatcher(t, "*_test.go"), kernel.ShouldNot),
			message:   `internal/db/conn_test.go: should not, filename matches "*_test.go"; it does`,
		},
		{
			name:      "a folder a file should be in and is not",
			violation: filesassertion.NewNamingViolation("internal/db/conn.go", folderMatcher(t, "internal/api/**"), kernel.Should),
			message:   `internal/db/conn.go: should, path without filename matches "internal/api/**"; it does not`,
		},
		{
			name:      "a predicate of the user's own that a file does not satisfy",
			violation: filesassertion.NewAdherenceViolation("internal/db/conn.go", "be at most 400 lines long", kernel.Should),
			message:   `internal/db/conn.go: should, adhere to "be at most 400 lines long"; it does not`,
		},
		{
			name:      "a predicate of the user's own that a file satisfies where the rule forbade it",
			violation: filesassertion.NewAdherenceViolation("internal/db/conn.go", "import the filesystem", kernel.ShouldNot),
			message:   `internal/db/conn.go: should not, adhere to "import the filesystem"; it does`,
		},
		{
			name: "a dependency a file should not have and does",
			violation: written(filesassertion.NewDependencyViolation(
				"internal/api/handler.go",
				[]matching.Filter{folderMatcher(t, "internal/db/**")},
				[]string{"internal/db/tx.go", "internal/db/conn.go", "internal/db/cache/lru.go"},
				kernel.ShouldNot,
			),
				at(extraction.NewEdge("internal/api/handler.go", "internal/db/tx.go", false), 9, 2, `import "example.com/app/internal/db"`),
				at(extraction.NewEdge("internal/api/handler.go", "internal/db/cache/lru.go", false), 7, 2, `import lru "example.com/app/internal/db/cache"`),
				at(extraction.NewEdge("internal/api/handler.go", "internal/db/conn.go", false), 9, 2, `import "example.com/app/internal/db"`),
			),
			// One line per import the file wrote, down the file, with every file one import reached on its
			// line: a Go import names a package, and there is one import to delete, not one per file. The
			// rule it broke is not repeated, because the header above the list says it.
			message: "internal/api/handler.go:7:2 → internal/db/cache/lru.go   import lru \"example.com/app/internal/db/cache\"\n" +
				"internal/api/handler.go:9:2 → internal/db/conn.go, internal/db/tx.go   import \"example.com/app/internal/db\"",
		},
		{
			name: "a dependency a file should not have, built by hand without its imports",
			violation: filesassertion.NewDependencyViolation(
				"internal/api/handler.go",
				[]matching.Filter{folderMatcher(t, "internal/db/**")},
				[]string{"internal/db/tx.go", "internal/db/conn.go"},
				kernel.ShouldNot,
			),
			// The dependencies sorted, as the violation itself sorted them, and no position, because nothing
			// says where they were written: a position made up for them would send a reader to the wrong line.
			message: "internal/api/handler.go → internal/db/conn.go, internal/db/tx.go",
		},
		{
			name: "a dependency a file should have and has on none of them",
			violation: filesassertion.NewDependencyViolation(
				"internal/api/handler.go",
				[]matching.Filter{folderMatcher(t, "internal/db/**"), filenameMatcher(t, "*.go")},
				nil,
				kernel.Should,
			),
			// Both object selectors, in the order they were chained, because either of them can be the one
			// the reader has to go and fix.
			message: `internal/api/handler.go: should, depend on files, path without filename matches "internal/db/**", ` +
				`filename matches "*.go"; it depends on none of them`,
		},
		{
			name: "a dependency on any file at all",
			violation: filesassertion.NewDependencyViolation(
				"internal/api/handler.go", nil, []string{"internal/db/conn.go"}, kernel.ShouldNot,
			),
			message: "internal/api/handler.go → internal/db/conn.go",
		},
		{
			name: "an external module a file should not depend on and does",
			violation: writtenExternal(filesassertion.NewExternalDependencyViolation(
				"internal/domain/order.go",
				[]matching.Filter{pathMatcher(t, "*.*/**")},
				[]string{"gorm.io/gorm", "github.com/gin-gonic/gin"},
				kernel.ShouldNot,
			),
				at(extraction.NewEdge("internal/domain/order.go", "gorm.io/gorm", true), 6, 2, `import "gorm.io/gorm"`),
				at(extraction.NewEdge("internal/domain/order.go", "github.com/gin-gonic/gin", true), 5, 2, `import "github.com/gin-gonic/gin"`),
			),
			// Each import on its own line, down the file, and each import path spelled as the file wrote it:
			// a package of a module, not the module it was published as.
			message: "internal/domain/order.go:5:2 → github.com/gin-gonic/gin   import \"github.com/gin-gonic/gin\"\n" +
				"internal/domain/order.go:6:2 → gorm.io/gorm   import \"gorm.io/gorm\"",
		},
		{
			name: "an external module a file should not depend on, built by hand without its imports",
			violation: filesassertion.NewExternalDependencyViolation(
				"internal/domain/order.go",
				[]matching.Filter{pathMatcher(t, "*.*/**")},
				[]string{"gorm.io/gorm", "github.com/gin-gonic/gin"},
				kernel.ShouldNot,
			),
			message: "internal/domain/order.go → github.com/gin-gonic/gin, gorm.io/gorm",
		},
		{
			name: "several external modules any one of which would do, and none of them does",
			violation: filesassertion.NewExternalDependencyViolation(
				"internal/adapter/store.go",
				[]matching.Filter{pathMatcher(t, "gorm.io/**"), pathMatcher(t, "github.com/lib/pq")},
				nil,
				kernel.Should,
			),
			// Joined with `or`, where the object of `depend on files` is joined with a comma: these are
			// alternatives, and a report that spelled them as one requirement would name a module that
			// cannot exist.
			message: `internal/adapter/store.go: should, depend on external modules, path matches "gorm.io/**" or ` +
				`path matches "github.com/lib/pq"; it depends on none of them`,
		},
		{
			name: "a dependency on anything outside the project at all",
			violation: filesassertion.NewExternalDependencyViolation(
				"internal/domain/order.go", nil, []string{"net/http"}, kernel.ShouldNot,
			),
			// The standard library is external too, because what leaves the project was decided in extraction
			// and this layer does not re-decide it.
			message: "internal/domain/order.go → net/http",
		},
		{
			name:      "a rule that selected nothing",
			violation: kernel.NewEmptyTestViolation("files", folderMatcher(t, "internal/renamed/**")),
			// The pattern as the user typed it, in the quotes they typed it in, because it is the word they
			// search their test for — and then why this fails on purpose, what usually caused it, and the
			// switch, in the words every ArchUnit port uses.
			message: `Empty test: no file matches "internal/renamed/**" (the files this rule checks), so it checks nothing.` +
				whyEmptyFilesFail,
		},
		{
			name: "the object half of a relational rule that selected nothing",
			violation: emptyTest(t, kernel.EmptyTestOptions{
				Subject: "files to depend on", Selectors: []matching.Filter{folderMatcher(t, "internal/renamed/**")},
				Role: kernel.RoleObject,
			}),
			// The side is named, because a relational rule has two patterns and only one of them is stale.
			message: `Empty test: no file matches "internal/renamed/**" (the dependencies this rule targets), so it checks nothing.` +
				whyEmptyFilesFail,
		},
		{
			name: "a selection of several selectors, one of them excepting",
			violation: kernel.NewEmptyTestViolation("files",
				folderMatcher(t, "internal/**"), excepting(t, filenameMatcher(t, "*.go"), "*_gen.go", "*_mock.go")),
			// Joined with `and`, as the selectors are combined, and each `except` after the pattern it took
			// files back out of.
			message: `Empty test: no file matches "internal/**" and "*.go" except "*_gen.go", "*_mock.go" ` +
				`(the files this rule checks), so it checks nothing.` + whyEmptyFilesFail,
		},
		{
			name: "one group of several that came to nothing",
			violation: emptyTest(t, kernel.EmptyTestOptions{
				Subject: `files in layer "db"`, Selectors: []matching.Filter{folderMatcher(t, "internal/db/**")},
				Group: `layer "db"`,
			}),
			message: `Empty test: no file matches "internal/db/**" for layer "db" (the files this rule checks), so it checks nothing.` +
				whyEmptyFilesFail,
		},
		{
			name:      "a selection of classes",
			violation: kernel.NewEmptyTestViolation("measurements", classnameMatcher(t, "*Service")),
			// A classname pattern selects classes, and every line that counts them says so.
			message: `Empty test: no class matches "*Service" (the classes this rule checks), so it checks nothing.` +
				"\nThis check is deliberate: a rule that selects no classes always passes and protects nothing." +
				"\nUsually the pattern has a typo, or the classes were moved or renamed." +
				"\nIf the selection is meant to be empty, or you have another clear reason, " +
				"you can turn this check off with archunit.CheckOptions{AllowEmptyTests: true}.",
		},
		{
			name: "a selection the rule names itself",
			violation: emptyTest(t, kernel.EmptyTestOptions{
				Subject: "components", Selectors: []matching.Filter{folderMatcher(t, "internal/**")}, Noun: "package",
			}),
			message: `Empty test: no package matches "internal/**" (the packages this rule checks), so it checks nothing.` +
				"\nThis check is deliberate: a rule that selects no packages always passes and protects nothing." +
				"\nUsually the pattern has a typo, or the packages were moved or renamed." +
				"\nIf the selection is meant to be empty, or you have another clear reason, " +
				"you can turn this check off with archunit.CheckOptions{AllowEmptyTests: true}.",
		},
		{
			name:      "a rule that selected nothing and says nothing about what",
			violation: kernel.NewEmptyTestViolation(""),
			message:   "Empty test: this rule found no files to check, so it checks nothing." + whyEmptyFilesFail,
		},
		{
			name: "a cycle between two files",
			violation: filesassertion.NewCycleViolation(writtenCycle(t,
				at(extraction.NewEdge("internal/api/handler.go", "internal/db/conn.go", false), 5, 2, `import "example.com/app/internal/db"`),
				at(extraction.NewEdge("internal/db/conn.go", "internal/api/handler.go", false), 4, 8, `import api "example.com/app/internal/api"`),
			)),
			// One line per step, in the order the cycle runs, each the import that made it: any one of them
			// is a place to break the cycle.
			message: "internal/api/handler.go:5:2 → internal/db/conn.go   import \"example.com/app/internal/db\"\n" +
				"internal/db/conn.go:4:8 → internal/api/handler.go   import api \"example.com/app/internal/api\"",
		},
		{
			name: "a cycle between three files, built by hand without its imports",
			violation: filesassertion.NewCycleViolation(
				cycle(t, "internal/api/handler.go", "internal/db/conn.go", "internal/db/query.go"),
			),
			message: "internal/api/handler.go → internal/db/conn.go\n" +
				"internal/db/conn.go → internal/db/query.go\n" +
				"internal/db/query.go → internal/api/handler.go",
		},
		{
			// Not something the enumeration can produce, and a report of it still names no file that is
			// not there.
			name:      "a cycle built by hand out of nothing",
			violation: filesassertion.CycleViolation{},
			message:   "a cycle through no files: should, have no cycles",
		},
		{
			name: "a layer that may not depend on another and does",
			violation: layersassertion.NewDependencyViolation(
				layersassertion.NewClause("db", []string{"api"}, kernel.ShouldNot), "api",
				extraction.NewEdge("internal/db/conn.go", "internal/api/router.go", false, extraction.ImportKindPlain),
			),
			// The mood is `may not` rather than `should not`: a layer policy is the one family whose user
			// spells the mood as part of the predicate. The pair of layers is the offense and the files are
			// where to look, in that order.
			message: `layer "db": may not depend on layers "api"; it depends on api` +
				"\ninternal/db/conn.go → internal/api/router.go",
		},
		{
			name: "a layer that may not depend on another, with the imports that made it",
			violation: layersassertion.NewDependencyViolation(
				layersassertion.NewClause("db", []string{"api"}, kernel.ShouldNot), "api",
				at(extraction.NewEdge("internal/db/conn.go", "internal/api/router.go", false), 6, 2, `import "example.com/app/internal/api"`),
				at(extraction.NewEdge("internal/db/conn.go", "internal/api/handler.go", false), 6, 2, `import "example.com/app/internal/api"`),
				at(extraction.NewEdge("internal/db/audit.go", "internal/api/router.go", false), 3, 8, `import "example.com/app/internal/api"`),
			),
			message: `layer "db": may not depend on layers "api"; it depends on api` +
				"\ninternal/db/audit.go:3:8 → internal/api/router.go   import \"example.com/app/internal/api\"" +
				"\ninternal/db/conn.go:6:2 → internal/api/handler.go, internal/api/router.go   import \"example.com/app/internal/api\"",
		},
		{
			name: "a layer that depends on one an allowlist did not name",
			violation: layersassertion.NewDependencyViolation(
				layersassertion.NewClause("api", []string{"domain", "db"}, kernel.Should), "transport",
				extraction.NewEdge("internal/api/handler.go", "internal/transport/http.go", false, extraction.ImportKindPlain),
				extraction.NewEdge("internal/api/router.go", "internal/transport/http.go", false, extraction.ImportKindPlain),
			),
			// Every layer the clause named, in the order the user typed them, because any of them may be the
			// one they meant to write differently — and every file dependency, because a layer policy fails
			// per pair of layers and all of them have to be unpicked.
			message: `layer "api": may only depend on layers "domain", "db"; it depends on transport` +
				"\ninternal/api/handler.go → internal/transport/http.go" +
				"\ninternal/api/router.go → internal/transport/http.go",
		},
		{
			name: "a sealed layer that depends on another at all",
			violation: layersassertion.NewDependencyViolation(
				layersassertion.NewClause("domain", nil, kernel.Should), "db",
				extraction.NewEdge("internal/domain/order.go", "internal/db/conn.go", false, extraction.ImportKindPlain),
			),
			// `may only depend on layers` with nothing named reads as `no layers`, which is the one reading of
			// the empty list that is still English.
			message: `layer "domain": may only depend on no layers; it depends on db` +
				"\ninternal/domain/order.go → internal/db/conn.go",
		},
		{
			// A violation built by hand may carry no dependency, and a report of it then names the pair of
			// layers alone rather than a file that is not there.
			name: "a layer dependency built by hand out of no files",
			violation: layersassertion.NewDependencyViolation(
				layersassertion.NewClause("db", []string{"api"}, kernel.ShouldNot), "api"),
			message: `layer "db": may not depend on layers "api"; it depends on api`,
		},
		{
			name: "a package in the zone of pain",
			violation: metricsassertion.NewZoneViolation(
				"internal/db", "zone of pain", 0, 0, kernel.ShouldNot),
			// The subject is called a component rather than named bare, because a folder and a file are told
			// apart by nothing but the slash in them. The finding is the pair of coordinates: a reader told
			// their package is in the corner still has to know whether the way out is an interface or fewer
			// dependents.
			message: `component "internal/db": should not, be in zone of pain; it is, at abstractness 0 and instability 0`,
		},
		{
			name: "a package in the zone of uselessness",
			violation: metricsassertion.NewZoneViolation(
				"internal/port", "zone of uselessness", 1, 1, kernel.ShouldNot),
			message: `component "internal/port": should not, be in zone of uselessness; ` +
				"it is, at abstractness 1 and instability 1",
		},
		{
			// Not something the fluent API can build, where each verb spells its own `should not` — and the
			// finding still says what was actually the case rather than negating the requirement twice.
			name: "a package the positive mood wanted in a zone and did not find there",
			violation: metricsassertion.NewZoneViolation(
				"internal/api", "zone of pain", 0.5, 1.0/3.0, kernel.Should),
			// As many digits as it takes to say which float64 the ratio is, because a coordinate that was
			// quietly rounded is a coordinate nobody can check against the rule that reported it.
			message: `component "internal/api": should, be in zone of pain; ` +
				"it is not, at abstractness 0.5 and instability 0.3333333333333333",
		},
		{
			name: "a file over the figure its rule held it to",
			violation: metricsassertion.NewThresholdViolation(
				"internal/api/handler.go", "lines of code", 900, "below", 400, kernel.Should),
			// The requirement is the comparison in the words the rule was written in, and the finding names the
			// metric with the number, because a report that only said the limit was broken would leave a reader
			// to measure the project again by hand. The auxiliary is `is` and not `does`, because the verb is
			// `be`.
			message: "internal/api/handler.go: should, be below 400; it is not, at lines of code 900",
		},
		{
			name: "a class the maximum of its rule leaves out",
			violation: metricsassertion.NewThresholdViolation(
				"internal/api.Handler", "method count", 40, "below or equal", 10, kernel.Should),
			message: "internal/api.Handler: should, be below or equal 10; it is not, at method count 40",
		},
		{
			// The comparison that is the equality itself carries no word of its own, so the figure follows `be`
			// directly rather than after a gap where a word would have been. Both numbers are printed with as
			// many digits as it takes to say which float64 they are.
			name: "a package that is not the one figure its rule allows",
			violation: metricsassertion.NewThresholdViolation(
				"internal/port", "abstractness", 1.0/3.0, "", 1, kernel.Should),
			message: "internal/port: should, be 1; it is not, at abstractness 0.3333333333333333",
		},
		{
			// Not something the fluent API can build, where each of the five verbs spells its own `should` — and
			// the finding still says what was actually the case rather than negating the requirement twice.
			name: "a class the negated mood forbade the comparison to hold for",
			violation: metricsassertion.NewThresholdViolation(
				"internal/api.Handler", "method count", 40, "above", 10, kernel.ShouldNot),
			message: "internal/api.Handler: should not, be above 10; it is, at method count 40",
		},
		{
			name: "a class whose number the user's own predicate rejects",
			violation: metricsassertion.NewSatisfactionViolation(
				"internal/api.Handler", "method count", 40, "be at most 10 methods wide", kernel.Should),
			// The requirement is the user's prose, quoted so that a reader can see where their sentence begins
			// and ends, as adherence does for the files module's escape hatch. The finding names the metric with
			// the number, because a report that only said the rule was broken would leave a reader to measure
			// the project again by hand.
			message: `internal/api.Handler: should, satisfy "be at most 10 methods wide"; ` +
				"it does not, at method count 40",
		},
		{
			// The subject is whichever population the metric was about, and unquoted for that reason: the metric
			// named in the finding is what says whether it was a file, a class or a folder.
			name: "a file whose number the user's own predicate rejects",
			violation: metricsassertion.NewSatisfactionViolation(
				"internal/api/handler.go", "lines of code", 700, "be at most 400 lines long", kernel.Should),
			message: `internal/api/handler.go: should, satisfy "be at most 400 lines long"; ` +
				"it does not, at lines of code 700",
		},
		{
			// Not something the fluent API can build, where `should satisfy` spells its own mood — and the
			// finding still says what was actually the case rather than negating the requirement twice. The
			// number is printed with as many digits as it takes to say which float64 it is.
			name: "a package the negated mood forbade the predicate to hold for",
			violation: metricsassertion.NewSatisfactionViolation(
				"internal/api", "abstractness", 1.0/3.0, "be mostly concrete", kernel.ShouldNot),
			message: `internal/api: should not, satisfy "be mostly concrete"; ` +
				"it does, at abstractness 0.3333333333333333",
		},
		{
			name: "a slice that should not depend on another and does",
			violation: slicesassertion.NewDependencyViolation("api", "db", kernel.ShouldNot,
				extraction.NewEdge("internal/api/handler.go", "internal/db/conn.go", false, extraction.ImportKindPlain),
			),
			// The subject is the depending slice and the requirement names the other one, so the sentence is
			// the rule without the end the subject already gave. The files are where to look, as they are for
			// every family whose subject is a group rather than a file.
			message: `slice "api": should not, contain dependency "db"; it depends on db` +
				"\ninternal/api/handler.go → internal/db/conn.go",
		},
		{
			name: "a slice that should not depend on another and does, with the import that made it",
			violation: slicesassertion.NewDependencyViolation("api", "db", kernel.ShouldNot,
				at(extraction.NewEdge("internal/api/handler.go", "internal/db/conn.go", false), 5, 2, `import "example.com/app/internal/db"`),
			),
			message: `slice "api": should not, contain dependency "db"; it depends on db` +
				"\ninternal/api/handler.go:5:2 → internal/db/conn.go   import \"example.com/app/internal/db\"",
		},
		{
			name:      "a slice that should depend on another and does not",
			violation: slicesassertion.NewDependencyViolation("db", "domain", kernel.Should),
			// The one violation in the library that is about something absent, and it is phrased as the absence
			// rather than as a list of no files: the projection has nothing to show, which is the offense.
			message: `slice "db": should, contain dependency "domain"; it does not depend on domain`,
		},
		{
			name: "a dependency the diagram of the project does not draw",
			violation: slicesassertion.NewUndrawnDependencyViolation("api", "db",
				extraction.NewEdge("internal/api/handler.go", "internal/db/conn.go", false, extraction.ImportKindPlain),
			),
			// The finding a diagram is drawn for, and the words say what to do about it: the arrow is missing
			// from the drawing, and the files are what a reader decides between drawing it and deleting the
			// import by. The requirement is spelled out because `adhere to diagram` has one mood.
			message: `slice "api": should, adhere to diagram; it depends on db, which the diagram does not draw` +
				"\ninternal/api/handler.go → internal/db/conn.go",
		},
		{
			name:      "a slice the diagram of the project does not declare",
			violation: slicesassertion.NewUndeclaredSliceViolation("ui"),
			// The subject is a slice, so the reader is told to open the drawing and add a component to it. The
			// arrows it is an end of are not reported until it is one of the components the diagram is about.
			message: `slice "ui": should, adhere to diagram; the diagram does not declare it`,
		},
		{
			name:      "a component the project has no slice for",
			violation: slicesassertion.NewAbsentComponentViolation("cache"),
			// The other direction, and the subject changes with it: a component rather than a slice, because
			// the name is the drawing's own and it is the drawing a reader has to go and change.
			message: `component "cache": should, adhere to diagram; the project has no slice for it`,
		},
		{
			// A violation built by hand can carry a finding that is none of the three, and a report of it says
			// what it can rather than dropping the line: a gap in a report is how a reader finds out.
			name:      "a diagram violation of no finding at all",
			violation: slicesassertion.DiagramViolation{Finding: 42, Slice: "api"},
			message:   `slice "api": should, adhere to diagram; unknown finding`,
		},
	} {
		t.Run(wanted.name, func(t *testing.T) {
			message := archtest.NewViolationFactory(nil).Message(wanted.violation)

			if message != wanted.message {
				t.Errorf("a %s violation reads\n\t%s\nwant\n\t%s", wanted.violation.Kind(), message, wanted.message)
			}
		})
	}
}

func TestEveryKindOfViolationTheLibraryDeclaresHasAPhrasingOfItsOwn(t *testing.T) {
	// Step 8 of AGENTS.md's "Adding a new rule" — teach the violation factory how to phrase it — held to
	// mechanically for the kinds that exist today: a family the factory has not been taught falls back to
	// its own String, which is a message but not a phrasing, and this is what notices.
	phrased := map[kernel.ViolationKind]kernel.Violation{
		kernel.KindEmptyTest:              kernel.NewEmptyTestViolation("files", folderMatcher(t, "internal/**")),
		filesassertion.KindFileCycle:      filesassertion.NewCycleViolation(cycle(t, "a.go", "b.go")),
		filesassertion.KindFileNaming:     filesassertion.NewNamingViolation("a.go", filenameMatcher(t, "*.go"), kernel.Should),
		filesassertion.KindFileDependency: filesassertion.NewDependencyViolation("a.go", nil, nil, kernel.Should),
		filesassertion.KindFileAdherence:  filesassertion.NewAdherenceViolation("a.go", "be short", kernel.Should),
		filesassertion.KindFileExternalDependency: filesassertion.NewExternalDependencyViolation(
			"a.go", nil, nil, kernel.Should),
		layersassertion.KindLayerDependency: layersassertion.NewDependencyViolation(
			layersassertion.NewClause("api", []string{"domain"}, kernel.Should), "db"),
		metricsassertion.KindMetricsZone: metricsassertion.NewZoneViolation(
			"internal/db", "zone of pain", 0, 0, kernel.ShouldNot),
		metricsassertion.KindMetricsThreshold: metricsassertion.NewThresholdViolation(
			"internal/api/handler.go", "lines of code", 900, "below", 400, kernel.Should),
		metricsassertion.KindMetricsSatisfaction: metricsassertion.NewSatisfactionViolation(
			"internal/api.Handler", "method count", 40, "be at most 10 methods wide", kernel.Should),
		slicesassertion.KindSliceDependency: slicesassertion.NewDependencyViolation(
			"api", "db", kernel.ShouldNot),
		slicesassertion.KindSliceDiagram: slicesassertion.NewUndrawnDependencyViolation("api", "db"),
	}

	for kind, violation := range phrased {
		if violation.Kind() != kind {
			t.Errorf("the fixture for %q reports kind %q, want them to agree", kind, violation.Kind())
		}
		message := archtest.NewViolationFactory(nil).Message(violation)
		if strings.Contains(message, "has not been taught") {
			t.Errorf("a %q violation reads %q, want a phrasing of its own", kind, message)
		}
		if strings.HasPrefix(message, string(kind)) {
			t.Errorf("a %q violation reads %q, want the offender named rather than the kind", kind, message)
		}
	}
}

func TestAViolationTheFactoryHasNotBeenTaughtStillReportsWhatItCan(t *testing.T) {
	// A rule family in a module written later, or a Checkable of a user's own: the report says what kind of
	// violation it is and lets the violation say the rest of it. Losing the wording is acceptable; losing
	// the information is not.
	message := archtest.NewViolationFactory(nil).Message(describedViolation{})

	if message != "custom-kind: the whole story, told by the violation itself" {
		t.Errorf("an unknown violation reads %q, want its kind and its own words", message)
	}
}

func TestAViolationThatCannotDescribeItselfIsReportedFieldByField(t *testing.T) {
	// What is left to report is the violation's own data, field by field, and that the phrasing is
	// outstanding — naming what has to be taught is the only reminder a report can give.
	message := archtest.NewViolationFactory(nil).Message(silentViolation{File: "internal/api/handler.go", Line: 12})

	want := "custom-kind: {File:internal/api/handler.go Line:12}; " +
		"archtest.ViolationFactory has not been taught to phrase this kind"
	if message != want {
		t.Errorf("an unknown violation reads %q, want %q", message, want)
	}
}

func TestAViolationThatCannotDescribeItselfNeverPrintsAnAddress(t *testing.T) {
	// A pointer is read for what it points at, and a field that is neither a string, a number nor a bool —
	// a nil pointer, a slice, a struct — is left out, so the report reads the same in every run and holds
	// nothing a reader cannot use.
	extra := 3
	message := archtest.NewViolationFactory(nil).Message(pointingViolation{
		File: "a.go", Extra: &extra, Lines: []int{3, 8}, Site: silentViolation{File: "b.go"}, Weight: 0.5,
		Decisive: true,
	})

	want := "custom-kind: {File:a.go Extra:3 Weight:0.5 Decisive:true}; " +
		"archtest.ViolationFactory has not been taught to phrase this kind"
	if message != want {
		t.Errorf("an unknown violation holding pointers reads %q, want %q", message, want)
	}
	pointed := archtest.NewViolationFactory(nil).Message(&silentViolation{File: "a.go", Line: 7})
	if !strings.HasPrefix(pointed, "custom-kind: {File:a.go Line:7}; ") {
		t.Errorf("an unknown violation passed by pointer reads %q, want the fields it points at", pointed)
	}
}

func TestAViolationWithNoKindAtAllIsNamedByItsType(t *testing.T) {
	// A forgotten kind constant still leaves a reader something to search the code for: the type.
	message := archtest.NewViolationFactory(nil).Message(namelessViolation{})

	want := "archtest_test.namelessViolation: {}; archtest.ViolationFactory has not been taught to phrase this kind"
	if message != want {
		t.Errorf("a violation of no kind reads %q, want %q", message, want)
	}
}

func TestANilViolationIsReportedRatherThanCrashingTheHostTest(t *testing.T) {
	// A nil in a []Violation is a bug in whatever built the list. This layer describes somebody else's
	// failing test, and taking their test process down while doing it is the one outcome worse than a
	// vague message.
	message := archtest.NewViolationFactory(nil).Message(nil)

	if message != "(no violation)" {
		t.Errorf("a nil violation reads %q, want it said plainly", message)
	}
}

func TestMessagesPhrasesEveryViolationInTheOrderTheRuleFoundThem(t *testing.T) {
	violations := []kernel.Violation{
		filesassertion.NewNamingViolation("a.go", filenameMatcher(t, "*_test.go"), kernel.Should),
		filesassertion.NewNamingViolation("b.go", filenameMatcher(t, "*_test.go"), kernel.Should),
	}

	messages := archtest.NewViolationFactory(nil).Messages(violations)

	want := []string{
		`a.go: should, filename matches "*_test.go"; it does not`,
		`b.go: should, filename matches "*_test.go"; it does not`,
	}
	if !slices.Equal(messages, want) {
		t.Errorf("the messages are %q, want %q", messages, want)
	}
}

func TestMessagesOfNoViolationsIsNoMessages(t *testing.T) {
	// An empty result is the pass, and how a pass reads is the result factory's to say rather than a list
	// of one message claiming there was nothing to report.
	for _, violations := range [][]kernel.Violation{nil, {}} {
		if messages := archtest.NewViolationFactory(nil).Messages(violations); len(messages) != 0 {
			t.Errorf("the messages of %v are %q, want none", violations, messages)
		}
	}
}

func TestAColoredMessageIsThePlainOneWithTheRolesPainted(t *testing.T) {
	// Color is decoration and never content: a report read from a terminal and the same report read from a
	// CI log have to say the same thing, so stripping the escape sequences has to give the plain message
	// back exactly.
	for _, violation := range []kernel.Violation{
		filesassertion.NewNamingViolation("internal/db/conn_test.go", filenameMatcher(t, "*_test.go"), kernel.ShouldNot),
		written(filesassertion.NewDependencyViolation(
			"internal/api/handler.go",
			[]matching.Filter{folderMatcher(t, "internal/db/**")},
			[]string{"internal/db/conn.go"},
			kernel.ShouldNot,
		), at(extraction.NewEdge("internal/api/handler.go", "internal/db/conn.go", false), 5, 2, `import "example.com/app/internal/db"`)),
	} {
		options := &archtest.MessageOptions{Palette: archtest.DefaultPalette()}

		colored := archtest.NewViolationFactory(options).Message(violation)
		plain := archtest.NewViolationFactory(nil).Message(violation)

		if colored == plain {
			t.Errorf("the colored message is %q, want it painted", colored)
		}
		if stripped := plainText(colored); stripped != plain {
			t.Errorf("the colored message strips to\n\t%s\nwant\n\t%s", stripped, plain)
		}
	}
}

func TestEveryPartOfAMessageIsPaintedInTheColorOfItsRole(t *testing.T) {
	// The roles the palette names, each painted in the color it was given: the file to open in cyan, the
	// rule it broke in yellow, what it actually does in red — and, on an import's line, the position and the
	// import as written in gray, because the file and what it reached are what a reader scans for.
	options := &archtest.MessageOptions{Palette: archtest.DefaultPalette()}
	factory := archtest.NewViolationFactory(options)

	sentence := factory.Message(
		filesassertion.NewNamingViolation("internal/db/conn_test.go", filenameMatcher(t, "*_test.go"), kernel.ShouldNot))
	reference := factory.Message(written(filesassertion.NewDependencyViolation(
		"internal/api/handler.go",
		[]matching.Filter{folderMatcher(t, "internal/db/**")},
		[]string{"internal/db/conn.go"},
		kernel.ShouldNot,
	), at(extraction.NewEdge("internal/api/handler.go", "internal/db/conn.go", false), 5, 2, `import "example.com/app/internal/db"`)))

	if want := "\x1b[36minternal/db/conn_test.go\x1b[0m: \x1b[33mshould not, filename matches \"*_test.go\"\x1b[0m; " +
		"\x1b[31mit does\x1b[0m"; sentence != want {
		t.Errorf("the colored sentence is\n\t%q\nwant\n\t%q", sentence, want)
	}
	if want := "\x1b[36minternal/api/handler.go\x1b[0m\x1b[90m:5:2\x1b[0m → \x1b[31minternal/db/conn.go\x1b[0m   " +
		"\x1b[90mimport \"example.com/app/internal/db\"\x1b[0m"; reference != want {
		t.Errorf("the colored import is\n\t%q\nwant\n\t%q", reference, want)
	}
}

func TestTheExplanationOfAnEmptyTestIsPaintedApartFromThePatterns(t *testing.T) {
	// The line naming the patterns is the one to act on, so it is painted as the requirement; the lines
	// that explain the library rather than the code under it are the quietest thing in the report, one
	// line at a time, because a reader who already knows them should be able to skip them.
	violation := kernel.NewEmptyTestViolation("files", folderMatcher(t, "internal/renamed/**"))
	options := &archtest.MessageOptions{Palette: archtest.DefaultPalette()}

	colored := archtest.NewViolationFactory(options).Message(violation)

	lines := strings.Split(colored, "\n")
	if len(lines) != 4 {
		t.Fatalf("the empty-test message is %q, want four lines", colored)
	}
	if !strings.HasPrefix(lines[0], "\x1b[33mEmpty test: ") || !strings.HasSuffix(lines[0], "\x1b[0m") {
		t.Errorf("the first line is %q, want it painted in the requirement color", lines[0])
	}
	for _, line := range lines[1:] {
		if !strings.HasPrefix(line, "\x1b[90m") || !strings.HasSuffix(line, "\x1b[0m") {
			t.Errorf("the line %q is not painted in the hint color", line)
		}
	}
	want := `Empty test: no file matches "internal/renamed/**" (the files this rule checks), so it checks nothing.` +
		whyEmptyFilesFail
	if plainText(colored) != want {
		t.Errorf("the empty-test message strips to %q, want the plain one", plainText(colored))
	}
}

// describedViolation is a violation of a family this layer has not been taught, of the kind every violation
// in the library is: one that renders itself for a log line.
type describedViolation struct{}

func (describedViolation) Kind() kernel.ViolationKind {
	return "custom-kind"
}

func (describedViolation) String() string {
	return "the whole story, told by the violation itself"
}

// silentViolation is the same, without even that: the least a Violation can be, which is what the interface
// actually requires, and some data of its own.
type silentViolation struct {
	File string
	Line int
}

func (silentViolation) Kind() kernel.ViolationKind {
	return "custom-kind"
}

// pointingViolation is a violation of a family this layer has not been taught that holds more than strings
// and numbers: a pointer to one, a pointer to nothing, and data a phrasing would have to be written for.
type pointingViolation struct {
	File     string
	Extra    *int
	Missing  *string
	Lines    []int
	Site     silentViolation
	Weight   float64
	Decisive bool
}

func (pointingViolation) Kind() kernel.ViolationKind {
	return "custom-kind"
}

// namelessViolation is a violation whose kind was never declared — a zero ViolationKind, which is what a
// forgotten constant looks like.
type namelessViolation struct{}

func (namelessViolation) Kind() kernel.ViolationKind {
	return ""
}

// filenameMatcher and folderMatcher are the selectors a rule's scope is built from, compiled the one way
// the library compiles a pattern: through a RegexFactory, in the glob syntax a user types.
func filenameMatcher(t *testing.T, pattern string) matching.Filter {
	t.Helper()

	selector, err := matching.NewRegexFactory(nil).FilenameMatcher(pattern)
	if err != nil {
		t.Fatalf("compiling the filename pattern %q failed: %v", pattern, err)
	}
	return selector
}

func folderMatcher(t *testing.T, pattern string) matching.Filter {
	t.Helper()

	selector, err := matching.NewRegexFactory(nil).FolderMatcher(pattern)
	if err != nil {
		t.Fatalf("compiling the folder pattern %q failed: %v", pattern, err)
	}
	return selector
}

func classnameMatcher(t *testing.T, pattern string) matching.Filter {
	t.Helper()

	selector, err := matching.NewRegexFactory(nil).ClassnameMatcher(pattern)
	if err != nil {
		t.Fatalf("compiling the classname pattern %q failed: %v", pattern, err)
	}
	return selector
}

// excepting is a selector with these patterns taken back out of it, the way `except` qualifies the selector
// in front of it.
func excepting(t *testing.T, selector matching.Filter, patterns ...string) matching.Filter {
	t.Helper()

	excepted, err := matching.Excepting([]matching.Filter{selector}, matching.NewRegexFactory(nil), patterns, nil)
	if err != nil {
		t.Fatalf("excepting %q failed: %v", patterns, err)
	}
	return excepted[0]
}

// emptyTest is the violation the empty-test guard reports for a selection described by these options.
func emptyTest(t *testing.T, options kernel.EmptyTestOptions) kernel.EmptyTestViolation {
	t.Helper()

	violations := kernel.GatherEmptyTestViolations(0, &options)
	violation, ok := violations[0].(kernel.EmptyTestViolation)
	if len(violations) != 1 || !ok {
		t.Fatalf("the empty-test guard reported %v, want one empty test", violations)
	}
	return violation
}

// at is an edge as extraction finds one: written at this line and column of its source, as this import.
func at(edge extraction.Edge, line, column int, specifier string) extraction.Edge {
	edge.Line, edge.Column, edge.Specifier = line, column, specifier
	return edge
}

// written is a file dependency violation carrying the imports it was broken by, as the gather function
// builds one.
func written(violation filesassertion.DependencyViolation, edges ...extraction.Edge) filesassertion.DependencyViolation {
	violation.Edges = extraction.NewGraph(edges...)
	return violation
}

// writtenExternal is written for the external modules a file depends on.
func writtenExternal(
	violation filesassertion.ExternalDependencyViolation, edges ...extraction.Edge,
) filesassertion.ExternalDependencyViolation {
	violation.Edges = extraction.NewGraph(edges...)
	return violation
}

func pathMatcher(t *testing.T, pattern string) matching.Filter {
	t.Helper()

	selector, err := matching.NewRegexFactory(nil).PathMatcher(pattern)
	if err != nil {
		t.Fatalf("compiling the path pattern %q failed: %v", pattern, err)
	}
	return selector
}

// cycle is the circular chain of dependencies between these files, in the order they are given, closing
// from the last one back onto the first. It goes through the enumeration because Circuit has no exported
// constructor, on purpose: a cycle is something a projection found.
func cycle(t *testing.T, files ...string) cycles.Circuit {
	t.Helper()

	edges := make([]projection.ProjectedEdge, 0, len(files))
	for index, file := range files {
		next := files[(index+1)%len(files)]
		edges = append(edges, projection.NewProjectedEdge(file, next, extraction.NewEdge(file, next, false, extraction.ImportKindPlain)))
	}
	circuits, complete := cycles.ProjectCircuits(edges, nil)
	if !complete || len(circuits) != 1 {
		t.Fatalf("the fixture %v has %d cycles (complete: %t), want exactly one", files, len(circuits), complete)
	}
	return circuits[0]
}

// writtenCycle is the cycle these extracted edges close, each step projected from the one edge that is its
// import, the way a projection of files projects them.
func writtenCycle(t *testing.T, steps ...extraction.Edge) cycles.Circuit {
	t.Helper()

	edges := make([]projection.ProjectedEdge, 0, len(steps))
	for _, step := range steps {
		edges = append(edges, projection.NewProjectedEdge(step.Source, step.Target, step))
	}
	circuits, complete := cycles.ProjectCircuits(edges, nil)
	if !complete || len(circuits) != 1 {
		t.Fatalf("the fixture %v has %d cycles (complete: %t), want exactly one", steps, len(circuits), complete)
	}
	return circuits[0]
}

// ansiEscape matches one ANSI escape sequence, which is everything Color.Paint ever emits.
var ansiEscape = regexp.MustCompile("\x1b\\[[0-9;]*m")

// plainText is a colored message with the color taken back out, which is how a test says "the same report,
// read from a CI log".
func plainText(message string) string {
	return ansiEscape.ReplaceAllString(message, "")
}
