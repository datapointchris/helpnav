package cmd

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/datapointchris/goclikit"
	"github.com/datapointchris/goselfupdate/autoupdate"
)

// runLine drives the command line through execute, the path main takes, with
// the update check suppressed. goclikit resolves the command from os.Args, so
// the line goes there rather than through SetArgs. Cobra keeps a flag's value
// from one run to the next, so each is put back before and after the run.
func runLine(t *testing.T, args ...string) error {
	t.Helper()
	original := os.Args
	os.Args = append([]string{"helpnav"}, args...)
	t.Cleanup(func() {
		os.Args = original
		resetFlags()
	})
	resetFlags()
	return execute(context.Background(), autoupdate.Config{Suppress: true})
}

func resetFlags() {
	depthFlag, onceFlag, jsonFlag, jsonSchemaFlag = depthBound{}, false, false, false
	tuiCmd.Flags().Lookup("depth").Changed = false
	doNotRunJSONFlag, doNotRunJSONSchemaFlag = false, false
}

// Each line names a word helpnav cannot act on, and is answered with that word
// and exit 2 rather than with a screen or a flag.
func TestAMistypedWordIsRefusedByName(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, c := range []struct {
		args []string
		word string
	}{
		{[]string{"tui", "no-such-tool"}, "no-such-tool"},
		{[]string{"tui", "--depth", "-1", "no-such-tool"}, "-1"},
		{[]string{"shell", "bogus"}, "bogus"},
		{[]string{"help", "nosuch"}, "nosuch"},
		{[]string{"help", "shell", "bogus"}, "bogus"},
		{[]string{"completion", "nosh"}, "nosh"},
	} {
		err := runLine(t, c.args...)
		if !errors.Is(err, goclikit.ErrUsage) {
			t.Errorf("%v: error is not a usage error: %v", c.args, err)
			continue
		}
		if !strings.Contains(err.Error(), c.word) {
			t.Errorf("%v answered %q, want it to name %q", c.args, err, c.word)
		}
	}
}
