# Sandbox examples

A sandbox is a small Linux machine in the DigitalOcean cloud that you create from code, run commands in, pause, snapshot and delete. The `sandbox` package (`github.com/digitalocean/godo/sandbox`) is the Go SDK for it: it wraps the `/v2/sandboxes` API and gives you a sandbox with `Exec`, `Commands` and `Files`, plus snapshot and template methods. Each example below is a small program in its own folder that you can run.

Status: pre-release. The examples were checked against an internal test API.

## Set up

You need Go 1.23 or newer (the SDK uses range-over-func iterators), a DigitalOcean API token that can use sandboxes, and the address of the API you test against. Run from the root of this repository (the `feat/sandbox-sdk` branch).

```shell
export DIGITALOCEAN_ACCESS_TOKEN=<your-token>
export DIGITALOCEAN_API_URL=<test-api-address>   # leave unset for the public API
```

The SDK reads both variables, so your code does not need to pass them (example 16 passes them on purpose). Check that they work:

```shell
go run ./examples/sandbox/01-hello
```

## Run the examples

Run each from the repository root, for example `go run ./examples/sandbox/01-hello`.

| Folder | What it does |
| --- | --- |
| [`01-hello`](01-hello/main.go) | Creates a sandbox, runs `echo` and `uname -a`, prints output, exit code and `OK`, deletes it |
| [`02-exec-options`](02-exec-options/main.go) | `Cwd`, `EnvVars`, `Timeout`, shell vs argv, a failing command, `Check` and `CommandError` |
| [`03-stream-output`](03-stream-output/main.go) | Streams output with `OnStdout`, then reads `Exec.Start` events |
| [`04-stdin`](04-stdin/main.go) | Writes to `cat` through a session, then pipes text to `wc -l` with `Stdin` |
| [`05-lifecycle`](05-lifecycle/main.go) | Create, list, get, pause, resume, connect, kill |
| [`06-files`](06-files/main.go) | Make a directory, write, read, exists, list, move, remove |
| [`07-snapshots`](07-snapshots/main.go) | Creates a snapshot, waits for it, gets it, lists it, deletes it |
| [`08-templates`](08-templates/main.go) | Lists templates; with `TEMPLATE_IMAGE` builds one, reads its builds, rebuilds, deletes it |
| [`09-errors`](09-errors/main.go) | `sandbox.IsNotFound`, `IsInvalidRequest`, `IsUnauthorized`, request id, `CommandError` |
| [`10-parallel`](10-parallel/main.go) | Runs three sandboxes at the same time with goroutines |
| [`11-cleanup`](11-cleanup/main.go) | Lists your sandboxes older than `MAX_AGE_HOURS`; deletes them with `DELETE=1` |
| [`12-commands`](12-commands/main.go) | Background commands: start, list, attach by pid, kill, wait (deprecated; prefer `29-background-exec`) |
| [`29-background-exec`](29-background-exec/main.go) | Background exec: `Exec.Start` with `Background`, List, Get, Attach, Kill |
| [`13-pty`](13-pty/main.go) | An interactive terminal: `Exec.Start` with a PTY, write, read, resize, exit |
| [`14-archive`](14-archive/main.go) | `Upload` with `IsArchive` and `Download` with `AsArchive`: a tar in and out of a directory |
| [`15-network`](15-network/main.go) | No internet access, a default sandbox, `EnvVars` as secrets |
| [`16-client`](16-client/main.go) | A `Client` with an explicit token and API URL; wrapping a `godo.Client` |
| [`17-shell`](17-shell/main.go) | Opens an interactive shell on your terminal and prints its exit code |
| [`18-restore`](18-restore/main.go) | Starts a new sandbox from a snapshot with `RestoreFromSnapshotID` |
| [`19-egress`](19-egress/main.go) | `Network.AllowHosts`: a sandbox that reaches only the hosts you name |
| [`20-rollback`](20-rollback/main.go) | `Rollback`: put a sandbox back to a snapshot, same ID |
| [`21-fork`](21-fork/main.go) | `Fork`: start copies of a sandbox from its current state |
| [`22-mounts`](22-mounts/main.go) | `Mounts`: a Spaces or S3 bucket mounted with FUSE (needs a bucket and keys) |
| [`23-workspace`](23-workspace/main.go) | `WorkspaceID`: a persistent workspace that keeps files across sandboxes |
| [`24-large-files`](24-large-files/main.go) | `Upload` and `Download` of a large file with progress, checked by SHA-256 |
| [`25-preview-url`](25-preview-url/main.go) | `IngressPorts` + `GetPreviewURL`: an HTTPS URL for a guest port (needs a team token) |
| [`26-idempotency`](26-idempotency/main.go) | `IdempotencyKey` and `WithIdempotencyKey`: a retried create or fork returns the first result; a different body with the same key fails with 422 |

