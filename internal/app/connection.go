// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"thaw/internal/fnmeta"
	"thaw/internal/logger"
	"thaw/internal/snowflake"
)

// ConnectionChangedPayload is broadcast on "connection:changed" whenever the
// shared Snowflake connection connects or disconnects so every open window
// stays in sync. Sensitive credential fields are always stripped from Params.
type ConnectionChangedPayload struct {
	Connected bool                     `json:"connected"`
	Params    *snowflake.ConnectParams `json:"params,omitempty"`
}

func sanitizeConnectParams(p *snowflake.ConnectParams) *snowflake.ConnectParams {
	if p == nil {
		return nil
	}
	cp := *p
	cp.Password = ""
	cp.Passcode = ""
	cp.PrivateKeyPassphrase = ""
	cp.Token = ""
	cp.OAuthClientSecret = ""
	cp.ProxyPassword = ""
	return &cp
}

// ConnectionService exposes Snowflake connection lifecycle, per-tab session
// management, session context/parameters, Snowflake CLI profile CRUD, and
// interactive MFA passcode submission as a Wails-bound service.
type ConnectionService struct {
	app *App

	cancelConnectMu  sync.Mutex
	cancelConnect    context.CancelFunc
	cancelConnectSeq uint64

	// Pending interactive MFA-code prompts, keyed by request id. promptMFACode
	// registers a response channel and emits "mfa:prompt-code"; SubmitMFACode
	// delivers the user's code back. See mfaprompt.go and issue #804.
	mfaPromptsMu sync.Mutex
	mfaPrompts   map[string]chan string
	mfaPromptSeq atomic.Uint64

	// Optional test hooks (nil in production).
	newClientFn   func(context.Context, snowflake.ConnectParams, ...snowflake.ClientOption) (*snowflake.Client, error)
	closeClientFn func(*snowflake.Client)
}

// NewConnectionService creates a ConnectionService backed by app.
func NewConnectionService(app *App) *ConnectionService {
	return &ConnectionService{app: app}
}

// InitTabSession eagerly opens a dedicated Snowflake connection for the given
// tab ID.  Calling this after Connect ensures the tab session exists before the
// first query runs; subsequent calls for the same ID are no-ops.
func (s *ConnectionService) InitTabSession(tabId string) error {
	_, err := s.app.getOrInitTabSession(tabId)
	return err
}

// CloseTabSession cancels any in-flight query and closes the Snowflake
// connection for the given tab, then removes it from the session map.
// It is a no-op when no session exists for tabId.
func (s *ConnectionService) CloseTabSession(tabId string) {
	if s.app.windowMgr != nil {
		s.app.windowMgr.removeTab(tabId)
	}
	val, ok := s.app.tabSessions.LoadAndDelete(tabId)
	if !ok {
		s.app.evictedContexts.Delete(tabId)
		return
	}
	ts := val.(*tabSession)
	ts.queryMu.Lock()
	if ts.queryCancelFunc != nil {
		ts.queryCancelFunc()
	}
	ts.queryMu.Unlock()
	if !ts.shared {
		go ts.client.Close() //nolint:errcheck
	}
	s.app.evictedContexts.Delete(tabId)
	s.app.notifyTrayStateChanged()
}

func (s *ConnectionService) beginCancelableConnect() (context.Context, func()) {
	parentCtx := s.app.ctx
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(parentCtx)
	s.cancelConnectMu.Lock()
	s.cancelConnectSeq++
	seq := s.cancelConnectSeq
	s.cancelConnect = cancel
	s.cancelConnectMu.Unlock()
	return ctx, func() {
		cancel()
		s.cancelConnectMu.Lock()
		if s.cancelConnectSeq == seq {
			s.cancelConnect = nil
		}
		s.cancelConnectMu.Unlock()
	}
}

func (s *ConnectionService) dialClient(ctx context.Context, params snowflake.ConnectParams) (*snowflake.Client, error) {
	fn := s.newClientFn
	if fn == nil {
		fn = snowflake.NewClient
	}
	return fn(ctx, params, snowflake.WithPasscodePrompt(s.promptMFACodeFor(params.User, params.Account)))
}

