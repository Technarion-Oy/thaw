// SPDX-License-Identifier: GPL-3.0-or-later

package snowflake

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"

	sf "github.com/snowflakedb/gosnowflake/v2"
)

func TestMapSnowflakeError_000606(t *testing.T) {
	raw := &sf.SnowflakeError{
		Number:   ErrCodeNoActiveWarehouse,
		SQLState: "57P03",
		QueryID:  "01b4a000-0000-0000-0000-000000000606",
		Message:  "No active warehouse selected in the current session. Select an active warehouse with the 'use warehouse' command.",
	}

	mapped := MapSnowflakeError(raw)
	if !errors.Is(mapped, ErrNoActiveWarehouse) {
		t.Fatalf("MapSnowflakeError(000606): errors.Is(mapped, ErrNoActiveWarehouse) = false, got %v", mapped)
	}
	if !IsNoActiveWarehouseError(mapped) {
		t.Fatalf("IsNoActiveWarehouseError(mapped) = false, want true")
	}
	if mapped.Error() != ErrNoActiveWarehouse.Error() {
		t.Errorf("mapped.Error() = %q, want %q", mapped.Error(), ErrNoActiveWarehouse.Error())
	}

	// Underlying SnowflakeError must still be recoverable via errors.As.
	var gotSF *sf.SnowflakeError
	if !errors.As(mapped, &gotSF) {
		t.Fatalf("errors.As(mapped, *sf.SnowflakeError) = false, want true")
	}
	if gotSF.Number != ErrCodeNoActiveWarehouse || gotSF.QueryID != raw.QueryID {
		t.Errorf("unwrapped SnowflakeError = (%d, %q), want (%d, %q)", gotSF.Number, gotSF.QueryID, ErrCodeNoActiveWarehouse, raw.QueryID)
	}

	// Idempotent: mapping an already-mapped error does not double-wrap.
	if remapped := MapSnowflakeError(mapped); remapped != mapped {
		t.Errorf("MapSnowflakeError(mapped) returned a different value: got %p, want %p", remapped, mapped)
	}
}

func TestMapSnowflakeError_WrappedAndStringFallback(t *testing.T) {
	t.Run("wrapped SnowflakeError", func(t *testing.T) {
		wrapped := fmt.Errorf("query failed: %w", &sf.SnowflakeError{
			Number:   ErrCodeNoActiveWarehouse,
			SQLState: "57P03",
			Message:  "No active warehouse selected in the current session.",
		})
		mapped := MapSnowflakeError(wrapped)
		if !errors.Is(mapped, ErrNoActiveWarehouse) {
			t.Fatalf("expected ErrNoActiveWarehouse for wrapped 000606, got %v", mapped)
		}
		var gotSF *sf.SnowflakeError
		if !errors.As(mapped, &gotSF) || gotSF.Number != ErrCodeNoActiveWarehouse {
			t.Errorf("expected original SnowflakeError in unwrap chain, got %v", gotSF)
		}
	})

	t.Run("plain string fallback with 000606", func(t *testing.T) {
		plain := errors.New("000606 (57P03): No active warehouse selected in the current session. Select an active warehouse with the 'use warehouse' command.")
		mapped := MapSnowflakeError(plain)
		if !errors.Is(mapped, ErrNoActiveWarehouse) {
			t.Fatalf("expected ErrNoActiveWarehouse for plain 000606 string, got %v", mapped)
		}
		if mapped.Error() != ErrNoActiveWarehouse.Error() {
			t.Errorf("mapped.Error() = %q, want %q", mapped.Error(), ErrNoActiveWarehouse.Error())
		}
	})

	t.Run("direct sentinel", func(t *testing.T) {
		if !IsNoActiveWarehouseError(ErrNoActiveWarehouse) {
			t.Error("IsNoActiveWarehouseError(ErrNoActiveWarehouse) = false, want true")
		}
		if got := MapSnowflakeError(ErrNoActiveWarehouse); got != ErrNoActiveWarehouse {
			t.Errorf("MapSnowflakeError(ErrNoActiveWarehouse) = %v, want sentinel itself", got)
		}
	})
}

func TestMapSnowflakeError_NonMatchingErrorsUnchanged(t *testing.T) {
	if got := MapSnowflakeError(nil); got != nil {
		t.Fatalf("MapSnowflakeError(nil) = %v, want nil", got)
	}
	if IsNoActiveWarehouseError(nil) {
		t.Fatal("IsNoActiveWarehouseError(nil) = true, want false")
	}

	cases := []error{
		&sf.SnowflakeError{Number: 3001, SQLState: "42501", Message: "Insufficient privileges to operate on database"},
		&sf.SnowflakeError{Number: 2003, SQLState: "42S02", Message: "SQL compilation error: Object does not exist"},
		errors.New("some unrelated error mentioning 000606 without warehouse"),
		errors.New("connection refused"),
	}
	for _, err := range cases {
		if IsNoActiveWarehouseError(err) {
			t.Errorf("IsNoActiveWarehouseError(%q) = true, want false", err)
		}
		if got := MapSnowflakeError(err); got != err {
			t.Errorf("MapSnowflakeError(%q) = %v, want original error unchanged", err, got)
		}
	}
}

func TestClientMapQueryErrorClearsCachedWarehouse(t *testing.T) {
	c := &Client{
		connector: &sessionConnector{
			wh:        "DROPPED_WH",
			whChecked: true,
		},
	}
	err := c.mapQueryError(&sf.SnowflakeError{
		Number:   ErrCodeNoActiveWarehouse,
		SQLState: "57P03",
		Message:  "No active warehouse selected in the current session.",
	})
	if !errors.Is(err, ErrNoActiveWarehouse) {
		t.Fatalf("expected ErrNoActiveWarehouse, got %v", err)
	}
	if got := c.GetCachedSessionContext().Warehouse; got != "" {
		t.Errorf("cached warehouse = %q, want empty after 000606", got)
	}
	if !c.HasCheckedEmptyWarehouse() {
		t.Error("HasCheckedEmptyWarehouse() = false, want true after 000606")
	}
}

