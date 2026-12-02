// SPDX-License-Identifier: GPL-3.0-or-later

//go:build darwin && cgo

package app

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestFlattenDarwinTrayMenu(t *testing.T) {
	store := newDarwinTrayCallbackStore()
	callbacks := make(map[uint64]func())

	var clickedShow, clickedProfile atomic.Int32
	specs := []trayMenuItemSpec{
		{Label: "Disconnected", Disabled: true, OnClick: func() { t.Error("disabled item should not register callback") }},
		{Separator: true},
		{Label: "Show Thaw", OnClick: func() { clickedShow.Add(1) }},
		{
			Label: "Connect Profile",
			Submenu: []trayMenuItemSpec{
				{Label: "prod", OnClick: func() { clickedProfile.Add(1) }},
				{Separator: true},
				{Label: "Disabled Sub", Disabled: true, OnClick: func() { t.Error("disabled submenu item should not register callback") }},
			},
		},
	}

	flat := flattenDarwinTrayMenu(specs, -1, store, callbacks)
	if len(flat) != 7 {
		t.Fatalf("len(flat) = %d, want 7", len(flat))
	}

	// Index 0: disabled status row -> no itemID
	if flat[0].parentIdx != -1 || !flat[0].disabled || flat[0].itemID != 0 {
		t.Fatalf("flat[0] = %+v, want disabled root row with itemID=0", flat[0])
	}
	// Index 1: root separator
	if flat[1].parentIdx != -1 || !flat[1].separator {
		t.Fatalf("flat[1] = %+v, want root separator", flat[1])
	}
	// Index 2: Show Thaw -> clickable root item
	if flat[2].parentIdx != -1 || flat[2].itemID == 0 || flat[2].disabled {
		t.Fatalf("flat[2] = %+v, want clickable root item", flat[2])
	}
	// Index 3: Connect Profile -> submenu root
	if flat[3].parentIdx != -1 || !flat[3].hasSubmenu || flat[3].itemID != 0 {
		t.Fatalf("flat[3] = %+v, want root submenu", flat[3])
	}
	// Index 4: prod -> child of index 3
	if flat[4].parentIdx != 3 || flat[4].itemID == 0 || flat[4].label != "prod" {
		t.Fatalf("flat[4] = %+v, want clickable child of submenu 3", flat[4])
	}
	// Index 5: separator inside submenu 3
	if flat[5].parentIdx != 3 || !flat[5].separator {
		t.Fatalf("flat[5] = %+v, want separator child of submenu 3", flat[5])
	}
	// Index 6: disabled item inside submenu 3 -> no itemID
	if flat[6].parentIdx != 3 || !flat[6].disabled || flat[6].itemID != 0 {
		t.Fatalf("flat[6] = %+v, want disabled child of submenu 3 with itemID=0", flat[6])
	}

	if len(callbacks) != 2 {
		t.Fatalf("len(callbacks) = %d, want 2", len(callbacks))
	}
	callbacks[flat[2].itemID]()
	callbacks[flat[4].itemID]()
	if clickedShow.Load() != 1 || clickedProfile.Load() != 1 {
		t.Fatalf("clickedShow=%d clickedProfile=%d, want 1, 1", clickedShow.Load(), clickedProfile.Load())
	}
}

func TestDarwinTrayCallbackStorePrunePreservesOpenAndJustClosedMenus(t *testing.T) {
	store := newDarwinTrayCallbackStore()

	id1 := store.nextItemID()
	id2 := store.nextItemID()
	id3 := store.nextItemID()
	id4 := store.nextItemID()

	store.registerGen(1, map[uint64]func(){id1: func() {}})
	store.prune(1, 0)

	// Menu 1 is open while updates 2 and 3 arrive.
	store.registerGen(2, map[uint64]func(){id2: func() {}})
	store.prune(1, 2)
	store.registerGen(3, map[uint64]func(){id3: func() {}})
	store.prune(1, 3)

	// Gen 2 was superseded while menu 1 stayed open, so gen 2 should be pruned
	// while both open gen 1 and pending gen 3 remain resolvable.
	if store.lookup(id1) == nil {
		t.Fatal("open menu gen 1 callback was prematurely pruned")
	}
	if store.lookup(id2) != nil {
		t.Fatal("superseded pending gen 2 callback should have been pruned")
	}
	if store.lookup(id3) == nil {
		t.Fatal("current pending gen 3 callback was prematurely pruned")
	}

	// Menu closes and swaps to gen 3: prevGen (1) must stay resolvable in case
	// AppKit dispatches the clicked item's action after the deferred swap.
	store.prune(3, 0)
	if store.lookup(id1) == nil {
		t.Fatal("just-closed prevGen 1 callback should stay resolvable after swap to gen 3")
	}
	if store.lookup(id3) == nil {
		t.Fatal("active gen 3 callback should be resolvable")
	}

	// Once gen 4 replaces gen 3, gen 1 is finally dropped while gen 3 becomes prevGen.
	store.registerGen(4, map[uint64]func(){id4: func() {}})
	store.prune(4, 0)
	if store.lookup(id1) != nil {
		t.Fatal("stale gen 1 callback should have been pruned after gen 4 replaced gen 3")
	}
	if store.lookup(id3) == nil || store.lookup(id4) == nil {
		t.Fatal("prevGen 3 and active gen 4 should both remain resolvable")
	}
}

func TestDarwinTrayRegistryDispatchesClickAsync(t *testing.T) {
	trayID, store := registerDarwinTrayStore()
	defer unregisterDarwinTrayStore(trayID)

	called := make(chan struct{}, 1)
	itemID := store.nextItemID()
	store.registerGen(1, map[uint64]func(){
		itemID: func() {
			called <- struct{}{}
		},
	})
	store.prune(1, 0)

	// Invoke through the same Go registry helper used by the cgo export.
	if cb := lookupDarwinTrayStore(trayID).lookup(itemID); cb == nil {
		t.Fatal("expected callback in registry")
	} else {
		go cb()
	}

	select {
	case <-called:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for tray click callback")
	}

	unregisterDarwinTrayStore(trayID)
	if lookupDarwinTrayStore(trayID) != nil {
		t.Fatal("expected nil store after unregister")
	}
}
