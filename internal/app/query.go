// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	sf "github.com/snowflakedb/gosnowflake/v2"

	"thaw/internal/apperrors"
	"thaw/internal/logger"
	"thaw/internal/queryhistory"
	"thaw/internal/querylog"
	"thaw/internal/queryprofile"
	"thaw/internal/snowflake"
)

// QueryService exposes SQL query execution, cancellation, EXPLAIN / operator
// stats, query history, and the session query log as a Wails-bound service.
type QueryService struct {
	app      *App
	queryLog *querylog.Log
}

// NewQueryService creates a QueryService backed by app with an initialized
// session query log.
func NewQueryService(app *App) *QueryService {
	return &QueryService{
		app:      app,
		queryLog: querylog.New(),
	}
}

// recordInternalQuery is invoked by the shared Snowflake client's OnQuery hook
// for every statement executed on the shared or tab clients. It forwards to
// persistent file logging (independent of the in-memory log) and records
// internal queries into the session query log when enabled.
func (s *QueryService) recordInternalQuery(ctx context.Context, sql, qid string, err error, dur time.Duration) {
	src := querylog.GetSource(ctx)
	// File logging of executed SQL is independent of the in-memory query
	// log: it is governed solely by LogPrefs and writes to thaw.log.
	if s.app.settingsSvc != nil {
		s.app.settingsSvc.maybeFileLogQuery(src, sql, qid, err, dur)
	}
	if !s.queryLog.IsEnabled() {
		return
	}
	if src == querylog.SourceUser {
		return // user queries are tracked separately with RUNNING→final status
	}
	status := querylog.StatusSuccess
	var errMsg string
	if err != nil {
		status = querylog.StatusFail
		errMsg = err.Error()
	}
	entry := querylog.Entry{
		Timestamp:  time.Now(),
		SQL:        sql,
		QueryID:    qid,
		Status:     status,
		DurationMs: dur.Milliseconds(),
		Error:      errMsg,
		Source:     querylog.SourceInternal,
		Feature:    querylog.GetFeature(ctx),
		TabID:      querylog.GetTabID(ctx),
	}
	entry.ID = s.queryLog.Record(entry)
	s.app.emit("querylog:entry", entry)
}

// clearOnDisconnect empties the session query log and notifies the frontend so
// mounted panels drop stale entries from the previous connection.
func (s *QueryService) clearOnDisconnect() {
	s.queryLog.Clear()
	s.app.emit("querylog:cleared")
}

// QueryStatementStartPayload is the Wails event payload for "query:statement-start",
// emitted before each statement in a multi-statement script begins executing.
type QueryStatementStartPayload struct {
	Index int `json:"index"`
	Total int `json:"total"`
}

// QueryStatementQIDPayload is the Wails event payload for "query:statement-qid",
// emitted once Snowflake assigns a query ID to a statement in a multi-statement script.
type QueryStatementQIDPayload struct {
	Index   int    `json:"index"`
	QueryID string `json:"queryID"`
}

// ExecuteQuery runs a SQL statement and returns the result set.
// Used by context-menu shortcuts (e.g. "Select Top 1000"). For the main editor
// flow use StartQuery + WaitForQueryResult to surface the query ID early.
func (s *QueryService) ExecuteQuery(sql string) (*snowflake.QueryResult, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	work := s.app.workNotifier.Begin(WorkMeta{
		Kind: WorkKindQuery,
	})
	qidChan := make(chan string, 1)
	ctx := sf.WithQueryIDChan(s.app.ctx, qidChan)
	ctx = querylog.WithSource(ctx, querylog.SourceUser)

	start := time.Now()
	result, err := client.Execute(ctx, sql)
	dur := time.Since(start)
	work.Finish(WorkOutcome{
		Err:      err,
		Canceled: ctx.Err() != nil || errors.Is(err, context.Canceled),
		Summary:  queryResultSummary(result, err),
	})

	var qid string
	if result != nil {
		select {
		case q := <-qidChan:
			qid = q
			result.QueryID = q
		default:
		}
	}

	// Record the completed query in the session log.
	if s.queryLog.IsEnabled() {
		status := querylog.StatusSuccess
		var errMsg string
		if err != nil {
			if errors.Is(err, context.Canceled) {
				status = querylog.StatusCanceled
			} else {
				status = querylog.StatusFail
				errMsg = err.Error()
			}
		}
		entry := querylog.Entry{
			Timestamp:  start,
			SQL:        sql,
			QueryID:    qid,
			Status:     status,
			DurationMs: dur.Milliseconds(),
			Error:      errMsg,
			Source:     querylog.SourceUser,
			Feature:    FeatureSQLEditor,
		}
		entry.ID = s.queryLog.Record(entry)
		s.app.emit("querylog:entry", entry)
	}

	return result, err
}