// Connect opens a Snowflake connection with the provided parameters.
// It can be interrupted by calling CancelConnect.
func (s *ConnectionService) Connect(params snowflake.ConnectParams) error {
	ctx, cleanup := s.beginCancelableConnect()
	defer cleanup()

	logger.L.Info("connecting to Snowflake", "account", params.Account, "user", params.User, "authenticator", params.Authenticator)
	client, err := s.dialClient(ctx, params)
	if err != nil {
		if ctx.Err() != nil {
			logger.L.Info("connection canceled by user")
			return fmt.Errorf("connection canceled")
		}
		logger.L.Error("connection failed", "account", params.Account, "err", err)
		return err
	}
	// Wire the query-log hook on the shared client so internal queries
	// (object listing, DDL fetching, session setup) are captured. Set it before
	// publishing the client below so tab sessions that snapshot it inherit the
	// hook and never observe it half-initialized.
	client.OnQuery = func(ctx context.Context, sql, qid string, err error, dur time.Duration) {
		if s.app.querySvc != nil {
			s.app.querySvc.recordInternalQuery(ctx, sql, qid, err, dur)
		}
	}

	s.publishConnection(client, params)

	logger.L.Info("connected", "account", params.Account, "user", params.User)

	// Warn the active window when Snowflake assigned no default warehouse so
	// the user can pick one up front instead of hitting 000606 on their first
	// query, report, or metadata view. See issue #1108.
	if client.HasCheckedEmptyWarehouse() {
		s.app.emitToActiveWindow("session:no-warehouse-on-connect")
	}

	// Refresh the function metadata cache in the background.
	if s.app.fnStore != nil {
		go func() {
			if err := fnmeta.SyncFromSnowflake(s.app.fctx(FeatureSQLEditor), client, s.app.fnStore); err != nil {
				logger.L.Warn("fnmeta: background sync failed", "err", err)
			}
		}()
	}

	// Nudge the user (once) to enable account-level MFA-token caching when it's
	// off. Gated to the dedicated username_password_mfa authenticator on purpose:
	// the driver only requests/reuses a cached MFA token for that authenticator,
	// so ALLOW_CLIENT_MFA_CACHING does nothing for plain password + TOTP auth
	// (those users are steered toward the MFA authenticator / key-pair by the
	// prominent connect-dialog warning instead). Best-effort and backgrounded so
	// it never delays connect; checked here so non-MFA connects don't spin a
	// goroutine. See issue #804.
	if snowflake.IsMFAAuthenticator(params.Authenticator) {
		go s.maybeHintMFACaching(client)
	}

	return nil
}

// publishConnection atomically installs client/params and — when replacing an
// existing live connection — tears down every previous tab session while
// holding tabSessionInitMu.
//
// Lock ordering invariant: tabSessionInitMu is always acquired BEFORE connMu
// (matching getOrInitTabSession). Publishing the new client first and draining
// tabSessions under tabSessionInitMu guarantees:
//   - any getOrInitTabSession already in flight finishes and stores its old-account
//     session before we acquire tabSessionInitMu, so our drain closes it;
//   - any getOrInitTabSession arriving concurrently blocks until after the new
//     client/params are published and the drain finishes, so it always connects
//     to the new account.
func (s *ConnectionService) publishConnection(client *snowflake.Client, params snowflake.ConnectParams) {
	tabSessionInitMu.Lock()
	s.app.connMu.Lock()
	prevClient := s.app.client
	s.app.client = client
	s.app.connectParams = &params
	s.app.connMu.Unlock()

	var oldSessions []*tabSession
	if prevClient != nil {
		var tabIds []string
		s.app.tabSessions.Range(func(key, _ any) bool {
			tabIds = append(tabIds, key.(string))
			return true
		})
		for _, tid := range tabIds {
			if val, ok := s.app.tabSessions.LoadAndDelete(tid); ok {
				oldSessions = append(oldSessions, val.(*tabSession))
			}
		}
		s.app.evictedContexts.Range(func(key, _ any) bool {
			s.app.evictedContexts.Delete(key)
			return true
		})
	}
	tabSessionInitMu.Unlock()

	if prevClient != nil {
		if s.app.mcpManager != nil {
			s.app.mcpManager.StopAll()
		}
		for _, ts := range oldSessions {
			ts.queryMu.Lock()
			cancel := ts.queryCancelFunc
			ts.queryMu.Unlock()
			if cancel != nil {
				cancel()
			}
			if !ts.shared && ts.client != nil {
				s.closeClientAsync(ts.client)
			}
		}
		if s.app.querySvc != nil {
			s.app.querySvc.clearOnDisconnect()
		}
		if prevClient != client {
			s.closeClientAsync(prevClient)
		}
	}

	s.app.applyFeatureFlagExclusions()

	// Ungrey the connection-dependent native menu items. Deliberately after the
	// error/cancel returns in Connect, so a failed or canceled connect enables nothing.
	if s.app.setMenuConnected != nil {
		s.app.setMenuConnected(true)
	}
	// Broadcast connection state so every open window updates its toolbar/sidebar.
	s.app.emit("connection:changed", ConnectionChangedPayload{
		Connected: true,
		Params:    sanitizeConnectParams(&params),
	})
	s.app.notifyTrayConnectionChanged(true)
}

func (s *ConnectionService) closeClientAsync(c *snowflake.Client) {
	if c == nil {
		return
	}
	if s.closeClientFn != nil {
		s.closeClientFn(c)
		return
	}
	go c.Close() //nolint:errcheck
}

