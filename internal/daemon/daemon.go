package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pancsta/gosway/ipc"
	daemonstates "github.com/pancsta/sway-yasm/states"
	"github.com/samber/lo"

	amhelp "github.com/pancsta/asyncmachine-go/pkg/helpers"
	am "github.com/pancsta/asyncmachine-go/pkg/machine"
	arpc "github.com/pancsta/asyncmachine-go/pkg/rpc"
	ssrpc "github.com/pancsta/asyncmachine-go/pkg/rpc/states"

	"github.com/pancsta/sway-yasm/internal/types"
	"github.com/pancsta/sway-yasm/internal/watcher"
	usrCmds "github.com/pancsta/sway-yasm/pkg/usr-cmds"
)

// CONFIG TODO file
const (
	maxTracked = 100
	lenSpace   = 8
	lenDisplay = 3
	lenApp     = 15
	lenTitle   = 40
	// how long a PID can hold the switcher
	pidTimeout = time.Second * 3
)

// ss are the daemon states, shared by all the RPC handlers.
var ss = daemonstates.DaemonStates

// config end

type Daemon struct {
	am.ExceptionHandler

	Mach               *am.Machine
	Mux                *arpc.Mux
	clients            map[string]*arpc.Server
	clientsMu          sync.Mutex
	conn               *ipc.SwayConnection
	MouseFollowsFocus  bool
	watcher            *watcher.PathWatcher
	ctx                context.Context
	winFocus           []string
	winData            map[string]types.WindowData
	winMx              sync.Mutex
	openedByPID        int
	openedAt           time.Time
	Autoconfig         bool
	DefaultKeybindings bool
	Logger             *log.Logger
	// current mouse output
	mouseInOutput     string
	outputs           []string
	skipMouseToOutput bool
}

// API compat check
var _ usrCmds.DaemonAPI = &Daemon{}

// ///// ///// /////

// ///// DAEMON

// ///// ///// /////

func isClipmanRunning() bool {
	out, err := exec.Command("pgrep", "-a", "wl-paste").Output()
	if err != nil {
		return false
	}

	return strings.Contains(string(out), "clipman")
}

func (d *Daemon) Outputs() []string {
	outputs, err := d.conn.GetOutputs()
	if err != nil {
		d.Logger.Print("error:", err)
		return []string{}
	}

	var ret = []string{}
	for _, output := range outputs {
		ret = append(ret, output.Name)
	}

	return ret
}

func (d *Daemon) Start() {
	var err error
	d.ctx = context.Background()

	// init the daemon state machine
	opts := &am.Opts{
		Id: "sway-yasm",
	}
	if isDev() {
		opts.DontPanicToException = true
	}
	d.Mach, err = am.NewCommon(d.ctx, opts.Id, daemonstates.DaemonSchema,
		daemonstates.DaemonStates.Names(), d, nil, opts)
	if err != nil {
		d.Logger.Fatal("error: ", err)
	}
	d.Mach.SetGroups(daemonstates.DaemonGroups, daemonstates.DaemonStates)
	d.Mach.SemLogger().SetArgsMapper(amhelp.LogArgsMapper)
	amhelp.MachDebugEnv(d.Mach)

	d.winData = make(map[string]types.WindowData)
	d.watcher, err = watcher.New(d.ctx, d.Logger)
	if err != nil {
		d.Logger.Fatalf("error: %s", err)
	}

	// connect
	conn, err := ipc.NewSwayConnection()
	if err != nil {
		d.Logger.Fatal(err)
	}
	d.conn = conn

	// read the existing tree to fill out the MRU list
	tree, err := conn.GetTree()
	if err != nil {
		d.Logger.Fatal("error:", err)
	}
	for _, output := range tree.Nodes {
		d.outputs = append(d.outputs, output.Name)
		for _, workspace := range output.Nodes {
			for _, container := range workspace.Nodes {
				d.parseNode(&container, workspace.Name, output.Name)
			}
		}
	}

	if d.Autoconfig {
		err = d.autoconfig(err)
	}

	if d.DefaultKeybindings {
		err = d.defaultKeybinding(err)
	}

	// subscribe to events
	subCon, err := ipc.NewSwayConnection()
	if err != nil {
		d.Logger.Fatal(err)
	}

	// Subscribe only to the window related events
	_, err = subCon.SendCommand(ipc.IPC_SUBSCRIBE, `["window", "workspace", "input"]`)
	if err != nil {
		d.Logger.Fatal(err)
	}

	// Listen for the events
	s := subCon.Subscribe()
	defer s.Close()

	// start the daemon machine and the aRPC mux (one server per client)
	d.Mach.Add1(ss.Start, nil)
	d.clients = make(map[string]*arpc.Server)
	d.Mux, err = arpc.NewMux(d.ctx, types.RpcAddr(), d.Mach.Id(), d.Mach,
		&arpc.MuxOpts{
			Parent:      d.Mach,
			NewServerFn: d.newClientConn,
		})
	if err != nil {
		d.Logger.Fatal("rpc error: ", err)
	}
	amhelp.MachDebugEnv(d.Mux.Mach)
	d.Mux.Start(nil)
	err = amhelp.WaitForAll(d.ctx, 2*time.Second,
		d.Mux.Mach.When1(ssrpc.MuxStates.Ready, d.ctx))
	if err != nil {
		d.Logger.Fatal("rpc error: ", err)
	}
	d.Logger.Printf("aRPC listening on %s", types.RpcAddr())

	// optional REPL, env-based
	_, _ = arpc.MachReplEnv(d.Mach, &arpc.ReplOpts{
		Args: types.ArgsRpc,
	})

	d.watcher.Start()
	d.Logger.Printf("Listening for sway events...")

	for {
		select {

		case event := <-s.Events:
			if isLog() {
				d.Logger.Printf("Event: %s #%d (%s)", event.Change, event.Container.ID,
					event.Container.Type)
			}

			// dispatch known window events as states
			state := swayEventState(event.Change)
			if state == "" {
				continue
			}
			d.Mach.Add1(state, am.A{"event": event})

		case err := <-s.Errors:
			// TODO reconnect / backoff
			log.Println("Error:", err)
			os.Exit(1)
		}
	}
}