// GetQueryOperatorStats runs GET_QUERY_OPERATOR_STATS for the given Snowflake
// query ID and returns the typed execution-plan operator statistics.  The JSON
// object columns (operator_statistics, execution_time_breakdown,
// operator_attributes) are pre-parsed so the frontend receives them as JSON
// objects rather than raw strings.
func (s *QueryService) GetQueryOperatorStats(queryID string) ([]queryprofile.OperatorStat, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return queryprofile.GetOperatorStats(s.app.fctx(FeatureSQLEditor), client, queryID)
}

// RunExplain runs EXPLAIN USING JSON for the provided SQL and returns both
// the parsed plan tree and detected performance issues in a single response.
// Used by the editor context-menu "Explain SQL" action.
func (s *QueryService) RunExplain(tabId string, sql string) (*queryprofile.ExplainResult, error) {
	client := s.app.currentClient()
	if tabId != "" {
		if ts, err := s.app.getOrInitTabSession(tabId); err == nil {
			client = ts.client
		}
	}
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}

	// Use a single pinned connection for the entire explain operation.
	// This ensures that the context sync and the EXPLAIN command share
	// the same session and see the same database/schema context.
	conn, err := client.GetConn(s.app.fctx(FeatureSQLEditor))
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()

	// 1. Sync session context on the pinned connection.
	if _, err := client.GetSessionContextOnConn(s.app.fctx(FeatureSQLEditor), conn); err != nil {
		logger.L.Warn("RunExplain: failed to sync session context", "err", err)
	}

	// 2. Run EXPLAIN on the same pinned connection.
	return queryprofile.RunExplainOnConn(s.app.fctx(FeatureSQLEditor), client, conn, sql)
}

