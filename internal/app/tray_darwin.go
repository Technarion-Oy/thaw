// SPDX-License-Identifier: GPL-3.0-or-later

//go:build darwin && cgo

package app

/*
#cgo LDFLAGS: -framework Cocoa -framework CoreFoundation

#include <stdlib.h>
#include "tray_darwin.h"
*/
import "C"

import (
	"sync"
	"unsafe"
)

// darwinTrayCallbackStore keeps menu-item click callbacks keyed by menu
// generation so an open menu remains clickable even if a live update arrives
// while the user is browsing it (or right as AppKit fires menuDidClose: before
// dispatching the clicked item's action).
type darwinTrayCallbackStore struct {
	mu       sync.Mutex
	nextID   uint64
	activeID uint64
	prevGen  uint64
	byGen    map[uint64]map[uint64]func()
}

func newDarwinTrayCallbackStore() *darwinTrayCallbackStore {
	return &darwinTrayCallbackStore{
		byGen: make(map[uint64]map[uint64]func()),
	}
}

func (s *darwinTrayCallbackStore) registerGen(gen uint64, callbacks map[uint64]func()) {
	s.mu.Lock()
	s.byGen[gen] = callbacks
	s.mu.Unlock()
}

func (s *darwinTrayCallbackStore) nextItemID() uint64 {
	s.mu.Lock()
	s.nextID++
	id := s.nextID
	s.mu.Unlock()
	return id
}

func (s *darwinTrayCallbackStore) lookup(itemID uint64) func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.byGen {
		if cb, ok := m[itemID]; ok {
			return cb
		}
	}
	return nil
}

// prune keeps activeGen, pendingGen, and the single most recently replaced
// active generation (prevGen) so an item clicked right as menuDidClose: swaps
// a pending menu still resolves its callback.
func (s *darwinTrayCallbackStore) prune(activeGen, pendingGen uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if activeGen != 0 && s.activeID != 0 && activeGen != s.activeID {
		s.prevGen = s.activeID
	}
	if activeGen != 0 {
		s.activeID = activeGen
	}
	for g := range s.byGen {
		if g == activeGen || g == pendingGen || g == s.prevGen {
			continue
		}
		delete(s.byGen, g)
	}
}

var (
	darwinTrayRegistryMu sync.Mutex
	darwinTrayNextID     uint64
	darwinTrayRegistry   = make(map[uint64]*darwinTrayCallbackStore)
)

func registerDarwinTrayStore() (uint64, *darwinTrayCallbackStore) {
	store := newDarwinTrayCallbackStore()
	darwinTrayRegistryMu.Lock()
	darwinTrayNextID++
	id := darwinTrayNextID
	darwinTrayRegistry[id] = store
	darwinTrayRegistryMu.Unlock()
	return id, store
}

func unregisterDarwinTrayStore(trayID uint64) {
	darwinTrayRegistryMu.Lock()
	delete(darwinTrayRegistry, trayID)
	darwinTrayRegistryMu.Unlock()
}

func lookupDarwinTrayStore(trayID uint64) *darwinTrayCallbackStore {
	darwinTrayRegistryMu.Lock()
	store := darwinTrayRegistry[trayID]
	darwinTrayRegistryMu.Unlock()
	return store
}

//export thawDarwinTrayItemClicked
func thawDarwinTrayItemClicked(trayID C.uint64_t, itemID C.uint64_t) {
	store := lookupDarwinTrayStore(uint64(trayID))
	if store == nil {
		return
	}
	cb := store.lookup(uint64(itemID))
	if cb != nil {
		// Always dispatch tray actions off the AppKit main thread so
		// InvokeSync, confirmDialog, Connect/Disconnect, and Quit cannot deadlock.
		go cb()
	}
}

//export thawDarwinTrayMenuApplied
func thawDarwinTrayMenuApplied(trayID C.uint64_t, activeGen C.uint64_t, pendingGen C.uint64_t) {
	store := lookupDarwinTrayStore(uint64(trayID))
	if store == nil {
		return
	}
	store.prune(uint64(activeGen), uint64(pendingGen))
}

// darwinSystemTray drives a native macOS NSStatusItem with statusItem.menu
// permanently assigned. This avoids Wails v3.1.0's local NSEvent monitor and
// synthesized mouseDown: workaround in systemtray_darwin.m, which fails to open
// the menu when another app is active on macOS 27 (wailsapp/wails#5760, #6147)
// and starves label updates while the menu is open (wailsapp/wails#6154).
type darwinSystemTray struct {
	trayID uint64
	store  *darwinTrayCallbackStore
	ctrl   unsafe.Pointer
	gen    uint64
}

