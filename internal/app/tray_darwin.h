// SPDX-License-Identifier: GPL-3.0-or-later

//go:build darwin && cgo

#ifndef THAW_TRAY_DARWIN_H
#define THAW_TRAY_DARWIN_H

#include <stdbool.h>
#include <stdint.h>

// ThawTrayMenuEntry is a flat pre-order representation of one tray menu item
// passed from Go to Objective-C in a single cgo call.
typedef struct {
    int32_t parentIdx; // -1 for root menu; index into entries array for submenu children
    const char *label;
    uint64_t itemID;   // 0 for non-clickable / separator / submenu rows
    bool disabled;
    bool separator;
    bool hasSubmenu;
} ThawTrayMenuEntry;

void *thawDarwinTrayCreate(uint64_t trayID, const unsigned char *iconBytes, int iconLen);
void thawDarwinTrayApply(
    void *ctrlPtr,
    uint64_t gen,
    const char *label,
    const char *tooltip,
    const ThawTrayMenuEntry *entries,
    int entryCount
);
void thawDarwinTrayDestroy(void *ctrlPtr);

#endif // THAW_TRAY_DARWIN_H