// StartQuery submits a SQL statement and returns the Snowflake query ID as
// soon as Snowflake assigns one.  For queries that need more than one HTTP
// round-trip (slow queries) this returns while execution is still in progress,
// giving the frontend a chance to display the query ID in the loading spinner.
// Call WaitForQueryResult afterwards to obtain the actual rows.
// An in-flight query can be stopped with CancelQuery.
func (s *QueryService) StartQuery(tabId string, sql string) (string, error) {
	ts, err := s.app.getOrInitTabSession(tabId)
	if err != nil {
		return "", err
	}

	// Route per-statement progress events strictly to the window owning tabId.
	var ownerWinID string
	if s.app.windowMgr != nil {
		ownerWinID = s.app.windowMgr.ownerOfTab(tabId)
		if ownerWinID == "" {
			ownerWinID = s.app.windowMgr.activeWindowID()
			s.app.windowMgr.bindTabIfUnowned(ownerWinID, tabId)
		}
	}

	// Create a per-query cancellable context and replace any previous one.
	ctx, cancel := context.WithCancel(s.app.ctx)
	ctx = querylog.WithSource(ctx, querylog.SourceUser)

	// Record a RUNNING entry in the query log before execution begins.
	var logEntryID int
	logStart := time.Now()
	if s.queryLog.IsEnabled() {
		entry := querylog.Entry{
			Timestamp: logStart,
			SQL:       sql,
			Status:    querylog.StatusRunning,
			Source:    querylog.SourceUser,
			Feature:   FeatureSQLEditor,
			TabID:     tabId,
		}
		entry.ID = s.queryLog.Record(entry)
		logEntryID = entry.ID
		s.app.emit("querylog:entry", entry)
	}

	work := s.app.workNotifier.Begin(WorkMeta{
		Kind:     WorkKindQuery,
		WindowID: ownerWinID,
		TabID:    tabId,
	})

	var prevWork *workHandle
	ts.queryMu.Lock()
	if ts.queryCancelFunc != nil {
		ts.queryCancelFunc() // cancel any still-running previous query
	}
	prevWork = ts.queryWorkHandle
	ts.queryCancelFunc = cancel
	ts.queryCancelCtxDone = ctx.Done()
	ts.queryDone = nil // clear stale channel from previous query
	ts.queryID = ""
	ts.queryLogEntryID = logEntryID
	ts.queryLogStart = logStart
	ts.queryWorkHandle = work
	ts.queryMu.Unlock()
	if prevWork != nil {
		prevWork.Finish(WorkOutcome{Canceled: true})
	}

	qidChan := make(chan string, 1)
	ctx = sf.WithQueryIDChan(ctx, qidChan)
	ctx = sf.WithAsyncMode(ctx) // ask Snowflake to return query ID immediately, before results are ready
	done := make(chan struct{})

	// Execute the query in a background goroutine so this method can return
	// as soon as the query ID arrives (before results are ready).
	var wg sync.WaitGroup
	go func() {
		result, err := ts.client.Execute(ctx, sql, func(idx, total int, stmtQidChan <-chan string) {
			// Notify the owning window which statement is about to run.
			if ownerWinID != "" {
				s.app.emitToWindow(ownerWinID, "query:statement-start", QueryStatementStartPayload{
					Index: idx,
					Total: total,
				})
			} else {
				s.app.emitToActiveWindow("query:statement-start", QueryStatementStartPayload{
					Index: idx,
					Total: total,
				})
			}
			// Watch for the per-statement query ID.  The channel is closed
			// by Execute once queryOnConn returns, so this goroutine always
			// terminates without needing ctx.Done().
			wg.Add(1)
			go func(i int, ch <-chan string) {
				defer wg.Done()
				// The gosnowflake driver closes ch after writing the qid, so
				// this select always terminates.  ctx.Done() is a fallback for
				// the rare case where the query is canceled before the driver
				// writes to the channel.
				select {
				case qid := <-ch:
					if qid != "" {
						// Keep ts.queryID up to date so WaitForQueryResult can
						// embed the last statement's query ID in the result.
						ts.queryMu.Lock()
						ts.queryID = qid
						ts.queryMu.Unlock()
						payload := QueryStatementQIDPayload{
							Index:   i,
							QueryID: qid,
						}
						if ownerWinID != "" {
							s.app.emitToWindow(ownerWinID, "query:statement-qid", payload)
						} else {
							s.app.emitToActiveWindow("query:statement-qid", payload)
						}
					}
				case <-ctx.Done():
				}
			}(idx, stmtQidChan)
		})
		// Wait for every per-statement qid goroutine to finish before
		// closing done, so WaitForQueryResult always reads a complete ts.queryID.
		wg.Wait()
		ts.queryMu.Lock()
		ts.queryResult = result
		ts.queryErr = err
		ts.queryMu.Unlock()
		close(done)
		s.app.notifyTrayStateChanged()

		canceled := ctx.Err() != nil || errors.Is(err, context.Canceled)
		work.Finish(WorkOutcome{
			Err:      err,
			Canceled: canceled,
			Summary:  queryResultSummary(result, err),
		})
	}()

	// Block until the driver assigns a query ID (arrives with the first HTTP
	// response), the background goroutine finishes (fast query), or the query
	// is canceled.
	var queryID string
	select {
	case qid := <-qidChan:
		queryID = qid
	case <-done:
		// Fast query: results arrived before our select ran. Drain the channel.
		select {
		case qid := <-qidChan:
			queryID = qid
		default:
		}
	case <-ctx.Done():
		work.Finish(WorkOutcome{Canceled: true})
		return "", ctx.Err()
	}

	ts.queryMu.Lock()
	// For single-statement queries, queryID comes from the outer qidChan
	// (async mode) and should be stored.  For multi-statement queries the
	// outer qidChan never fires (queryID = ""), so we leave ts.queryID as-is:
	// the per-statement qid goroutines (guarded by wg.Wait before close(done))
	// have already written the last statement's query ID into ts.queryID.
	if queryID != "" {
		ts.queryID = queryID
	}
	ts.queryDone = done
	ts.queryMu.Unlock()
	s.app.notifyTrayStateChanged()

	logger.L.Info("query started", "queryID", queryID)
	return queryID, nil
}

// HasRunningQueries reports whether any tab in any open window currently has a
// SQL query in flight. Used by ConnectModal before switching connections so
// running queries in other tabs/windows are never canceled silently.
func (s *QueryService) HasRunningQueries() bool {
	if s.app == nil {
		return false
	}
	return s.app.isQueryRunning()
}

