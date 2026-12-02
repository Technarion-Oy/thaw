// SPDX-License-Identifier: GPL-3.0-or-later

//go:build darwin && cgo

#import <Cocoa/Cocoa.h>
#import <CoreFoundation/CoreFoundation.h>
#include "tray_darwin.h"

extern void thawDarwinTrayItemClicked(uint64_t trayID, uint64_t itemID);
extern void thawDarwinTrayMenuApplied(uint64_t trayID, uint64_t activeGen, uint64_t pendingGen);

// ThawTrayMenuSpec is an immutable Foundation snapshot of a ThawTrayMenuEntry
// copied on the calling goroutine before hopping to the AppKit main run loop.
@interface ThawTrayMenuSpec : NSObject
@property (nonatomic, assign) int32_t parentIdx;
@property (nonatomic, copy) NSString *label;
@property (nonatomic, assign) uint64_t itemID;
@property (nonatomic, assign) BOOL disabled;
@property (nonatomic, assign) BOOL separator;
@property (nonatomic, assign) BOOL hasSubmenu;
@end

@implementation ThawTrayMenuSpec
- (void)dealloc {
    [_label release];
    [super dealloc];
}
@end

// ThawTrayController owns one NSStatusItem with a permanently assigned NSMenu
// (no NSEvent local monitors, no menu=nil toggling, no synthesized mouseDown:).
// All mutable fields are accessed exclusively on the macOS main thread.
@interface ThawTrayController : NSObject <NSMenuDelegate>
@property (nonatomic, assign) uint64_t trayID;
@property (nonatomic, retain) NSStatusItem *statusItem;
@property (nonatomic, assign) BOOL hasIcon;
@property (nonatomic, assign) BOOL menuOpen;
@property (nonatomic, assign) BOOL destroyed;
@property (nonatomic, assign) uint64_t activeGen;
@property (nonatomic, retain) NSMenu *pendingMenu;
@property (nonatomic, assign) uint64_t pendingGen;
- (void)menuItemClicked:(NSMenuItem *)sender;
@end

@implementation ThawTrayController

- (void)dealloc {
    [_pendingMenu release];
    [_statusItem release];
    [super dealloc];
}

- (void)menuItemClicked:(NSMenuItem *)sender {
    if (self.destroyed) {
        return;
    }
    id rep = [sender representedObject];
    if (![rep isKindOfClass:[NSNumber class]]) {
        return;
    }
    uint64_t itemID = [(NSNumber *)rep unsignedLongLongValue];
    if (itemID != 0) {
        thawDarwinTrayItemClicked(self.trayID, itemID);
    }
}

- (void)menuWillOpen:(NSMenu *)menu {
    (void)menu;
    self.menuOpen = YES;
}

- (void)menuDidClose:(NSMenu *)menu {
    (void)menu;
    self.menuOpen = NO;
    if (self.destroyed || self.pendingMenu == nil) {
        return;
    }
    // AppKit fires menuDidClose: BEFORE the clicked NSMenuItem's action runs.
    // Defer installing pendingMenu to the next main-queue turn so the selected
    // item's action always dispatches cleanly against the menu that was open.
    ThawTrayController *ctrl = [self retain];
    dispatch_async(dispatch_get_main_queue(), ^{
        if (!ctrl.destroyed && !ctrl.menuOpen && ctrl.pendingMenu != nil && ctrl.statusItem != nil) {
            NSMenu *oldMenu = ctrl.statusItem.menu;
            if (oldMenu != nil) {
                oldMenu.delegate = nil;
            }
            NSMenu *nextMenu = ctrl.pendingMenu;
            uint64_t nextGen = ctrl.pendingGen;
            nextMenu.delegate = ctrl;
            ctrl.statusItem.menu = nextMenu;
            ctrl.activeGen = nextGen;
            ctrl.pendingMenu = nil;
            ctrl.pendingGen = 0;
            thawDarwinTrayMenuApplied(ctrl.trayID, ctrl.activeGen, 0);
        }
        [ctrl release];
    });
}

@end

