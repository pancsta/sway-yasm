// Package rpcclient provides a synchronous CLI wrapper around the daemon aRPC
// server.
package rpcclient

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	amhelp "github.com/pancsta/asyncmachine-go/pkg/helpers"
	am "github.com/pancsta/asyncmachine-go/pkg/machine"
	arpc "github.com/pancsta/asyncmachine-go/pkg/rpc"
	ssrpc "github.com/pancsta/asyncmachine-go/pkg/rpc/states"
	"github.com/pancsta/sway-yasm/states"

	"github.com/pancsta/sway-yasm/internal/types"
)

var ss = states.DaemonStates

const (
	// DialTimeout is the maximum time to wait for an aRPC handshake.
	DialTimeout = 3 * time.Second
	// CallTimeout is the default timeout for a daemon operation.
	CallTimeout = 5 * time.Second
	// LongCallTimeout is used by operations which may wait for the watcher or
	// run user commands.
	LongCallTimeout = 30 * time.Second
)

// rpcArgs is a typed aRPC argument set with a request ID and client ID.
type rpcArgs interface {
	am.ArgsApi
	GetId() string
	SetRpcId(string)
	SetClientID(string)
}

// Client is a short-lived CLI client of the daemon aRPC server.
type Client struct {
	mach     *am.Machine
	rpc      *arpc.Client
	payloads chan *arpc.AServerPayload

	// callMx serializes request / response pairs.
	callMx sync.Mutex
	id     string
	seq    atomic.Uint64
}

// New creates a new CLI client and waits for the aRPC handshake.
func New(ctx context.Context, addr string) (*Client, error) {
	consumer := am.New(ctx, ssrpc.ConsumerSchema, &am.Opts{
		Id: "sway-yasm-cli",
	})
	amhelp.MachDebugEnv(consumer)
	c := &Client{
		mach:     consumer,
		payloads: make(chan *arpc.AServerPayload, 16),
		id:       fmt.Sprintf("sway-yasm-cli-%d", os.Getpid()),
	}
	_, err := consumer.HandlersBind(&consumerHandlers{c: c})
	if err != nil {
		return nil, err
	}

	r, err := arpc.NewClient(ctx, addr, c.id, states.DaemonSchema,
		&arpc.ClientOpts{Consumer: consumer})
	if err != nil {
		return nil, err
	}
	amhelp.MachDebugEnv(r.Mach)

	r.Start(nil)
	err = amhelp.WaitForAll(ctx, DialTimeout,
		r.Mach.When1(ssrpc.ClientStates.Ready, ctx))
	if err != nil {
		r.Mach.Dispose()
		return nil, fmt.Errorf(
			"rpc connection error, is the daemon running?: %w", err)
	}
	c.rpc = r

	return c, nil
}

// Close disconnects from the daemon and waits for the server to release the
// connection, so the next client can connect cleanly.
func (c *Client) Close() {
	if c == nil || c.rpc == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c.rpc.Stop(ctx, nil, true)
	c.rpc = nil
}

// WinList returns the tracked windows in MRU order.
func (c *Client) WinList(ctx context.Context) (string, error) {
	return c.request(ctx, ss.WinList, &types.AWinList{}, CallTimeout)
}

// FzfListSwitcher returns lines for the window switcher.
func (c *Client) FzfListSwitcher(ctx context.Context) (string, error) {
	return c.request(ctx, ss.FzfListSwitcher, &types.AFzfListSwitcher{},
		CallTimeout)
}

// FzfListPickWin returns lines for the window picker.
func (c *Client) FzfListPickWin(ctx context.Context) (string, error) {
	return c.request(ctx, ss.FzfListPickWin, &types.AFzfListPickWin{},
		CallTimeout)
}

// FzfListPickSpace returns lines for the workspace picker.
func (c *Client) FzfListPickSpace(ctx context.Context) (string, error) {
	return c.request(ctx, ss.FzfListPickSpace, &types.AFzfListPickSpace{},
		CallTimeout)
}

// ShouldOpen checks and locks the singleton switcher.
func (c *Client) ShouldOpen(ctx context.Context, pid int) (bool, error) {
	res, err := c.request(ctx, ss.ShouldOpen, &types.AShouldOpen{PID: pid},
		CallTimeout)
	if err != nil {
		return false, err
	}

	return res == "true", nil
}