// CancelQuery cancels the query currently in flight for tabId (started by
// StartQuery).  It is a no-op if no query is running for that tab.  In addition
// to canceling the local context, it issues SYSTEM$CANCEL_QUERY so that
// Snowflake stops the query server-side and stops consuming credits.
func (s *QueryService) CancelQuery(tabId string) {
	val, ok := s.app.tabSessions.Load(tabId)
	if !ok {
		return
	}
	ts := val.(*tabSession)
	ts.queryMu.Lock()
	cancel := ts.queryCancelFunc
	queryID := ts.queryID
	ts.queryMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if queryID != "" && ts.client != nil {
		logger.L.Info("canceling query", "queryID", queryID)
		go func() {
			ctx, done := context.WithTimeout(s.app.ctx, 15*time.Second)
			defer done()
			if err := ts.client.CancelSnowflakeQuery(ctx, queryID); err != nil {
				logger.L.Warn("SYSTEM$CANCEL_QUERY failed", "queryID", queryID, "err", err)
			}
		}()
	}
	s.app.notifyTrayStateChanged()
}

// WaitForQueryResult blocks until the query submitted by StartQuery for tabId
// completes and returns the result set with the query ID embedded.
//
// If CancelQuery is called and the background goroutine does not finish within
// a 2-second grace period (e.g. the gosnowflake driver stalls while draining
// Arrow chunks after context cancellation), WaitForQueryResult returns
// context.Canceled immediately so the UI can reset without waiting for the
// driver to recover.  The background goroutine continues running and will clean
// up on its own once the driver eventually releases the connection.
func (s *QueryService) WaitForQueryResult(tabId string) (*snowflake.QueryResult, error) {
	val, ok := s.app.tabSessions.Load(tabId)
	if !ok {
		return nil, fmt.Errorf("no query in progress")
	}
	ts := val.(*tabSession)

	ts.queryMu.Lock()
	done := ts.queryDone
	ctxDone := ts.queryCancelCtxDone
	ts.queryMu.Unlock()

	if done == nil {
		return nil, fmt.Errorf("no query in progress")
	}

	select {
	case <-done:
		// Normal path: background goroutine finished.
	case <-s.app.ctx.Done():
		// App is shutting down.
		return nil, s.app.ctx.Err()
	case <-ctxDone:
		// CancelQuery was called.  Give the driver a short window to respond
		// cleanly (it usually does — the Arrow error is logged before returning).
		select {
		case <-done:
			// Finished in time; fall through to the normal result-read below.
		case <-time.After(2 * time.Second):
			// Driver is stuck (Arrow chunk drain blocked on network I/O).
			// Unblock the UI now; the goroutine will clean up asynchronously.
			logger.L.Warn("query goroutine did not finish after cancellation; unblocking UI")
			ts.queryMu.Lock()
			if ts.queryCancelFunc != nil {
				ts.queryCancelFunc()
				ts.queryCancelFunc = nil
			}
			ts.queryDone = nil
			ts.queryID = ""
			ts.queryCancelCtxDone = nil
			stuckLogID := ts.queryLogEntryID
			stuckLogStart := ts.queryLogStart
			stuckWork := ts.queryWorkHandle
			ts.queryLogEntryID = 0
			ts.queryWorkHandle = nil
			ts.queryMu.Unlock()
			if stuckWork != nil {
				stuckWork.Finish(WorkOutcome{Canceled: true})
			}
			s.app.notifyTrayStateChanged()
			// Update log entry for the stuck-canceled query.
			if stuckLogID > 0 {
				durationMs := time.Since(stuckLogStart).Milliseconds()
				s.queryLog.UpdateStatus(stuckLogID, querylog.StatusCanceled, durationMs, "", "")
				s.app.emit("querylog:update", querylog.UpdatePayload{
					ID:         stuckLogID,
					Status:     querylog.StatusCanceled,
					DurationMs: durationMs,
				})
			}
			return nil, context.Canceled
		}
	}

	ts.queryMu.Lock()
	result := ts.queryResult
	err := ts.queryErr
	// Read queryID after done fires so multi-statement queries get the last
	// per-statement qid (updated by wg-tracked goroutines before close(done)).
	queryID := ts.queryID
	logEntryID := ts.queryLogEntryID
	logStart := ts.queryLogStart
	// Snapshot whether the query was explicitly canceled by the user BEFORE
	// calling queryCancelFunc: the cancel func also closes ctxDone, so
	// checking after cleanup would always report "canceled".
	var wasExplicitlyCancelled bool
	select {
	case <-ctxDone:
		wasExplicitlyCancelled = true
	default:
	}
	// Clean up so a subsequent call does not re-read stale state.
	if ts.queryCancelFunc != nil {
		ts.queryCancelFunc() // no-op if already canceled; ensures context resources are freed
		ts.queryCancelFunc = nil
	}
	ts.queryDone = nil
	ts.queryID = ""
	ts.queryCancelCtxDone = nil
	ts.queryLogEntryID = 0
	ts.queryWorkHandle = nil
	ts.queryMu.Unlock()
	s.app.notifyTrayStateChanged()

	if result != nil && queryID != "" {
		result.QueryID = queryID
	}
	// Backstop: if the query was explicitly canceled (user called CancelQuery)
	// but the driver still returned a driver-level error (e.g. "Object does not
	// exist" from an aborted S3 pre-signed URL), replace it with
	// context.Canceled so the frontend shows "query canceled", not a
	// misleading error message.
	if err != nil && wasExplicitlyCancelled {
		err = context.Canceled
	}
	if err != nil {
		if errors.Is(err, context.Canceled) {
			logger.L.Info("query canceled", "queryID", queryID)
		} else {
			logger.L.Error("query failed", "queryID", queryID, "err", err)
		}
	} else {
		logger.L.Info("query completed", "queryID", queryID)
	}

	// Update the query log entry with the final status.
	if logEntryID > 0 {
		durationMs := time.Since(logStart).Milliseconds()
		var status querylog.Status
		var errMsg string
		if err != nil {
			if errors.Is(err, context.Canceled) {
				status = querylog.StatusCanceled
			} else {
				status = querylog.StatusFail
				errMsg = err.Error()
			}
		} else {
			status = querylog.StatusSuccess
		}
		s.queryLog.UpdateStatus(logEntryID, status, durationMs, errMsg, queryID)
		s.app.emit("querylog:update", querylog.UpdatePayload{
			ID:         logEntryID,
			Status:     status,
			DurationMs: durationMs,
			Error:      errMsg,
			QueryID:    queryID,
		})
	}

	return result, err
}

