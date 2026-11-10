package cmds

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"

	arg "github.com/alexflint/go-arg"
	"github.com/lithammer/dedent"
	"github.com/pancsta/sway-yasm/internal/daemon"
	"github.com/pancsta/sway-yasm/internal/rpcclient"
	"github.com/pancsta/sway-yasm/internal/types"
)

var clipboardSanitize = regexp.MustCompile(`\s+`)

// ///// ///// /////

// ///// ARGS

// ///// ///// /////

// Args defines the sway-yasm CLI.
type Args struct {
	Daemon     *DaemonCmd     `arg:"subcommand:daemon" help:"Start tracking focus in sway"`
	MRUList    *struct{}      `arg:"subcommand:mru-list" help:"Print a list of MRU window IDs"`
	Fzf        *FzfCmd        `arg:"subcommand:fzf" help:"Pure FZF versions of the switcher and pickers"`
	UsrCmd     *UsrCmd        `arg:"subcommand:usr-cmd" help:"Run a user command with a specific name and optional args"`
	Switcher   *struct{}      `arg:"subcommand:switcher" help:"Show the window switcher window using foot"`
	PickWin    *struct{}      `arg:"subcommand:pick-win" help:"Show the window picker using foot"`
	PickSpace  *struct{}      `arg:"subcommand:pick-space" help:"Show the workspace picker using foot"`
	Path       *struct{}      `arg:"subcommand:path" help:"Show the +x files from PATH using foot"`
	WinToSpace *WinToSpaceCmd `arg:"subcommand:win-to-space" help:"Move the current window to a specific workspace"`
	Config     *ConfigCmd     `arg:"subcommand:config" help:"Change the config of a running daemon process"`
	Clipboard  *struct{}      `arg:"subcommand:clipboard" help:"Set the clipboard contents from the history"`
	Help       *struct{}      `arg:"subcommand:help" help:"Show this help"`
}

// Version prints the build version for --version.
func (Args) Version() string {
	build, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}

	return build.Main.Version
}

// FzfCmd defines the pure fzf subcommands.
type FzfCmd struct {
	Switcher  *struct{} `arg:"subcommand:switcher" help:"Run fzf with a list of windows"`
	PickWin   *struct{} `arg:"subcommand:pick-win" help:"Run fzf with a list of windows to pick"`
	PickSpace *struct{} `arg:"subcommand:pick-space" help:"Run fzf with a list of workspaces to pick"`
	Path      *struct{} `arg:"subcommand:path" help:"Run fzf with a list of executable files from PATH"`
	Clipboard *struct{} `arg:"subcommand:clipboard" help:"Run fzf with your clipboard history and copy the selection"`
}

// DaemonCmd defines the daemon flags.
type DaemonCmd struct {
	MouseFollowsFocus  bool `arg:"--mouse-follows-focus" help:"Calls 'input ... map_to_output OUTPUT' on each focus"`
	Autoconfig         bool `arg:"--autoconfig" default:"true" help:"Automatically configure the layout and start clipman"`
	DefaultKeybindings bool `arg:"--default-keybindings" help:"Add default keybindings"`
}

// UsrCmd defines the usr-cmd positional args.
type UsrCmd struct {
	Name string   `arg:"positional,required" help:"User command name"`
	Args []string `arg:"positional" help:"Optional arguments, prefixed with --"`
}

// WinToSpaceCmd defines the win-to-space positional arg.
type WinToSpaceCmd struct {
	SpaceNum int `arg:"positional,required" help:"Workspace number"`
}

// ConfigCmd defines the config flags.
type ConfigCmd struct {
	MouseFollowsFocus bool `arg:"--mouse-follows-focus" help:"Calls 'input ... map_to_output OUTPUT' on each focus"`
}

// Parse parses the CLI args and runs the selected command.
func Parse(logger *log.Logger) {
	var args Args
	p := arg.MustParse(&args)

	switch {
	case args.Daemon != nil:
		CmdDaemon(logger, args.Daemon)
	case args.MRUList != nil:
		CmdMRUList()
	case args.Fzf != nil:
		cmdFzf(p, args.Fzf)
	case args.UsrCmd != nil:
		CmdUsrCmd(args.UsrCmd.Name, args.UsrCmd.Args)
	case args.Switcher != nil:
		CmdSwitcher()
	case args.PickWin != nil:
		CmdPickWin()
	case args.PickSpace != nil:
		CmdPickSpace()
	case args.Path != nil:
		CmdPath()
	case args.WinToSpace != nil:
		CmdWinToSpace(args.WinToSpace.SpaceNum)
	case args.Config != nil:
		CmdConfig(args.Config.MouseFollowsFocus)
	case args.Clipboard != nil:
		CmdClipboard()
	case args.Help != nil:
		_ = p.WriteHelpForSubcommand(os.Stdout)
	default:
		CmdRoot()
	}
}

func cmdFzf(p *arg.Parser, args *FzfCmd) {
	switch {
	case args.Switcher != nil:
		CmdFzfSwitcher()
	case args.PickWin != nil:
		CmdFzfPickWin()
	case args.PickSpace != nil:
		CmdFzfPickSpace()
	case args.Path != nil:
		CmdFzfPath()
	case args.Clipboard != nil:
		CmdFzfClipboard()
	default:
		_ = p.WriteHelpForSubcommand(os.Stdout, "fzf")
	}
}

