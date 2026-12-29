// What Blood's window toolkit has no call for: the menu bar, and where the window and the displays
// are. `native.blood` calls it; what the menus hold and where a window goes is decided in Blood.
#import <AppKit/AppKit.h>
#import <ColorSync/ColorSync.h>
#include <stdint.h>
#include <string.h>

// ---- the displays and the window

static uint64_t display_mark(NSScreen *screen) {
    CGDirectDisplayID id = [screen.deviceDescription[@"NSScreenNumber"] unsignedIntValue];
    CFUUIDRef uuid = CGDisplayCreateUUIDFromDisplayID(id);
    if (!uuid) return id;
    CFUUIDBytes bytes = CFUUIDGetUUIDBytes(uuid);
    CFRelease(uuid);
    uint64_t mark = 14695981039346656037ull;
    const uint8_t *b = (const uint8_t *)&bytes;
    for (size_t i = 0; i < sizeof bytes; i++) mark = (mark ^ b[i]) * 1099511628211ull;
    return mark;
}

// Each display's whole area, then its visible one, less the menu bar and the Dock: x, y, width and
// height each, from the bottom left, the main display first. Gives how many there are.
uint64_t twig_displays(double *areas, size_t areas_len, uint64_t *marks, size_t marks_len) {
    @autoreleasepool {
        uint64_t n = 0;
        for (NSScreen *screen in NSScreen.screens) {
            if ((n + 1) * 8 > areas_len || n >= marks_len) break;
            const NSRect both[2] = { screen.frame, screen.visibleFrame };
            for (int k = 0; k < 2; k++) {
                double *to = areas + n * 8 + k * 4;
                to[0] = both[k].origin.x;
                to[1] = both[k].origin.y;
                to[2] = both[k].size.width;
                to[3] = both[k].size.height;
            }
            marks[n] = display_mark(screen);
            n++;
        }
        return n;
    }
}

static NSWindow *notes_window(void) {
    for (NSWindow *w in NSApp.windows) {
        if (![w isKindOfClass:NSPanel.class] && (w.styleMask & NSWindowStyleMaskResizable) && (w.styleMask & NSWindowStyleMaskTitled)) return w;
    }
    return nil;
}

enum { TWIG_THERE = 1, TWIG_FULL = 2, TWIG_KEYS = 4, TWIG_AWAY = 8 };

static bool g_filling = false;

static void watch_full_screen(void) {
    static dispatch_once_t once;
    dispatch_once(&once, ^{
        NSNotificationCenter *c = NSNotificationCenter.defaultCenter;
        [c addObserverForName:NSWindowWillEnterFullScreenNotification object:nil queue:nil usingBlock:^(NSNotification *n) { g_filling = true; }];
        [c addObserverForName:NSWindowDidExitFullScreenNotification object:nil queue:nil usingBlock:^(NSNotification *n) { g_filling = false; }];
        [c addObserverForName:@"NSWindowDidFailToEnterFullScreenNotification" object:nil queue:nil usingBlock:^(NSNotification *n) { g_filling = false; }];
    });
}

// Where the window is, as twig_displays gives places, and the display it is on. Gives TWIG_ flags;
// 0 when there is no window.
uint64_t twig_window(double *place, size_t place_len, uint64_t *mark, size_t mark_len) {
    @autoreleasepool {
        if (!NSApp || place_len < 4 || mark_len < 1) return 0;
        watch_full_screen();
        NSWindow *w = notes_window();
        if (!w) return 0;
        NSRect r = w.frame;
        NSSize size = [w contentRectForFrameRect:r].size;
        place[0] = r.origin.x;
        place[1] = r.origin.y;
        place[2] = size.width;
        place[3] = size.height;
        mark[0] = w.screen ? display_mark(w.screen) : 0;
        uint64_t flags = TWIG_THERE;
        if (g_filling || (w.styleMask & NSWindowStyleMaskFullScreen)) flags |= TWIG_FULL;
        if (w.isKeyWindow) flags |= TWIG_KEYS;
        if (w.isMiniaturized || !w.isVisible) flags |= TWIG_AWAY;
        return flags;
    }
}

// ---- the menu bar

static NSMutableArray<NSString *> *g_chosen;
static NSMutableDictionary<NSString *, NSMenuItem *> *g_items;

