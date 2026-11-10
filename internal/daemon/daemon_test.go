package daemon

import (
	"context"
	"io"
	"log"
	"testing"

	"github.com/pancsta/gosway/ipc"

	am "github.com/pancsta/asyncmachine-go/pkg/machine"
	daemonstates "github.com/pancsta/sway-yasm/states"

	"github.com/pancsta/sway-yasm/internal/types"
)

func TestNewMachine(t *testing.T) {
	d := &Daemon{
		Logger: log.New(io.Discard, "", 0),
	}

	mach, err := am.NewCommon(context.Background(), "test-daemon",
		daemonstates.DaemonSchema, daemonstates.DaemonStates.Names(), d, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !mach.StatesVerified() {
		t.Fatal("states not verified")
	}
	if !mach.Has1(daemonstates.DaemonStates.Exception) {
		t.Fatal("missing Exception state")
	}
}

func TestSwayEventState(t *testing.T) {
	ss := daemonstates.DaemonStates
	tests := map[ipc.ChangeEvent]string{
		"new":      ss.WinNew,
		"title":    ss.WinTitle,
		"floating": ss.WinFloating,
		"focus":    ss.WinFocus,
		"close":    ss.WinClose,
		"mark":     "",
	}

	for change, want := range tests {
		if got := swayEventState(change); got != want {
			t.Errorf("%s: got %q, want %q", change, got, want)
		}
	}
}

func TestWinEventData(t *testing.T) {
	d := &Daemon{
		Logger:  log.New(io.Discard, "", 0),
		winData: map[string]types.WindowData{"42": {ID: 42}},
	}
	mach, err := am.NewCommon(context.Background(), "test-daemon-events",
		daemonstates.DaemonSchema, daemonstates.DaemonStates.Names(), d, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	d.Mach = mach

	event := func(con ipc.Container) *am.Event {
		return &am.Event{Args: am.A{
			"event": ipc.Event{Container: con},
		}}
	}

	// title
	d.WinTitleState(event(ipc.Container{ID: 42, Name: "new title"}))
	if got := d.winData["42"].Title; got != "new title" {
		t.Fatalf("title: got %q", got)
	}

	// floating
	d.WinFloatingState(event(ipc.Container{ID: 42, Type: "floating_con"}))
	if !d.winData["42"].Floating {
		t.Fatal("floating: not set")
	}
	d.WinFloatingState(event(ipc.Container{ID: 42, Type: "con"}))
	if d.winData["42"].Floating {
		t.Fatal("floating: not unset")
	}

	// untracked windows are ignored
	d.WinTitleState(event(ipc.Container{ID: 99, Name: "other"}))
	if _, ok := d.winData["99"]; ok {
		t.Fatal("untracked window was added")
	}
}
