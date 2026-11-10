package types

import (
	"os"

	"github.com/pancsta/gosway/ipc"
)

const (
	rpcAddr    = "localhost:7853"
	rpcAddrDbg = "localhost:7854"
)

// RpcAddr returns the aRPC address of the daemon, depending on the debug env.
func RpcAddr() string {
	if os.Getenv("YASM_DEBUG") != "" {
		return rpcAddrDbg
	}

	return rpcAddr
}

type WindowData struct {
	ID int
	// eg HEADLESS-1
	Output    string
	Workspace string
	Title     string
	App       string
	Mark      string
	Floating  bool
	Rect      ipc.Rect
}