Every program that creates something deletes it at the end with `defer`. Each program is one `main` function with no helpers. A failed call is a plain `panic(err)`: panic runs the deferred cleanups, so sandboxes and snapshots are still deleted, and the error text of an API error already includes the request id. `09-errors` shows how to unwrap `*godo.ErrorResponse` to read the status and `RequestID` yourself.

## 1. Hello

```go
c, _ := sandbox.NewClient(nil)
sb, _ := c.Create(ctx, nil) // template "coding-base", size "mars-2vcpu-4gb"
defer sb.Kill(ctx)
res, _ := sb.Exec.RunShell(ctx, "echo hello from the sandbox; uname -a", nil)
fmt.Println(res.Stdout, res.ExitCode, res.OK)
```

`Create` returns once the sandbox is running. `RunShell` runs a command and waits for it. Expect the sandbox id, your echo line, a `Linux ...` line, `exit code: 0`, `ok: true` and `sandbox deleted`.

Try this: pass `&sandbox.CreateParams{Template: ..., Size: ..., EnvVars: ...}`.

## 2. Exec options

```go
sb.Exec.RunShell(ctx, "pwd && echo $GREETING", &sandbox.ExecOptions{Cwd: "/tmp", EnvVars: map[string]string{"GREETING": "hi"}})
sb.Exec.Run(ctx, []string{"echo", "$HOME"}, nil) // argv: no shell, prints $HOME literally
sb.Exec.RunShell(ctx, "exit 4", &sandbox.ExecOptions{Check: true}) // returns *sandbox.CommandError
```

`RunShell` runs through a shell; `Run` takes an argv. A non-zero exit is data (`res.OK` is false), not an error, unless you set `Check`. `Timeout` is a `time.Duration`. Expect `/tmp` and `GREETING=hi`, `$HOME` unexpanded for the argv form, `ok=false exit_code=3`, and the `CommandError` with exit code 4.

## 3. Stream output

```go
sb.Exec.RunShell(ctx, "for i in 1 2 3; do echo tick $i; sleep 1; done",
	&sandbox.ExecOptions{OnStdout: func(text string) { fmt.Println("got:", text) }})

session, _ := sb.Exec.Start(ctx, []string{"bash", "-c", "echo out; echo err >&2"}, &sandbox.ExecStartOptions{KeepStdinOpen: &keep})
for ev, err := range session.Events(ctx) { ... } // started, stdout, stderr, exit
```

The callback runs as output arrives. A session gives you every event. With `KeepStdinOpen` false there is no `started` event; with stdin open (example 4) you get one with the exec id.

## 4. Stdin

```go
session, _ := sb.Exec.Start(ctx, []string{"cat"}, nil)
session.WriteStdin(ctx, []byte("first line\n"), false)
session.CloseStdin(ctx) // cat sees end of file and exits
res, _ := session.Wait(ctx, nil)

sb.Exec.RunShell(ctx, "wc -l", &sandbox.ExecOptions{Stdin: []byte("a\nb\nc\n")}) // one shot
```

Use a session when you answer a running program step by step, `Stdin` when you have the whole input. Expect both lines back from `cat`, then `3`.

## 5. Lifecycle

```go
sb, _ := c.Create(ctx, nil)
c.List(&sandbox.ListParams{State: godo.SandboxStateRunning}).All(ctx) // iterator over every page
c.Get(ctx, id)
sb.Pause(ctx); sb.Resume(ctx)
c.Connect(ctx, id) // get, and resume if paused
sb.Kill(ctx)
```

Paused sandboxes keep their state but do not run commands. Expect `SANDBOX_STATE_RUNNING`, then `PAUSED` with `is running: false`, then running again, and a not found error that confirms the delete.

## 6. Files

