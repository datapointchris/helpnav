package cmd

import (
	"bufio"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/datapointchris/goclikit"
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
tools. --json prints both as one document, and --json-schema prints that
document's JSON Schema. When the file is there and cannot be read whole, the
rest of the list is printed and the exit status is 1.`,
	Example: `  helpnav do-not-run         see which tools are refused, why, and the file to edit
  helpnav do-not-run --json | jq -r '.tools[].name'
  helpnav do-not-run --json-schema    the shape --json follows`,
	Args:          cobra.NoArgs,
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, _ []string) error {
		out := cmd.OutOrStdout()
		if doNotRunJSONSchemaFlag {
			if doNotRunJSONFlag {
				return goclikit.UsageError(errors.New("--json-schema prints the shape --json follows, so give one of them"))
			}
			_, err := out.Write(doNotRunSchema)
			return err
		}
		// A list that may be short is still printed, then fails the command.
		tools, notRead := doNotRunList()
		if doNotRunJSONFlag {
			if err := printJSON(out, doNotRunDocument{
				SchemaVersion: doNotRunDocumentVersion,
				File:          doNotRunPath(),
				Tools:         tools,
			}); err != nil {
				return err
			}
			return notRead
		}
		for _, tool := range tools {
			if _, err := fmt.Fprintf(out, "%-18s %s\n", tool.Name, tool.Reason); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "\nadd to this list in %s\n", doNotRunPath()); err != nil {
			return err
		}
		return notRead
	},
}

var (
	doNotRunJSONFlag       bool
	doNotRunJSONSchemaFlag bool
)

// doNotRunSchema is the shape --json prints, which --json-schema prints in
// turn, so an installed binary answers for its own output.
//
//go:embed do-not-run.schema.json
var doNotRunSchema []byte

func init() {
	doNotRunCmd.Flags().BoolVar(&doNotRunJSONFlag, "json", false, "print the list and the file to edit as JSON to stdout")
	doNotRunCmd.Flags().BoolVar(&doNotRunJSONSchemaFlag, "json-schema", false, "print the JSON Schema of what --json prints, then exit")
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
//
// The error is doNotRunReasons' own, so with one, a tool that is not listed may
// still be named in the part of the file that was not read.
func doNotRun(binary string) (reason string, listed bool, err error) {
	reasons, err := doNotRunReasons()
	if reason, listed = reasons[binary]; listed {
		return reason, true, err
	}
	reason, listed = reasons[filepath.Base(binary)]
	return reason, listed, err
}

// doNotRunReasons is every listed tool and why it is listed: the built-in list,
// then the person's file, whose reason wins where both name a tool.
//
// A missing file is not an error, because most people never write one. Any other
// failure to read it is returned beside the built-in list and the lines that
// were read. The caller says so and decides whether to go on.
func doNotRunReasons() (map[string]string, error) {
	reasons := maps.Clone(builtinDoNotRun)
	listed, err := readDoNotRunFile()
	maps.Copy(reasons, listed)
	return reasons, err
}

func readDoNotRunFile() (map[string]string, error) {
	listed := map[string]string{}
	path := doNotRunPath()
	if path == "" {
		return listed, nil
	}
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return listed, nil
	}
	if err != nil {
		return listed, notReadWhole(path, err)
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		name, reason := parseDoNotRunLine(scanner.Text())
		if name != "" {
			listed[name] = reason
		}
	}
	if err := scanner.Err(); err != nil {
		return listed, notReadWhole(path, err)
	}
	return listed, nil
}

// notReadWhole says what a failed read of the file at path costs. The path in
// an error from os is dropped, because the sentence already names it.
func notReadWhole(path string, err error) error {
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		err = pathErr.Err
	}
	return fmt.Errorf("helpnav: could not read all of %s, so a tool listed there may not be refused: %w", path, err)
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

// refuseToRun is the error a listed tool produces. It names `helpnav
// do-not-run`, which lists every refused tool and the file that changes the
// list, so the person who disagrees knows where to say so.
func refuseToRun(binary, reason string) error {
	if reason == "" {
		reason = "listed as a tool that must not be run"
	}
	return fmt.Errorf("helpnav: refusing to read %q: %s\nreading it means running it; `helpnav do-not-run` lists the refused tools and the file that changes them",
		binary, reason)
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

// doNotRunList is every listed tool with its reason, sorted by name. The error
// is doNotRunReasons' own, and says that the list may be short.
func doNotRunList() ([]doNotRunEntry, error) {
	reasons, err := doNotRunReasons()
	entries := make([]doNotRunEntry, 0, len(reasons))
	for _, name := range slices.Sorted(maps.Keys(reasons)) {
		entries = append(entries, doNotRunEntry{Name: name, Reason: reasons[name]})
	}
	return entries, err
}