@interface TwigMenuTarget : NSObject
@end

@implementation TwigMenuTarget
- (void)chosen:(NSMenuItem *)item {
    if (!item.representedObject) return;
    [g_chosen addObject:item.representedObject];
    // Ends the window's wait, so that what was chosen is done at once.
    NSEvent *wake = [NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint modifierFlags:0 timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0];
    if (wake) [NSApp postEvent:wake atStart:NO];
}
@end

static TwigMenuTarget *g_target;

// The keys shown beside Twig's own commands are only shown: the window gets them pressed, as it
// does in a recording of new ones, and so each is done once. The system's items take theirs.
@interface TwigMenu : NSMenu
@end

static const NSEventModifierFlags KEY_FLAGS = NSEventModifierFlagCommand | NSEventModifierFlagShift | NSEventModifierFlagOption | NSEventModifierFlagControl;

static bool has_key(NSMenuItem *item, NSEvent *e) {
    if (item.keyEquivalent.length == 0 || (e.modifierFlags & KEY_FLAGS) != item.keyEquivalentModifierMask) return false;
    // A layout without Latin letters gives them with Command down.
    for (NSString *typed in @[ e.charactersIgnoringModifiers ?: @"", [e charactersByApplyingModifiers:NSEventModifierFlagCommand] ?: @"" ]) {
        if ([typed.lowercaseString isEqualToString:item.keyEquivalent.lowercaseString]) return true;
    }
    return false;
}

@implementation TwigMenu
- (BOOL)performKeyEquivalent:(NSEvent *)e {
    for (NSMenuItem *item in self.itemArray) {
        if (item.hasSubmenu || item.target == g_target || !item.enabled || !has_key(item, e)) continue;
        [self performActionForItemAtIndex:[self indexOfItem:item]];
        return YES;
    }
    return NO;
}
@end

static TwigMenu *new_menu(NSString *title) {
    TwigMenu *m = [[TwigMenu alloc] initWithTitle:title];
    m.autoenablesItems = NO;
    return m;
}

static NSMenuItem *find_action(NSMenu *menu, SEL action) {
    for (NSMenuItem *item in menu.itemArray) {
        if (item.action == action) return item;
        NSMenuItem *under = item.submenu ? find_action(item.submenu, action) : nil;
        if (under) return under;
    }
    return nil;
}

// The toolkit's own item moved into a menu here: it keeps its target, and the toolkit its hold of it.
static bool move_item(NSMenu *bar, NSMenu *to, SEL action) {
    NSMenuItem *item = find_action(bar, action);
    if (!item) return false;
    [item.menu removeItem:item];
    [to addItem:item];
    return true;
}

static bool add_system(NSMenu *bar, NSMenu *to, NSString *what) {
    if ([what isEqualToString:@"hide"]) return move_item(bar, to, @selector(hide:));
    if ([what isEqualToString:@"hideOthers"]) return move_item(bar, to, @selector(hideOtherApplications:));
    if ([what isEqualToString:@"showAll"]) return move_item(bar, to, @selector(unhideAllApplications:));
    if ([what isEqualToString:@"quit"]) return move_item(bar, to, NSSelectorFromString(@"cmdQuit:"));
    if ([what isEqualToString:@"close"]) return move_item(bar, to, @selector(performClose:));
    if ([what isEqualToString:@"fullScreen"]) {
        NSMenuItem *item = find_action(bar, @selector(toggleFullScreen:));
        if (item) g_items[@"fullScreen"] = item;
        return move_item(bar, to, @selector(toggleFullScreen:));
    }
    if ([what isEqualToString:@"services"]) {
        NSMenuItem *item = [to addItemWithTitle:@"Services" action:nil keyEquivalent:@""];
        item.submenu = [[NSMenu alloc] initWithTitle:@"Services"];
        NSApp.servicesMenu = item.submenu;
        return true;
    }
    return false;
}