```go
sb.Files.MakeDir(ctx, "/workspace/demo")
sb.Files.Upload(ctx, "/workspace/demo/hello.txt", strings.NewReader("hello files\n"), nil)
sb.Files.Download(ctx, path, &buf, nil); sb.Files.List(ctx, dir, nil); sb.Files.Exists(ctx, path)
sb.Files.Move(ctx, src, dst); sb.Files.Remove(ctx, path)
```

Paths must be under `/workspace`. Expect the write, the read-back text, the listing, and `exists: false` after the remove.

## 7. Snapshots

```go
snap, _ := sb.CreateSnapshot(ctx, &sandbox.SnapshotParams{Name: "example-123", TTL: "1h"})
snap.WaitUntilReady(ctx, nil)
c.GetSnapshot(ctx, snap.ID())
c.ListSnapshots(&sandbox.ListSnapshotsParams{SandboxID: sb.ID()}).All(ctx)
snap.Delete(ctx)
```

`CreateSnapshot` returns at once in `CREATING`; `WaitUntilReady` polls until `COMPLETE`. Names are 1 to 63 lowercase letters, digits and hyphens, so the program adds a timestamp. Expect `created`, `ready`, `get`, `list` and `deleted: true`.

## 8. Templates

```go
for t, err := range c.ListTemplates(nil).All(ctx) { ... }
t, _ := c.CreateTemplate(ctx, &sandbox.TemplateParams{Name: "example-123", SourceOCIRef: "registry/repo:tag"})
t.WaitUntilReady(ctx, nil)
for b, err := range t.Builds(0).All(ctx) { ... }; t.Build(ctx, buildID)
t.Update(ctx, &sandbox.TemplateUpdate{SourceOCIRef: "registry/repo:tag2"}) // starts a new build
t.Delete(ctx)
```

`ListTemplates` shows only your custom templates; the built-in `coding-base` is not listed. Without `TEMPLATE_IMAGE` the program lists and exits. With it, the program builds (about a minute or two), reads the build, runs a command in a sandbox from it, rebuilds with `Update` and waits, then deletes. A template with an active build cannot be deleted (400), which is why it waits. The build record has a status and an `Error`, but no log text. The Go SDK has no `Image` helpers.

Try this: `TEMPLATE_IMAGE=<registry/repository:tag> go run ./examples/sandbox/08-templates`

## 9. Errors

```go
_, err := c.Get(ctx, id)
if sandbox.IsNotFound(err) { ... }
var apiErr *godo.ErrorResponse
if errors.As(err, &apiErr) { fmt.Println(apiErr.Response.StatusCode, apiErr.RequestID) }
```

Helpers by HTTP status: `IsUnauthorized` (401), `IsPermissionDenied` (403), `IsNotFound` (404), `IsInvalidRequest` (400, 422), `IsConflict` (409), `IsRateLimited` (429). The program triggers 404 (unknown id), 422 (`Size: "no-such-size"`), 401 (a client with a wrong token, so your environment is untouched), a bad snapshot name that the SDK rejects before any request (not an API error), and a `*CommandError` from `Check`.

## 10. Parallel

```go
var wg sync.WaitGroup
for i := range 3 {
	wg.Add(1)
	go func() { defer wg.Done(); work(ctx, c, i+1) }() // each owns its sandbox
}
wg.Wait()
```

Each goroutine creates a sandbox and `defer`s its kill. Expect three lines and a total time near one sandbox.

## 11. Cleanup

```go
for sb, err := range c.List(nil).All(ctx) {
	if time.Since(sb.Info.CreatedAt.Time) > maxAge { sb.Kill(ctx) }
}
```

Lists sandboxes older than `MAX_AGE_HOURS` (default 1) and does nothing else unless you set `DELETE=1`. It sees every sandbox your token can see, so read the dry run before you delete.

Try this: `MAX_AGE_HOURS=24 go run ./examples/sandbox/11-cleanup`

## 12. Commands

```go
cmd, _ := sb.Commands.Start(ctx, "bash", &sandbox.StartOptions{Args: []string{"-lc", "sleep 300"}})
sb.Commands.List(ctx)             // pid, cmd, cwd of what is running
attached := sb.Commands.Connect(cmd.PID) // no request; attach by pid
for ev, err := range attached.Events(ctx) { ... }
attached.Kill(ctx)                // SIGTERM; Signal(ctx, godo.SandboxCommandSignalKill) for SIGKILL
attached.Wait(ctx, nil)           // output and exit code
```

