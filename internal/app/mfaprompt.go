// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"fmt"
	"strconv"
	"time"
)

// MFAPromptPayload is the Wails event payload for "mfa:prompt-code", emitted
// when a passcode-authenticated MFA session must re-login and needs a fresh
// one-time passcode from the user.
type MFAPromptPayload struct {
	RequestID string `json:"requestId"`
	User      string `json:"user"`
	Account   string `json:"account"`
}

// mfaPromptTimeout bounds how long a re-login waits for the user to enter a fresh
// one-time code. Generous enough to open an authenticator app, short enough that
// a forgotten prompt doesn't pin the connection indefinitely.
const mfaPromptTimeout = 2 * time.Minute

// promptMFACode asks the frontend for a fresh one-time MFA passcode and blocks
// until the user submits one, cancels, the request times out, or ctx is
// canceled. It is wired into the snowflake client (via WithPasscodePrompt) and
// invoked when a passcode-authenticated session must re-login — its lone pooled
// connection was lost and the original single-use code is spent. Serialized by
// the client's login gate, so at most one prompt is outstanding per account+user.
func (s *ConnectionService) promptMFACode(ctx context.Context) (string, error) {
	var user, account string
	if p := s.app.currentConnectParams(); p != nil {
		user, account = p.User, p.Account
	}
	return s.promptMFACodeWith(ctx, user, account)
}

// promptMFACodeFor returns a passcode prompt callback bound to a specific
// user/account pair, used by Connect and TestConnection where the target
// credentials may not yet be (or must not become) the app's active connection.
func (s *ConnectionService) promptMFACodeFor(user, account string) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		return s.promptMFACodeWith(ctx, user, account)
	}
}

func (s *ConnectionService) promptMFACodeWith(ctx context.Context, user, account string) (string, error) {
	id := strconv.FormatUint(s.mfaPromptSeq.Add(1), 10)
	ch := make(chan string, 1)

	s.mfaPromptsMu.Lock()
	if s.mfaPrompts == nil {
		s.mfaPrompts = make(map[string]chan string)
	}
	s.mfaPrompts[id] = ch
	s.mfaPromptsMu.Unlock()
	defer func() {
		s.mfaPromptsMu.Lock()
		delete(s.mfaPrompts, id)
		s.mfaPromptsMu.Unlock()
	}()

	s.app.emitToActiveWindow("mfa:prompt-code", MFAPromptPayload{
		RequestID: id,
		User:      user,
		Account:   account,
	})

	timer := time.NewTimer(mfaPromptTimeout)
	defer timer.Stop()
	select {
	case code := <-ch:
		if code == "" {
			return "", fmt.Errorf("MFA code entry canceled")
		}
		return code, nil
	case <-timer.C:
		s.app.emit("mfa:prompt-close", id)
		return "", fmt.Errorf("timed out waiting for a new MFA code")
	case <-ctx.Done():
		s.app.emit("mfa:prompt-close", id)
		return "", ctx.Err()
	}
}

// SubmitMFACode delivers a one-time MFA passcode the user entered in response to
// an "mfa:prompt-code" event. An empty code signals cancellation. Unknown or
// already-resolved request ids are ignored (e.g. a late submit after timeout).
func (s *ConnectionService) SubmitMFACode(requestID, code string) {
	s.mfaPromptsMu.Lock()
	ch := s.mfaPrompts[requestID]
	s.mfaPromptsMu.Unlock()
	if ch == nil {
		return
	}
	// Non-blocking: the channel is buffered (cap 1) and each id is delivered once.
	select {
	case ch <- code:
	default:
	}
}
