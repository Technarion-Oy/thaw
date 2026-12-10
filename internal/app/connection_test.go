// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"thaw/internal/snowflake"
)

func TestConnectionServiceTestConnectionSuccessLeavesActiveUntouched(t *testing.T) {
	a := NewApp("", "")
	s := a.connectionSvc

	activeClient := &snowflake.Client{}
	activeParams := &snowflake.ConnectParams{Account: "prod-acct", User: "prod-user"}
	a.client = activeClient
	a.connectParams = activeParams
	a.tabSessions.Store("tab-1", &tabSession{client: activeClient, shared: true})

	menuToggled := false
	a.setMenuConnected = func(bool) { menuToggled = true }

	testClient := &snowflake.Client{}
	var closed []*snowflake.Client
	var dialedParams snowflake.ConnectParams
	s.newClientFn = func(_ context.Context, p snowflake.ConnectParams, _ ...snowflake.ClientOption) (*snowflake.Client, error) {
		dialedParams = p
		return testClient, nil
	}
	s.closeClientFn = func(c *snowflake.Client) {
		closed = append(closed, c)
	}

	testParams := snowflake.ConnectParams{Account: "dev-acct", User: "dev-user", Authenticator: "snowflake_jwt"}
	if err := s.TestConnection(testParams); err != nil {
		t.Fatalf("TestConnection() returned unexpected error: %v", err)
	}

	if dialedParams.Account != "dev-acct" || dialedParams.User != "dev-user" {
		t.Errorf("dialed params = (%q, %q), want (dev-acct, dev-user)", dialedParams.Account, dialedParams.User)
	}
	if len(closed) != 1 || closed[0] != testClient {
		t.Fatalf("closed clients = %v, want only testClient", closed)
	}
	if a.currentClient() != activeClient {
		t.Error("active client was modified by TestConnection")
	}
	if got := a.currentConnectParams(); got != activeParams {
		t.Errorf("active connectParams = %v, want %v", got, activeParams)
	}
	if _, ok := a.tabSessions.Load("tab-1"); !ok {
		t.Error("existing tab session was removed by TestConnection")
	}
	if menuToggled {
		t.Error("setMenuConnected was called during TestConnection")
	}
}

func TestConnectionServiceTestConnectionErrorLeavesActiveUntouched(t *testing.T) {
	a := NewApp("", "")
	s := a.connectionSvc

	activeClient := &snowflake.Client{}
	a.client = activeClient

	wantErr := errors.New("390100 (08004): Incorrect username or password")
	s.newClientFn = func(_ context.Context, _ snowflake.ConnectParams, _ ...snowflake.ClientOption) (*snowflake.Client, error) {
		return nil, wantErr
	}

	err := s.TestConnection(snowflake.ConnectParams{Account: "bad-acct", User: "bad-user"})
	if !errors.Is(err, wantErr) {
		t.Fatalf("TestConnection() err = %v, want %v", err, wantErr)
	}
	if a.currentClient() != activeClient {
		t.Error("active client was modified on TestConnection failure")
	}
}

func TestConnectionServiceTestConnectionCancel(t *testing.T) {
	a := NewApp("", "")
	s := a.connectionSvc

	started := make(chan struct{})
	s.newClientFn = func(ctx context.Context, _ snowflake.ConnectParams, _ ...snowflake.ClientOption) (*snowflake.Client, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}

	var (
		wg  sync.WaitGroup
		err error
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		err = s.TestConnection(snowflake.ConnectParams{Account: "slow-acct", User: "user"})
	}()

	<-started
	s.CancelConnect()
	wg.Wait()

	if err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("TestConnection() after CancelConnect err = %v, want canceled error", err)
	}
}

func TestConnectionServicePromptMFACodeForUsesTargetParams(t *testing.T) {
	a := NewApp("", "")
	s := a.connectionSvc
	a.connectParams = &snowflake.ConnectParams{Account: "active-acct", User: "active-user"}

	prompt := s.promptMFACodeFor("test-user", "test-acct")

	done := make(chan struct{})
	var (
		code string
		err  error
	)
	go func() {
		defer close(done)
		code, err = prompt(context.Background())
	}()

	// Wait for the prompt to register and deliver a code.
	var reqID string
	for reqID == "" {
		s.mfaPromptsMu.Lock()
		for id := range s.mfaPrompts {
			reqID = id
		}
		s.mfaPromptsMu.Unlock()
	}
	s.SubmitMFACode(reqID, "654321")
	<-done

	if err != nil {
		t.Fatalf("prompt returned error: %v", err)
	}
	if code != "654321" {
		t.Errorf("code = %q, want 654321", code)
	}
}
