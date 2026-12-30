// What Blood's window toolkit has no call for: the menu bar, what a screen reader reads, and where the window and the displays
// are. `native.blood` calls it; what the menus hold and where a window goes is decided in Blood.
#import <AppKit/AppKit.h>
#import <ColorSync/ColorSync.h>
#import <objc/runtime.h>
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

// ---- what a screen reader reads

// The window's view draws everything itself, so the toolkit has nothing to say of it. `native.blood`
// gives a tree of what is on it, and these are its nodes. Nothing is made until macOS asks for it.
@interface TwigNode : NSAccessibilityElement
@property (copy) NSString *key;
@property (copy) NSString *kind;
@property (copy) NSString *name;
@property (copy) NSString *text;
@property (weak) TwigNode *up;
@property NSMutableArray<TwigNode *> *under;
@property NSRect place;
@property BOOL has_keys;
@property BOOL off;
@property NSRange chosen;
@property NSArray<NSNumber *> *starts;
@end

static __weak NSView *g_view;
static bool g_asked = false;
static bool g_no_view = false;
static NSMutableDictionary<NSString *, TwigNode *> *g_nodes;
static NSArray<TwigNode *> *g_tops;
static TwigNode *g_on;
static NSMutableArray<NSString *> *g_wants;

static void wake(void) {
    NSEvent *e = [NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint modifierFlags:0 timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0];
    if (e && NSApp) [NSApp postEvent:e atStart:NO];
}

static void ask(void) {
    if (g_asked) return;
    g_asked = true;
    wake();
}

static void want(NSString *what) {
    if (!g_wants) g_wants = [NSMutableArray array];
    [g_wants addObject:what];
    wake();
}

@implementation TwigNode
- (BOOL)writes { return [self.kind isEqualToString:@"text"] || [self.kind isEqualToString:@"line"]; }
- (BOOL)holds { return [@[ @"group", @"list", @"grid", @"dialog" ] containsObject:self.kind]; }
- (BOOL)isAccessibilityElement { return YES; }
- (NSAccessibilityRole)accessibilityRole {
    if ([self.kind isEqualToString:@"text"]) return NSAccessibilityTextAreaRole;
    if ([self.kind isEqualToString:@"line"]) return NSAccessibilityTextFieldRole;
    if ([self.kind isEqualToString:@"heading"]) return @"AXHeading";
    if ([self.kind isEqualToString:@"words"] || [self.kind isEqualToString:@"item"]) return NSAccessibilityStaticTextRole;
    if ([self.kind isEqualToString:@"button"] || [self.kind isEqualToString:@"switch"]) return NSAccessibilityButtonRole;
    if ([self.kind isEqualToString:@"list"] || [self.kind isEqualToString:@"grid"]) return NSAccessibilityListRole;
    return NSAccessibilityGroupRole;
}
- (NSAccessibilitySubrole)accessibilitySubrole { return [self.kind isEqualToString:@"dialog"] ? NSAccessibilityDialogSubrole : nil; }
- (NSString *)accessibilityRoleDescription {
    if ([self.kind isEqualToString:@"switch"]) return @"switch";
    if ([self.kind isEqualToString:@"grid"]) return @"table";
    if ([self.kind isEqualToString:@"item"]) return @"block";
    return NSAccessibilityRoleDescription(self.accessibilityRole, self.accessibilitySubrole);
}
- (NSString *)accessibilityIdentifier { return self.key; }
- (NSString *)accessibilityLabel { return [self.kind isEqualToString:@"words"] || [self.kind isEqualToString:@"item"] ? nil : self.name; }
- (id)accessibilityValue {
    if ([self writes]) return self.text;
    return [self.kind isEqualToString:@"words"] || [self.kind isEqualToString:@"item"] ? self.name : nil;
}
- (id)accessibilityParent { return self.up ?: NSAccessibilityUnignoredAncestor(g_view); }
- (NSArray *)accessibilityChildren { return [self holds] ? self.under : nil; }
- (BOOL)isAccessibilityEnabled { return !self.off; }
- (BOOL)isAccessibilityFocused { return self.has_keys; }
- (void)setAccessibilityFocused:(BOOL)on { if (on && !self.has_keys) want([@"focus\t" stringByAppendingString:self.key]); }
- (id)accessibilityWindow { return g_view.window; }
- (id)accessibilityTopLevelUIElement { return g_view.window; }
- (NSRect)onScreen:(NSRect)r {
    NSView *v = g_view;
    if (!v.isFlipped) r.origin.y = v.bounds.size.height - r.origin.y - r.size.height;
    return !v.window ? r : [v.window convertRectToScreen:[v convertRect:r toView:nil]];
}
- (NSRect)accessibilityFrame { return [self onScreen:self.place]; }
- (BOOL)accessibilityPerformPress {
    if (self.off || [self writes] || [self holds] || [self.kind isEqualToString:@"words"]) return NO;
    want([@"press\t" stringByAppendingString:self.key]);
    return YES;
}
- (BOOL)accessibilityPerformShowMenu {
    if (self.off || [self holds]) return NO;
    want([@"menu\t" stringByAppendingString:self.key]);
    return YES;
}
- (BOOL)isAccessibilitySelectorAllowed:(SEL)s {
    if (s == @selector(accessibilityPerformPress)) return !self.off && ![self writes] && ![self holds] && ![self.kind isEqualToString:@"words"];
    NSString *name = NSStringFromSelector(s);
    if (![self writes]) for (NSString *part in @[ @"SelectedText", @"NumberOfCharacters", @"InsertionPoint", @"VisibleCharacterRange" ]) if ([name containsString:part]) return NO;
    return [super isAccessibilitySelectorAllowed:s];
}

