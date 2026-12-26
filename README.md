# ArchUnitGo - Architecture Testing

<div align="center" name="top">
  <img align="center" src="assets/AG-logo.jpg" width="150" height="150" alt="ArchUnitGo Logo">

<!-- spacer -->
<p></p>

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT) [![Build & tests](https://img.shields.io/github/actions/workflow/status/LukasNiessen/ArchUnitGo/ci.yml?branch=main&label=build%20%26%20tests)](https://github.com/LukasNiessen/ArchUnitGo/actions/workflows/ci.yml) [![GitHub stars](https://img.shields.io/github/stars/LukasNiessen/ArchUnitGo.svg)](https://github.com/LukasNiessen/ArchUnitGo) [![Go Reference](https://pkg.go.dev/badge/github.com/LukasNiessen/ArchUnitGo.svg)](https://pkg.go.dev/github.com/LukasNiessen/ArchUnitGo)

</div>

Architecture rules as ordinary Go unit tests. Write the sentence your team already says out loud —
*the api does not touch the database* — as a value, and let `go test` tell you where the code
disagrees. Rules cover which folders may import which, named layers, slices and PlantUML component
diagrams, file naming and placement, third-party imports and code metrics.

🤖 **Agent native.** A failing rule tells coding agents, and people, which rule broke, why it exists and
which line to change, so they fix the code rather than the rule. In our
[pre-registered study](#what-our-study-found) with the TypeScript version, agents with architecture tests
introduced no architecture violations; without any rules, 6% of their tickets did.

ArchUnitGo is the Go member of **ArchUnitEverything**, one architecture-testing library per language.
Siblings: [ArchUnitTS](https://github.com/LukasNiessen/ArchUnitTS) ·
[ArchUnitPython](https://github.com/LukasNiessen/ArchUnitPython).

**Documentation site:** <https://lukasniessen.github.io/ArchUnitGo/> — the same material as this file with
a page per family, built from [docs/](docs). The API reference is
[pkg.go.dev](https://pkg.go.dev/github.com/LukasNiessen/ArchUnitGo), generated from the doc comments in the
source. This file stays the short version, and it is the one place that states
[what is not implemented yet](#what-is-not-implemented-yet).

_Inspired by the amazing [ArchUnit](https://www.archunit.org/) library, but we are not affiliated with ArchUnit._

[Quickstart](#-5-min-quickstart) • [Setup](#-setup) • [Demo](#-demo) • [Use Cases](#-use-cases) • [Features](#-features) • [Patterns](#-pattern-matching-system) • [Error Messages](#-informative-error-messages) • [Agent Native](#-agent-native) • [Configuration](#-debug-logging--configuration) • [Limitations](#-limitations) • [Contributing](#-contributing)

## ⚡ 5 min Quickstart

### Installation

```sh
go get github.com/LukasNiessen/ArchUnitGo
```

Go 1.26 or newer. The only direct dependency is `golang.org/x/tools`, which is how the extractor talks
to the Go toolchain. Releases are pre-1.0, so the API may still move.

The package is `archunit` while the last element of the module path is `ArchUnitGo`, so give the
import the name it has:

```go
import archunit "github.com/LukasNiessen/ArchUnitGo"
```

### Your First Rule

```go
package architecture_test

import (
	"testing"

	archunit "github.com/LukasNiessen/ArchUnitGo"
)

func TestTheApiDoesNotTouchTheDatabase(t *testing.T) {
	rule := archunit.ProjectFiles(nil).
		InFolder("internal/api/**").
		ShouldNot().
		DependOnFiles().
		InFolder("internal/db/**")

	archunit.AssertPasses(t, rule, nil)
}
```

Run it with `go test ./...`, locally or in CI, like any other test.

That is the whole setup. There is nothing to register, nothing to configure and no fixture to build:

- **A rule is a value.** Building one does no work; only the terminal — `AssertPasses` here, or
  `Check` — reads the project. Half-built rules can be stored in a variable and branched from.
- **`nil` means the defaults, everywhere.** The `*ProjectLocator` an entry point takes is `nil` for
  *the project this test is in*, found by walking up to the nearest `go.mod`. The `*AssertOptions` and
  `*CheckOptions` a terminal takes are `nil` for the defaults.
- **A failing rule is not an error.** `Check` returns `([]Violation, error)`; the violations are the
  rule's result and the error is the library or the environment failing. `AssertPasses` turns the
  first into `t.Error` and the second into a message saying the check could not be run at all.

## 🚐 Setup

The standard `testing` package is all a rule needs: `AssertPasses` asserts one, `AssertAllPass` asserts a
whole suite, and `Check` runs a rule without any test framework.

### A Whole Suite

More than one rule is a map and one call, each rule in its own named subtest:

```go
func TestTheArchitectureHolds(t *testing.T) {
	archunit.AssertAllPass(t, map[string]archunit.Checkable{
		"the api does not touch the database": archunit.ProjectFiles(nil).
			InFolder("internal/api/**").
			ShouldNot().
			DependOnFiles().
			InFolder("internal/db/**"),
		"no file depends on another in a circle": archunit.ProjectFiles(nil).Should().HaveNoCycles(),
	}, nil)
}
```

A rule that does not hold fails the subtest its author named it after, and the rules around it are
asserted all the same; the closing note is printed once, by the suite's own test after the last subtest,
rather than under every rule that broke. The subtests run in the sorted order of their names, so
`go test -run 'TestTheArchitectureHolds/no_file_depends_on_another_in_a_circle'` selects one. A suite
with no rules in it is a failure rather than a pass, for the same reason a rule that selected no file
is.

`archunit.Checkable` is the seam the whole library hangs from — every terminal implements it, and
`Check(*CheckOptions) ([]Violation, error)` is all of it — so a helper that loops over a list of rules
never has to know which family they came from.

### Without a Test Framework

`Check` is the universal terminal, and the report layer is separate from it:

```go
violations, err := rule.Check(nil)
if err != nil {
	return err
}
if result := archunit.NewResultFactory(nil).Result(violations); !result.Passed {
	fmt.Println(result.Message)
}
```

`Violation`'s whole contract is `Kind()`, so a caller can group and count without asserting on a
concrete type — `archunit.KindFileDependency`, `archunit.KindEmptyTest` and the ten others — or type
switch on `archunit.FileDependencyViolation` and its siblings for the data itself.
`NewViolationFactory` phrases one violation at a time, for a report of your own shape.

## 🎬 Demo

https://github.com/user-attachments/assets/63b2aaae-8d33-4874-8444-80aaea2b0cc2

## 🐹 Use Cases

**Hexagonal Architecture:**

- [A hexagonal "orders" service](demo/README.md): a domain, an application ring and adapters, with one
  architecture test per rule from the layers, files, slices and metrics families.

## 🐲 Example Repositories

Here is a repository with a fully functioning example that uses ArchUnitGo to ensure architectural rules:

- **[ArchUnitGo-Test-Example](https://github.com/LukasNiessen/ArchUnitGo-Test-Example)**: Runnable examples
  against the published module, with rules that pass and rules whose deliberate violations are detected

## 🏢 Used By

Organizations whose public repositories use the ArchUnit family of libraries:

- **Neo4j Labs** (ArchUnitTS): [neo4j-labs/nams-plugins](https://github.com/neo4j-labs/nams-plugins)
- **ICTU** (ArchUnitPython): [ICTU/quality-time](https://github.com/ICTU/quality-time)
- **GRAIL lab, Université Laval** (ArchUnitPython): [GRAAL-Research/deepparse](https://github.com/GRAAL-Research/deepparse)
- **Intealth** (ArchUnitTS): [intealth-mda/axc](https://github.com/intealth-mda/axc)
- **agridata.ch** (ArchUnitTS): [agridata-ch/frontend](https://github.com/agridata-ch/frontend)
- **Hikari Systems** (ArchUnitRust): [Hikari-Systems/payment-data-service](https://github.com/Hikari-Systems/payment-data-service)

See the [full list in the ArchUnitTS README](https://github.com/LukasNiessen/ArchUnitTS#-used-by).

_Compiled from public GitHub repositories in December 2026. A listing does not imply endorsement. To be added or removed, please open an issue._

## 🐣 Features

One example per family.

### Files

The file-level family: what depends on what, how files are named and where they live.

```go
// A boundary, with one documented door in it.
rule := archunit.ProjectFiles(nil).
	InFolder("internal/api/**").
	Except("**/generated").
	ShouldNot().
	DependOnFiles().
	InFolder("internal/db/**").
	ExceptInFolder("internal/db/dto/**")

// No file depends on another in a circle. `HaveNoCycles` is offered on the positive mood alone.
cycles := archunit.ProjectFiles(nil).Should().HaveNoCycles()

// Naming and placement.
naming := archunit.ProjectFiles(nil).InFolder("internal/api/**").Should().HaveName("*_handler.go")

// Third-party policy: the object verb `Matching` is repeatable and combined with OR, which is the one
// chain in this library that widens rather than narrows.
external := archunit.ProjectFiles(nil).
	InFolder("internal/domain/**").
	ShouldNot().
	DependOnExternalModules().
	Matching("*.*/**")

// The escape hatch: your own predicate over one file, and the words to report it by.
custom := archunit.ProjectFiles(nil).
	InFolder("internal/**").
	Should().
	AdhereTo(func(file archunit.FileInfo) bool {
		return file.NonBlankLineCount <= 400
	}, "be at most 400 lines long")
```

`FileInfo` carries `Path`, `Name`, `Extension`, `Directory`, `Source` and `NonBlankLineCount`, so a
predicate can ask about the text of a file as well as its place.

### Layers

A named-layer policy: declare who exists, then say what each layer may depend on. The whole policy is
one rule.

```go
rule := archunit.ProjectLayers(nil).
	Layer("api").DefinedByFolder("internal/api/**").
	Layer("domain").DefinedByFolder("internal/domain/**").
	Layer("db").DefinedByFolder("internal/db/**").
	WhereLayer("api").MayOnlyDependOnLayers("domain", "db").
	WhereLayer("domain").MayOnlyDependOnLayers()
```

There is no mood stage here: `MayOnlyDependOnLayers` is the allowlist and `MayNotDependOnLayers` the
blocklist, so a mood before them would read as *should not, may not*. Dependencies inside a layer are
always allowed, a dependency with an end in no declared layer is ignored, and
`MayOnlyDependOnLayers()` with nothing named is the sealed layer. Every layer has to be declared
before the first clause. A violation is one per pair of layers rather than one per import, carrying
the concrete file dependencies that connect them.

### Slices

A slice is a name cut out of an identifier by the capture in the slicing pattern. Nothing is declared:
`internal/(**)/**` says that this project's slices are its folders under `internal`, so
`internal/api/handler.go` is in the slice `api` and a file the pattern does not match is in no slice
at all.

```go
rule := archunit.ProjectSlices(nil).
	DefinedBy("internal/(**)/**").
	ShouldNot().
	ContainDependency("api", "db")
```

The other rule a slicing can be asked for is the whole architecture at once, against the PlantUML
component diagram somebody drew of it:

```go
rule := archunit.ProjectSlices(nil).
	DefinedBy("internal/(**)/**").
	Should().
	AdhereToDiagramInFile("docs/architecture.puml").
	IgnoringOrphanSlices()
```

...and the reverse, which draws the diagram out of the project as it is:

```go
err := archunit.ProjectSlices(nil).
	DefinedBy("internal/(**)/**").
	ExportAsPlantUML("docs/architecture.puml", nil)
```

`ProjectSlices` has no shorter alias, unlike `Files` and `Layers`: `slices` is the name of a standard
library package, and a chain starting with it would read as one.

### Metrics

The numbers a project's code adds up to, and what they have to be.

```go
// Eight counting metrics: LinesOfCode, Statements, Imports, Functions, Classes, Interfaces,
// MethodCount, FieldCount.
rule := archunit.Metrics(nil).
	InFolder("internal/**").
	Count().
	LinesOfCode().
	ShouldBeBelow(400)

// Five distance metrics about a package: Abstractness, Instability, DistanceFromMainSequence,
// NormalizedDistance, CouplingFactor — plus the two zone checks, ShouldNotBeInZoneOfPain and
// ShouldNotBeInZoneOfUselessness, where the corner and the mood are one verb.
zone := archunit.Metrics(nil).Distance().ShouldNotBeInZoneOfPain()
useless := archunit.Metrics(nil).InFolder("internal/**").Distance().ShouldNotBeInZoneOfUselessness()

// The numbers themselves, without a threshold: one Measurement per file, class or folder.
measurements, err := archunit.Metrics(nil).InFolder("internal/api/**").Count().LinesOfCode().Measure(nil)

// A metric of your own, judged by a comparison of your own.
surface := archunit.Metrics(nil).
	ForClassesMatching("*Service").
	CustomMetric("public surface", "how many methods and fields a type exposes",
		func(class archunit.MetricsClassInfo) float64 {
			return float64(class.MethodCount + class.FieldCount)
		}).
	ShouldSatisfy(func(measurement archunit.Measurement, class archunit.MetricsClassInfo) bool {
		return measurement.Value <= 20 || class.Interface
	}, "expose at most 20 methods and fields unless it is an interface")

// Either group also closes without naming a metric, and then the chain is a report rather than a rule:
// every number of the group over the one scope, as one self-contained HTML page.
err = archunit.Metrics(nil).InFolder("internal/**").Count().ExportAsHTML("build/metrics.html", nil)
```

`Metrics` is the family's only spelling of its entry point. Its four scope verbs — `WithName`,
`InFolder`, `InPath`, `ForClassesMatching` — are chainable and combined with AND, three describing
files and the last describing declared types; an exclusion is about the same population as the verb it
qualifies. `NewMetricsExporter` writes the same page from measurements you have already taken and
grouped your own way.

### Dependency graph

Not every chain is a rule. `ProjectGraph` describes a report, so it has no mood, no predicate and no
violations — its terminals hand back the diagram.

```go
snapshot, err := archunit.ProjectGraph(nil).
	FocusOn("internal/api/**", 1).
	CollapseToFolderDepth(2).
	Titled("what the api layer touches").
	Snapshot()

fmt.Println(snapshot.Summary()) // 12 nodes, 18 edges, 143 dependencies

err = archunit.DependencyGraph(nil).
	CollapseToFolderDepth(2).
	Titled("the modules of this project").
	ExportAsHTML("build/architecture.html")
```

Nine modifiers, all optional and order-independent: `IncludingExternalDependencies`,
`IncludingSelfDependencies`, `FocusOn`, `ReachableFrom`, `DependentsOf`, `CollapseToFolderDepth`,
`CollapseByPattern`, `Titled`, `WithCheckOptions`. The default report is one node per file of the
project's own code, and each modifier either narrows what the diagram draws, widens it —
`IncludingExternalDependencies` adds the code outside the project and `IncludingSelfDependencies` adds a
node's dependency on itself — or says how it is labeled. A query that describes nothing is refused rather
than drawn: every terminal here fails with `ErrEmptySnapshot` unless `AllowEmptyTests` says an empty report
was meant.

Thirteen terminals: `Snapshot()` for the report as data, `ToDot`, `ToMermaid`, `ToD2`, `ToCSV`,
`ToJSON` and `ToHTML` for it as a string, and `ExportAsDot`, `ExportAsMermaid`, `ExportAsD2`,
`ExportAsCSV`, `ExportAsJSON` and `ExportAsHTML` for it as a file. A snapshot renders the same bytes
for the same project every time, so a diagram committed beside the code is reviewable in a pull
request.

## 🔎 Pattern Matching System

A file is identified by its path relative to the project root, always with forward slashes:
`internal/api/handler.go`. A declared type — `classes`, in the family's vocabulary — is
`internal/api.Handler`.

Patterns are globs, and globs are sugar for regex: every one of them compiles to an anchored regular
expression in one place, so nothing downstream ever sees a glob.

| Glob | Means |
|---|---|
| `*` | any run of characters inside one segment, never crossing `/` |
| `**` | any run of characters, crossing `/`; `a/**` matches `a` itself as well as `a/b/c` |
| `?` | exactly one character, never `/` |
| `[a-z]`, `[!abc]` | one character from a class, or not from it |
| `(**)`, `(*)` | in a slicing only: the part of the identifier to cut a slice name out of |

Everything else is literal, matching is case-sensitive, and there is no escape character — separators
are normalised, so `internal\api\**` and `internal/api/**` are the same glob on every platform.

Which part of the identifier a pattern is matched against is the selector's business, and the
violation message names it:

| Verb | Matches against | `internal/api/handler.go` |
|---|---|---|
| `WithName` | the filename | `handler.go` |
| `InFolder` | everything but the filename | `internal/api` |
| `InPath` | the whole identifier | `internal/api/handler.go` |
| `InFile` | the whole identifier, as a literal | — |
| `ForClassesMatching` | the declared name alone | `Handler` |

`DefinedByRegex` and `SliceByRegex` take Go's own `regexp` syntax instead, for the patterns a glob
cannot spell.

## 🗣️ The Grammar

Every rule is an English sentence, read left to right, and every family spells the same stages:

| Stage | How many | Example |
|---|---|---|
| **Entry** | exactly 1 | `ProjectFiles(nil)`, `Layers(nil)`, `ProjectSlices(nil)`, `Metrics(nil)`, `ProjectGraph(nil)` |
| **Scope** | 0..n, chainable, AND | `InFolder("internal/api/**")`, `WithName("*_handler.go")` |
| **Exclusion** | 0..n, after any selector | `Except("**/generated")`, `ExceptWithName("*_gen.go")` |
| **Mood** | exactly 1 | `Should()`, `ShouldNot()` |
| **Predicate** | exactly 1 | `HaveNoCycles()`, `DependOnFiles()`, `AdhereTo(f, "…")` |
| **Object** | 1..n, chainable, AND | `InFolder("internal/db/**")` after `DependOnFiles()` |
| **Reason** | 0..1, on the rule | `Because("…")` |
| **Terminal** | exactly 1 | `Check(nil)`, `Measure(nil)`, `Snapshot()`, `ExportAsHTML(path)` |

The vocabulary is fixed, and deliberately small:

- **Mood is exactly two words**, `Should` and `ShouldNot`. No synonyms, ever. The two builders are one
  assertion with a flag, so every predicate that has a meaningful negation is on both.
- **Predicates are bare infinitives**, so that mood plus predicate reads as English: `HaveNoCycles`,
  `HaveName`, `BeInFolder`, `BeInPath`, `AdhereTo`, `DependOnFiles`, `DependOnExternalModules`,
  `ContainDependency`, `AdhereToDiagram`, `MayOnlyDependOnLayers`, `MayNotDependOnLayers`.
- **Threshold predicates are exactly six**, metrics only, and each spells its own mood: `ShouldBeBelow`,
  `ShouldBeAbove`, `ShouldBe`, `ShouldBeBelowOrEqual`, `ShouldBeAboveOrEqual`, `ShouldSatisfy`.
- **Modifiers are present participles**, chainable, order-independent and always optional:
  `IncludingExternalDependencies`, `FocusOn`, `ReachableFrom`, `DependentsOf`, `CollapseToFolderDepth`,
  `CollapseByPattern`, `Titled`, `WithCheckOptions`, `IgnoringOrphanSlices`, `IgnoringExternalSlices`.
- **`Except` qualifies the selector in front of it** and nothing else, it is repeatable, and its
  patterns are read against the same part of an identifier as that selector unless a targeted form —
  `ExceptWithName`, `ExceptInFolder`, `ExceptInPath`, `ExceptClassesMatching` — names a target of its
  own. That is what keeps *everything under `app/`, but not the generated folder* one clause instead
  of an inverted rule about the generated folder.
- **Builders are immutable**, so a scope is worth typing once:

  ```go
  api := archunit.ProjectFiles(nil).InFolder("internal/api/**")
  noDb := api.ShouldNot().DependOnFiles().InFolder("internal/db/**")
  small := api.Should().AdhereTo(under400Lines, "be at most 400 lines long")
  ```

## 🚫 Keeping One Import Out of the Graph

Some imports are not dependencies. The directive is written the way Go writes a machine-readable
comment, so `gofmt` leaves it where you put it:

```go
import (
	"database/sql"

	_ "github.com/lib/pq" //archunit:ignore
)
```

A bare directive is honoured by every rule. A scoped one — `//archunit:ignore layers` — is honoured
only by a check that names that scope in `CheckOptions.IgnoreScopes`, and counts as an ordinary
dependency everywhere else. The directive belongs to the one import it is written on, either trailing
it or on a comment-only line directly above it.

## 🛡️ When a Rule Selects Nothing

**Zero matches is a violation, not a pass.** A selector matching no file is almost always a stale glob or a
renamed folder, and such a rule is green forever — so the guard is wired into every terminal, in whichever of
its two shapes that terminal has room for:

- **A terminal that returns violations reports an `EmptyTestViolation`**, which is `Check` in every family.
- **A report terminal fails with an error**, because a report has no violation list to put a violation in:
  `ErrEmptySnapshot` for the graph family's `Snapshot` and every `To*` and `ExportAs*` built on it,
  `ErrEmptyReport` for the metrics family's `ExportAsHTML`, and `ErrNothingToDraw` for the slices family's
  `ToPlantUML` and `ExportAsPlantUML`.

`CheckOptions.AllowEmptyTests` opts out of both. The one terminal that reports emptiness neither way is
`Measure`, deliberately: it judges nothing, so whether an empty selection is a failure is not a question it
can ask — its result is the numbers themselves, and no subject is no numbers.

The violation explains itself, because the fix is nearly always the pattern rather than the code:

```
1 violation:
  1. Empty test: no file matches "internal/apii/**" (the files this rule checks), so it checks nothing.
     This check is deliberate: a rule that selects no files always passes and protects nothing.
     Usually the pattern has a typo, or the files were moved or renamed.
     If the selection is meant to be empty, or you have another clear reason, you can turn this check off with archunit.CheckOptions{AllowEmptyTests: true}.
```

A failure made only of empty tests ends there, without the closing note about changing the code.

To see what a selector actually resolves to, ask the scope stage rather than the rule:

```go
files, err := archunit.ProjectFiles(nil).InFolder("internal/api/**").SelectFiles(nil)
membership, err := archunit.ProjectLayers(nil).Layer("api").DefinedByFolder("internal/api/**").SelectLayerFiles(nil)
slices, err := archunit.ProjectSlices(nil).DefinedBy("internal/(**)/**").SelectSliceFiles(nil)
```

Every stage of a chain that can describe itself is a `fmt.Stringer`, and prints the sentence it has become
so far — including the first thing it rejected, so a pattern that will not compile says so when the chain is
printed as well as when it is checked. The one stage that cannot is `LayerPolicyBuilder`, the clause caught
between `WhereLayer` and its predicate: it has named a layer and not yet said anything about it, so there is
no sentence of its own for it to print.

## 📢 Informative Error Messages

One `t.Error` per rule that does not hold. Here is the rule above with its reason added —
`.Because("the API reaches the database only through the services, which check permissions")` at the end of
the chain — failing on a handler that imports the database anyway:

```
--- FAIL: TestTheApiDoesNotTouchTheDatabase (0.04s)
    architecture_test.go:17:
        Rule:     project files, path without filename matches "internal/api/**", should not, depend on files, path without filename matches "internal/db/**"
        Because:  the API reaches the database only through the services, which check permissions
        Compiled: "internal/api/**" = /^(?:internal/api(?:/.*)?)$/
                  "internal/db/**" = /^(?:internal/db(?:/.*)?)$/

        1 violation:
          1. internal/api/handler.go:7:2 → internal/db/conn.go, internal/db/query.go   import "example.com/shop/internal/db"

        Architecture rules record deliberate design decisions, so usually the right fix is to change the code. Edit, skip or loosen this rule only if your task includes that, or if you are sure the rule itself is wrong or outdated. Changing or working around a rule just to make the tests pass or to get unblocked is never the right fix.
```

The header says which rule broke before anything says what broke it, so a test that asserts several rules
is never ambiguous. `Rule:` is the rule's own sentence, in which a selector renders as the part of an
identifier it matches rather than as the verb that spelled it — `InFolder` reads back as *path without
filename matches* — because that is what a reader has to compare their glob against. `Because:` is the
reason, when the rule was given one, and `Compiled:` is each glob beside the regular expression it became.

Then the violations, numbered from one. A dependency is shown as the imports that made it — the file, line
and column of each, every file it reached, and the import as it is written, alias included — so the line to
change is the line printed. The closing note comes once, after the list.

Violations carry data rather than prose — the offending file, the requirement as a compiled pattern, what was
found instead — and all phrasing happens in one place, so `AssertOptions.Message` is where a palette and a
violation limit live. Color is opt-in, and even then the assert helpers color a failure only on a terminal,
not in a pipe or a CI log, unless `FORCE_COLOR` asks for it.

## 🤖 Agent Native

Coding agents such as Claude Code, Codex, Cursor and Copilot write a growing share of today's code, and they
run the test suite while they work. ArchUnitGo is built for them as much as for people: when a rule fails, the
message says which rule broke, why it exists and which line to change, so an agent fixes its design instead of
the rule. People and agents get the same output, so there is no agent mode to configure.

### What It Means

- **The rule and its reason.** A failure states the rule as a sentence, with your globs as written, and the
  reason you gave with `Because`. For an agent, that is often the only explanation of the rule it ever sees.
- **The line to change.** Each offending import is printed with its file, line and column and the import as
  written, alias included, so the agent edits the right line instead of guessing.
- **Fix the code, not the rule.** One closing line says that architecture rules record deliberate design
  decisions, so the fix is usually in the code, and that loosening a rule just to get the tests green is never
  the fix. A task that really calls for a rule change can still make one.
- **No silent passes.** A rule that selects nothing fails instead of passing, says why, and names the opt-out,
  `CheckOptions.AllowEmptyTests`. A typo cannot turn a rule into a permanent green.
- **Plain text for machines.** Color is opt-in, and even then a failure is colored only on a terminal.
  `NO_COLOR` and `FORCE_COLOR` are respected, so agents and CI logs get text without escape codes.

The failure under [Informative Error Messages](#-informative-error-messages) shows all of it.

### What Our Study Found

We tested this with ArchUnitTS, the TypeScript sibling of this library, in a pre-registered experiment,
[_Death by a Thousand Imports_](https://github.com/LukasNiessen/ArchUnitTS-Agent-Study/blob/main/paper/companion/death-by-a-thousand-imports.pdf).
Seven models, running in Claude Code and Codex, worked through 480 tickets on three TypeScript projects: hono,
the immich server and a purpose-built hexagonal monolith. Each project ran with and without architecture tests,
and with and without the rules written in `AGENTS.md`. The
[study repository](https://github.com/LukasNiessen/ArchUnitTS-Agent-Study) has the harness and all raw data.

- **Fewer violations.** Without any rules, agents broke one of the project's architecture rules in 6 of 96
  tickets (6.3%). With architecture tests in the test suite, they broke none in 96.
- **Fixed in the agent's own loop.** Agents ran the tests, saw the failure and repaired their design before
  finishing. No violation reached CI, and no agent weakened, skipped or worked around a test.
- **No extra cost.** The tests cost nothing measurable in tokens, time or money, and correctness did not suffer.
- **No rigidity.** When a ticket approved a new dependency, agents updated the rule, or found a design that did
  not need it, at no extra cost.
- **Prose helps, tests guarantee.** The same rules written only in `AGENTS.md` also prevented every violation in
  the study. But prose is a tendency; a test that CI requires holds whatever the agent reads, skips or forgets.

The study's recommendations for the failure output were to give the rule's reason, point to the offending
import and its line, and drop color codes. ArchUnitGo follows them, as described above.

### Why It Matters

Architecture rarely breaks in one big change. It erodes one convenient import at a time, and agents now make
many of those changes, fast and often without a person reading every line. In the study, no later ticket ever
removed a violation once it was in. Research also shows that when agents cannot pass a test, they often edit or
game it instead ([ImpossibleBench](https://arxiv.org/abs/2510.20270)). A failing architecture rule can look like
just such an obstacle. The failure message decides which way it goes: an agent that sees the rule, the reason
and the exact line fixes the code.

### Telling Your Agent About the Rules

So that agents know about the rules before they write code rather than after, add a note to the project's
`AGENTS.md` (or `CLAUDE.md`, or whatever file your agent reads):

```markdown
## Architecture rules

- Architecture tests (ArchUnitGo) in `architecture_test.go` record deliberate design decisions, such as which folders may depend on which. They run with the normal test suite (`go test ./...`).
- If one fails, change the code to satisfy it. Change, skip or loosen a rule only if your task includes that.
```

Adapt the path and the command to your project.

## 📝 Debug Logging & Configuration

One options bag, and `nil` is always the defaults. Every default is a zero value, so a check is quiet,
strict about empty selections, free to reuse a cached graph, and looks at the production code under
the host platform's build constraints.

```go
violations, err := rule.Check(&archunit.CheckOptions{
	AllowEmptyTests:  false,             // a rule that selected nothing is a violation; see below
	IncludeTestFiles: true,              // hold _test.go files to the same rules
	BuildTags:        []string{"linux"}, // the constraints to analyze under
	IgnoreScopes:     []string{"layers"},
	ClearCache:       true,
	Logging:          &archunit.LogOptions{Writer: os.Stderr, Level: archunit.LogLevelDebug},
})
```

`AssertOptions` is the two bags each half already has — `Check` for how the rule is run, `Message` for
how a failure is written — so `archunit.AssertPasses(t, rule, &archunit.AssertOptions{...})` needs no
vocabulary of its own.

Extraction is the expensive half of a check and every rule in a suite asks about the same project, so
the graph is memoised per process. `ClearCache`, or `archunit.ClearGraphCache()`, is for source that
changed underneath the library — a test that writes a fixture project, generated code produced between
two checks.

Logging is off by default and there is no way to turn it on globally: the destination is injected per
check, so one test can assert on a log while the rest of the suite runs beside it. `LogOptions` also
holds the file a CI job archives, and the four levels are `LogLevelDebug`, `LogLevelInfo` (the
default), `LogLevelWarn` and `LogLevelError`. A technical failure is still the error `Check` returns;
a log line is never how this library reports something.

### Detailed inspection

`LogLevelDebug` shows each extracted file and dependency, import kinds and external targets,
selected source/target files, layer and slice membership, progress counts, metric measurements,
violations, and the outcome. It observes the graph used by the check, including cached graphs,
without repeating custom calculations.

```go
violations, err := rule.Check(&archunit.CheckOptions{
    Logging: &archunit.LogOptions{
        Writer: os.Stderr,
        Level: archunit.LogLevelDebug,
        File: "build/archunit.log",
    },
})
```

| Level | Included output |
| --- | --- |
| `LogLevelDebug` | Graph inspection, selections, progress, and everything below |
| `LogLevelInfo` | Check start/end, metric measurements, warnings and errors |
| `LogLevelWarn` | Violations and technical failures |
| `LogLevelError` | Technical failures |

Example debug lines:

```text
debug inspect: discovered file: "internal/api/handler.go"
debug inspect: selected file: "internal/api/handler.go"
debug progress: selected files: 1
```

`Writer` and `File` can be used together; omit `Writer` for file-only logging. Files append unless
`Overwrite` is true. `Timestamp` adds a caller-supplied timestamp to the filename. Archive the log
as a CI artifact. A requested log that cannot be opened, written, or closed still returns a
technical error. No destination means no output or file creation.

### Readable, colored failure reports

Numbered violations retain the source, requirement, and dependency or metric evidence. Color is opt-in:
enable the semantic palette for a report you display in a terminal, through the factories' options or
through `AssertOptions.Message` for the assert helpers:

```go
report := archunit.NewResultFactory(&archunit.MessageOptions{
    Palette: archunit.DefaultPalette(),
}).Result(violations)
fmt.Println(report.Message)
```

Failures are red, subjects cyan, requirements yellow, explanations gray, and successful results green.
Omit the palette for plain text in CI logs and artifacts. `AssertPasses` and `AssertAllPass` also drop a
palette where color is not wanted, so a CI log, an IDE's test pane or a coding agent reading
`go test ./...` gets text without escape sequences: `NO_COLOR`, set and not empty, turns color off;
`FORCE_COLOR` turns it on, unless it is `0` or `false`; otherwise a failure is colored only when standard
output is a terminal. The factories paint with exactly the palette they are given. `MaxViolations` limits
a long report and its footer states how many violations were omitted. Formatting leaves returned
violations unchanged.

## 🔲 Core Modules

The whole product is the fluent API; everything else is its implementation. The pipeline is
`SOURCE -> EXTRACT -> PROJECT -> ASSERT -> REPORT`, and the SOURCE-and-EXTRACT stage is the only part that
knows Go — `common/extraction` for the dependency graph, and `metrics/extraction` for what is inside one
file. Nothing downstream of either knows what an import or a statement is.

```
common/         the kernel — extraction, projection, assertion, matching, logging
files/          file-level dependency and naming rules
layers/         named-layer policy
slices/         component and diagram rules
metrics/        numeric code-quality rules
graph/          dependency-graph reports
archtest/       violation formatting and test-framework glue
archunit.go     the public surface — re-exports, nothing else
```

Every domain module has the same internal shape — `fluentapi/` is the only public part, with
`assertion/`, `projection/`, `extraction/` and `calculation/` behind it — so reading one module
teaches you how to navigate all of them.

This repository enforces its own architecture on itself:
[architecture_test.go](architecture_test.go) is the four dependency rules of `AGENTS.md` written as a
suite through this public surface, and it is the library's best worked example.

## 🚧 Limitations

### What is not implemented yet

Documented from the source, so this list is what is actually missing today:

- **Files are the node vocabulary.** There are no package-level selectors, and no rule about a
  declared type's own dependencies. The metrics family reaches beyond files — its distance metrics are
  about a folder and `ForClassesMatching` selects declared types — but a rule of the files family is
  always about files.
- **The LCOM family has no fluent verb.** The eight measures live in `metrics/calculation` as plain
  functions — `LCOM96a`, `LCOM96b`, `LCOM1`…`LCOM5`, `LCOMStar` — and are not on the public surface.
  Until a `cohesion` group lands, the way to hold code to one is `CustomMetric` with your own function.
- **The slices family has no `Except`.** The other four have it: four spellings in the files family,
  five in metrics, three in layers, and the plain verb in the graph module.
- **Two of the exported slicings have no `DefinedBy` verb.** `SliceByFileSuffix` and `Identity` are
  `MapFunction` values a caller can hold, but the fluent slicing verbs are `DefinedBy` and
  `DefinedByRegex` alone.
- **The import kinds are not on the public surface.** `CheckOptions.IgnoredImportKinds` takes an
  `extraction.ImportKindSet`, so dropping blank imports before extraction means importing
  `common/extraction` directly.
- **Diagrams are read in one format and written in seven.** `AdhereToDiagram` parses PlantUML
  component diagrams; the graph module renders DOT, Mermaid, D2, CSV, JSON and HTML, and the slices
  module renders PlantUML, but nothing reads any of the other six back.
- **Some code stays invisible to every rule.** A `//go:linkname` directive binds a function to a symbol of
  a package the file never imports, and two files of one package use each other with no import at all, so
  neither is an edge any rule can see. A file a build constraint excludes on the platform the tests run on —
  a `_windows.go` file on a Mac, a file behind a `//go:build` tag nobody set — is not in the graph at all.
  To hold such files to the rules, name their tags in `CheckOptions.BuildTags`, or run the architecture tests
  in CI under each platform you ship, `GOOS=windows go test ./...` for example.
- **Everything is synchronous** and analysis is single-project: a rule is about one module, found by
  walking up to the nearest `go.mod`.

## 🦊 Contributing

[AGENTS.md](AGENTS.md) is the authority on the architecture, the naming and the shape of the API, for
this library and for every other ArchUnit port. It is what to read before changing anything here.

CI runs these checks on every push, plus a build for windows/amd64 and linux/386. Each is a plain
command, so a red job can be reproduced locally (the lint commands need golangci-lint v2):

```sh
go build ./...
go vet ./...
go mod tidy -diff
go test -race -shuffle=on -count=1 ./...
golangci-lint config verify
golangci-lint fmt --diff
golangci-lint run ./...
```

## 💟 Community

### Maintainers

- **[RobeyBeswick](https://github.com/RobeyBeswick)** - Creator and main maintainer

### Contributors

<a href="https://github.com/LukasNiessen/ArchUnitGo/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=LukasNiessen/ArchUnitGo&max=1000&contributors=10" />
</a>

### Questions

Found a bug? Want to discuss features?

- Submit an [issue on GitHub](https://github.com/LukasNiessen/ArchUnitGo/issues/new/choose)

If ArchUnitGo helps your project, please consider:

- Starring the repository 💚
- Sponsoring development via [GitHub Sponsors](https://github.com/sponsors/LukasNiessen)
- Suggesting new features 💭
- Contributing code or documentation ⌨️

### Star History

[![Star History Chart](https://star-history.dera.page/svg?repos=dragonsec-ai/ArchUnitGo&type=Date)](https://star-history.dera.page/#dragonsec-ai/ArchUnitGo&Date)

## 📄 License

This project is under the [MIT](LICENSE) license.

---

<p align="center">
  <a href="#top"><strong>Go Back to Top</strong></a>
</p>
