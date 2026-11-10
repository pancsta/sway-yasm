package rpcclient

import (
	"context"
	"testing"
	"time"

	amhelp "github.com/pancsta/asyncmachine-go/pkg/helpers"
	am "github.com/pancsta/asyncmachine-go/pkg/machine"
	arpc "github.com/pancsta/asyncmachine-go/pkg/rpc"
	ssrpc "github.com/pancsta/asyncmachine-go/pkg/rpc/states"
	"github.com/pancsta/sway-yasm/states"

	"github.com/pancsta/sway-yasm/internal/types"
)

// testSource is a minimal aRPC state source implementing the WinList state.
type testSource struct {
	am.ExceptionHandler

	Mach *am.Machine
	Srv  *arpc.Server
}

var _ = ss.WinList

func (s *testSource) WinListState(e *am.Event) {
	s.Mach.Remove1(ss.WinList, nil)
	args := am.ParseArgs[types.AWinList](e.Args)

	s.Mach.Fork(s.Mach.NewStateCtx(ss.Start), e, func() {
		err := s.Srv.SendPayload(context.Background(), e, &arpc.MsgSrvPayload{
			Name: ss.WinList,
			Data: &types.RpcResponse{
				Id:     idOf(args),
				State:  ss.WinList,
				Result: "42 43 ",
			},
		})
		if err != nil {
			s.Mach.AddErr(err, nil)
		}
	})
}

func idOf(args *types.AWinList) string {
	if args == nil {
		return ""
	}

	return args.Id
}

func TestClientWinList(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	src := &testSource{}
	mach, err := am.NewCommon(ctx, "testdaemon", states.DaemonSchema,
		states.DaemonStates.Names(), src, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	src.Mach = mach

	srv, err := arpc.NewServer(ctx, "127.0.0.1:0", "testdaemon", mach, nil)
	if err != nil {
		t.Fatal(err)
	}
	src.Srv = srv
	mach.Add1(ss.Start, nil)
	srv.Start(nil)

	err = amhelp.WaitForAll(ctx, 3*time.Second,
		srv.Mach.When1(ssrpc.ServerStates.RpcReady, ctx))
	if err != nil {
		t.Fatal(err)
	}

	c, err := New(ctx, srv.Addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	res, err := c.WinList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res != "42 43 " {
		t.Fatalf("unexpected result: %q", res)
	}
}