// Puts up the menus `text` says, a line for each thing: `menu NAME`, `item ID LABEL`, `sub NAME` to
// `end`, `system WHAT`, `line`, `window` and `help NAME`, their parts a tab apart. Gives 1, or 0 with
// the toolkit's menus left as they were.
uint64_t twig_menu_build(const char *text) {
    @autoreleasepool {
        NSMenu *old = NSApp.mainMenu;
        NSMenu *window = NSApp.windowsMenu;
        NSString *said = text ? [NSString stringWithUTF8String:text] : nil;
        if (!old || !window || !said || g_items) return 0;
        for (NSString *name in @[ @"hide:", @"hideOtherApplications:", @"unhideAllApplications:", @"cmdQuit:", @"performClose:", @"toggleFullScreen:" ]) {
            if (!find_action(old, NSSelectorFromString(name))) return 0;
        }
        g_items = [NSMutableDictionary dictionary];
        g_chosen = [NSMutableArray array];
        g_target = [TwigMenuTarget new];
        NSMenu *bar = [[NSMenu alloc] init];
        NSMenu *help = nil;
        NSMenu *top = nil;
        NSMenu *at = nil;
        for (NSString *line in [said componentsSeparatedByString:@"\n"]) {
            NSArray<NSString *> *part = [line componentsSeparatedByString:@"\t"];
            NSString *kind = part[0];
            NSString *name = part.count > 1 ? part[1] : @"";
            if ([kind isEqualToString:@"menu"] || [kind isEqualToString:@"help"]) {
                NSMenuItem *item = [bar addItemWithTitle:name action:nil keyEquivalent:@""];
                top = at = item.submenu = new_menu(name);
                if ([kind isEqualToString:@"help"]) help = top;
            } else if ([kind isEqualToString:@"window"]) {
                NSMenuItem *item = [bar addItemWithTitle:@"Window" action:nil keyEquivalent:@""];
                for (NSMenuItem *was in old.itemArray) if (was.submenu == window) was.submenu = nil;
                item.submenu = window;
            } else if ([kind isEqualToString:@"line"]) {
                [at addItem:NSMenuItem.separatorItem];
            } else if ([kind isEqualToString:@"sub"]) {
                NSMenuItem *item = [top addItemWithTitle:name action:nil keyEquivalent:@""];
                at = item.submenu = new_menu(name);
            } else if ([kind isEqualToString:@"end"]) {
                at = top;
            } else if ([kind isEqualToString:@"system"]) {
                (void)add_system(old, at, name);
            } else if ([kind isEqualToString:@"item"] && part.count > 2) {
                NSMenuItem *item = [at addItemWithTitle:part[2] action:@selector(chosen:) keyEquivalent:@""];
                item.target = g_target;
                item.representedObject = name;
                g_items[name] = item;
            }
        }
        NSApp.mainMenu = bar;
        if (help) NSApp.helpMenu = help;
        return 1;
    }
}

// How one item is now: 1 available, 2 ticked, and for "fullScreen" 4 while the screen is filled.
void twig_menu_item(const char *id, uint64_t state, const char *key, uint64_t mods) {
    @autoreleasepool {
        NSMenuItem *item = id ? g_items[[NSString stringWithUTF8String:id]] : nil;
        if (!item) return;
        item.enabled = (state & 1) != 0;
        if (item.target != g_target) { item.title = (state & 4) ? @"Exit Full Screen" : @"Enter Full Screen"; return; }
        item.state = (state & 2) ? NSControlStateValueOn : NSControlStateValueOff;
        item.keyEquivalent = (key ? [NSString stringWithUTF8String:key] : nil) ?: @"";
        NSEventModifierFlags flags = 0;
        if (mods & 1) flags |= NSEventModifierFlagCommand;
        if (mods & 2) flags |= NSEventModifierFlagShift;
        if (mods & 4) flags |= NSEventModifierFlagOption;
        if (mods & 8) flags |= NSEventModifierFlagControl;
        item.keyEquivalentModifierMask = flags;
    }
}

// The next command chosen in the menus, its id written to `out`; its length, 0 when there is none.
uint64_t twig_menu_next(uint8_t *out, size_t cap) {
    @autoreleasepool {
        if (g_chosen.count == 0) return 0;
        const char *id = [g_chosen[0] UTF8String];
        size_t n = strlen(id);
        if (n > cap) n = 0;
        memcpy(out, id, n);
        [g_chosen removeObjectAtIndex:0];
        return n;
    }
}