Commands keep running after `Start` returns. Expect the pid, the list, three `tick` lines read after attaching (output starts when you attach, earlier lines are not replayed), `exit_code=143 status="signal: terminated"` after the kill, and a short command whose result comes from `Wait`. Output can only be read while a command runs, so attach before you kill.

## 13. PTY

```go
session, _ := sb.Exec.Start(ctx, nil, &sandbox.ExecStartOptions{PTY: &sandbox.PTYOptions{Rows: 24, Cols: 80}})
session.WriteStdin(ctx, []byte("echo hi\n"), false)
session.Resize(ctx, 40, 120) // rows, cols
```

An empty argv with a PTY starts the default shell. Read the events in a goroutine and write lines to stdin. Expect the shell prompt and your command echoed back, `stty size` printing `24 80` and then `40 120` after the resize, and the shell exiting. Terminal escape codes are part of the output.

## 14. Archive

```go
sb.Files.Upload(ctx, "/workspace/project", tarReader, &sandbox.UploadOptions{IsArchive: true})   // unpack a tar into a directory
sb.Files.Download(ctx, "/workspace/project", &buf, &sandbox.DownloadOptions{AsArchive: true})    // download a directory as a tar
```

The program builds the tar with `archive/tar`, uploads it, checks the files with `find` and runs a script from it, then downloads the directory and lists the tar. `AsArchive` is for a directory; use a plain `Download` for one file.

## 15. Network

```go
offline := false
closed, _ := c.Create(ctx, &sandbox.CreateParams{AllowInternetAccess: &offline})
open, _ := c.Create(ctx, &sandbox.CreateParams{EnvVars: map[string]string{"API_KEY": "..."}})
```

In the offline sandbox `exec` works but an outbound `curl` fails (`blocked`); in a default sandbox it works (`ok`). `EnvVars` are set at create time and the API never returns them, so use them for secrets; the program reads one inside the sandbox. A bare sandbox accepts only unrestricted egress or none; host allowlists are in `19-egress`. There is no separate `secrets` option in the Go SDK.

## 16. Client

```go
c, _ := sandbox.NewClient(&sandbox.Config{Token: os.Getenv("DIGITALOCEAN_ACCESS_TOKEN"), APIURL: os.Getenv("DIGITALOCEAN_API_URL")})
c.Create(ctx, nil); c.Get(ctx, id); c.List(nil); c.Kill(ctx, id)
wrapped := &sandbox.Client{API: myGodoClient} // reuse a godo client you already have
```

A `Client` owns its token and API URL; an empty `Config` reads the two environment variables. There is no per-call token in Go: to use another token, make another client (the program shows a wrong token answering 401). `Client.API` is the `*godo.Client` underneath, so you can wrap your own.

## 17. Shell

```go
code, err := sb.Shell(ctx, nil) // default shell; run from a terminal
code, err = sb.Shell(ctx, &sandbox.ShellOptions{Cwd: "/workspace", Rows: 30, Cols: 100})
```

`Shell` is an `Exec.Start` with a PTY and no command, bridged to your terminal: raw mode (restored on exit), window resizes forwarded, output passed through as bytes. It returns the remote exit code; a non-zero code is not an error. Stdin must be a TTY, or it fails with `shell requires a local TTY`. It returns when the remote shell exits; the goroutine reading stdin may swallow one later keypress. Bare sandboxes only.

## 18. Restore from a snapshot

```go
copy, err := c.Create(ctx, &sandbox.CreateParams{RestoreFromSnapshotID: snap.ID()})
```

Starts a sandbox from a `COMPLETE` snapshot of your team: the memory and boot disk come back as they were. `Size` must match the snapshot's source sandbox (set it if the source did not use the default), and `EnvVars` must be empty because the snapshot keeps its environment. The example writes a file, takes a snapshot, restores it and reads the file back. Expect `file     : from the first sandbox`.

## 19. Egress allow lists

```go
sb, err := c.Create(ctx, &sandbox.CreateParams{
	Network: &godo.SandboxNetwork{AllowHosts: []string{"api.github.com"}},
})
```

