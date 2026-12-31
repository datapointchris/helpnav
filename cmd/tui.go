package cmd

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
	"github.com/datapointchris/clisurface"
	"github.com/datapointchris/goclikit"
	"github.com/datapointchris/gotermboard/printedframe"
	"github.com/spf13/cobra"

	"github.com/datapointchris/helpnav/nav"
	"github.com/datapointchris/helpnav/tui"
)

var (
	depthFlag      depthBound
	onceFlag       bool
	jsonFlag       bool
	jsonSchemaFlag bool
)

// commandTreeSchema is the shape --json prints, which --json-schema prints in
// turn, so an installed binary answers for its own output.
//
//go:embed tui-command-tree.schema.json
var commandTreeSchema []byte

// errSchemaAlone refuses a tool or another flag beside --json-schema, because
// the schema is the same whatever tool --json would read.
var errSchemaAlone = errors.New("--json-schema prints the shape --json follows, so it takes no tool, --once, --json or --depth")

// depthBound is --depth, a number of words the parser refuses below zero.
// pflag's own int accepts a negative, and the reader treats every value under
// one as its built-in bound, so a typed -1 would read as deep as an omitted
// flag and say nothing. Zero stays that bound, because a read stopped at the
// tool's own name leaves no command to browse.
type depthBound struct{ words int }

func (d *depthBound) Set(raw string) error {
	words, err := strconv.Atoi(raw)
	if err != nil {
		return errors.New("a depth is counted in whole words")
	}
	if words < 0 {
		return errors.New("a depth cannot be negative; the smallest is 0")
	}
	d.words = words
	return nil
}

// String starts at "0", which pflag reads as a zero value and prints no
// default for, so the help line alone says what an omitted flag does.
func (d *depthBound) String() string { return strconv.Itoa(d.words) }

func (d *depthBound) Type() string { return "int" }

// errNoTerminal refuses a browser nobody could drive, rather than waiting on a
// keyboard nobody holds.
var errNoTerminal = errors.New("helpnav tui needs a terminal; --once prints one frame and --json the command tree")

// errDepthWithOnce refuses a depth that the one frame has no use for, because
// the frame shows only the tool's first level.
var errDepthWithOnce = errors.New("--once draws only the first level of commands, so it takes no --depth; --json reads to a --depth")

// The frame --once draws where COLUMNS and LINES are unset and stdout is no
// terminal.
const (
	onceFallbackWidth  = 120
	onceFallbackHeight = 40
)

var tuiCmd = &cobra.Command{
	Use:     "tui <tool>",
	GroupID: groupBrowse,
	Short:   "Browse a tool's help tree and print the command you stop on",
	Long: `Browse one tool's help as a tree, and print the command you stop on.

Three columns show where you came from, the commands here, and the help of the
one under the cursor. enter prints that command on stdout and exits, and q exits
printing nothing. The screen draws on stderr, so ` + "`$(helpnav tui docker)`" + `
holds only the command. ? lists every key.

--once prints the screen the browser opens on, at COLUMNS by LINES, else at the
terminal's size, else at 120 by 40. It reads only the commands that screen shows,
so it takes no --depth. --json prints the command tree the browser opens on,
each command with its help, so a program reads what a person reads. That help is
what the tool printed when asked for no color, wrapped wide rather than at the
screen's width. A tool that prints color anyway leaves its escape sequences in
it. A command's children_complete is false where the read stopped above its
children. helpnav tui --json-schema prints the JSON Schema of what --json
prints. With no terminal and none of those flags, helpnav tui refuses.`,
	Example: `  helpnav tui docker            a large tree, read whole before you walk it
  helpnav tui aws               too large up front, so read a level at a time
  helpnav tui uv                a Rust tool, read the same as any other
  CMD=$(helpnav tui docker)     the screen on stderr, the command on stdout
  COLUMNS=160 LINES=50 helpnav tui uv --once > frame.txt
  helpnav tui uv --json | jq '.root.children[].argv | join(" ")'
  helpnav tui --json-schema     the shape --json follows`,
	Args:          oneTool,
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if jsonSchemaFlag {
			if len(args) > 0 || onceFlag || jsonFlag || cmd.Flags().Changed("depth") {
				return goclikit.UsageError(errSchemaAlone)
			}
			_, err := cmd.OutOrStdout().Write(commandTreeSchema)
			return err
		}
		if onceFlag && cmd.Flags().Changed("depth") {
			return goclikit.UsageError(errDepthWithOnce)
		}
		return runTUI(cmd.OutOrStdout(), cmd.ErrOrStderr(), args[0])
	},
}