// newClientConn creates an aRPC server for a single mux connection and tracks
// it by client ID, so replies can be routed back to the right client.
func (d *Daemon) newClientConn(
	mux *arpc.Mux, id string, _ net.Conn,
) (*arpc.Server, error) {
	// skip ServerOpts.Args on purpose: its unmarshaller only handles flat REPL
	// args and would overwrite typed args sent by network clients
	srv, err := arpc.NewServer(d.Mach.Context(), "", "sway-yasm-"+id, d.Mach,
		&arpc.ServerOpts{
			Parent: mux.Mach,
		})
	if err != nil {
		return nil, err
	}
	amhelp.MachDebugEnv(srv.Mach)

	ctx := d.Mach.NewStateCtx(ss.Start)
	go func() {
		select {
		case <-srv.Mach.When1(ssrpc.ServerStates.HandshakeDone, ctx):
		case <-srv.Mach.WhenDisposed():
			return
		case <-ctx.Done():
			return
		}

		clientID := srv.ClientId()
		if clientID == "" {
			return
		}

		d.clientsMu.Lock()
		d.clients[clientID] = srv
		d.clientsMu.Unlock()

		select {
		case <-srv.Mach.WhenNot1(ssrpc.ServerStates.ClientConnected, ctx):
		case <-srv.Mach.WhenDisposed():
		case <-ctx.Done():
		}

		d.clientsMu.Lock()
		delete(d.clients, clientID)
		d.clientsMu.Unlock()
	}()

	return srv, nil
}

func (d *Daemon) defaultKeybinding(err error) error {
	var msgs []string
	if isDev() {
		msgs = []string{
			`bindsym alt+tab exec env YASM_DEBUG=1 sway-yasm switcher`,
			`bindsym mod4+o exec env YASM_DEBUG=1 sway-yasm pick-space`,
			`bindsym mod4+p exec env YASM_DEBUG=1 sway-yasm pick-win`,
			`bindsym mod4+d exec env YASM_DEBUG=1 sway-yasm path`,
			`bindsym alt+mod4+c exec env YASM_DEBUG=1 sway-yasm clipboard`,
		}
	} else {

		// TODO support $mod, read config
		msgs = []string{
			`bindsym alt+tab exec sway-yasm switcher`,
			`bindsym mod4+o exec sway-yasm pick-space`,
			`bindsym mod4+p exec sway-yasm pick-win`,
			`bindsym mod4+d exec sway-yasm path`,
			`bindsym alt+mod4+c exec env sway-yasm clipboard`,
		}
	}

	err = d.SwayMsgs(msgs)
	if err != nil {
		d.Logger.Fatal("error:", err)
	}

	return err
}

