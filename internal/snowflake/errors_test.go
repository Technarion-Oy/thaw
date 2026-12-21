// SPDX-License-Identifier: GPL-3.0-or-later

package snowflake

import (
	"errors"
	"fmt"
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
