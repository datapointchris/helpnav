# helpnav

Browse a command-line tool's help as a tree, and leave with the command typed.

`--help` answers one screen at a time. Finding a subcommand three levels down
means running it four times and holding the shape in your head. helpnav reads
every level first and hands you the tree. You walk it and stop on a command.
helpnav prints that command.

Reading help is the job of
[clisurface](https://github.com/datapointchris/clisurface). helpnav is the
browser over what it reads: the cursor, the three columns, and the command
handed back on the way out.

## Install

```bash
go install github.com/datapointchris/helpnav@latest  # build from source with a Go toolchain
helpnav update                                       # later: replace the binary with the latest release
```

Each release also publishes a `.tar.gz` archive for Linux and macOS, on amd64
and arm64. One unpacked onto your `PATH` needs no Go toolchain.
`helpnav update` installs from those archives and checks each one against the
release's published checksums.

At a terminal, helpnav asks GitHub for a newer release at most once a day. When
one exists, it prints a single line on stderr naming it. It installs nothing on
its own. The check is skipped unless stdout and stderr are both terminals, so
`$(helpnav tui docker)` never makes it. Set `HELPNAV_NO_AUTO_UPDATE` to any value
to turn it off.

## Starting from scratch

```bash
go install github.com/datapointchris/helpnav@latest  # or unpack a release archive onto PATH
helpnav version                      # a release number; a build from an untagged or modified checkout says dev
helpnav do-not-run                   # the tools it never starts, then the file that extends the list
eval "$(helpnav shell widgets zsh)"  # put this in .zshrc; it defines helpnav-widget and hn
bindkey '^X^H' helpnav-widget        # any key you have free; helpnav binds none itself
hn helpnav                           # walk its own tree; enter leaves the command at the next prompt
```

`helpnav update` refuses a copy whose version is dev, because it has no release
to compare against. A binary from `go install` or from a release archive
reports its release number and updates normally.

`do-not-run` is worth reading before the first browse. Reading a tool means
starting it, and a listed tool is refused before anything starts. The refusal
names the file to edit.

`hn helpnav` is the proof. The screen opens on helpnav's own commands. Stop on
one, press `enter`, and that command waits at the next prompt, ready to edit.

The widget block exists for zsh alone. In any other shell, `helpnav tui <tool>`
prints the chosen command on stdout for the shell to take from there.

A name that is not on `PATH` exits 2 before the screen opens. A typo is
answered on the line it was typed on, not after a screen that flashes and
closes.

## `helpnav tui <tool>` — the help tree in three columns, ending in a command

```bash
helpnav tui docker         # read docker's help, then walk it
CMD=$(helpnav tui docker)  # the screen draws on stderr; the chosen command goes to stdout
```

The three columns are where you came from, what is here, and the help for the
row under the cursor. The footer carries the command as it assembles.

The help pane's top line names the command the help belongs to. Once a section's
heading scrolls off, the line names that section too, as in `uv › add › Options`.
Each section heading carries `▾`, or `▸` with a line count while folded. A fold
holds for every command printing that heading, so `Global options` closed once
stays closed as you move. A help with no headings shows no marks.

| Key | |
| --- | --- |
| `j` `k` | move through the commands |
| `l` `h` | into a command, back out |
| `g` `G` | first, last |
| `ctrl+d` `ctrl+u`, `f` `b`, `J` `K` | scroll the help pane half a screen, a page, a line |
| `[` `]` | bring the help's previous or next section to the top |
| `space` | fold the help section at the top, or open it again; the footer names that section when it has room |
| `enter` | take this one and quit |
| `q` `esc` | leave with nothing |
| `?` | show these keys, which any key closes |

The arrow keys, Home and End do what their letters do, and PgDn and PgUp do what `ctrl+d` and
`ctrl+u` do.

`enter` always takes the row under the cursor. `l` only ever descends. It
refuses a command with nothing below it. Neither key has to guess which one you
meant.

Leaving with `q` prints nothing. A caller substituting the output gets an empty
string, never a command nobody chose.

Stepping back out with `h` returns the cursor to the row you left, not to the
top of the list.

## `--once` and `--json` — what the browser opens on, printed for a program

```bash
COLUMNS=160 LINES=50 helpnav tui uv --once > frame.txt  # the first screen, as text
helpnav tui uv --json | jq '.root.children[].argv | join(" ")'
```

`--once` draws the screen the browser opens on at `COLUMNS` by `LINES`, then
exits. Where those are unset it takes the terminal's size, and a file or a pipe
gets 120 by 40. A frame written to a file or a pipe carries no color. Only the
tool's first level is read, because the screen shows nothing below it, so
`--depth` beside `--once` exits 2.

`--json` prints the command tree the browser opens on. Each command carries its
name, its path, the argv `enter` would print, and the help it printed.
`children_complete` is false where the read stopped above a command's children,
as it does at `--depth`, so an empty list there is not a leaf.
[`cmd/tui-command-tree.schema.json`](cmd/tui-command-tree.schema.json) holds the
shape. The help in it is what the tool printed when asked for no color, wrapped
wide rather than at the screen's width. A tool that prints color anyway leaves
its escape sequences in it.

With no terminal and neither flag, `helpnav tui` exits 2 and names both, rather
than waiting on a keyboard nobody holds.

## `shell widgets zsh` — the chosen command lands on the line you were typing

```bash
eval "$(helpnav shell widgets zsh)"  # defines helpnav-widget and hn
bindkey '^X^H' helpnav-widget        # replace the line you are typing
hn docker                            # or load the next prompt, and keep this one
```

The widget reads the first word already on the line as the tool. Type
`docker`, press the key, walk the tree, and the line becomes
`docker container ls`, ready to run or edit.

Nothing is bound for you. Only you know what the rest of your keymap uses.

`hn` loads the result onto the *next* prompt instead. Use it when the line you
are on is worth keeping.

Run `helpnav shell widgets zsh` without the `eval` to read the block before you
load it.

## `do-not-run` — reading a tool means starting it, so some tools are never read

```bash
helpnav do-not-run                                 # every listed tool, its reason, and the file you add to
helpnav do-not-run --json | jq -r '.tools[].name'  # the same list for a program
```

The list goes to stdout and the file's name to stderr, so a pipe carries only
tools. `--json` prints both as one document.
[`cmd/do-not-run.schema.json`](cmd/do-not-run.schema.json) holds its shape.

helpnav asks a tool for `--help` at each level. Where the framework has a
completion callback, it asks that too. A few tools print help no reader can
parse, so they are read from a fixed entry point instead, such as `git help -a`
or `tmux list-commands`. A bare subcommand is never run, because a noun that
performs a read when invoked with no verb would perform it.

That bounds what helpnav asks for, not what a tool does when asked. Answering
`--help` means starting the program. Everything it does before printing happens
too: a group callback, an update check, a lazily cloned config repo. Some tools
ignore `--help` and open a window instead.

Those tools are on the list. Add to it in
`$XDG_CONFIG_HOME/helpnav/do-not-run.txt`, which is
`~/.config/helpnav/do-not-run.txt` by default. Write one tool per line, with a
reason after the name. `#` starts a comment. The reason is printed when the tool
is refused.

A missing file is not an error, and the built-in entries still stand. When the
file is there but cannot be read whole, helpnav says so on stderr and keeps the
entries it has. `helpnav tui` then carries on, so a tool named in the unread part
may be started. `helpnav do-not-run` prints the entries it has and exits 1.

The list is written by hand. You know a desktop app is not a CLI before it costs
you twenty seconds finding out. A threshold would have to start the tool once to
learn that, which is the cost the list exists to avoid.

## A read costs the tool's startup, not helpnav's

Most commands in the tree cost one start of the tool. A cobra tool costs about
two for each, because its completion callback is asked as well as its help. Some
tools list their whole tree on one screen. Those are started again only for a
command whose row leaves its verbs to its own screen. helpnav reads sibling
commands concurrently, as many at once as the machine has CPUs. A compiled tool
starts in milliseconds, so its whole tree arrives quickly. A Python tool takes
about a fifth of a second to start, so a large one takes seconds to arrive. The
screen says `reading <tool>…` until the tree arrives. `q` works throughout.

A surface too large to read up front is read one level at a time. aws is read
this way: a service's operations are read the first time you step into it.

The walk stops at clisurface's built-in bound, `clisurface.DefaultMaxDepth`
words past the tool's own name. A command at the bound reads
`children_complete: false` in `--json`. `--depth` raises the bound for a surface
that goes further.

## clisurface does the reading, so helpnav works on tools that know nothing about it

helpnav needs no cooperation from the tool, in any language. clisurface carries
a reader for each shape a help screen takes: cobra's completion callback, the
box panels Typer and Click draw, clap's `Commands:` rows, argparse's
brace-wrapped choices, and hand-rolled headings. A tool no reader reaches is
read from a recipe that names its entry point. git and tmux are read that way.

This repo holds the interaction: the cursor over the tree, the columns that
draw it, and the command handed back on exit. A help screen read wrong is
clisurface's to fix.
