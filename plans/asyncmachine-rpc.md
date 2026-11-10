# Port daemon RPC from net/rpc to asyncmachine-go aRPC

- Repo: `github.com/pancsta/sway-yasm`
- Worktree: `opensource/sway-yasm-clones/gen-asyncmachine`
- Branch: `gen/asyncmachine`
- Base: `main` @ `46fceb1`

## Goal

Replace the daemon's `net/rpc` transport with asyncmachine-go aRPC, making the
daemon a state machine (aRPC state source) and modelling every existing RPC
method as a state with typed args.

## Constraints

- Do not touch docs (`*.md`, CHANGELOG, `.local/*`).
- Commit only after a successful `go build ./...`.
- Small follow-up fixes after the build are amended into the commit.

## Dependency upgrade

`asyncmachine-go v0.6.1` has no `pkg/rpc`, so the daemon must move to
`v0.19.6`. This forces the Go directive to `1.26.5` and a migration of the
existing watcher code to the modern machine API.

## Architecture

- The daemon becomes an `am.Machine` created with `am.NewCommon`, inheriting
  `ss.BasicSchema`, `ss.DisposedSchema`, and `ssrpc.StateSourceSchema`.
- Every former `Remote*` RPC method becomes a state (`WinList`, `ShouldOpen`,
  `FocusWin`, ...), all `Multi: true` and `Require: Start`.
- Operation handlers fork off the machine and self-remove the operation state.
- Results are sent with `arpc.Server.SendPayload` as `types.RpcResponse` and
  received by a CLI consumer machine on `ssrpc.ConsumerStates.ServerPayload`.
- A single `arpc.Server` is used. It accepts one client at a time and
  re-listens after disconnect, which matches short-lived CLI commands. A
  `arpc.NewMux` is the escalation path for concurrent clients.

## State mapping

| Old net/rpc method | State | Args | Result |
|---|---|---|---|
| RemoteWinList | WinList | AWinList | MRU IDs |
| RemoteFZFListSwitcher | FzfListSwitcher | AFzfListSwitcher | fzf lines |
| RemoteFZFListPickWin | FzfListPickWin | AFzfListPickWin | fzf lines |
| RemoteFZFListPickSpace | FzfListPickSpace | AFzfListPickSpace | workspace list |
| RemoteShouldOpen | ShouldOpen | AShouldOpen{PID} | true/false |
| RemoteFocusWinID | FocusWin | AFocusWin{WinID} | - |
| RemoteMoveSpaceToOutput | MoveSpaceToOutput | AMoveSpaceToOutput{Workspace} | - |
| RemoteMoveWinToSpace | MoveWinToSpace | AMoveWinToSpace{WinID} | - |
| RemoteSetConfig | SetConfig | ASetConfig{MouseFollowsFocus} | - |
| RemoteGetPathFiles | GetPathFiles | AGetPathFiles | file list |
| RemoteExec | Exec | AExec{ExePath} | - |
| RemoteWinToSpace | WinToSpace | AWinToSpace{SpaceNum} | - |
| RemoteCopy | Copy | ACopy{Clipboard} | - |
| RemoteUsrCmd | UsrCmd | AUsrCmd{UsrCmd, UsrArgs} | command output |

## File changes

- `go.mod`, `go.sum`: bump asyncmachine-go, Go directive, `go mod tidy`.
- `internal/watcher/states/ss_watcher.go`: `am.Struct` -> `am.Schema`, add
  `Exception`.
- `internal/watcher/watcher.go`: modern API migration
  (`HandlersBind`, `e.Machine()`, `AddErr(err, nil)`, `NewLogArgsMapper`,
  `MachDebugEnv`, `mut.IsCalled`).
- `states/ss_daemon.go` (new): daemon schema, groups, names.
- `internal/types/args.go` (new): typed args, `RpcResponse`, gob registration.
- `internal/daemon/rpc.go` (rewrite): remove net/rpc; add state handlers and
  `reply` helper.
- `internal/daemon/daemon.go`: embed `am.ExceptionHandler`, add `Mach` and
  `Server`, initialize machine and aRPC server in `Start`.
- `internal/rpcclient/client.go` (new): consumer machine, aRPC client, typed
  CLI convenience methods, payload matching, clean close.
- `internal/cmds/cmds.go`, `internal/cmds/fzf.go`: replace `RemoteCall` with
  `rpcclient` calls, fix error handling.
- Optional: env-gated REPL via `arpc.MachReplEnv`, fake-source integration test.

## Verification

1. `go build ./...`
2. `go vet ./...`
3. Optional integration test for the aRPC client.
4. Manual smoke test on a sway host (`daemon`, `mru-list`, fzf commands,
   `config`, `usr-cmd`, am-dbg / arpc).

## Known risks

- Large dependency jump; watcher migration is mandatory.
- Single aRPC client at a time; mux is the fallback.
- Remote exceptions are invisible to clients; operation errors are returned
  through `RpcResponse.Err`.
- `winData` / `winFocus` races are pre-existing and out of scope unless
  requested.