static void thawRunOnMainCommonModes(void (^block)(void)) {
    CFRunLoopRef mainRL = CFRunLoopGetMain();
    CFRunLoopPerformBlock(mainRL, kCFRunLoopCommonModes, block);
    CFRunLoopWakeUp(mainRL);
}

static NSMenu *thawBuildNSMenu(ThawTrayController *ctrl, NSArray *specs) {
    NSMenu *root = [[NSMenu alloc] initWithTitle:@"Thaw"];
    [root setAutoenablesItems:NO];

    NSUInteger count = [specs count];
    NSMutableArray *menusByIdx = [[NSMutableArray alloc] initWithCapacity:count];

    for (NSUInteger i = 0; i < count; i++) {
        ThawTrayMenuSpec *spec = [specs objectAtIndex:i];
        NSMenu *parent = root;
        if (spec.parentIdx >= 0 && (NSUInteger)spec.parentIdx < [menusByIdx count]) {
            id candidate = [menusByIdx objectAtIndex:(NSUInteger)spec.parentIdx];
            if ([candidate isKindOfClass:[NSMenu class]]) {
                parent = (NSMenu *)candidate;
            }
        }

        if (spec.separator) {
            [parent addItem:[NSMenuItem separatorItem]];
            [menusByIdx addObject:[NSNull null]];
            continue;
        }

        NSString *title = spec.label != nil ? spec.label : @"";

        if (spec.hasSubmenu) {
            NSMenu *sub = [[NSMenu alloc] initWithTitle:title];
            [sub setAutoenablesItems:NO];
            NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:title action:nil keyEquivalent:@""];
            [item setSubmenu:sub];
            [parent addItem:item];
            [menusByIdx addObject:sub];
            [item release];
            [sub release];
            continue;
        }

        SEL action = (spec.itemID != 0 && !spec.disabled) ? @selector(menuItemClicked:) : nil;
        NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:title action:action keyEquivalent:@""];
        if (action != nil) {
            [item setTarget:ctrl];
            [item setRepresentedObject:[NSNumber numberWithUnsignedLongLong:spec.itemID]];
        }
        [item setEnabled:!spec.disabled];
        [parent addItem:item];
        [menusByIdx addObject:[NSNull null]];
        [item release];
    }

    [menusByIdx release];
    return root; // caller owns +1
}

void *thawDarwinTrayCreate(uint64_t trayID, const unsigned char *iconBytes, int iconLen) {
    @autoreleasepool {
        ThawTrayController *ctrl = [[ThawTrayController alloc] init];
        ctrl.trayID = trayID;

        NSData *iconData = nil;
        if (iconBytes != NULL && iconLen > 0) {
            iconData = [[NSData alloc] initWithBytes:iconBytes length:(NSUInteger)iconLen];
        }

        ThawTrayController *retainedCtrl = [ctrl retain];
        thawRunOnMainCommonModes(^{
            @autoreleasepool {
                if (!retainedCtrl.destroyed) {
                    NSStatusBar *statusBar = [NSStatusBar systemStatusBar];
                    NSStatusItem *statusItem = [statusBar statusItemWithLength:NSVariableStatusItemLength];
                    retainedCtrl.statusItem = statusItem;

                    NSStatusBarButton *button = statusItem.button;
                    if (iconData != nil) {
                        NSImage *img = [[NSImage alloc] initWithData:iconData];
                        if (img != nil) {
                            CGFloat thickness = [statusBar thickness];
                            [img setSize:NSMakeSize(thickness, thickness)];
                            [img setTemplate:YES];
                            button.image = img;
                            button.imagePosition = NSImageOnly;
                            retainedCtrl.hasIcon = YES;
                            [img release];
                        }
                    }
                    if (!retainedCtrl.hasIcon) {
                        button.title = @"Thaw";
                        button.imagePosition = NSNoImage;
                    }
                }
                [iconData release];
                [retainedCtrl release];
            }
        });

        // Return +1 retained pointer owned by Go until thawDarwinTrayDestroy.
        return (void *)ctrl;
    }
}

