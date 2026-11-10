package cmds

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"

	fzf "github.com/junegunn/fzf/src"
	"github.com/pancsta/sway-yasm/internal/daemon"
)

// TODO gen fzf.yml for user overrides

const (
	promptSwitcher  = "Switcher: "
	promptPickWin   = "Move which window to this workspace?: "
	promptClipboard = "Copy which one to the clipboard?: "
	promptPickSpace = "Move which workspace to this output?: "
	promptPath      = "Run: "

	// fzfBind makes space accept and tab/btab scroll the list.
	fzfBind = "space:accept,tab:offset-down,btab:offset-up"
	// junegunn/seoul256.vim (light)
	fzfLight = "--color=bg+:#D9D9D9,bg:#E1E1E1,border:#C8C8C8," +
		"spinner:#719899,hl:#719872,fg:#616161,header:#719872,info:#727100," +
		"pointer:#E12672,marker:#E17899,fg+:#616161,preview-bg:#D9D9D9," +
		"prompt:#0099BD,hl+:#719899"

	shellSwitcher = `
    foot --title "sway-yasm" sway-yasm fzf switcher
`
	shellPickWin = `
    foot --title "sway-yasm" sway-yasm fzf pick-win
`
	shellPickSpace = `
    foot --title "sway-yasm" sway-yasm fzf pick-space
`
	shellPath = `
    foot --title "sway-yasm" sway-yasm fzf path
`
	shellClipboard = `
    foot --title "sway-yasm" sway-yasm fzf clipboard
`
)

// errFzfCanceled is returned when the user cancels an fzf selection.
var errFzfCanceled = errors.New("fzf canceled")

// runFZF runs the embedded fzf finder with the given prompt and returns the
// selection.
func runFZF(prompt string, noSort bool, input string) (string, error) {
	args := []string{
		"--prompt", prompt,
		"--layout=reverse",
		"--info=hidden",
		"--bind=" + fzfBind,
	}
	if noSort {
		args = append(args, "--no-sort")
	}
	if daemon.IsLightMode() {
		args = append(args, fzfLight)
	}

	opts, err := fzf.ParseOptions(true, args)
	if err != nil {
		return "", err
	}
	// always render in the current terminal, never in a tmux/zellij popup
	opts.Tmux = nil

	// feed items without touching stdin
	var lines []string
	if input != "" {
		lines = strings.Split(strings.TrimSuffix(input, "\n"), "\n")
	}
	in := make(chan string, len(lines))
	for _, line := range lines {
		in <- line
	}
	close(in)

	// collect the selection without touching stdout
	var mx sync.Mutex
	var sel []string
	opts.Input = in
	opts.Printer = func(line string) {
		mx.Lock()
		sel = append(sel, line)
		mx.Unlock()
	}

	code, err := fzf.Run(opts)
	switch code {
	case fzf.ExitOk:
		mx.Lock()
		defer mx.Unlock()
		return strings.Join(sel, "\n"), nil
	case fzf.ExitNoMatch, fzf.ExitInterrupt:
		return "", errFzfCanceled
	}
	if err != nil {
		return "", err
	}

	return "", fmt.Errorf("fzf exit code %d", code)
}

// ///// ///// /////

// ///// FZF COMMANDS

// ///// ///// /////

func CmdFzfSwitcher() {
	ctx := context.Background()
	c := newRpcClient()
	defer c.Close()

	// req the daemon
	input, err := c.FzfListSwitcher(ctx)
	if err != nil {
		log.Fatalf("rpc error: %s", err)
	}

	// run fzf
	result, err := runFZF(promptSwitcher, true, input)
	if errors.Is(err, errFzfCanceled) {
		return
	}
	if err != nil {
		log.Fatalf("fzf error: %s", err)
	}

	// match the window's ID at the end of the line
	winID, err := matchSuffixID(result)
	if err != nil {
		log.Fatalf("error: %s", err)
	}

	// focus the window
	err = c.FocusWinID(ctx, winID)
	if err != nil {
		log.Fatalf("error: %s", err)
	}
}

func CmdFzfPickWin() {
	ctx := context.Background()
	c := newRpcClient()
	defer c.Close()

	// req the daemon
	input, err := c.FzfListPickWin(ctx)
	if err != nil {
		log.Fatalf("rpc error: %s", err)
	}
	// run fzf
	result, err := runFZF(promptPickWin, true, input)
	if errors.Is(err, errFzfCanceled) {
		return
	}
	if err != nil {
		log.Fatalf("fzf error: %s", err)
	}

	// match the window's ID at the end of the line
	winID, err := matchSuffixID(result)
	if err != nil {
		log.Fatalf("error: %s", err)
	}

	// move the window to the current workspace
	err = c.MoveWinToSpace(ctx, winID)
	if err != nil {
		log.Fatalf("error: %s", err)
	}
}

func CmdFzfPickSpace() {
	ctx := context.Background()
	c := newRpcClient()
	defer c.Close()

	// req the daemon
	list, err := c.FzfListPickSpace(ctx)
	if err != nil {
		log.Fatalf("rpc error: %s", err)
	}

	// run fzf to pick the workspace
	result, err := runFZF(promptPickSpace, true, list)
	if errors.Is(err, errFzfCanceled) {
		return
	}
	if err != nil {
		log.Fatalf("fzf error: %s", err)
	}

	// move the workspace to the current output
	err = c.MoveSpaceToOutput(ctx, strings.Trim(result, " \n"))
	if err != nil {
		log.Fatalf("error: %s", err)
	}
}

func CmdFzfClipboard() {
	shell := os.Getenv("SHELL")
	if len(shell) == 0 {
		shell = "sh"
	}
	cmdClipman := "clipman show-history"

	// get json
	histJSON, err := exec.Command(shell, "-c", cmdClipman).Output()
	if err != nil {
		log.Fatalf("clipman error: %s", err)
	}

	// parse json
	var hist []string
	err = json.Unmarshal(histJSON, &hist)
	if err != nil {
		log.Fatalf("json error: %s", err)
	}
	slices.Reverse(hist)

	// prep fzf input
	fzfInput := ""
	for i, h := range hist {
		clean := strings.Trim(clipboardSanitize.ReplaceAllString(h, " "), " ")
		if clean == "" {
			continue
		}

		fzfInput += fmt.Sprintf("(%d) %s\n", i, clean)
	}

	// run fzf
	result, err := runFZF(promptClipboard, false, fzfInput)
	if errors.Is(err, errFzfCanceled) {
		return
	}
	if err != nil {
		log.Fatalf("fzf error: %s", err)
	}
	// match the entry's ID at the end of the line
	id, err := matchPrefixID(result)
	if err != nil {
		log.Fatalf("error: %s", err)
	}

	// set the clipboard
	ctx := context.Background()
	c := newRpcClient()
	defer c.Close()

	err = c.Copy(ctx, hist[id])
	if err != nil {
		log.Fatalf("error: %s", err)
	}
}

func CmdFzfPath() {
	ctx := context.Background()
	c := newRpcClient()
	defer c.Close()

	// req the daemon
	list, err := c.GetPathFiles(ctx)
	if err != nil {
		log.Fatalf("rpc error: %s", err)
	}

	// run fzf
	result, err := runFZF(promptPath, false, list)
	if errors.Is(err, errFzfCanceled) {
		return
	}
	if err != nil {
		log.Fatalf("fzf error: %s", err)
	}

	// return the picked exe
	result = strings.TrimSpace(result)
	log.Printf("path: %s", result)
	err = c.Exec(ctx, result)
	if err != nil {
		log.Fatalf("error: cant run %s: %s", result, err)
	}
}