// maybeHintMFACaching emits the "mfa:enable-caching-hint" event when the account's
// ALLOW_CLIENT_MFA_CACHING parameter is confirmed disabled. It stays silent when
// caching is already on or when the value can't be read (so it only nudges on a
// confirmed-off account). Call only for MFA connections. See issue #804.
func (s *ConnectionService) maybeHintMFACaching(client *snowflake.Client) {
	if client == nil {
		return
	}
	status := client.GetMFACachingEnabled(s.app.fctx(FeatureSessionSetup))
	if status.Known && !status.Enabled {
		s.app.emitToActiveWindow("mfa:enable-caching-hint")
	}
}

// TestConnection opens a Snowflake connection with the provided parameters,
// verifies it, and closes it immediately without publishing it as the active
// connection or disturbing any existing session. It can be interrupted by
// calling CancelConnect.
func (s *ConnectionService) TestConnection(params snowflake.ConnectParams) error {
	ctx, cleanup := s.beginCancelableConnect()
	defer cleanup()

	logger.L.Info("testing Snowflake connection", "account", params.Account, "user", params.User, "authenticator", params.Authenticator)
	client, err := s.dialClient(ctx, params)
	if err != nil {
		if ctx.Err() != nil {
			logger.L.Info("connection test canceled by user")
			return fmt.Errorf("connection test canceled")
		}
		logger.L.Error("connection test failed", "account", params.Account, "err", err)
		return err
	}
	if client != nil {
		if s.closeClientFn != nil {
			s.closeClientFn(client)
		} else {
			_ = client.Close()
		}
	}
	logger.L.Info("connection test succeeded", "account", params.Account, "user", params.User)
	return nil
}

// CancelConnect aborts an in-progress Connect or TestConnection call.
func (s *ConnectionService) CancelConnect() {
	s.cancelConnectMu.Lock()
	cancel := s.cancelConnect
	s.cancelConnectMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Disconnect closes the active Snowflake connection and all per-tab sessions.
func (s *ConnectionService) Disconnect() error {
	// Stop all MCP sessions — they hold their own clients bound to this
	// connection and must not outlive it.
	if s.app.mcpManager != nil {
		s.app.mcpManager.StopAll()
	}

	// Clear client/params and drain tabSessions under tabSessionInitMu (same
	// lock order as getOrInitTabSession: tabSessionInitMu -> connMu) so an
	// in-flight tab-session init cannot store an orphaned session after
	// Disconnect returns.
	tabSessionInitMu.Lock()
	s.app.connMu.Lock()
	client := s.app.client
	s.app.client = nil
	s.app.connectParams = nil
	s.app.connMu.Unlock()

	var oldSessions []*tabSession
	var tabIds []string
	s.app.tabSessions.Range(func(key, _ any) bool {
		tabIds = append(tabIds, key.(string))
		return true
	})
	for _, tid := range tabIds {
		if val, ok := s.app.tabSessions.LoadAndDelete(tid); ok {
			oldSessions = append(oldSessions, val.(*tabSession))
		}
	}
	s.app.evictedContexts.Range(func(key, _ any) bool {
		s.app.evictedContexts.Delete(key)
		return true
	})
	tabSessionInitMu.Unlock()

	for _, ts := range oldSessions {
		ts.queryMu.Lock()
		cancel := ts.queryCancelFunc
		ts.queryMu.Unlock()
		if cancel != nil {
			cancel()
		}
		if !ts.shared && ts.client != nil {
			go ts.client.Close() //nolint:errcheck
		}
	}

	// Clear the session query log on disconnect and notify the frontend so it
	// drops stale entries (the component may still be mounted).
	if s.app.querySvc != nil {
		s.app.querySvc.clearOnDisconnect()
	}

	// Grey out the connection-dependent native menu items again.
	if s.app.setMenuConnected != nil {
		s.app.setMenuConnected(false)
	}
	// Broadcast disconnection so secondary windows immediately clear connection state.
	s.app.emit("connection:changed", ConnectionChangedPayload{Connected: false})
	s.app.notifyTrayConnectionChanged(false)

	if client == nil {
		return nil
	}
	return client.Close()
}

// IsConnected returns true when a Snowflake connection is active.
func (s *ConnectionService) IsConnected() bool {
	client := s.app.currentClient()
	return client != nil && client.IsAlive()
}

// GetConnectionInfo returns the live shared connection status and non-secret
// connection parameters so newly opened windows can hydrate immediately.
func (s *ConnectionService) GetConnectionInfo() ConnectionChangedPayload {
	client := s.app.currentClient()
	if client == nil || !client.IsAlive() {
		return ConnectionChangedPayload{Connected: false}
	}
	return ConnectionChangedPayload{
		Connected: true,
		Params:    sanitizeConnectParams(s.app.currentConnectParams()),
	}
}
