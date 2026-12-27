package meja

import (
	"context"
	"os/exec"
	"syscall"

	"github.com/husniadil/olympus/backend"
)

// Attach prepares an attach client for the engine to run inside a PTY.
//
// The command is returned rather than run: the PTY, the signal handling and the
// terminal restore of §8.2 belong to one shared engine, not to each backend.
func (m *Meja) Attach(ctx context.Context, target string, spec backend.AttachSpec) (backend.Attachment, error) {
	// Checked here so an attach onto nothing fails as not-found rather than as
	// whatever the client happens to print.
	if state := m.Probe(ctx, target); state != backend.StatePresent {
		if state == backend.StateAbsent {
			return backend.Attachment{}, backend.Errorf(backend.CodeSessionNotFound, "no session %s", target)
		}
		return backend.Attachment{}, backend.Errorf(backend.CodeBackendUnavailable, "cannot reach meja to attach %s", target)
	}

	cmd := exec.CommandContext(ctx, "meja", append(m.addressing(), "attach", "-t", target)...)
	cmd.Env = attachEnv()
	// A cancelled context asks the client to leave, as endClient does.
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = clientExit
	attachment := backend.Attachment{Cmd: cmd}
	if spec.Role == backend.RoleViewer {
		// meja has no read-only client. Dropping input silently would be worse
		// than saying so: a watcher who believes they cannot type, and can,
		// will eventually type into somebody else's session (§8.7).
		return backend.Attachment{}, backend.Errorf(backend.CodeUnsupported,
			"meja has no read-only client, so a viewer attach cannot be made passive")
	}
	// meja keeps one client per session, and a new one ends the last itself
	// (§8.4). So superseding needs nothing, and keeping the others is what
	// cannot be done.
	if !spec.Supersede {
		attachment.Notices = append(attachment.Notices, keepOthersNotice)
	}
	return attachment, nil
}

const keepOthersNotice = "meja keeps one client per session, so --keep-others cannot be honored here: this attach ends any client already on it"