`Network` limits where the sandbox can connect. A non-empty `AllowHosts` (domains such as `api.github.com` or `*.example.com`) or `AllowIPs` (exact addresses) turns on a default-deny proxy; the platform file-transfer host stays reachable. `VPCUUID` and `SubnetUUID` route egress through one of your VPCs. It is set at create time only and is not returned by `Get`. It cannot be combined with `AllowInternetAccess` false; `Create` returns an error before sending. Expect `HTTP 200` for the allowed host and a failed `curl` (exit 56) for any other.

## 20. Roll back

```go
err := sb.Rollback(ctx, snap.ID())
```

Restores the sandbox to one of its own `COMPLETE` snapshots. It keeps its ID and is running when the call returns; the boot disk and memory come from the snapshot and the environment variables are the current ones. Running commands end and in-flight file transfers are cancelled. The snapshot must be from this sandbox, and a sandbox with a workspace cannot be rolled back. The example runs eight steps: create a sandbox, snapshot it, edit one file, delete another and add a third, check those changes are there, roll back, check they are gone, then delete the snapshot and the sandbox. It stops with an error if a check fails.

## 21. Fork

```go
forks, err := sb.Fork(ctx, 2) // 1 to 4, 0 means 1
for _, f := range forks { /* f.Sandbox or f.Err */ }
```

Starts `count` new sandboxes from the current state of a running or paused sandbox. Every fork starts from one snapshot (`SnapshotID` on each result) that you own: it counts against your snapshot quota until you delete it with `DeleteSnapshot`, and deleting it does not affect the forks. A fork that cannot start has `Err` set (a `*sandbox.ForkError`) while the others start, so check each one. A retry creates new forks. The source cannot have a workspace. The example forks twice, reads the same file in both and cleans up.

## 22. Mounts

```go
sb, err := c.Create(ctx, &sandbox.CreateParams{Mounts: []godo.SandboxMount{
	{Path: "/workspace/readonly", ReadOnly: true, Bucket: b, Endpoint: e, AccessKey: k, SecretKey: s},
	{Path: "/workspace/readwrite", Bucket: b, Endpoint: e, AccessKey: k, SecretKey: s},
}})
```

Mounts a Spaces or S3 bucket with FUSE before create returns. Up to 8. The example mounts the same bucket twice, at `/workspace/readonly` (`ReadOnly` true) and `/workspace/readwrite`, then: writing to the read-only mount fails, writing to the read-write mount works, `ls` shows the file, `rm` removes it, and the sandbox is deleted. The path is a plain absolute path below `/workspace`, the bucket is the name only, the endpoint is an `https://` URL and a prefix limits a mount to a folder. The keys are used for the mount only and are never returned. Your team must be enrolled for S3 mounts, and mounts cannot be combined with a snapshot restore. The example needs `SPACES_BUCKET`, `SPACES_ENDPOINT`, `SPACES_ACCESS_KEY` and `SPACES_SECRET_KEY` (and optionally `SPACES_PREFIX`), and exits with a note when they are not set. It writes one small file to your bucket and removes it.

## 23. Workspace

```go
ws, err := c.CreateWorkspace(ctx, sandbox.CreateWorkspaceParams{SizeLimitGiB: 1})
err = ws.WaitUntilAvailable(ctx, nil)
sb, err := c.Create(ctx, &sandbox.CreateParams{WorkspaceID: ws.ID()})
```

A workspace is a persistent volume of 1 to 100 GiB. Attached to a sandbox it appears under `/workspace`, and its files outlive the sandbox. One sandbox uses it at a time, and it cannot be combined with `RestoreFromSnapshotID` or `Mounts`. After the sandbox is deleted the workspace is releasing for a moment: `WaitUntilAvailable` before you reuse or delete it, because deleting an attached workspace fails with a conflict. The example creates a workspace, writes a file from one sandbox, deletes that sandbox, reads the file from a second sandbox, then deletes both sandboxes and the workspace. `c.ListWorkspaces` pages through your workspaces, with an optional `State` filter.

## 24. Large files

```go
res, err := sb.Files.Upload(ctx, "/workspace/large.bin", file, &sandbox.UploadOptions{OnProgress: func(done, total int64) { ... }})
res, err = sb.Files.Download(ctx, "/workspace/large.bin", dst, &sandbox.DownloadOptions{OnProgress: ...})
```

`Upload` takes an `*os.File` (or anything with `ReadAt` and `Seek`), `Download` writes into any `io.Writer`. Both move a file of up to 50 GiB through DigitalOcean Spaces and check its SHA-256. The program takes a size in MiB (64 by default), uploads that many random bytes, downloads them again and prints the two SHA-256 values, which match. The result carries the `TransferID`: quote it when you ask support about a transfer.