// The text being written, with its caret, as any field says it.
- (NSInteger)accessibilityNumberOfCharacters { return (NSInteger)self.text.length; }
- (NSRange)accessibilitySelectedTextRange { return self.chosen; }
- (void)setAccessibilitySelectedTextRange:(NSRange)r {
    if (![self writes] || NSMaxRange(r) > self.text.length) return;
    want([NSString stringWithFormat:@"caret\t%lu\t%lu\t%@", (unsigned long)r.location, (unsigned long)NSMaxRange(r), self.key]);
}
- (NSArray<NSValue *> *)accessibilitySelectedTextRanges { return @[ [NSValue valueWithRange:self.chosen] ]; }
- (NSString *)accessibilitySelectedText { return [self accessibilityStringForRange:self.chosen]; }
- (NSRange)accessibilityVisibleCharacterRange { return NSMakeRange(0, self.text.length); }
- (NSString *)accessibilityStringForRange:(NSRange)r {
    if (r.location > self.text.length) return nil;
    r.length = MIN(r.length, self.text.length - r.location);
    return [self.text substringWithRange:r];
}
- (NSAttributedString *)accessibilityAttributedStringForRange:(NSRange)r {
    NSString *s = [self accessibilityStringForRange:r];
    return s ? [[NSAttributedString alloc] initWithString:s] : nil;
}
- (NSRange)accessibilityRangeForIndex:(NSInteger)i {
    if (i < 0 || (NSUInteger)i >= self.text.length) return NSMakeRange(self.text.length, 0);
    return [self.text rangeOfComposedCharacterSequenceAtIndex:(NSUInteger)i];
}
- (NSInteger)accessibilityLineForIndex:(NSInteger)i {
    NSInteger line = 0;
    for (NSUInteger k = 0; k < self.starts.count; k++) if (self.starts[k].integerValue <= i) line = (NSInteger)k;
    return line;
}
- (NSRange)accessibilityRangeForLine:(NSInteger)line {
    NSUInteger n = self.text.length;
    if (self.starts.count == 0) return NSMakeRange(0, n);
    if (line < 0 || (NSUInteger)line >= self.starts.count) return NSMakeRange(n, 0);
    NSUInteger from = MIN(self.starts[(NSUInteger)line].unsignedIntegerValue, n);
    NSUInteger to = (NSUInteger)line + 1 < self.starts.count ? MIN(self.starts[(NSUInteger)line + 1].unsignedIntegerValue, n) : n;
    return NSMakeRange(from, to > from ? to - from : 0);
}
- (NSInteger)accessibilityInsertionPointLineNumber { return [self accessibilityLineForIndex:(NSInteger)self.chosen.location]; }
- (NSRect)accessibilityFrameForRange:(NSRange)r {
    NSRect at = self.place;
    NSUInteger n = MAX(self.starts.count, 1u);
    at.size.height /= n;
    at.origin.y += at.size.height * [self accessibilityLineForIndex:(NSInteger)r.location];
    return [self onScreen:at];
}
@end

static NSArray *view_children(NSView *self, SEL _cmd) {
    g_view = self;
    ask();
    return g_tops ?: @[];
}

static id view_focused(NSView *self, SEL _cmd) {
    g_view = self;
    ask();
    return g_on ?: self;
}

static id view_hit(NSView *self, SEL _cmd, NSPoint p) {
    g_view = self;
    ask();
    TwigNode *found = nil;
    NSArray<TwigNode *> *in = g_tops;
    while (in) {
        TwigNode *next = nil;
        for (TwigNode *n in in) if (NSPointInRect(p, n.accessibilityFrame)) next = n;
        if (!next) break;
        found = next;
        in = next.accessibilityChildren;
    }
    return found ?: self;
}

// Whether macOS has asked what is in the window. The first call takes over what the window's view
// answers; without the toolkit's view by its name, what the toolkit says stays.
uint64_t twig_ax_wanted(void) {
    static dispatch_once_t once;
    dispatch_once(&once, ^{
        Class view = NSClassFromString(@"UiMetalView");
        if (!view) { g_no_view = true; return; }
        class_replaceMethod(view, @selector(accessibilityChildren), (IMP)view_children, "@@:");
        class_replaceMethod(view, @selector(accessibilityFocusedUIElement), (IMP)view_focused, "@@:");
        class_replaceMethod(view, @selector(accessibilityHitTest:), (IMP)view_hit, "@@:{CGPoint=dd}");
    });
    return g_asked && !g_no_view ? 1 : 0;
}

