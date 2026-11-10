package daemon

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"syscall"
	"time"

	am "github.com/pancsta/asyncmachine-go/pkg/machine"
	arpc "github.com/pancsta/asyncmachine-go/pkg/rpc"

	"github.com/pancsta/sway-yasm/internal/types"
	ssw "github.com/pancsta/sway-yasm/internal/watcher/states"
	usrCmds "github.com/pancsta/sway-yasm/pkg/usr-cmds"
)

// RPC

var _ = ss.WinList

// WinListState lists the tracked windows in MRU order.
func (d *Daemon) WinListState(e *am.Event) {
	d.Mach.Remove1(ss.WinList, nil)
	args := am.ParseArgs[types.AWinList](e.Args)

	d.Mach.Fork(d.Mach.NewStateCtx(ss.Start), e, func() {
		focus, _ := d.winSnapshot()
		ids := ""
		for _, id := range focus {
			ids += fmt.Sprintf("%s ", id)
		}

		d.reply(e, ss.WinList, args, ids)
	})
}

var _ = ss.FzfListSwitcher

// FzfListSwitcherState returns lines for the window switcher.
func (d *Daemon) FzfListSwitcherState(e *am.Event) {
	d.Mach.Remove1(ss.FzfListSwitcher, nil)
	args := am.ParseArgs[types.AFzfListSwitcher](e.Args)

	d.Mach.Fork(d.Mach.NewStateCtx(ss.Start), e, func() {
		focus, winData := d.winSnapshot()
		ret := ""
		for i, id := range focus {
			// skip the current window
			if i == 0 {
				continue
			}

			ret += formatFzfLine(winData[id], id)
		}

		d.reply(e, ss.FzfListSwitcher, args, ret)
	})
}

var _ = ss.FzfListPickWin

// FzfListPickWinState returns lines for the window picker.
func (d *Daemon) FzfListPickWinState(e *am.Event) {
	d.Mach.Remove1(ss.FzfListPickWin, nil)
	args := am.ParseArgs[types.AFzfListPickWin](e.Args)

	d.Mach.Fork(d.Mach.NewStateCtx(ss.Start), e, func() {
		focus, winData := d.winSnapshot()
		space := ""
		if len(focus) > 0 {
			space = winData[focus[0]].Workspace
		}
		ret := ""
		for _, id := range focus {
			data := winData[id]
			// skip the same workspace
			if data.Workspace == space {
				continue
			}

			ret += formatFzfLine(data, id)
		}

		d.reply(e, ss.FzfListPickWin, args, ret)
	})
}

var _ = ss.FzfListPickSpace

// FzfListPickSpaceState returns lines for the workspace picker.
func (d *Daemon) FzfListPickSpaceState(e *am.Event) {
	d.Mach.Remove1(ss.FzfListPickSpace, nil)
	args := am.ParseArgs[types.AFzfListPickSpace](e.Args)

	d.Mach.Fork(d.Mach.NewStateCtx(ss.Start), e, func() {
		currWin := d.FocusedWindow()
		spaces, err := d.ListSpaces([]string{currWin.Output})
		if err != nil {
			d.replyErr(e, ss.FzfListPickSpace, args, err)
			return
		}

		d.reply(e, ss.FzfListPickSpace, args, strings.Join(spaces, "\n"))
	})
}

var _ = ss.ShouldOpen

// ShouldOpenState checks and locks the singleton switcher.
func (d *Daemon) ShouldOpenState(e *am.Event) {
	d.Mach.Remove1(ss.ShouldOpen, nil)
	args := am.ParseArgs[types.AShouldOpen](e.Args)
	if args == nil {
		d.replyErr(e, ss.ShouldOpen, nil, errors.New("missing args"))
		return
	}

	// serialize the lock check in the machine handler
	canOpen := false
	if d.openedByPID == 0 {
		canOpen = true
	} else {
		// check if the holding process is alive
		proc, _ := os.FindProcess(d.openedByPID)
		timeoutOut := time.Since(d.openedAt) > pidTimeout
		if dead := proc.Signal(syscall.Signal(0)); dead != nil || timeoutOut {
			canOpen = true
		}
	}
	if canOpen {
		d.openedByPID = args.PID
		d.openedAt = time.Now()
	}

	d.Mach.Fork(d.Mach.NewStateCtx(ss.Start), e, func() {
		if canOpen {
			d.reply(e, ss.ShouldOpen, args, "true")
			return
		}

		d.reply(e, ss.ShouldOpen, args, "false")
	})
}

var _ = ss.FocusWin

// FocusWinState focuses a window by ID.
func (d *Daemon) FocusWinState(e *am.Event) {
	d.Mach.Remove1(ss.FocusWin, nil)
	args := am.ParseArgs[types.AFocusWin](e.Args)
	if args == nil {
		d.replyErr(e, ss.FocusWin, nil, errors.New("missing args"))
		return
	}

	d.Mach.Fork(d.Mach.NewStateCtx(ss.Start), e, func() {
		log.Printf("focusing %d...", args.WinID)
		err := d.FocusWinID(args.WinID)
		if err != nil {
			log.Printf("error: %s", err)
		}

		d.replyErr(e, ss.FocusWin, args, err)
	})
}