// ///// ///// /////

// ///// DAEMON

// ///// ///// /////

func CmdDaemon(logger *log.Logger, args *DaemonCmd) {
	d := &daemon.Daemon{
		MouseFollowsFocus:  args.MouseFollowsFocus,
		Autoconfig:         args.Autoconfig,
		DefaultKeybindings: args.DefaultKeybindings,
		Logger:             logger,
	}
	if args.MouseFollowsFocus {
		d.Logger.Println("Mouse follows focus enabled")
	}

	d.Start()
}

func CmdMRUList() {
	ctx := context.Background()
	c := newRpcClient()
	defer c.Close()

	res, err := c.WinList(ctx)
	if err != nil {
		log.Fatal("rpc error: ", err)
	}
	fmt.Print(res)
}

// ///// ///// /////

// ///// TERM WRAPPER COMMANDS

// ///// ///// /////

// TODO open on all visible outputs, as screen session clients
// use https://github.com/rajveermalviya/go-wayland

func CmdSwitcher() {
	if !shouldOpenRpc() {
		log.Fatal("fzf error: already open")
	}
	_, err := run(shellSwitcher)
	if err != nil {
		log.Fatalf("foot error: %s", err)
	}
}

func CmdPickWin() {
	if !shouldOpenRpc() {
		log.Fatal("fzf error: already open")
	}
	_, err := run(shellPickWin)
	if err != nil {
		log.Fatal("foot error: " + err.Error())
	}
}

func CmdPickSpace() {
	if !shouldOpenRpc() {
		log.Fatal("fzf error: already open")
	}
	_, err := run(shellPickSpace)
	if err != nil {
		log.Fatalf("foot error: %s", err)
	}
}

func CmdPath() {
	if !shouldOpenRpc() {
		log.Fatal("fzf error: already open")
	}
	_, err := run(shellPath)
	if err != nil {
		log.Fatalf("foot error: %s", err)
	}
}

func CmdClipboard() {
	if !shouldOpenRpc() {
		log.Fatal("fzf error: already open")
	}

	_, err := run(shellClipboard)
	if err != nil {
		log.Fatalf("foot error: %s", err)
	}
}

// ///// ///// /////

// ///// OTHER CMDS

// ///// ///// /////

func CmdRoot() {
	fmt.Println(dedent.Dedent(strings.Trim(`
	sway-yasm: SWAY Yet Another Sway Manager

	Daemon for managing Sway WM windows, workspaces, outputs, clipboard and PATH
	using FZF, both as a floating window and in the terminal.

	Usage:

	$ sway-yasm daemon --autoconfig --default-keybindings
	$ sway-yasm switcher
	$ sway-yasm --help`, " \n")))
}

func CmdUsrCmd(name string, args []string) {
	usrArgs := strings.Join(args, " ")

	ctx := context.Background()
	c := newRpcClient()
	defer c.Close()

	result, err := c.UsrCmd(ctx, name, usrArgs)
	if err != nil {
		fmt.Printf("error: %s", err)
	}

	// TODO allow for fzf
	fmt.Print(result)
}

func CmdWinToSpace(spaceNum int) {
	ctx := context.Background()
	c := newRpcClient()
	defer c.Close()

	err := c.WinToSpace(ctx, spaceNum)
	if err != nil {
		log.Fatalf("rpc error: %s", err)
	}
}

func CmdConfig(mouseFollow bool) {
	ctx := context.Background()
	c := newRpcClient()
	defer c.Close()

	err := c.SetConfig(ctx, mouseFollow)
	if err != nil {
		log.Fatalf("rpc error: %s", err)
	}

	fmt.Println("Config updated:")
	fmt.Printf("- mouse follows focus: %t\n", mouseFollow)
	// TODO print out the current config (as yaml)
}

// ///// ///// /////

// ///// HELPERS

// ///// ///// /////

func matchSuffixID(result string) (int, error) {
	re := regexp.MustCompile(`\((\d+)\)\s*$`)
	match := re.FindStringSubmatch(result)
	if len(match) == 0 {
		return 0, fmt.Errorf("no (ID) match")
	}

	return strconv.Atoi(match[1])
}

func matchPrefixID(result string) (int, error) {
	re := regexp.MustCompile(`^\s*\((\d+)\)`)
	match := re.FindStringSubmatch(result)
	if len(match) == 0 {
		return 0, fmt.Errorf("no (ID) match")
	}

	return strconv.Atoi(match[1])
}

func newRpcClient() *rpcclient.Client {
	c, err := rpcclient.New(context.Background(), types.RpcAddr())
	if err != nil {
		log.Fatal(err)
	}

	return c
}

func shouldOpenRpc() bool {
	pid := os.Getpid()

	ctx := context.Background()
	c, err := rpcclient.New(ctx, types.RpcAddr())
	if err != nil {
		log.Printf("rpc error: %s", err)
		return false
	}
	defer c.Close()

	shouldOpen, err := c.ShouldOpen(ctx, pid)
	if err != nil {
		log.Printf("rpc error: %s", err)
		return false
	}

	return shouldOpen
}

func run(cmd string) (string, error) {
	shell := os.Getenv("SHELL")
	if len(shell) == 0 {
		shell = "sh"
	}
	cmd = strings.Trim(cmd, " \n")
	out, err := exec.Command(shell, "-c", cmd).Output()

	return string(out), err
}