static NSString *plain(NSString *s) {
    if (![s containsString:@"\\"]) return s;
    NSMutableString *out = [NSMutableString string];
    for (NSUInteger i = 0; i < s.length; i++) {
        unichar c = [s characterAtIndex:i];
        if (c == '\\' && i + 1 < s.length) { unichar d = [s characterAtIndex:++i]; c = d == 'n' ? '\n' : d == 't' ? '\t' : d == 'r' ? '\r' : d; }
        [out appendString:[NSString stringWithCharacters:&c length:1]];
    }
    return out;
}

// The tree as it is now, a line for each node, what holds others before them: id, parent's id,
// kind, name, value, x, y, width, height, flags (1 has the keys, 2 is off), what is chosen from and
// to, and where the lines start, a tab apart. A node keeps its object for as long as it is there.
void twig_ax_tree(const char *text) {
    @autoreleasepool {
        NSString *said = text ? [NSString stringWithUTF8String:text] : nil;
        if (!said) return;
        NSMutableDictionary<NSString *, TwigNode *> *now = [NSMutableDictionary dictionary];
        NSMutableArray<TwigNode *> *tops = [NSMutableArray array];
        TwigNode *on = nil;
        TwigNode *was_on = g_on;
        NSString *was_text = [was_on.text copy];
        NSString *was_name = [was_on.name copy];
        NSRange was_chosen = was_on.chosen;
        NSSet *was_keys = [NSSet setWithArray:g_nodes.allKeys ?: @[]];
        for (NSString *line in [said componentsSeparatedByString:@"\n"]) {
            NSArray<NSString *> *part = [line componentsSeparatedByString:@"\t"];
            if (part.count < 13) continue;
            NSString *key = plain(part[0]);
            if (now[key]) continue;
            TwigNode *n = g_nodes[key] ?: [TwigNode new];
            n.key = key;
            n.kind = part[2];
            n.name = plain(part[3]);
            n.text = plain(part[4]);
            n.place = NSMakeRect(part[5].doubleValue, part[6].doubleValue, part[7].doubleValue, part[8].doubleValue);
            NSInteger flags = part[9].integerValue;
            n.has_keys = (flags & 1) != 0;
            n.off = (flags & 2) != 0;
            NSUInteger lo = (NSUInteger)part[10].integerValue, hi = (NSUInteger)part[11].integerValue;
            n.chosen = NSMakeRange(lo, hi > lo ? hi - lo : 0);
            NSMutableArray<NSNumber *> *starts = [NSMutableArray array];
            for (NSString *s in [part[12] componentsSeparatedByString:@","]) if (s.length) [starts addObject:@(s.integerValue)];
            n.starts = starts;
            n.under = [NSMutableArray array];
            TwigNode *up = now[plain(part[1])];
            n.up = up;
            [(up ? up.under : tops) addObject:n];
            now[key] = n;
            if (n.has_keys) on = n;
        }
        g_nodes = now;
        g_tops = tops;
        g_on = on;
        NSView *view = g_view;
        if (![was_keys isEqualToSet:[NSSet setWithArray:now.allKeys]] && view) NSAccessibilityPostNotification(view, NSAccessibilityLayoutChangedNotification);
        if (on && on != was_on) {
            NSAccessibilityPostNotification(on, NSAccessibilityFocusedUIElementChangedNotification);
        } else if (on && [on writes]) {
            if (![on.text isEqualToString:was_text]) NSAccessibilityPostNotification(on, NSAccessibilityValueChangedNotification);
            if (!NSEqualRanges(on.chosen, was_chosen)) NSAccessibilityPostNotification(on, NSAccessibilitySelectedTextChangedNotification);
        } else if (on && ![on.name isEqualToString:was_name]) {
            NSAccessibilityPostNotification(on, NSAccessibilityTitleChangedNotification);
        }
    }
}

// Says something, at once or after what is being said.
void twig_ax_say(const char *text, uint64_t now) {
    @autoreleasepool {
        NSString *said = text ? [NSString stringWithUTF8String:text] : nil;
        NSWindow *window = g_view.window;
        if (!said || !window) return;
        NSAccessibilityPostNotificationWithUserInfo(window, NSAccessibilityAnnouncementRequestedNotification, @{
            NSAccessibilityAnnouncementKey : said,
            NSAccessibilityPriorityKey : @(now ? NSAccessibilityPriorityHigh : NSAccessibilityPriorityMedium),
        });
    }
}

// The next thing asked of a node: "press", "focus" or "menu" with its id, or "caret" with where from
// and to and its id, a tab apart. Its length; 0 when there is none.
uint64_t twig_ax_next(uint8_t *out, size_t cap) {
    @autoreleasepool {
        while (g_wants.count > 0) {
            const char *what = [g_wants[0] UTF8String];
            size_t n = strlen(what);
            if (n <= cap) memcpy(out, what, n);
            [g_wants removeObjectAtIndex:0];
            if (n <= cap) return n;
        }
        return 0;
    }
}
