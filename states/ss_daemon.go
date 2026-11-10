// Package states contains the state schema of the sway-yasm daemon.
package states

import (
	am "github.com/pancsta/asyncmachine-go/pkg/machine"
	ssrpc "github.com/pancsta/asyncmachine-go/pkg/rpc/states"
	ss "github.com/pancsta/asyncmachine-go/pkg/states"
	. "github.com/pancsta/asyncmachine-go/pkg/states/global"
)

// DaemonStatesDef contains all the states of the Daemon state machine.
type DaemonStatesDef struct {
	*am.StatesBase

	// WinList returns the tracked windows in MRU order.
	WinList string
	// FzfListSwitcher returns lines for the fzf window switcher.
	FzfListSwitcher string
	// FzfListPickWin returns lines for the fzf window picker.
	FzfListPickWin string
	// FzfListPickSpace returns lines for the fzf workspace picker.
	FzfListPickSpace string
	// ShouldOpen checks and locks the single-window switcher.
	ShouldOpen string
	// FocusWin focuses a window by ID.
	FocusWin string
	// MoveSpaceToOutput moves a workspace to the focused output.
	MoveSpaceToOutput string
	// MoveWinToSpace moves a window to the focused workspace.
	MoveWinToSpace string
	// SetConfig updates the daemon config.
	SetConfig string
	// GetPathFiles returns the executables from PATH.
	GetPathFiles string
	// Exec executes a path.
	Exec string
	// WinToSpace moves the focused window to a workspace number.
	WinToSpace string
	// Copy copies text to the clipboard.
	Copy string
	// UsrCmd runs a registered user command.
	UsrCmd string

	// WinNew is a new window event.
	WinNew string
	// WinTitle is a window title event.
	WinTitle string
	// WinFloating is a window floating-state event.
	WinFloating string
	// WinFocus is a window focus event.
	WinFocus string
	// WinClose is a window close event.
	WinClose string

	// inherit from BasicStatesDef
	*ss.BasicStatesDef
	// inherit from DisposedStatesDef
	*ss.DisposedStatesDef
	// inherit from StateSourceStatesDef
	*ssrpc.StateSourceStatesDef
}

// DaemonGroupsDef contains all the state groups of the Daemon state machine.
type DaemonGroupsDef struct {
	// Rpc is a group of RPC operation states.
	Rpc S
	// WinEvents is a group of sway window event states.
	WinEvents S
}

// DaemonSchema represents all relations and properties of DaemonStates.
var DaemonSchema = ss.BasicSchema.Merge(
	// inherit from DisposedSchema
	ss.DisposedSchema,
	// inherit from StateSourceSchema
	ssrpc.StateSourceSchema,
	am.Schema{
		ssD.WinList: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.FzfListSwitcher: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.FzfListPickWin: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.FzfListPickSpace: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.ShouldOpen: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.FocusWin: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.MoveSpaceToOutput: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.MoveWinToSpace: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.SetConfig: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.GetPathFiles: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.Exec: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.WinToSpace: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.Copy: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.UsrCmd: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.WinNew: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.WinTitle: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.WinFloating: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.WinFocus: {
			Multi:   true,
			Require: S{ssD.Start},
		},
		ssD.WinClose: {
			Multi:   true,
			Require: S{ssD.Start},
		},
	})

// EXPORTS AND GROUPS

var (
	ssD = am.NewStates(DaemonStatesDef{})
	sgD = am.NewStateGroups(DaemonGroupsDef{
		Rpc: S{
			ssD.WinList, ssD.FzfListSwitcher, ssD.FzfListPickWin,
			ssD.FzfListPickSpace, ssD.ShouldOpen, ssD.FocusWin,
			ssD.MoveSpaceToOutput, ssD.MoveWinToSpace, ssD.SetConfig,
			ssD.GetPathFiles, ssD.Exec, ssD.WinToSpace, ssD.Copy, ssD.UsrCmd,
		},
		WinEvents: S{
			ssD.WinNew, ssD.WinTitle, ssD.WinFloating, ssD.WinFocus,
			ssD.WinClose,
		},
	})

	// DaemonStates contains all the states for the Daemon machine.
	DaemonStates = ssD
	// DaemonGroups contains all the state groups for the Daemon machine.
	DaemonGroups = sgD
)