func (d *Daemon) autoconfig(err error) error {
	msgs := []string{
		`for_window [title="sway-yasm"] floating enable, border none, sticky enable`,
	}
	err = d.SwayMsgs(msgs)
	if err != nil {
		d.Logger.Fatal("error:", err)
	}

	if !isClipmanRunning() {
		d.Logger.Printf("clipman not running, starting...")

		err = d.SwayMsg("exec wl-paste -t text --watch clipman store " +
			"--no-persist --max-items=200")
		if err != nil {
			d.Logger.Fatal("error:", err)
		}
	}

	return err
}

// ListSpaces returns names of the current workspaces.
func (d *Daemon) ListSpaces(skipOutputs []string) ([]string, error) {
	tree, err := d.conn.GetTree()
	if err != nil {
		return nil, err
	}
	var ret = []string{}
	for _, output := range tree.Nodes {
		if lo.Contains(skipOutputs, output.Name) {
			continue
		}
		for _, workspace := range output.Nodes {
			if workspace.Name == "__i3_scratch" {
				continue
			}
			ret = append(ret, workspace.Name)
		}
	}
	return ret, nil
}

func (d *Daemon) ListOutputSpaces(name string) ([]string, error) {
	tree, err := d.conn.GetTree()
	if err != nil {
		return nil, err
	}
	var ret = []string{}
	for _, output := range tree.Nodes {
		if name != output.Name {
			continue
		}
		for _, workspace := range output.Nodes {
			if workspace.Name == "__i3_scratch" {
				continue
			}
			ret = append(ret, workspace.Name)
		}
	}
	return ret, nil
}

// GetWinTreePath returns the nodes between tree root and the passed window ID,
// starting with the workspace
func (d *Daemon) GetWinTreePath(id int) ([]*ipc.Node, error) {
	tree, err := d.conn.GetTree()
	if err != nil {
		return nil, err
	}

	for i := range tree.Nodes {
		for ii := range tree.Nodes[i].Nodes {
			workspace := &tree.Nodes[i].Nodes[ii]

			if workspace.Name == "__i3_scratch" {
				continue
			}

			_, path := findPathToRoot(workspace, int64(id), nil)
			if path != nil {
				slices.Reverse(path)
				return path, nil
			}
		}
	}

	return nil, errors.New("no tree path (floating?)")
}

// findPathToRoot searches for the target node and returns the path from the
// target to the root
func findPathToRoot(
	node *ipc.Node, targetID int64, path []*ipc.Node,
) (bool, []*ipc.Node) {
	// Add the current node to the path
	path = append([]*ipc.Node{node}, path...)

	// Check if the current node is the target
	if node.ID == targetID {
		return true, path
	}

	// Recursively search in the children
	for i := range node.Nodes {
		found, p := findPathToRoot(&node.Nodes[i], targetID, path)
		if found {
			return true, p
		}
	}

	// Target not found in this subtree
	return false, nil
}

func (d *Daemon) parseNode(con *ipc.Node, space, output string) {
	isWin := con.Layout != "splith" && con.Layout != "splitv" &&
		con.Layout != "tabbed" && con.Layout != "stacked"

	if isWin {
		id := strconv.Itoa(int(con.ID))
		data := types.WindowData{
			ID:        int(con.ID),
			Output:    output,
			Workspace: space,
			Title:     con.Name,
			// TODO add marks to IPC
			// Mark:      parseMarks(con.Marks),
			Floating: con.Type == "floating_con",
			App:      con.WindowProperties.Class,
			Rect:     con.Rect,
		}
		if con.AppID != nil {
			data.App = con.AppID.(string)
		}

		d.winMx.Lock()
		d.winData[id] = data
		d.winFocus, _ = unshiftAndTrim(d.winFocus, id)
		d.winMx.Unlock()
	}

	for _, node := range con.Nodes {
		d.parseNode(&node, space, output)
	}
}

// ///// ///// /////

// ///// SWAY EVENTS

// ///// ///// /////

// swayEventState maps a sway change event to its state.
func swayEventState(change ipc.ChangeEvent) string {
	switch change {
	case "new":
		return ss.WinNew
	case "title":
		return ss.WinTitle
	case "floating":
		return ss.WinFloating
	case "focus":
		return ss.WinFocus
	case "close":
		return ss.WinClose
	}

	return ""
}