var _ = ss.MoveSpaceToOutput

// MoveSpaceToOutputState moves a workspace to the focused output.
func (d *Daemon) MoveSpaceToOutputState(e *am.Event) {
	d.Mach.Remove1(ss.MoveSpaceToOutput, nil)
	args := am.ParseArgs[types.AMoveSpaceToOutput](e.Args)
	if args == nil {
		d.replyErr(e, ss.MoveSpaceToOutput, nil, errors.New("missing args"))
		return
	}

	d.Mach.Fork(d.Mach.NewStateCtx(ss.Start), e, func() {
		currentWin := d.FocusedWindow()
		if currentWin.Output == "" {
			err := errors.New("no focused window / output")
			log.Printf("error: %s", err)
			d.replyErr(e, ss.MoveSpaceToOutput, args, err)
			return
		}

		err := d.MoveSpaceToOutput(args.Workspace, currentWin.Output, currentWin)
		d.replyErr(e, ss.MoveSpaceToOutput, args, err)
	})
}

var _ = ss.MoveWinToSpace

// MoveWinToSpaceState moves a window to the focused workspace.
func (d *Daemon) MoveWinToSpaceState(e *am.Event) {
	d.Mach.Remove1(ss.MoveWinToSpace, nil)
	args := am.ParseArgs[types.AMoveWinToSpace](e.Args)
	if args == nil {
		d.replyErr(e, ss.MoveWinToSpace, nil, errors.New("missing args"))
		return
	}

	d.Mach.Fork(d.Mach.NewStateCtx(ss.Start), e, func() {
		space := d.FocusedWindow().Workspace
		if space == "" {
			err := errors.New("no focused window / space")
			log.Printf("error: %s", err)
			d.replyErr(e, ss.MoveWinToSpace, args, err)
			return
		}

		log.Printf("moving win %d to %s", args.WinID, space)
		err := d.SwayMsg(`[con_id="%d"] move workspace %s`, args.WinID, space)
		if err == nil {
			err = d.FocusWinID(args.WinID)
		} else {
			d.pruneStaleWin(err, args.WinID)
		}
		if err != nil {
			log.Printf("error: %s", err)
		}
		d.replyErr(e, ss.MoveWinToSpace, args, err)
	})
}

var _ = ss.SetConfig

// SetConfigState updates the daemon config.
func (d *Daemon) SetConfigState(e *am.Event) {
	d.Mach.Remove1(ss.SetConfig, nil)
	args := am.ParseArgs[types.ASetConfig](e.Args)
	if args == nil {
		d.replyErr(e, ss.SetConfig, nil, errors.New("missing args"))
		return
	}

	d.Mach.Fork(d.Mach.NewStateCtx(ss.Start), e, func() {
		log.Printf("SetConfig %v...", args.MouseFollowsFocus)
		d.MouseFollowsFocus = args.MouseFollowsFocus
		var err error
		if !d.MouseFollowsFocus {
			// set the pointer to all the outputs
			err = d.runSway(`input "*" map_to_output "*"`)
		}

		d.replyErr(e, ss.SetConfig, args, err)
	})
}

var _ = ss.GetPathFiles

// GetPathFilesState returns the executables from PATH.
func (d *Daemon) GetPathFilesState(e *am.Event) {
	d.Mach.Remove1(ss.GetPathFiles, nil)
	args := am.ParseArgs[types.AGetPathFiles](e.Args)

	d.Mach.Fork(d.Mach.NewStateCtx(ss.Start), e, func() {
		ctx := d.Mach.NewStateCtx(ss.Start)
		<-d.watcher.Mach.When1(ssw.AllRefreshed, ctx)
		d.watcher.ResultsLock.Lock()
		defer d.watcher.ResultsLock.Unlock()

		d.reply(e, ss.GetPathFiles, args,
			strings.Join(d.watcher.Results, "\n"))
	})
}

var _ = ss.Exec

// ExecState executes a path.
func (d *Daemon) ExecState(e *am.Event) {
	d.Mach.Remove1(ss.Exec, nil)
	args := am.ParseArgs[types.AExec](e.Args)
	if args == nil {
		d.replyErr(e, ss.Exec, nil, errors.New("missing args"))
		return
	}

	d.Mach.Fork(d.Mach.NewStateCtx(ss.Start), e, func() {
		err := d.runSway("exec " + args.ExePath)
		d.replyErr(e, ss.Exec, args, err)
	})
}

var _ = ss.WinToSpace

// WinToSpaceState moves the focused window to a workspace number.
func (d *Daemon) WinToSpaceState(e *am.Event) {
	d.Mach.Remove1(ss.WinToSpace, nil)
	args := am.ParseArgs[types.AWinToSpace](e.Args)
	if args == nil {
		d.replyErr(e, ss.WinToSpace, nil, errors.New("missing args"))
		return
	}

	d.Mach.Fork(d.Mach.NewStateCtx(ss.Start), e, func() {
		cw := d.FocusedWindow()
		err := d.MoveWinToSpaceNum(cw.ID, args.SpaceNum)
		d.replyErr(e, ss.WinToSpace, args, err)
	})
}

