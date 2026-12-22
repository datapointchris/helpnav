package cmd

import (
	"bufio"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

var doNotRunCmd = &cobra.Command{
	Use:     "do-not-run",
	GroupID: groupTool,
	Short:   "List tools helpnav never starts, and the file to edit",
	Long: `List the tools helpnav refuses to read.

Reading a tool means starting it, and a few programs answer --help by opening a
window instead of printing. Those are named here so nobody has to find out by
waiting twenty seconds for one.

The list is written by hand. Add to it in the file named after the list: one
tool per line, a reason after the name, and ` + "`#`" + ` for a comment.

The list goes to stdout and the file's name to stderr, so a pipe carries only
tools. --json prints both as one document, whose shape is in
cmd/do-not-run.schema.json in helpnav's repository.`,
	Example: `  helpnav do-not-run         see which tools are refused, why, and the file to edit
  helpnav do-not-run --json | jq -r '.tools[].name'`,
	Args:          cobra.NoArgs,
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, _ []string) error {
		out := cmd.OutOrStdout()
		tools := doNotRunList()
		if doNotRunJSONFlag {
			return printJSON(out, doNotRunDocument{
				SchemaVersion: doNotRunDocumentVersion,
				File:          doNotRunPath(),
				Tools:         tools,
			})
		}
		for _, tool := range tools {
			if _, err := fmt.Fprintf(out, "%-18s %s\n", tool.Name, tool.Reason); err != nil {
				return err
			}
		}
		_, err := fmt.Fprintf(cmd.ErrOrStderr(), "\nadd to this list in %s\n", doNotRunPath())
		return err
	},
}

var doNotRunJSONFlag bool

func init() {
	doNotRunCmd.Flags().BoolVar(&doNotRunJSONFlag, "json", false, "print the list and the file to edit as JSON to stdout")
	rootCmd.AddCommand(doNotRunCmd)
}

// Reading a tool means starting it, and a few programs answer `--help` by
// launching instead of printing. Measured across 176 installed CLIs: bitwarden
// took 1291ms and claude-desktop 20036ms, both showing no commands for it,
// against a median of 6ms and a slowest legitimate flat read of 380ms. Nothing
// sits in that gap.
//
// The list is written by hand rather than learned. A threshold would have to
// run the tool once to find out, which is the cost it exists to avoid, and a
// person already knows a desktop app is not a CLI before it wastes twenty
// seconds.
//
// A desktop entry is not the test. Twelve of the 176 ship one, and ten of
// those print help in under 100ms: htop, btop, mpv, kitty, ghostty, aerc,
// sioyek, rofi, vivaldi and zen-browser.
var builtinDoNotRun = map[string]string{
	"bitwarden":      "the desktop app; it ignores --help and opens a window",
	"claude-desktop": "an Electron app; it ignores --help and opens a window",
}

// doNotRunPath is where a person adds to the list without waiting for a
// release. One name per line, `#` starts a comment, and a reason after the name
// is shown when the tool is refused.
//
// Plain text rather than YAML or TOML: the file is a list of names, and the
// comment syntax already carries the explanation a structured format would be
// chosen for. Neither would earn the parser it costs.
func doNotRunPath() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "helpnav", "do-not-run.txt")
}

// doNotRun reports why a tool must not be read, and whether it is listed at all.
//
// A path starts the same program that its last word names, so a tool typed as
// /usr/bin/bitwarden is refused as bitwarden is. The whole path is looked up
// first, because the file may list one.
func doNotRun(binary string) (string, bool) {
	reasons := doNotRunReasons()
	if reason, listed := reasons[binary]; listed {
		return reason, true
	}
	reason, listed := reasons[filepath.Base(binary)]
	return reason, listed
}

// doNotRunReasons is every listed tool and why it is listed: the built-in list,
// then the person's file, whose reason wins where both name a tool.
//
// A missing or unreadable file is not an error. The built-in list still stands,
// and refusing to browse anything because a config file is absent would be a
// worse failure than the one this prevents.
func doNotRunReasons() map[string]string {
	reasons := maps.Clone(builtinDoNotRun)
	maps.Copy(reasons, readDoNotRunFile())
	return reasons
}

func readDoNotRunFile() map[string]string {
	listed := map[string]string{}
	path := doNotRunPath()
	if path == "" {
		return listed
	}
	file, err := os.Open(path)
	if err != nil {
		return listed
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		name, reason := parseDoNotRunLine(scanner.Text())
		if name != "" {
			listed[name] = reason
		}
	}
	return listed
}

// parseDoNotRunLine splits one line into the tool and the reason beside it.
// Returns an empty name for a blank line or a comment.
func parseDoNotRunLine(line string) (name, reason string) {
	if cut := strings.IndexByte(line, '#'); cut >= 0 {
		line = line[:cut]
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return "", ""
	}
	name, reason, _ = strings.Cut(line, " ")
	return name, strings.TrimSpace(reason)
}

// refuseToRun is the error a listed tool produces, naming the file so the
// person who disagrees knows where to say so.
func refuseToRun(binary string) error {
	reason, _ := doNotRun(binary)
	if reason == "" {
		reason = "listed as a tool that must not be run"
	}
	return fmt.Errorf("helpnav: refusing to read %q: %s\nreading it means running it; edit %s to change that",
		binary, reason, doNotRunPath())
}

// doNotRunDocument is `helpnav do-not-run --json`: the list and the file that
// adds to it. cmd/do-not-run.schema.json is its shape.
type doNotRunDocument struct {
	SchemaVersion int             `json:"schema_version"`
	File          string          `json:"file"`
	Tools         []doNotRunEntry `json:"tools"`
}

const doNotRunDocumentVersion = 1

type doNotRunEntry struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// doNotRunList is every listed tool with its reason, sorted by name.
func doNotRunList() []doNotRunEntry {
	reasons := doNotRunReasons()
	entries := make([]doNotRunEntry, 0, len(reasons))
	for _, name := range slices.Sorted(maps.Keys(reasons)) {
		entries = append(entries, doNotRunEntry{Name: name, Reason: reasons[name]})
	}
	return entries
}
