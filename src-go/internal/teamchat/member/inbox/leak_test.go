package inbox_test

import (
	"os"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/testkit/leakcheck"
)

func TestMain(m *testing.M) { os.Exit(leakcheck.Tests(m).Run()) }
