package ccytool_test

import (
	"testing"

	"fix/internal/ccytool"
	"fix/internal/desktop" // want `internal/ccytool \(ccy\) imports internal/desktop \(stays\), against the repository order`
)

func TestName(t *testing.T) {
	if ccytool.Name() != desktop.Name() {
		t.Fatal("differ")
	}
}
