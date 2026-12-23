// Package checkoutguards holds the tests that read this repository's own checkout (its docs,
// plays, tasks and units) to keep it in step with code that belongs to another repository: the
// teamchat and ccy packages. It has no code of its own: each test uses only the exported API of
// the package it guards, and the files it reads are this repository's.
package checkoutguards