// winEvent parses the sway event from the state args.
func winEvent(e *am.Event) (ipc.Event, bool) {
	event, ok := e.Args["event"].(ipc.Event)

	return event, ok
}

var _ = ss.WinNew

// WinNewState tracks a new window.
func (d *Daemon) WinNewState(e *am.Event) {
	event, ok := winEvent(e)
	if !ok || event.Container.ID == 0 {
		return
	}

	d.onFocus("new", &event.Container)
}

var _ = ss.WinFocus

// WinFocusState tracks window focus.
func (d *Daemon) WinFocusState(e *am.Event) {
	event, ok := winEvent(e)
	if !ok {
		return
	}

	// non-window container (divider) focused
	if event.Container.ID == 0 {
		space, err := d.conn.GetFocusedWorkspace()
		if err != nil {
			d.Logger.Printf("error: %s", err)
			return
		}
		d.onSpaceFocus("focus", space)

		return
	}

	d.onFocus("focus", &event.Container)
}

var _ = ss.WinClose

// WinCloseState untracks a closed window.
func (d *Daemon) WinCloseState(e *am.Event) {
	event, ok := winEvent(e)
	if !ok {
		return
	}

	d.onClose(&event.Container)
}

var _ = ss.WinTitle

// WinTitleState updates a window title.
func (d *Daemon) WinTitleState(e *am.Event) {
	event, ok := winEvent(e)
	if !ok {
		return
	}

	id := strconv.Itoa(event.Container.ID)
	d.winMx.Lock()
	defer d.winMx.Unlock()
	data, ok := d.winData[id]
	if !ok {
		return
	}

	data.Title = event.Container.Name
	d.winData[id] = data
}

var _ = ss.WinFloating

// WinFloatingState updates a window floating state.
func (d *Daemon) WinFloatingState(e *am.Event) {
	event, ok := winEvent(e)
	if !ok {
		return
	}

	id := strconv.Itoa(event.Container.ID)
	d.winMx.Lock()
	defer d.winMx.Unlock()
	data, ok := d.winData[id]
	if !ok {
		return
	}

	data.Floating = event.Container.Type == "floating_con"
	d.winData[id] = data
}

func (d *Daemon) onClose(c *ipc.Container) {
	id := strconv.Itoa(c.ID)

	d.winMx.Lock()
	d.winFocus = lo.Without(d.winFocus, id)
	data := d.winData[id]
	delete(d.winData, id)
	d.winMx.Unlock()

	// run user scripts
	for _, l := range usrCmds.Listeners["close"] {
		l.WinListenerFunc(d, data)
	}
}

func (d *Daemon) onFocus(event string, con *ipc.Container) {
	// TODO event enum

	// skip self
	if con.Name == "sway-yasm" {
		return
	}

	space, err := d.conn.GetFocusedWorkspace()
	if err != nil {
		d.Logger.Printf("error: %s", err)
	}

	// update win data
	id := strconv.Itoa(con.ID)
	data := types.WindowData{
		ID:        con.ID,
		Output:    space.Output,
		Workspace: space.Name,
		Title:     con.Name,
		Mark:      parseMarks(con),
		Floating:  con.Type == "floating_con",
		Rect:      con.Rect,
		App:       con.WindowProperties.Class,
	}
	if con.AppID != nil {
		data.App = con.AppID.(string)
	}

	d.winMx.Lock()
	d.winData[id] = data
	var removed []string
	d.winFocus, removed = unshiftAndTrim(d.winFocus, id)
	for _, id := range removed {
		delete(d.winData, id)
	}
	d.winMx.Unlock()

	err = d.MouseToOutput(data.Output)
	if err != nil {
		d.Logger.Printf("error: %s", err)
	}

	// run user scripts
	for _, l := range usrCmds.Listeners[event] {
		l.WinListenerFunc(d, data)
	}
}

func (d *Daemon) FocusedWindow() types.WindowData {
	d.winMx.Lock()
	defer d.winMx.Unlock()

	if len(d.winFocus) < 1 {
		return types.WindowData{}
	}

	return d.winData[d.winFocus[0]]
}

func (d *Daemon) PrevWindow() types.WindowData {
	d.winMx.Lock()
	defer d.winMx.Unlock()

	if len(d.winFocus) < 2 {
		return types.WindowData{}
	}

	return d.winData[d.winFocus[1]]
}

// TODO return []int
func (d *Daemon) MruList() []string {
	d.winMx.Lock()
	defer d.winMx.Unlock()

	return slices.Clone(d.winFocus)
}