func init() {
	tuiCmd.Flags().Var(&depthFlag, "depth",
		fmt.Sprintf("words past the tool's name to read (0 keeps the built-in bound of %d)", clisurface.DefaultMaxDepth))
	tuiCmd.Flags().BoolVar(&onceFlag, "once", false, "print the screen the browser opens on at COLUMNS by LINES, then exit")
	tuiCmd.Flags().BoolVar(&jsonFlag, "json", false, "print the command tree the browser opens on as JSON to stdout")
	tuiCmd.Flags().BoolVar(&jsonSchemaFlag, "json-schema", false, "print the JSON Schema of what --json prints, then exit")
	rootCmd.AddCommand(tuiCmd)
}

// oneTool accepts the one tool helpnav tui reads. A bare call is left to
// cobra's count check, which goclikit answers with this command's help. Words
// after the tool usually name a subcommand, which is reached by opening the
// tool and walking to it, so the refusal names the words and that walk.
// --json-schema reads no tool, so the command refuses a tool beside it.
func oneTool(cmd *cobra.Command, args []string) error {
	if jsonSchemaFlag {
		return nil
	}
	if len(args) < 2 {
		return cobra.ExactArgs(1)(cmd, args)
	}
	return goclikit.UsageError(fmt.Errorf("%s takes one tool, and was given %q; open %s and walk to %s",
		cmd.CommandPath(), strings.Join(args, " "), args[0], strings.Join(args[1:], " ")))
}

// runTUI opens the reader on one tool and prints whatever command it was
// left on. Walking away prints nothing, so a caller substituting the output
// gets an empty string rather than a command nobody chose.
func runTUI(out, warnings io.Writer, binary string) error {
	if onceFlag && jsonFlag {
		return goclikit.UsageError(errors.New("--once prints a frame and --json the command tree, so give one of them"))
	}
	// --once and --json read the tool too, and reading means starting it.
	reason, listed, notRead := doNotRun(binary)
	if notRead != nil {
		// A warning rather than a refusal, because one bad config file would
		// otherwise stop every tool from being browsed.
		if _, err := fmt.Fprintln(warnings, notRead); err != nil {
			return err
		}
	}
	if listed {
		return refuseToRun(binary, reason)
	}
	// LookPath runs before the browser opens, so a mistyped name is answered on
	// the line it was typed on rather than after a screen that flashes and
	// closes. A name that resolves to nothing is the caller's mistake and exits
	// 2. A tool that is there and prints no help is still clisurface's to report.
	if _, err := exec.LookPath(binary); err != nil {
		return goclikit.UsageError(noProgramAt(binary))
	}
	switch {
	case jsonFlag:
		return printTree(out, binary)
	case onceFlag:
		return printFrame(out, binary)
	}
	// The browser draws on stderr so stdout carries only the answer. That is what
	// lets `$(helpnav tui docker)` work: the browser paints on the terminal while
	// the chosen command goes down the pipe.
	keys, screen := os.Stdin, os.Stderr
	if !term.IsTerminal(keys.Fd()) || !term.IsTerminal(screen.Fd()) {
		return goclikit.UsageError(errNoTerminal)
	}
	argv, err := tui.Run(binary, depthFlag.words, keys, screen)
	if err != nil {
		return err
	}
	if len(argv) == 0 {
		return nil
	}
	_, err = fmt.Fprintln(out, strings.Join(argv, " "))
	return err
}

