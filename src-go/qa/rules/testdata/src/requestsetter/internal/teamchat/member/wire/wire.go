// Package wire stands for teamchat's link socket protocol.
package wire

// Request is one link socket request; its context ends at the request's deadline.
type Request struct{ Op string }