func (d *Daemon) WindowById(id string) types.WindowData {
	d.winMx.Lock()
	defer d.winMx.Unlock()

	return d.winData[id]
}

// winSnapshot returns a consistent copy of the MRU list and window data.
func (d *Daemon) winSnapshot() ([]string, map[string]types.WindowData) {
	d.winMx.Lock()
	defer d.winMx.Unlock()

	data := make(map[string]types.WindowData, len(d.winData))
	for id, win := range d.winData {
		data[id] = win
	}

	return slices.Clone(d.winFocus), data
}

func (d *Daemon) FocusWinID(id int) error {
	err := d.SwayMsg(`[con_id=%d] focus`, id)
	if err != nil {
		d.pruneStaleWin(err, id)
	}

	return err
}

func (d *Daemon) FocusSpace(name, output string) error {
	// move mouse before focusing
	// TODO prevent moving focus to the current (soon previous) output back,
	//  during an ongoing mouse movement
	if d.MouseFollowsFocus {
		err := d.MouseToOutput(output)
		if err != nil {
			return err
		}
		d.skipMouseToOutput = true
	}

	err := d.SwayMsg(`workspace %s`, name)
	if err != nil {
		return err
	}

	return nil
}

func (d *Daemon) SwayMsgs(msgs []string) error {
	for _, msg := range msgs {
		if isLog() {
			d.Logger.Printf("swaymsg %s", msg)
		}
		if err := d.runSway(msg); err != nil {
			return err
		}
	}

	return nil
}

func (d *Daemon) SwayMsg(msg string, args ...any) error {
	cmd := fmt.Sprintf(msg, args...)

	if isLog() {
		d.Logger.Printf("swaymsg %s", cmd)
	}

	return d.runSway(cmd)
}

// runSway runs a sway command and includes the sway error reply, which is
// printed as JSON on stdout.
func (d *Daemon) runSway(msg string) error {
	out, err := exec.Command("swaymsg", msg).CombinedOutput()
	if err == nil {
		return nil
	}

	// extract the JSON error, eg "No matching node."
	var replies []struct {
		Error string `json:"error"`
	}
	detail := strings.TrimSpace(string(out))
	if json.Unmarshal(out, &replies) == nil && len(replies) > 0 &&
		replies[0].Error != "" {

		detail = replies[0].Error
	}
	if detail == "" {
		return err
	}

	return fmt.Errorf("%w: %s", err, detail)
}

// pruneStaleWin removes a window ID which no longer exists in sway.
func (d *Daemon) pruneStaleWin(err error, id int) {
	if err == nil || !strings.Contains(err.Error(), "No matching node") {
		return
	}

	idStr := strconv.Itoa(id)
	d.winMx.Lock()
	d.winFocus = lo.Without(d.winFocus, idStr)
	delete(d.winData, idStr)
	d.winMx.Unlock()
}

func (d *Daemon) MouseToOutput(output string) error {
	// disabled
	if !d.MouseFollowsFocus {
		return nil
	}

	// suspended
	if d.skipMouseToOutput {
		d.skipMouseToOutput = false
		return nil
	}

	// no-op
	if d.mouseInOutput == output {
		return nil
	}

	err := d.runSway(fmt.Sprintf(`input "*" map_to_output "%s"`, output))
	if err != nil {
		return err
	}
	d.mouseInOutput = output

	return nil
}

func (d *Daemon) ListWindows() map[string]types.WindowData {
	d.winMx.Lock()
	defer d.winMx.Unlock()

	data := make(map[string]types.WindowData, len(d.winData))
	for id, win := range d.winData {
		data[id] = win
	}

	return data
}

func (d *Daemon) MoveWinToSpaceNum(winID, spaceNum int) error {
	name, err := d.spaceNameFromID(spaceNum)
	if err != nil {
		return err
	}

	return d.MoveWinToSpace(winID, name)
}

func (d *Daemon) MoveWinToSpace(winID int, space string) error {
	winIDStr := strconv.Itoa(winID)

	d.winMx.Lock()
	win, ok := d.winData[winIDStr]
	d.winMx.Unlock()

	if ok && win.Workspace == space {
		// skip already there
		return nil
	}

	err := d.SwayMsg("[con_id=%d] move to workspace %s", winID, space)
	if err != nil {
		d.pruneStaleWin(err, winID)
		return err
	}

	// set the new workspace
	d.winMx.Lock()
	win = d.winData[winIDStr]
	win.Workspace = space
	d.winData[winIDStr] = win
	d.winMx.Unlock()

	return nil
}

