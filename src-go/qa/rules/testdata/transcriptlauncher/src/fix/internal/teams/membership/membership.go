// Package membership is the launch line's owner: Launch is the command that starts a seat list.
package membership

// KindCcy is ccy's launcher name.
const KindCcy = "ccy"

// Launch is the command that starts list with launcher.
func Launch(launcher, list string) string { return launcher + " --teams " + list }