// ── Fake sql/driver for stale-pool warehouse healing tests ───────────────────

type fakeWHConn struct {
	mu           sync.Mutex
	activeWH     string
	allowUseWH   bool
	useWHCalls   int
	queryCalls   int
}

func (fc *fakeWHConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unused") }
func (fc *fakeWHConn) Close() error                        { return nil }
func (fc *fakeWHConn) Begin() (driver.Tx, error)           { return nil, errors.New("unused") }

func (fc *fakeWHConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(query)), "USE WAREHOUSE ") {
		fc.useWHCalls++
		if !fc.allowUseWH {
			return nil, &sf.SnowflakeError{Number: 2043, SQLState: "02000", Message: "Object does not exist, or operation cannot be performed."}
		}
		wh := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(query), "USE WAREHOUSE"))
		fc.activeWH = strings.Trim(wh, `"`)
		return driver.RowsAffected(0), nil
	}
	return driver.RowsAffected(0), nil
}

func (fc *fakeWHConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	fc.queryCalls++
	if strings.Contains(query, "CURRENT_WAREHOUSE()") {
		var whVal any
		if fc.activeWH != "" {
			whVal = fc.activeWH
		}
		return &fakeRows{
			cols: []string{"ROLE", "WH", "DB", "SC"},
			rows: [][]driver.Value{{"SYSADMIN", whVal, "MYDB", "PUBLIC"}},
		}, nil
	}
	if fc.activeWH == "" {
		return nil, &sf.SnowflakeError{
			Number:   ErrCodeNoActiveWarehouse,
			SQLState: "57P03",
			Message:  "No active warehouse selected in the current session.",
		}
	}
	return &fakeRows{
		cols: []string{"VAL"},
		rows: [][]driver.Value{{"ok"}},
	}, nil
}

type fakeRows struct {
	cols []string
	rows [][]driver.Value
	idx  int
}

func (r *fakeRows) Columns() []string { return r.cols }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

type fakeWHConnector struct {
	conn *fakeWHConn
}

func (f *fakeWHConnector) Connect(context.Context) (driver.Conn, error) { return f.conn, nil }
func (f *fakeWHConnector) Driver() driver.Driver                        { return nil }

func TestGetSessionContextHealsStalePooledWarehouse(t *testing.T) {
	fc := &fakeWHConn{activeWH: "", allowUseWH: true}
	db := sql.OpenDB(&fakeWHConnector{conn: fc})
	defer db.Close() //nolint:errcheck

	c := &Client{
		db: db,
		connector: &sessionConnector{
			wh:        "COMPUTE_WH",
			whChecked: true,
		},
	}

	sc, err := c.GetSessionContext(context.Background())
	if err != nil {
		t.Fatalf("GetSessionContext() error = %v", err)
	}
	if sc.Warehouse != "COMPUTE_WH" {
		t.Errorf("GetSessionContext().Warehouse = %q, want COMPUTE_WH", sc.Warehouse)
	}
	if got := c.GetCachedSessionContext().Warehouse; got != "COMPUTE_WH" {
		t.Errorf("cached warehouse = %q, want COMPUTE_WH", got)
	}
	if fc.useWHCalls != 1 {
		t.Errorf("USE WAREHOUSE calls = %d, want 1", fc.useWHCalls)
	}
}

func TestQueryCtxHealsStalePooledWarehouseAndFailsWhenDropped(t *testing.T) {
	t.Run("heals stale connection and succeeds on retry", func(t *testing.T) {
		fc := &fakeWHConn{activeWH: "", allowUseWH: true}
		db := sql.OpenDB(&fakeWHConnector{conn: fc})
		defer db.Close() //nolint:errcheck

		c := &Client{
			db: db,
			connector: &sessionConnector{
				wh:        "COMPUTE_WH",
				whChecked: true,
			},
		}

		rows, err := c.queryCtx(context.Background(), "SELECT 1 FROM INFORMATION_SCHEMA.TABLES")
		if err != nil {
			t.Fatalf("queryCtx() error = %v, want nil after healing", err)
		}
		rows.Close() //nolint:errcheck
		if fc.useWHCalls != 1 {
			t.Errorf("USE WAREHOUSE calls = %d, want 1", fc.useWHCalls)
		}
		if fc.queryCalls != 2 {
			t.Errorf("query attempts = %d, want 2 (initial + 1 retry)", fc.queryCalls)
		}
	})

	t.Run("clears cached warehouse and returns ErrNoActiveWarehouse when USE fails", func(t *testing.T) {
		fc := &fakeWHConn{activeWH: "", allowUseWH: false}
		db := sql.OpenDB(&fakeWHConnector{conn: fc})
		defer db.Close() //nolint:errcheck

		c := &Client{
			db: db,
			connector: &sessionConnector{
				wh:        "DROPPED_WH",
				whChecked: true,
			},
		}

		_, err := c.queryCtx(context.Background(), "SELECT 1 FROM INFORMATION_SCHEMA.TABLES")
		if !errors.Is(err, ErrNoActiveWarehouse) {
			t.Fatalf("queryCtx() error = %v, want ErrNoActiveWarehouse", err)
		}
		if got := c.GetCachedSessionContext().Warehouse; got != "" {
			t.Errorf("cached warehouse = %q, want empty after dropped warehouse", got)
		}
	})
}