// GetQueryHistory queries SNOWFLAKE.INFORMATION_SCHEMA.QUERY_HISTORY* table
// functions and returns a slice of QueryHistoryRow ordered by start time desc.
//
//   - filterType:             "session" | "user" | "warehouse" | "all"
//   - sessionID:              non-empty → SESSION_ID => <id> (filterType="session")
//   - userName:               non-empty → USER_NAME => '<name>'
//   - warehouseName:          non-empty → WAREHOUSE_NAME => '<name>'
//   - endTimeStart/End:       RFC3339 strings or "" for no filter
//   - resultLimit:            max rows returned (1–10 000)
//   - includeClientGenerated: include client-generated statements
//   - filters:                extra WHERE-clause filters (execution status, query
//     type, minimum duration, database, schema); a zero value applies none
func (s *QueryService) GetQueryHistory(
	filterType string,
	sessionID string,
	userName string,
	warehouseName string,
	endTimeStart string,
	endTimeEnd string,
	resultLimit int,
	includeClientGenerated bool,
	filters queryhistory.QueryHistoryFilters,
) ([]queryhistory.QueryHistoryRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return queryhistory.GetQueryHistory(s.app.fctx(FeatureSQLEditor), client, filterType, sessionID, userName, warehouseName, endTimeStart, endTimeEnd, resultLimit, includeClientGenerated, filters)
}

func queryResultSummary(result *snowflake.QueryResult, err error) string {
	if err != nil || result == nil {
		return ""
	}
	if n := len(result.Rows); n > 0 {
		if n == 1 {
			return "1 row"
		}
		return formatIntCommas(n) + " rows"
	}
	if result.RowsAffected > 0 {
		if result.RowsAffected == 1 {
			return "1 row affected"
		}
		return formatIntCommas(int(result.RowsAffected)) + " rows affected"
	}
	return ""
}
