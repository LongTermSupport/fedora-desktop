package kitleaf_test

import (
	"testing"

	"fix/internal/desktop" // want `internal/kitleaf \(kit\) imports internal/desktop \(stays\), against the repository order`
	"fix/internal/kitleaf"
)

func TestName(t *testing.T) {
	if kitleaf.Name() != desktop.Name() {
		t.Fatal("differ")
	}
}
