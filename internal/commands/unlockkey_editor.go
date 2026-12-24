package commands

// The editor's half of the SSH unlock key: credentialAdmin's unlock methods.
// Each rides the function the matching verb uses -- checkUnlockKeyFor,
// planUnlockKeySet, writeUnlockKeySet, writeUnlockKeyUnset -- held to the
// editor's drift baseline exactly as Set and Rekey are. What differs is
// only where the agent work runs: off the editor's update loop, ended by a
// context the editor's page owns.

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/pjlsergeant/byre/internal/configui"
	"github.com/pjlsergeant/byre/internal/credentials"
)

func (a *credentialAdmin) Unlock() (configui.UnlockState, error) {
	f, err := readCredTarget(a.t)
	if err != nil {
		return configui.UnlockState{}, err
	}
	st := configui.UnlockState{Block: f.hasBlock}
	if !f.hasBlock {
		return st, nil
	}
	st.Key, st.HasKey = f.block.UnlockKey, f.block.HasUnlockKey
	if f.block.UnlockKeyDiagnostic != "" {
		st.Diagnostic = unlockKeyDiagnosticLine(a.t.file, f.block.UnlockKeyDiagnostic)
	}
	return st, nil
}

func (a *credentialAdmin) UnlockDisclosure() string { return unlockKeyWholeFileDisclosure(a.t) }

func (a *credentialAdmin) UnlockKeyAbove() (credentials.UnlockKey, string, bool) {
	return unlockKeyAbove(a.t)
}

func (a *credentialAdmin) ProbeAgent() error {
	sess, err := openAgentSession()
	if err != nil {
		return err
	}
	sess.close()
	return nil
}

// quietStreams is the verbs' Streams with the progress lines dropped: the
// editor's page says what it is waiting for itself, and a line written to
// the terminal under a running TUI would tear its frame.
func (a *credentialAdmin) quietStreams() Streams {
	s := a.s
	s.Err = io.Discard
	return s
}

// agentSessionFor opens the agent and ties the session to ctx: when ctx
// ends the connection closes, so a request in flight returns at once and
// its answer is never read. stop releases the watch.
func agentSessionFor(ctx context.Context) (*agentSession, func(), error) {
	sess, err := openAgentSession()
	if err != nil {
		return nil, nil, err
	}
	if ctx.Err() != nil {
		sess.close()
		return nil, nil, ctx.Err()
	}
	// The watch closes the connection it captured, never the session
	// itself: the session's own fields belong to the goroutine making the
	// requests.
	conn := sess.conn
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			conn.Close()
		case <-done:
		}
	}()
	return sess, func() { close(done); sess.close() }, nil
}

// errUnlockCancelled is an agent wait the user ended: nothing was written.
var errUnlockCancelled = errors.New("cancelled — nothing was written")

// cancelled reports ctx's end as the cancellation it is, whatever error the
// closed connection produced on the way.
func cancelled(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return errUnlockCancelled
	}
	return err
}

func (a *credentialAdmin) CheckUnlockKey(ctx context.Context, key credentials.UnlockKey) (configui.CheckedUnlockKey, error) {
	sess, stop, err := agentSessionFor(ctx)
	if err != nil {
		return nil, cancelled(ctx, agentUnreachable(err))
	}
	defer stop()
	c, err := checkUnlockKeyFor(a.quietStreams(), sess, key)
	if err := cancelled(ctx, err); err != nil {
		return nil, err
	}
	return c, nil
}

func (a *credentialAdmin) PlanUnlockKey(ctx context.Context, key credentials.UnlockKey, base configui.CredentialBase) (configui.UnlockKeyPlan, error) {
	f, err := a.editorBase(base)
	if err != nil {
		return nil, err
	}
	if !f.hasBlock {
		return nil, fmt.Errorf("%s (%s) has no [credentials] block yet — its first credential can be locked to the key instead", a.t.label, a.t.path)
	}
	sess, stop, err := agentSessionFor(ctx)
	if err != nil {
		return nil, cancelled(ctx, agentUnreachable(err))
	}
	defer stop()
	p, err := planUnlockKeySet(a.quietStreams(), sess, a.t, f, key, func(string, ...any) {})
	if err := cancelled(ctx, err); err != nil {
		return nil, err
	}
	return p, nil
}