func (d *Daemon) spaceNameFromID(spaceID int) (string, error) {
	spaceIDStr := strconv.Itoa(spaceID)
	names, err := d.ListSpaces([]string{})
	if err != nil {
		return "", nil
	}

	for _, name := range names {
		if strings.HasPrefix(name, spaceIDStr) {
			return name, nil
		}

	}

	return "", errors.New("ws not found")
}

func (d *Daemon) MoveSpaceToOutput(
	space, output string, focusedWinData types.WindowData,
) error {
	d.Logger.Printf("moving space %s to %s", space, output)
	msgs := []string{
		fmt.Sprintf(`workspace "%s"`, space),
		fmt.Sprintf(`move workspace to output "%s"`, output),
	}
	err := d.SwayMsgs(msgs)
	if err != nil {
		d.Logger.Printf("error: %s", err)
		return err
	}

	time.Sleep(100 * time.Millisecond)

	// focus the original window back
	err = d.FocusWinID(focusedWinData.ID)
	if err != nil {
		d.Logger.Printf("error: %s", err)
		return err
	}
	err = d.MouseToOutput(focusedWinData.Output)
	if err != nil {
		d.Logger.Printf("error: %s", err)
		return err
	}

	return nil
}

func (d *Daemon) WinMatchApp(win types.WindowData, match string) bool {
	return strings.Contains(strings.ToLower(win.App), strings.ToLower(match))
}

func (d *Daemon) WinMatchTitle(win types.WindowData, match string) bool {
	return strings.Contains(strings.ToLower(win.Title), strings.ToLower(match))
}

func (d *Daemon) WinMatchMark(win types.WindowData, match string) bool {
	return strings.Contains(strings.ToLower(win.Mark), strings.ToLower(match))
}

func (d *Daemon) HandlerOnFocus(func(types.WindowData)) {
	// TODO
}

func (d *Daemon) HandlerOnClose(func(types.WindowData)) {
	// TODO
}

func (d *Daemon) HandlerOnNew(func(types.WindowData)) {
	// TODO
}

func (d *Daemon) onSpaceFocus(s string, space *ipc.Workspace) {
	d.MouseToOutput(space.Output)
}

// ///// ///// /////

// ///// UTILS

// ///// ///// /////

func unshiftAndTrim(slice []string, id string) ([]string, []string) {
	for i, v := range slice {
		if v == id {
			slice = append(slice[:i], slice[i+1:]...)
			break
		}
	}
	ret := append([]string{id}, slice...)
	var removed []string
	if len(ret) > maxTracked {
		removed = ret[maxTracked:]
		ret = ret[:maxTracked]
	}
	return ret, removed
}

func maxLen(str string, maxLength int) string {
	if len(str) > maxLength {
		if len(str) > 4 {
			return str[:maxLength-3] + "..."
		} else {
			return str[:maxLength]
		}
	}
	return str
}

func IsLightMode() bool {
	cmd := exec.Command("gsettings", "get", "org.gnome.desktop.interface", "color-scheme")
	output, err := cmd.Output()
	if err != nil {
		return false
	}

	return strings.Contains(string(output), "light")
}

func isLog() bool {
	return os.Getenv("YASM_LOG") != ""
}

func isDev() bool {
	return os.Getenv("YASM_DEBUG") != ""
}

// parseFlags parses a string of flags into a map
// input: 23 -a --b=4 foo=2 -bar=1
// output: map[123: a: b:4 bar:1 foo:2]
func parseFlags(input string) map[string]string {
	flags := strings.Split(input, " ")
	flagMap := make(map[string]string)

	for _, flag := range flags {
		prefix1 := strings.HasPrefix(flag, "--")
		prefix2 := strings.HasPrefix(flag, "-")
		equals := strings.Index(flag, "=") > 0

		if prefix1 || prefix2 || equals {
			parts := strings.SplitN(flag, "=", 2)
			if len(parts) == 2 {
				flagMap[parts[0]] = parts[1]
			} else {
				flagMap[parts[0]] = ""
			}
		} else {
			// index flag
			flagMap[flag] = ""
		}
	}

	return flagMap
}

func parseMarks(con *ipc.Container) string {
	var mark string
	for _, m := range con.Marks {
		if ms, ok := m.(string); ok {
			mark = ms
			break
		}
	}
	return mark
}