var _ = ss.Copy

// CopyState copies text to the clipboard.
func (d *Daemon) CopyState(e *am.Event) {
	d.Mach.Remove1(ss.Copy, nil)
	args := am.ParseArgs[types.ACopy](e.Args)
	if args == nil {
		d.replyErr(e, ss.Copy, nil, errors.New("missing args"))
		return
	}

	d.Mach.Fork(d.Mach.NewStateCtx(ss.Start), e, func() {
		err := d.copyToClipboard(args.Clipboard)
		d.replyErr(e, ss.Copy, args, err)
	})
}

var _ = ss.UsrCmd

// UsrCmdState runs a registered user command.
func (d *Daemon) UsrCmdState(e *am.Event) {
	d.Mach.Remove1(ss.UsrCmd, nil)
	args := am.ParseArgs[types.AUsrCmd](e.Args)
	if args == nil {
		d.replyErr(e, ss.UsrCmd, nil, errors.New("missing args"))
		return
	}

	d.Mach.Fork(d.Mach.NewStateCtx(ss.Start), e, func() {
		log.Printf("UsrCmd... %s", args.UsrCmd)

		// init
		var (
			cmdRet string
			err    error
			cmdArg = parseFlags(strings.Trim(args.UsrArgs, " \n"))
		)

		// run
		for name, fn := range usrCmds.Registered {
			if name != args.UsrCmd {
				continue
			}
			cmdRet, err = fn(d, cmdArg)
			break
		}

		// err
		if err != nil {
			log.Printf("error: %s", err)
			log.Printf("%s", cmdRet)
			d.replyErr(e, ss.UsrCmd, args, err)
			return
		}

		// ret
		log.Printf("%s", cmdRet)
		d.reply(e, ss.UsrCmd, args, cmdRet)
	})
}

// ///// ///// /////

// ///// HELPERS

// ///// ///// /////

// copyToClipboard passes the contents through listeners and copies them.
func (d *Daemon) copyToClipboard(contents string) error {
	// create a temp file
	tmpFile, err := os.CreateTemp("", "sway-yasm-clip.txt")
	if err != nil {
		return err
	}
	// clean up with a delay
	go func() {
		time.Sleep(time.Second)
		os.Remove(tmpFile.Name())
	}()

	// pass the clipboard through listeners
	for _, fn := range usrCmds.Listeners["clipboard"] {
		contents = fn.ClipListenerFunc(d, contents)
	}

	// save clipboard as a file
	if _, err := tmpFile.WriteString(contents); err != nil {
		tmpFile.Close()
		return err
	}
	tmpFile.Close()

	// copy from file
	return d.SwayMsg(`exec "cat %s | wl-copy"`, tmpFile.Name())
}

// replyArgs is the common part of all RPC argument structs.
type replyArgs interface {
	GetId() string
	GetClientID() string
}

// reply sends a successful RPC response.
func (d *Daemon) reply(e *am.Event, state string, args replyArgs, result string) {
	resp := &types.RpcResponse{
		State:  state,
		Result: result,
	}
	if args != nil {
		resp.Id = args.GetId()
		resp.ClientID = args.GetClientID()
	}

	d.sendReply(e, resp)
}

// replyErr sends an RPC response, with an error if one is present.
func (d *Daemon) replyErr(
	e *am.Event, state string, args replyArgs, err error,
) {
	if err == nil {
		d.reply(e, state, args, "")
		return
	}

	resp := &types.RpcResponse{
		State: state,
		Err:   err.Error(),
	}
	if args != nil {
		resp.Id = args.GetId()
		resp.ClientID = args.GetClientID()
	}

	d.sendReply(e, resp)
}

// sendReply routes a response payload to the client which made the request.
func (d *Daemon) sendReply(e *am.Event, resp *types.RpcResponse) {
	if resp.ClientID == "" {
		return
	}

	d.clientsMu.Lock()
	srv := d.clients[resp.ClientID]
	d.clientsMu.Unlock()
	if srv == nil {
		d.Logger.Printf("rpc reply error: no client %s", resp.ClientID)
		return
	}

	ctx := d.Mach.NewStateCtx(ss.Start)
	err := srv.SendPayload(ctx, e, &arpc.MsgSrvPayload{
		Name:        resp.State,
		Destination: resp.ClientID,
		Data:        resp,
	})
	if err != nil {
		d.Logger.Printf("rpc reply error: %s", err)
	}
}

func formatFzfLine(data types.WindowData, id string) string {
	display := strings.Replace(data.Output, "HEADLESS-", "H-", 1)
	mark := data.Mark
	if mark != "" {
		mark = "[" + mark + "] "
	}

	return fmt.Sprintf("%-*s | %-*s | %-*s | %s%-*s (%s) \n",
		lenDisplay, maxLen(display, lenDisplay),
		lenSpace, maxLen(data.Workspace, lenSpace),
		lenApp, maxLen(data.App, lenApp),
		mark,
		lenTitle, maxLen(data.Title, lenTitle),
		id,
	)
}