void thawDarwinTrayApply(
    void *ctrlPtr,
    uint64_t gen,
    const char *label,
    const char *tooltip,
    const ThawTrayMenuEntry *entries,
    int entryCount
) {
    if (ctrlPtr == NULL) {
        return;
    }
    @autoreleasepool {
        ThawTrayController *ctrl = [(ThawTrayController *)ctrlPtr retain];
        NSString *nsLabel = (label != NULL) ? [[NSString alloc] initWithUTF8String:label] : [[NSString alloc] initWithString:@""];
        NSString *nsTooltip = (tooltip != NULL) ? [[NSString alloc] initWithUTF8String:tooltip] : [[NSString alloc] initWithString:@""];

        NSMutableArray *specs = [[NSMutableArray alloc] initWithCapacity:(NSUInteger)(entryCount > 0 ? entryCount : 0)];
        for (int i = 0; i < entryCount; i++) {
            ThawTrayMenuSpec *spec = [[ThawTrayMenuSpec alloc] init];
            spec.parentIdx = entries[i].parentIdx;
            spec.label = (entries[i].label != NULL) ? [NSString stringWithUTF8String:entries[i].label] : @"";
            spec.itemID = entries[i].itemID;
            spec.disabled = entries[i].disabled ? YES : NO;
            spec.separator = entries[i].separator ? YES : NO;
            spec.hasSubmenu = entries[i].hasSubmenu ? YES : NO;
            [specs addObject:spec];
            [spec release];
        }

        thawRunOnMainCommonModes(^{
            @autoreleasepool {
                if (!ctrl.destroyed && ctrl.statusItem != nil) {
                    NSStatusBarButton *button = ctrl.statusItem.button;
                    if (ctrl.hasIcon) {
                        button.title = nsLabel;
                        button.imagePosition = ([nsLabel length] > 0) ? NSImageLeading : NSImageOnly;
                    } else {
                        button.title = ([nsLabel length] > 0) ? nsLabel : @"Thaw";
                        button.imagePosition = NSNoImage;
                    }
                    button.toolTip = ([nsTooltip length] > 0) ? nsTooltip : nil;

                    NSMenu *newMenu = thawBuildNSMenu(ctrl, specs);
                    if (ctrl.menuOpen) {
                        ctrl.pendingMenu = newMenu;
                        ctrl.pendingGen = gen;
                        thawDarwinTrayMenuApplied(ctrl.trayID, ctrl.activeGen, gen);
                    } else {
                        NSMenu *oldMenu = ctrl.statusItem.menu;
                        if (oldMenu != nil) {
                            oldMenu.delegate = nil;
                        }
                        newMenu.delegate = ctrl;
                        ctrl.statusItem.menu = newMenu;
                        ctrl.activeGen = gen;
                        ctrl.pendingMenu = nil;
                        ctrl.pendingGen = 0;
                        thawDarwinTrayMenuApplied(ctrl.trayID, gen, 0);
                    }
                    [newMenu release];
                }
                [specs release];
                [nsTooltip release];
                [nsLabel release];
                [ctrl release];
            }
        });
    }
}

void thawDarwinTrayDestroy(void *ctrlPtr) {
    if (ctrlPtr == NULL) {
        return;
    }
    // Takes ownership of Go's +1 retain and releases it on the main run loop
    // after removing the NSStatusItem from the system status bar.
    ThawTrayController *ctrl = (ThawTrayController *)ctrlPtr;
    thawRunOnMainCommonModes(^{
        @autoreleasepool {
            ctrl.destroyed = YES;
            if (ctrl.pendingMenu != nil) {
                ctrl.pendingMenu.delegate = nil;
                ctrl.pendingMenu = nil;
            }
            if (ctrl.statusItem != nil) {
                if (ctrl.statusItem.menu != nil) {
                    ctrl.statusItem.menu.delegate = nil;
                    ctrl.statusItem.menu = nil;
                }
                [[NSStatusBar systemStatusBar] removeStatusItem:ctrl.statusItem];
                ctrl.statusItem = nil;
            }
            [ctrl release];
        }
    });
}