// noProgramAt says what stands where LookPath found no program, and names the
// command that checks it. LookPath searches PATH only for a bare name. A name
// with a slash is a path the caller typed, so the error describes the file at
// that path rather than PATH. A bare name that resolves to nothing may be a
// typo, a tool not installed, or one installed off PATH, and helpnav cannot
// tell which, so that message names a check rather than a cause.
func noProgramAt(binary string) error {
	if !strings.Contains(binary, "/") {
		return fmt.Errorf("helpnav: %q is not a command on PATH, so there is no help to read. "+
			"Run \"command -v %s\" to see what your shell runs by that name, or pass the program's full path to helpnav tui",
			binary, binary)
	}
	info, err := os.Stat(binary)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("helpnav: %q does not exist. Run \"ls -l %s\" to see what is there", binary, filepath.Dir(binary))
	case err != nil:
		return fmt.Errorf("helpnav: %w. Run \"ls -l %s\" to check it", err, binary)
	case info.IsDir():
		return fmt.Errorf("helpnav: %q is a directory, not a program. Run \"ls -l %s\" to find the program inside it", binary, binary)
	default:
		return fmt.Errorf("helpnav: %q is not executable. Run \"chmod +x %s\" if it is a program", binary, binary)
	}
}

// printFrame draws the screen the browser opens on. A frame bound for a file
// or a pipe carries no escapes, because what reads it there is a program or a
// diff rather than a terminal.
func printFrame(out io.Writer, binary string) error {
	width, height := printedframe.Size(onceFallbackWidth, onceFallbackHeight)
	frame, err := tui.Once(binary, width, height)
	if err != nil {
		return err
	}
	if file, ok := out.(*os.File); !ok || !term.IsTerminal(file.Fd()) {
		frame = ansi.Strip(frame)
	}
	_, err = fmt.Fprintln(out, frame)
	return err
}

// printTree prints the command tree the browser opens on, as --json.
func printTree(out io.Writer, binary string) error {
	tool, err := tui.Tree(binary, depthFlag.words)
	if err != nil {
		return err
	}
	return printJSON(out, newCommandTree(tool, time.Now().UTC()))
}

// commandTree is `helpnav tui --json`: the tree the browser opens on.
// cmd/tui-command-tree.schema.json is its shape.
type commandTree struct {
	SchemaVersion int          `json:"schema_version"`
	Binary        string       `json:"binary"`
	Framework     string       `json:"framework"`
	ReadAt        time.Time    `json:"read_at"`
	Root          commandShown `json:"root"`
}

const commandTreeVersion = 1

// commandShown is one command with the help it printed. Every field is always
// present, so a reader tells an empty value from a missing one by its value.
type commandShown struct {
	Name     string         `json:"name"`
	Path     []string       `json:"path"`
	Argv     []string       `json:"argv"`
	Short    string         `json:"short"`
	Usage    string         `json:"usage"`
	Flags    []string       `json:"flags"`
	Help     string         `json:"help"`
	Unread   bool           `json:"unread"`
	Children []commandShown `json:"children"`
	// ChildrenComplete is false where the read stopped above whatever this
	// command holds, so an empty Children there says nothing about a leaf.
	ChildrenComplete bool `json:"children_complete"`
}

func newCommandTree(tool *clisurface.Tool, readAt time.Time) commandTree {
	root := tool.Root
	if root == nil {
		root = &clisurface.Node{}
	}
	return commandTree{
		SchemaVersion: commandTreeVersion,
		Binary:        tool.Binary,
		Framework:     string(tool.Framework),
		ReadAt:        readAt,
		Root:          newCommandShown(tool.Binary, root),
	}
}

func newCommandShown(binary string, node *clisurface.Node) commandShown {
	argv := nav.Argv(binary, node)
	shown := commandShown{
		// The last word of argv, so the root's is the binary however it was read.
		Name:     argv[len(argv)-1],
		Path:     append([]string{}, node.Path...),
		Argv:     argv,
		Short:    node.Short,
		Usage:    node.Usage,
		Flags:    append([]string{}, node.Flags...),
		Help:     node.Body,
		Unread:   node.Unread,
		Children: make([]commandShown, 0, len(node.Children)),
		// A command named but not read, or one the walk stopped at under
		// --depth or a recipe's own depth, has children nobody looked for.
		ChildrenComplete: !node.Unread && !node.Bounded,
	}
	for _, child := range node.Children {
		shown.Children = append(shown.Children, newCommandShown(binary, child))
	}
	return shown
}
