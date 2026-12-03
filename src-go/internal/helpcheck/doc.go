// Package helpcheck holds the detector of the class "asking for help is not help" (Plan 00269):
// a command or verb given --help that exits non-zero, prints its usage only to stderr, or takes
// --help as an operand and acts. Its test builds every command under cmd/ and runs each, and
// each verb the command dispatches, with --help in a sandbox, wanting exit 0, the usage on
// stdout and nothing changed. The package has no code: the class is behaviour, not a shape a
// go/analysis rule can see, so the test is the rule. term.AsksHelp is the one predicate the
// commands answer it by.
package helpcheck
