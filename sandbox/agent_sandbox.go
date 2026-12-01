package sandbox

import (
	"context"
	"errors"

	"github.com/digitalocean/godo"
)

// AgentSandbox is a sandbox created from an agent manifest: a harness session
// with an agent in it. Get one from Client.CreateAgent, GetSession or
// ListSessions.
//
// Two APIs, split by where you call from:
//
//   - The sandbox calls (Exec, Files, Commands, Pause, Resume, IsRunning,
//     SandboxInfo, CreateSnapshot) go to the sandbox API, keyed by the
//     session's sandbox ID. They are the same code a bare Sandbox runs.
//   - Agent is the harness API: the agent (Run, Send, Events) and every other
//     session call (checkpoints, forks, config updates, pausing the session).
//
// Kill and Delete are the exception: a session owns its sandbox, so they
// destroy the session through the harness API.
type AgentSandbox struct {
	client *Client

	// Info is the session record as last returned by the API. Agent.Refresh
	// updates it.
	Info godo.HostedAgentSession

	// Agent is the harness API for this session.
	Agent *AgentHandle

	// Commands starts, lists and streams the commands running in this
	// sandbox. The sandbox API.
	Commands *Commands

	// Files reads, writes and lists the files in this sandbox. The sandbox API.
	Files *Files

	// Exec runs processes in this sandbox and streams their output, stdin and
	// terminal. The sandbox API.
	Exec *Exec

	// ownsConfig is set for a session created from a manifest: the API saved
	// a config for it, which Kill deletes (and so revokes the managed key).
	ownsConfig bool
}

func newAgentSandbox(c *Client, info godo.HostedAgentSession) *AgentSandbox {
	box := &AgentSandbox{client: c, Info: info}
	box.Agent = &AgentHandle{box: box}
	box.Commands = &Commands{client: c}
	box.Files = &Files{client: c}
	box.Exec = &Exec{client: c}
	box.syncSandboxID()
	return box
}

// syncSandboxID points the sandbox calls at the session's current sandbox.
// A rollback replaces the sandbox, so every Info update goes through here.
func (b *AgentSandbox) syncSandboxID() {
	id := b.Info.SandboxID
	b.Commands.sandboxID, b.Files.sandboxID, b.Exec.sandboxID = id, id, id
}

// SessionID is the harness session ID.
func (b *AgentSandbox) SessionID() string { return b.Info.SessionID }

// SandboxID is the sandbox every sandbox call is made on. It is empty until
// the session has a sandbox: call Agent.WaitUntilReady.
func (b *AgentSandbox) SandboxID() string { return b.Info.SandboxID }

// Status is the session status as last returned by the API.
func (b *AgentSandbox) Status() godo.HostedAgentSessionStatus { return b.Info.Status }

func (b *AgentSandbox) sandboxID() (string, error) {
	if b.Info.SandboxID == "" {
		return "", errors.New("sandbox: session " + b.Info.SessionID + " has no sandbox yet: call Agent.WaitUntilReady first")
	}
	return b.Info.SandboxID, nil
}

// SandboxInfo reads the sandbox record. The sandbox API. For the session
// record use Agent.Refresh.
func (b *AgentSandbox) SandboxInfo(ctx context.Context) (*godo.Sandbox, error) {
	id, err := b.sandboxID()
	if err != nil {
		return nil, err
	}
	info, _, err := b.client.API.Sandboxes.Get(ctx, id)
	return info, err
}

// IsRunning reports whether the sandbox is running right now. The sandbox API.
func (b *AgentSandbox) IsRunning(ctx context.Context) (bool, error) {
	info, err := b.SandboxInfo(ctx)
	if err != nil {
		return false, err
	}
	return info.State == godo.SandboxStateRunning, nil
}

// Pause pauses the sandbox. The sandbox API. Agent.Pause pauses the session.
func (b *AgentSandbox) Pause(ctx context.Context) error {
	id, err := b.sandboxID()
	if err != nil {
		return err
	}
	_, _, err = b.client.API.Sandboxes.Pause(ctx, id)
	return err
}

// Resume resumes a paused sandbox. The sandbox API.
func (b *AgentSandbox) Resume(ctx context.Context) error {
	id, err := b.sandboxID()
	if err != nil {
		return err
	}
	_, _, err = b.client.API.Sandboxes.Resume(ctx, id)
	return err
}

// CreateSnapshot starts a snapshot of the sandbox. The sandbox API. Call
// WaitUntilReady on the result before relying on it.
func (b *AgentSandbox) CreateSnapshot(ctx context.Context, params *SnapshotParams) (*Snapshot, error) {
	id, err := b.sandboxID()
	if err != nil {
		return nil, err
	}
	return createSnapshot(ctx, b.client, id, params)
}

// Kill deletes the agent sandbox for good. It is the one call that goes to
// the harness API instead of the sandbox API: it destroys the session, which
// deletes its sandbox and the config saved for its manifest, and revokes the
// managed key. Deleting only the sandbox would leave the session and the key
// behind. It reports false, with no error, when the session is already gone.
func (b *AgentSandbox) Kill(ctx context.Context) (bool, error) {
	err := b.Agent.Destroy(ctx)
	if err == nil {
		return true, nil
	}
	if !IsNotFound(err) {
		return false, err
	}
	// Already gone. Still remove the saved config, so the managed key is revoked.
	return false, b.Agent.deleteOwnConfig(ctx)
}

// DeleteOptions are the options for Delete.
type DeleteOptions struct {
	// PurgeHistory is refused: no API purges a session's records yet.
	PurgeHistory bool
}

// Delete is Kill with the spec's options.
func (b *AgentSandbox) Delete(ctx context.Context, opts *DeleteOptions) (bool, error) {
	if opts != nil && opts.PurgeHistory {
		return false, unsupported("Delete: PurgeHistory is not supported: no API purges a session's records yet")
	}
	return b.Kill(ctx)
}
