package archtest

import "os"

// reportPalette is the palette an assert helper paints its report in: the one the options chose, if color
// is wanted where the report is going, and none at all otherwise. Color stays something a caller opts into —
// the zero Palette paints nothing anywhere — and what this adds is the other half: a palette that was asked
// for is dropped where an escape sequence would be noise.
//
// Whether color is wanted is decided the way every ArchUnit port decides it, so that one switch works
// across a polyglot repository:
//
//	NO_COLOR set and not empty            plain, whatever else is set
//	FORCE_COLOR set, and not 0 or false   painted
//	FORCE_COLOR=0 or FORCE_COLOR=false    plain
//	neither                               painted exactly when standard output is a terminal
//
// Color belongs on a terminal and nowhere else. A failure is read from a CI log, an IDE's test pane or a
// coding agent's transcript at least as often as from a terminal, and an escape sequence there is noise in
// front of the file a reader needs; `go test ./...` hands a test its output through a pipe, so the ordinary
// run of a whole module is plain. It is decided here, in the helpers, and not in the factories: a factory
// paints with exactly the palette it is given, so a report assembled by a caller of its own is the same on
// every machine.
func reportPalette(chosen Palette) Palette {
	if chosen == (Palette{}) {
		return chosen
	}
	return paletteFor(chosen, os.LookupEnv, stdoutIsTerminal)
}

// stdoutIsTerminal is asked once, while the package is initialized and before any test runs. Asking on
// every report would read os.Stdout while a parallel test may be replacing it to capture its output, and
// the race detector would fail that user's test run.
//
//nolint:gochecknoglobals // read-only after package initialization; asking later would race with tests.
var stdoutIsTerminal = standardOutputIsTerminal()

// paletteFor is reportPalette with the environment and the terminal handed in, which is all of its decision
// and the part a test can pin.
func paletteFor(chosen Palette, lookup func(string) (string, bool), terminal bool) Palette {
	if !colorWanted(lookup, terminal) {
		return Palette{}
	}
	return chosen
}

// colorWanted is the precedence reportPalette documents: NO_COLOR over FORCE_COLOR over the terminal.
func colorWanted(lookup func(string) (string, bool), terminal bool) bool {
	if value, set := lookup("NO_COLOR"); set && value != "" {
		return false
	}
	if value, set := lookup("FORCE_COLOR"); set {
		return value != "0" && value != "false"
	}
	return terminal
}

// standardOutputIsTerminal reports whether this process writes its standard output — where the testing
// package prints a failure — to a terminal rather than to a pipe or a file. A standard output that cannot
// even be asked is not a terminal.
func standardOutputIsTerminal() bool {
	info, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}
