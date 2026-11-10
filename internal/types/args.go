package types

import (
	"encoding/gob"

	am "github.com/pancsta/asyncmachine-go/pkg/machine"
	"github.com/pancsta/sway-yasm/states"
)

var ss = states.DaemonStates

// ///// ///// /////

// ///// ARGS

// ///// ///// /////

const APrefix = "daemon"

// RpcArgs is the common base of all daemon RPC arguments.
type RpcArgs struct {
	am.ArgsBase `json:"-"`

	// Id correlates a request with its response payload.
	Id string `log:"id"`
	// ClientID is the aRPC client ID, used to route the response payload.
	ClientID string `log:"client_id"`
}

func (RpcArgs) ArgsPrefix() string {
	return APrefix
}

// GetId returns the request ID used to correlate a response payload.
func (a RpcArgs) GetId() string {
	return a.Id
}

// SetRpcId sets the request ID used to correlate a response payload.
func (a *RpcArgs) SetRpcId(id string) {
	a.Id = id
}

// GetClientID returns the aRPC client ID used to route the response payload.
func (a RpcArgs) GetClientID() string {
	return a.ClientID
}

// SetClientID sets the aRPC client ID used to route the response payload.
func (a *RpcArgs) SetClientID(id string) {
	a.ClientID = id
}

// -----

// AWinList lists the tracked windows in MRU order.
type AWinList struct {
	RpcArgs `json:"-"`
}

func (AWinList) ArgsState() string {
	return ss.WinList
}

// -----

// AFzfListSwitcher returns lines for the window switcher.
type AFzfListSwitcher struct {
	RpcArgs `json:"-"`
}

func (AFzfListSwitcher) ArgsState() string {
	return ss.FzfListSwitcher
}

// -----

// AFzfListPickWin returns lines for the window picker.
type AFzfListPickWin struct {
	RpcArgs `json:"-"`
}

func (AFzfListPickWin) ArgsState() string {
	return ss.FzfListPickWin
}

// -----

// AFzfListPickSpace returns lines for the workspace picker.
type AFzfListPickSpace struct {
	RpcArgs `json:"-"`
}

func (AFzfListPickSpace) ArgsState() string {
	return ss.FzfListPickSpace
}

// -----

// AShouldOpen checks and locks the singleton switcher.
type AShouldOpen struct {
	RpcArgs `json:"-"`

	PID int `log:"pid"`
}

func (AShouldOpen) ArgsState() string {
	return ss.ShouldOpen
}

// -----

// AFocusWin focuses a window by ID.
type AFocusWin struct {
	RpcArgs `json:"-"`

	WinID int `log:"win_id"`
}

func (AFocusWin) ArgsState() string {
	return ss.FocusWin
}

// -----

// AMoveSpaceToOutput moves a workspace to the focused output.
type AMoveSpaceToOutput struct {
	RpcArgs `json:"-"`

	Workspace string `log:"workspace"`
}

func (AMoveSpaceToOutput) ArgsState() string {
	return ss.MoveSpaceToOutput
}

// -----

// AMoveWinToSpace moves a window to the focused workspace.
type AMoveWinToSpace struct {
	RpcArgs `json:"-"`

	WinID int `log:"win_id"`
}

func (AMoveWinToSpace) ArgsState() string {
	return ss.MoveWinToSpace
}

// -----

// ASetConfig updates the daemon config.
type ASetConfig struct {
	RpcArgs `json:"-"`

	MouseFollowsFocus bool `log:"mouse_follows_focus"`
}

func (ASetConfig) ArgsState() string {
	return ss.SetConfig
}

// -----

// AGetPathFiles returns the executables from PATH.
type AGetPathFiles struct {
	RpcArgs `json:"-"`
}

func (AGetPathFiles) ArgsState() string {
	return ss.GetPathFiles
}

// -----

// AExec executes a path.
type AExec struct {
	RpcArgs `json:"-"`

	ExePath string `log:"exe_path"`
}

func (AExec) ArgsState() string {
	return ss.Exec
}

// -----

// AWinToSpace moves the focused window to a workspace number.
type AWinToSpace struct {
	RpcArgs `json:"-"`

	SpaceNum int `log:"space_num"`
}

func (AWinToSpace) ArgsState() string {
	return ss.WinToSpace
}

// -----

// ACopy copies text to the clipboard.
type ACopy struct {
	RpcArgs `json:"-"`

	Clipboard string `log:"clipboard"`
}

func (ACopy) ArgsState() string {
	return ss.Copy
}

// -----

// AUsrCmd runs a registered user command.
type AUsrCmd struct {
	RpcArgs `json:"-"`

	UsrCmd  string `log:"usr_cmd"`
	UsrArgs string `log:"usr_args"`
}

func (AUsrCmd) ArgsState() string {
	return ss.UsrCmd
}

// ///// ///// /////

// ///// RESPONSES

// ///// ///// /////

// RpcResponse is a daemon response sent to the client as an aRPC payload.
type RpcResponse struct {
	// Id echoes the request ID.
	Id string
	// ClientID echoes the aRPC client ID, used to route the response payload.
	ClientID string
	// State is the RPC state which produced this response.
	State string
	// Result is the string result of the operation.
	Result string
	// Err is the operation error, if any.
	Err string
}

// ///// ///// /////

// ///// RPC BOILERPLATE

// ///// ///// /////

func init() {
	for _, arg := range ArgsRpc {
		gob.Register(arg)
	}
	gob.Register(&RpcResponse{})
}

// ArgsRpc will be available in the REPL.
var ArgsRpc = []am.ArgsApi{
	&AWinList{},
	&AFzfListSwitcher{},
	&AFzfListPickWin{},
	&AFzfListPickSpace{},
	&AShouldOpen{},
	&AFocusWin{},
	&AMoveSpaceToOutput{},
	&AMoveWinToSpace{},
	&ASetConfig{},
	&AGetPathFiles{},
	&AExec{},
	&AWinToSpace{},
	&ACopy{},
	&AUsrCmd{},
}