## 25. Preview URL

```go
sb, _ := c.Create(ctx, &sandbox.CreateParams{IngressPorts: []int64{8080}})
preview, _ := sb.GetPreviewURL(ctx, 8080)
_ = preview.WaitUntilReady(ctx, nil)
fmt.Println(preview.URL(), preview.State())
```

`IngressPorts` names the guest ports the sandbox may publish (omit it for the defaults 8642, 8080, 9090, 8000, 9000). `GetPreviewURL` publishes on the first call and returns the same hostname afterwards. Call `WaitUntilReady` before relying on it. Bind your app to `0.0.0.0` on that port. Requests to the URL need a DigitalOcean token with access to the sandbox as a Bearer header; it is not an anonymous link. The example starts a tiny HTTP server, waits for the URL, checks the second call matches, and fetches with the team token.

## 26. Idempotency key

```go
sb, _ := c.Create(ctx, &sandbox.CreateParams{IdempotencyKey: "order-1234"})
same, _ := c.Create(ctx, &sandbox.CreateParams{IdempotencyKey: "order-1234"}) // same sandbox
forks, _ := sb.Fork(sandbox.WithIdempotencyKey(ctx, "fork-1234"), 1)
```

`Create` and `CreateWorkspace` send a new random key on every call, so a retry inside one call is already safe. Set `IdempotencyKey` to make a retry safe across calls or processes. Within 24 hours the same key and params return the first result; the same key with different params fails with 422 (`idempotency_key_reused`, which `sandbox.IsInvalidRequest` reports). `Fork` and `Rollback` send no key unless the context comes from `sandbox.WithIdempotencyKey`, because a replayed fork returns the earlier forks instead of starting new ones. The example creates twice with one key, reuses the key with a different body, forks twice with one key and prints what it saw.

## 29. Background exec

```go
sess, _ := sb.Exec.Start(ctx, []string{"bash", "-lc", "make test"}, &sandbox.ExecStartOptions{Background: true})
execID := sess.ExecID
_ = sess.Close() // process keeps running
got, _ := sb.Exec.Get(ctx, execID)
attached, _ := sb.Exec.Attach(ctx, execID)
_ = sb.Exec.Kill(ctx, execID)
```

Prefer this over `Commands.Start` (deprecated). `List` / `Get` / `Attach` / `Kill` manage the exec after you disconnect. See [`29-background-exec`](29-background-exec/main.go).

## Known limits

| Area | What happens | What to do |
| --- | --- | --- |
| `Commands.Run` | Fails (not found) for a command that exits at once: output can only be read while it runs | Use `Exec.RunShell` for short commands |
| `Command.WriteStdin` | 404 | Use `Exec.Start` for stdin (example 4) |
| `Files` | Only paths under `/workspace` work | Use `/workspace` |
| `Files.Download` with `AsArchive` | Meant for a directory | Plain `Download` for a file |
| `Exec` timeout | A command that runs into its timeout answers 504 after about 10 seconds | Keep one-shot execs short; use `Exec.Start` with `Background` for long jobs (example 29) |
| `Template.Delete` | 400 while a build is active | Wait for the build first |
| Egress | Bare sandboxes accept only none or unrestricted | Host lists: use `Network` (see `19-egress`) |

## Cost and cleanup

Sandboxes bill while they exist, including paused ones. All programs delete what they create with `defer`. The programs panic on an API error, which still runs the deferred deletes, but a hard kill (or Ctrl+C) can leave a sandbox behind. If that happens, run `go run ./examples/sandbox/11-cleanup` to see your old sandboxes and `DELETE=1` to remove them.

## Environment variables

| Variable | Used by | Meaning |
| --- | --- | --- |
| `DIGITALOCEAN_ACCESS_TOKEN` | all | Your API token, `<your-token>` |
| `DIGITALOCEAN_API_URL` | all | API address, `<test-api-address>`; defaults to `https://api.digitalocean.com` |
| `TEMPLATE_IMAGE` | 08 | Container image (`registry/repository:tag`) to build a template from |
| `MAX_AGE_HOURS` | 11 | Age limit in hours (default 1) |
| `DELETE` | 11 | `1` deletes the sandboxes found; otherwise a dry run |
