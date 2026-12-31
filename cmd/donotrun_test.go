package cmd

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestALineSplitsIntoToolAndReason(t *testing.T) {
	cases := []struct{ line, name, reason string }{
		{"obsidian   an Electron note app", "obsidian", "an Electron note app"},
		{"  bitwarden  opens a window  ", "bitwarden", "opens a window"},
		{"figma", "figma", ""},
		{"slack # not a CLI", "slack", ""},
		{"# a whole-line comment", "", ""},
		{"   ", "", ""},
		{"", "", ""},
	}
	for _, c := range cases {
		name, reason := parseDoNotRunLine(c.line)
		if name != c.name || reason != c.reason {
			t.Errorf("%q -> (%q, %q), want (%q, %q)", c.line, name, reason, c.name, c.reason)
		}
	}
}

func TestTheListLivesUnderXDGConfigWithAnExtension(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/xdg")

	if got, want := doNotRunPath(), "/xdg/helpnav/do-not-run.txt"; got != want {
		t.Errorf("path = %q, want %q", got, want)
	}
}

// The built-in list stands on a machine with no config file, because a desktop
// app is not a CLI whether or not anyone has written that down yet.
func TestTheBuiltinListStandsWithoutAConfigFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	if _, listed, err := doNotRun("claude-desktop"); !listed || err != nil {
		t.Errorf("claude-desktop -> (%v, %v), want it listed and no error", listed, err)
	}
	if _, listed, _ := doNotRun("/opt/claude/claude-desktop"); !listed {
		t.Error("claude-desktop typed as a path was not listed")
	}
	if _, listed, _ := doNotRun("docker"); listed {
		t.Error("docker was listed; an ordinary CLI must stay readable")
	}
}

func TestTheFileAddsToTheBuiltinList(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "helpnav"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "# mine\nobsidian   an Electron note app\n\nfigma\n"
	if err := os.WriteFile(filepath.Join(dir, "helpnav", "do-not-run.txt"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	if reason, listed, _ := doNotRun("obsidian"); !listed || reason != "an Electron note app" {
		t.Errorf("obsidian -> (%q, %v), want the file's reason", reason, listed)
	}
	if _, listed, _ := doNotRun("figma"); !listed {
		t.Error("a name with no reason was not listed")
	}
	if _, listed, _ := doNotRun("claude-desktop"); !listed {
		t.Error("the file replaced the built-in list instead of adding to it")
	}
}

// helpnav do-not-run --json puts one document on stdout and nothing else, in
// the shape that helpnav do-not-run --json-schema prints.
func TestDoNotRunJSONHoldsToItsSchema(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	t.Cleanup(func() { rootCmd.SetOut(nil) })

	if err := runLine(t, "do-not-run", "--json"); err != nil {
		t.Fatal(err)
	}
	holdsToSchema(t, out.Bytes(), "do-not-run", "--json-schema")
}

// A file cut short by a line too long to scan fails do-not-run, which still
// prints the entries before that line, and leaves another tool browsable.
func TestAFileNotReadWholeFailsTheListAndNotTheBrowser(t *testing.T) {
	demoOnPath(t)
	dir := filepath.Dir(doNotRunPath())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "obsidian   an Electron note app\n" + strings.Repeat("x", bufio.MaxScanTokenSize) + "\nfigma\n"
	if err := os.WriteFile(doNotRunPath(), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(io.Discard)
	t.Cleanup(func() { rootCmd.SetOut(nil); rootCmd.SetErr(nil) })

	if err := runLine(t, "do-not-run", "--json"); !errors.Is(err, bufio.ErrTooLong) {
		t.Errorf("do-not-run answered %v, want the read's own error", err)
	}
	var printed doNotRunDocument
	if err := json.Unmarshal(out.Bytes(), &printed); err != nil {
		t.Fatal(err)
	}
	if len(printed.Tools) != len(builtinDoNotRun)+1 {
		t.Errorf("printed %v, want the built-in list and obsidian", printed.Tools)
	}
	if err := runLine(t, "tui", "demo", "--json"); err != nil {
		t.Errorf("tui answered %v, want demo read", err)
	}
}