// agentUnreachable is openAgentSession's refusal with what was written.
func agentUnreachable(err error) error {
	return fmt.Errorf("%v — nothing was written", err)
}

func (a *credentialAdmin) SetUnlockKey(plan configui.UnlockKeyPlan, current string, base configui.CredentialBase) (configui.CredentialResult, error) {
	p, ok := plan.(*unlockKeySetPlan)
	if !ok || p == nil {
		return configui.CredentialResult{}, errors.New("no SSH unlock key plan from this editor's credential path — nothing was written")
	}
	f, err := a.editorBase(base)
	if err != nil {
		return configui.CredentialResult{}, err
	}
	// The plan opened the identity it read; a file that moved since then
	// is a different file, whatever its baseline says now.
	if !sameCredFileState(f.raw, f.readErr, p.f.raw, p.f.readErr) {
		return configui.CredentialResult{}, errEditorCredentialDrift
	}
	if p.inForce {
		return configui.CredentialResult{}, fmt.Errorf("the %s (%s) already unlocks with SSH key %s — nothing to write", a.t.label, a.t.path, p.key.Fingerprint())
	}
	if p.id == nil {
		if err := p.openWith(a.t, current); err != nil {
			return configui.CredentialResult{}, err
		}
	}
	after, err := writeUnlockKeySet(a.s, a.t, p)
	if err != nil {
		return configui.CredentialResult{}, editorDrift(err)
	}
	return configui.CredentialResult{File: after}, nil
}

func (a *credentialAdmin) UnsetUnlockKey(base configui.CredentialBase) (configui.CredentialResult, error) {
	f, err := a.editorBase(base)
	if err != nil {
		return configui.CredentialResult{}, err
	}
	if !f.hasBlock || !f.block.UnlockKeyPresent {
		return configui.CredentialResult{}, fmt.Errorf("the %s (%s) names no SSH unlock key — nothing to remove", a.t.label, a.t.path)
	}
	after, err := writeUnlockKeyUnset(a.s, a.t, f)
	if err != nil {
		return configui.CredentialResult{}, editorDrift(err)
	}
	return configui.CredentialResult{File: after}, nil
}

func (a *credentialAdmin) RekeyCurrent(ctx context.Context, base configui.CredentialBase) (configui.CheckedUnlockKey, []string, error) {
	f, err := a.editorBase(base)
	if err != nil {
		return nil, nil, err
	}
	if !f.hasBlock || !f.block.HasUnlockKey {
		return nil, nil, nil
	}
	var notes []string
	say := func(format string, args ...any) { notes = append(notes, fmt.Sprintf(format, dataArgs(args)...)) }
	sess, stop, err := agentSessionFor(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, errUnlockCancelled
		}
		say("%v — type the current passphrase instead.", err)
		return nil, notes, nil
	}
	defer stop()
	c, err := rekeyCurrentFromAgent(sess, a.t, f, say)
	if err := cancelled(ctx, err); err != nil {
		return nil, nil, err
	}
	if c == nil {
		return nil, notes, nil
	}
	return c, notes, nil
}

func (a *credentialAdmin) RekeyWithKey(current configui.CheckedUnlockKey, newPw string, base configui.CredentialBase) (configui.CredentialResult, error) {
	c, ok := current.(*checkedUnlockKey)
	if !ok || c == nil {
		return configui.CredentialResult{}, errors.New("no current passphrase from this editor's credential path — nothing was written")
	}
	return a.Rekey(c.passphrase, newPw, base)
}
