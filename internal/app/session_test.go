// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"context"
	"errors"
	"testing"

	"thaw/internal/apperrors"
	"thaw/internal/snowflake"
)

func TestUseWarehouseWhenDisconnected(t *testing.T) {
	a := NewApp("", "")
	err := a.connectionSvc.UseWarehouse("tab-1", "COMPUTE_WH")
	if !errors.Is(err, apperrors.ErrNotConnected) {
		t.Fatalf("UseWarehouse() err = %v, want ErrNotConnected", err)
	}
}

func TestSetDefaultWarehouseCopiesConnectParams(t *testing.T) {
	a := NewApp("", "")
	orig := &snowflake.ConnectParams{Account: "acct", User: "user", Warehouse: ""}
	a.connectParams = orig

	a.setDefaultWarehouse("COMPUTE_WH")

	if orig.Warehouse != "" {
		t.Errorf("original ConnectParams mutated in place: Warehouse = %q, want empty", orig.Warehouse)
	}
	got := a.currentConnectParams()
	if got == nil || got.Warehouse != "COMPUTE_WH" {
		t.Fatalf("currentConnectParams().Warehouse = %v, want COMPUTE_WH", got)
	}
}

func TestSyncEmptyTabWarehousesUpdatesEvictedContexts(t *testing.T) {
	a := NewApp("", "")
	a.evictedContexts.Store("tab-empty", snowflake.SessionContext{Role: "PUBLIC", Warehouse: ""})
	a.evictedContexts.Store("tab-custom", snowflake.SessionContext{Role: "ANALYST", Warehouse: "ANALYTICS_WH"})
	a.evictedContexts.Store("tab-target", snowflake.SessionContext{Role: "PUBLIC", Warehouse: "OLD_WH"})

	if err := a.connectionSvc.syncEmptyTabWarehouses(context.Background(), "tab-target", "COMPUTE_WH"); err != nil {
		t.Fatalf("syncEmptyTabWarehouses() unexpected error: %v", err)
	}

	check := func(tabID, wantWH string) {
		t.Helper()
		val, ok := a.evictedContexts.Load(tabID)
		if !ok {
			t.Fatalf("evictedContexts missing %q", tabID)
		}
		got := val.(snowflake.SessionContext).Warehouse
		if got != wantWH {
			t.Errorf("evictedContexts[%q].Warehouse = %q, want %q", tabID, got, wantWH)
		}
	}
	check("tab-empty", "COMPUTE_WH")
	check("tab-custom", "ANALYTICS_WH")
	check("tab-target", "COMPUTE_WH")
}

func TestSyncEmptyTabWarehousesRunningTabBehavior(t *testing.T) {
	t.Run("target tab running returns error", func(t *testing.T) {
		a := NewApp("", "")
		running := &tabSession{
			client:    &snowflake.Client{},
			queryDone: make(chan struct{}),
		}
		a.tabSessions.Store("tab-running", running)

		err := a.connectionSvc.syncEmptyTabWarehouses(context.Background(), "tab-running", "COMPUTE_WH")
		if err == nil {
			t.Fatal("syncEmptyTabWarehouses() = nil, want error when target tab is running a query")
		}
	})

	t.Run("non-target tab running is skipped without error", func(t *testing.T) {
		a := NewApp("", "")
		running := &tabSession{
			client:    &snowflake.Client{},
			queryDone: make(chan struct{}),
		}
		a.tabSessions.Store("tab-other", running)

		if err := a.connectionSvc.syncEmptyTabWarehouses(context.Background(), "tab-active", "COMPUTE_WH"); err != nil {
			t.Fatalf("syncEmptyTabWarehouses() unexpected error for non-target running tab: %v", err)
		}
	})
}