// FocusWinID focuses a window by ID.
func (c *Client) FocusWinID(ctx context.Context, id int) error {
	_, err := c.request(ctx, ss.FocusWin, &types.AFocusWin{WinID: id},
		CallTimeout)

	return err
}

// MoveSpaceToOutput moves a workspace to the focused output.
func (c *Client) MoveSpaceToOutput(ctx context.Context, space string) error {
	_, err := c.request(ctx, ss.MoveSpaceToOutput,
		&types.AMoveSpaceToOutput{Workspace: space}, CallTimeout)

	return err
}

// MoveWinToSpace moves a window to the focused workspace.
func (c *Client) MoveWinToSpace(ctx context.Context, id int) error {
	_, err := c.request(ctx, ss.MoveWinToSpace,
		&types.AMoveWinToSpace{WinID: id}, CallTimeout)

	return err
}

// SetConfig updates the daemon config.
func (c *Client) SetConfig(ctx context.Context, mouseFollowsFocus bool) error {
	_, err := c.request(ctx, ss.SetConfig,
		&types.ASetConfig{MouseFollowsFocus: mouseFollowsFocus}, CallTimeout)

	return err
}

// GetPathFiles returns the executables from PATH.
func (c *Client) GetPathFiles(ctx context.Context) (string, error) {
	return c.request(ctx, ss.GetPathFiles, &types.AGetPathFiles{},
		LongCallTimeout)
}

// Exec executes a path.
func (c *Client) Exec(ctx context.Context, path string) error {
	_, err := c.request(ctx, ss.Exec, &types.AExec{ExePath: path}, CallTimeout)

	return err
}

// WinToSpace moves the focused window to a workspace number.
func (c *Client) WinToSpace(ctx context.Context, spaceNum int) error {
	_, err := c.request(ctx, ss.WinToSpace,
		&types.AWinToSpace{SpaceNum: spaceNum}, CallTimeout)

	return err
}

// Copy copies text to the clipboard.
func (c *Client) Copy(ctx context.Context, clipboard string) error {
	_, err := c.request(ctx, ss.Copy, &types.ACopy{Clipboard: clipboard},
		CallTimeout)

	return err
}

// UsrCmd runs a registered user command.
func (c *Client) UsrCmd(
	ctx context.Context, name, usrArgs string,
) (string, error) {
	return c.request(ctx, ss.UsrCmd, &types.AUsrCmd{
		UsrCmd:  name,
		UsrArgs: usrArgs,
	}, LongCallTimeout)
}

// ///// ///// /////

// ///// INTERNAL

// ///// ///// /////

// request performs a single aRPC operation and waits for its payload.
func (c *Client) request(
	ctx context.Context, state string, args rpcArgs, timeout time.Duration,
) (string, error) {
	c.callMx.Lock()
	defer c.callMx.Unlock()

	id := c.nextId()
	args.SetRpcId(id)
	// the server identifies clients by their machine ID
	args.SetClientID(c.rpc.Mach.Id())

	if res := c.rpc.NetMach.Add1(state, am.Pass(args)); res == am.Canceled {
		return "", fmt.Errorf("rpc call %s: canceled", state)
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		select {

		case p := <-c.payloads:
			if p == nil || p.Payload == nil || p.Payload.Name != state {
				continue
			}
			resp, ok := p.Payload.Data.(*types.RpcResponse)
			if !ok {
				return "", fmt.Errorf(
					"rpc call %s: invalid payload type %T", state,
					p.Payload.Data)
			}
			// ignore a late payload of a previous request
			if resp.Id != "" && resp.Id != id {
				continue
			}
			if resp.Err != "" {
				return "", errors.New(resp.Err)
			}

			return resp.Result, nil

		case <-ctx.Done():
			return "", ctx.Err()

		case <-timer.C:
			return "", fmt.Errorf("rpc call %s: timeout", state)
		}
	}
}

func (c *Client) nextId() string {
	return fmt.Sprintf("%s-%d", c.id, c.seq.Add(1))
}

// ///// ///// /////

// ///// HANDLERS

// ///// ///// /////

type consumerHandlers struct {
	c *Client
}

var _ = ssrpc.ConsumerStates.ServerPayload

func (h *consumerHandlers) ServerPayloadState(e *am.Event) {
	payload := am.ParseArgs[arpc.AServerPayload](e.Args)
	if payload == nil {
		return
	}

	select {
	case h.c.payloads <- payload:
	default:
		// the CLI handles one request at a time
	}
}