func newNativeDarwinSystemTray(icons TrayIcons) (osSystemTray, bool) {
	trayID, store := registerDarwinTrayStore()

	var iconPtr *C.uchar
	var iconLen C.int
	if len(icons.Template) > 0 {
		iconPtr = (*C.uchar)(unsafe.Pointer(&icons.Template[0]))
		iconLen = C.int(len(icons.Template))
	}

	ctrl := C.thawDarwinTrayCreate(C.uint64_t(trayID), iconPtr, iconLen)
	if ctrl == nil {
		unregisterDarwinTrayStore(trayID)
		return nil, false
	}

	return &darwinSystemTray{
		trayID: trayID,
		store:  store,
		ctrl:   ctrl,
	}, true
}

func (d *darwinSystemTray) Apply(snap traySnapshot) {
	if d.ctrl == nil {
		return
	}
	d.gen++
	gen := d.gen

	callbacks := make(map[uint64]func())
	flat := flattenDarwinTrayMenu(snap.Menu, -1, d.store, callbacks)
	d.store.registerGen(gen, callbacks)

	cLabel := C.CString(snap.Label)
	defer C.free(unsafe.Pointer(cLabel))
	cTooltip := C.CString(snap.Tooltip)
	defer C.free(unsafe.Pointer(cTooltip))

	cStrings := make([]*C.char, 0, len(flat))
	defer func() {
		for _, s := range cStrings {
			C.free(unsafe.Pointer(s))
		}
	}()

	var cEntries []C.ThawTrayMenuEntry
	var entriesPtr *C.ThawTrayMenuEntry
	if len(flat) > 0 {
		cEntries = make([]C.ThawTrayMenuEntry, len(flat))
		for i, e := range flat {
			var cs *C.char
			if !e.separator {
				cs = C.CString(e.label)
				cStrings = append(cStrings, cs)
			}
			cEntries[i] = C.ThawTrayMenuEntry{
				parentIdx:  C.int32_t(e.parentIdx),
				label:      cs,
				itemID:     C.uint64_t(e.itemID),
				disabled:   C.bool(e.disabled),
				separator:  C.bool(e.separator),
				hasSubmenu: C.bool(e.hasSubmenu),
			}
		}
		entriesPtr = &cEntries[0]
	}

	C.thawDarwinTrayApply(
		d.ctrl,
		C.uint64_t(gen),
		cLabel,
		cTooltip,
		entriesPtr,
		C.int(len(cEntries)),
	)
}

func (d *darwinSystemTray) Destroy() {
	if d.ctrl == nil {
		return
	}
	ctrl := d.ctrl
	d.ctrl = nil
	unregisterDarwinTrayStore(d.trayID)
	C.thawDarwinTrayDestroy(ctrl)
}

type flatDarwinMenuEntry struct {
	parentIdx  int32
	label      string
	itemID     uint64
	disabled   bool
	separator  bool
	hasSubmenu bool
}

func flattenDarwinTrayMenu(
	items []trayMenuItemSpec,
	parentIdx int32,
	store *darwinTrayCallbackStore,
	callbacks map[uint64]func(),
) []flatDarwinMenuEntry {
	out := make([]flatDarwinMenuEntry, 0, len(items))
	var appendItems func(specs []trayMenuItemSpec, parent int32)
	appendItems = func(specs []trayMenuItemSpec, parent int32) {
		for _, spec := range specs {
			if spec.Separator {
				out = append(out, flatDarwinMenuEntry{
					parentIdx: parent,
					separator: true,
				})
				continue
			}
			if len(spec.Submenu) > 0 {
				idx := int32(len(out))
				out = append(out, flatDarwinMenuEntry{
					parentIdx:  parent,
					label:      spec.Label,
					hasSubmenu: true,
				})
				appendItems(spec.Submenu, idx)
				continue
			}
			var itemID uint64
			if spec.OnClick != nil && !spec.Disabled {
				itemID = store.nextItemID()
				callbacks[itemID] = spec.OnClick
			}
			out = append(out, flatDarwinMenuEntry{
				parentIdx: parent,
				label:     spec.Label,
				itemID:    itemID,
				disabled:  spec.Disabled,
			})
		}
	}
	appendItems(items, parentIdx)
	return out
}
