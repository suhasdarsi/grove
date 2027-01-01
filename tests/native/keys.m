// Loaded into the real Twig by tests/keys.py: types at it through the system's own queue of events,
// as a keyboard does, with no press of the mouse first. Nobody sees or feels it run: the program
// has no Dock icon and cannot come to the front, and its window is clear and behind all others.
#import <AppKit/AppKit.h>
#import <objc/runtime.h>

static NSWindow *g_window;
static bool g_keyed = true;
static NSMutableArray<NSEvent *> *g_queue;

static void swap(Class of, SEL name, id body) {
    Method m = class_getInstanceMethod(of, name);
    if (!m) { fprintf(stderr, "no %s\n", sel_getName(name)); exit(3); }
    class_replaceMethod(of, name, imp_implementationWithBlock(body), method_getTypeEncoding(m));
}

static void wait_then(double secs, dispatch_block_t body) {
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(secs * NSEC_PER_SEC)), dispatch_get_main_queue(), body);
}

// ---- what a person does

// A key every few milliseconds: no keyboard gives a whole line at once.
static void post(NSEvent *e) { [g_queue addObject:e]; }

static void post_next(void) {
    if (g_queue.count) { [NSApp postEvent:g_queue[0] atStart:NO]; [g_queue removeObjectAtIndex:0]; }
    wait_then(0.004, ^{ post_next(); });
}

static void press(unsigned short code, NSString *letters, NSEventModifierFlags flags) {
    for (NSNumber *type in @[ @(NSEventTypeKeyDown), @(NSEventTypeKeyUp) ]) {
        post([NSEvent keyEventWithType:type.unsignedIntegerValue location:NSZeroPoint modifierFlags:flags timestamp:NSProcessInfo.processInfo.systemUptime
                                      windowNumber:g_window.windowNumber context:nil characters:letters charactersIgnoringModifiers:letters isARepeat:NO keyCode:code]);
    }
}

static void type(NSString *words) {
    [words enumerateSubstringsInRange:NSMakeRange(0, words.length) options:NSStringEnumerationByComposedCharacterSequences
                           usingBlock:^(NSString *letter, NSRange a, NSRange b, BOOL *stop) { press(0, letter, 0); }];
}

static void enter(void) { press(36, @"\r", 0); }
static void tab(NSEventModifierFlags flags) { press(48, flags ? @"\x19" : @"\t", flags); }
static void escape(void) { press(53, @"\x1b", 0); }
static void new_page(void) { press(45, @"n", NSEventModifierFlagCommand); }

static void page(NSString *name, NSString *words) { new_page(); type(name); enter(); type(words); }

static void click(NSPoint at) {
    for (NSNumber *type in @[ @(NSEventTypeLeftMouseDown), @(NSEventTypeLeftMouseUp) ]) {
        post([NSEvent mouseEventWithType:type.unsignedIntegerValue location:at modifierFlags:0 timestamp:NSProcessInfo.processInfo.systemUptime
                                        windowNumber:g_window.windowNumber context:nil eventNumber:0 clickCount:1 pressure:1]);
    }
}

static void tell(NSNotificationName name, id of) { [NSNotificationCenter.defaultCenter postNotificationName:name object:of]; }

static void keyed(bool on) {
    g_keyed = on;
    tell(on ? NSWindowDidBecomeKeyNotification : NSWindowDidResignKeyNotification, g_window);
    tell(on ? NSApplicationDidBecomeActiveNotification : NSApplicationDidResignActiveNotification, NSApp);
}

static void choose(NSMenu *menu, NSString *title) {
    for (NSMenuItem *item in menu.itemArray) {
        if ([item.title isEqualToString:title]) { [menu performActionForItemAtIndex:[menu indexOfItem:item]]; return; }
        if (item.submenu) choose(item.submenu, title);
    }
}

// As VoiceOver does it.
static bool press_named(id of, NSString *name) {
    for (id x in [of accessibilityChildren]) {
        if ([[x accessibilityLabel] hasPrefix:name] && [x accessibilityPerformPress]) return true;
        if (press_named(x, name)) return true;
    }
    return false;
}

static bool has_text(id of, NSString *words) {
    for (id x in [of accessibilityChildren]) {
        id value = [x accessibilityValue];
        if (([value isKindOfClass:NSString.class] && [value isEqualToString:words]) || has_text(x, words)) return true;
    }
    return false;
}

static NSArray<dispatch_block_t> *steps(void) {
    NSString *what = @(getenv("TWIG_KEYS") ?: "");
    if ([what isEqualToString:@"short"]) return @[ ^{ page(@"Again", @"words"); } ];
    NSView<NSTextInputClient> *view = (id)g_window.firstResponder;
    return @[
        ^{ page(@"Launched", @"one"); enter(); type(@"two"); tab(0); enter(); type(@"three"); tab(NSEventModifierFlagShift); press(126, @"\uF700", 0); press(119, @"\uF72B", 0); type(@"s"); escape(); },
        ^{ press(40, @"k", NSEventModifierFlagCommand); type(@"three"); },
        ^{ enter(); },
        ^{ escape(); escape(); page(@"Searched", @"words"); },
        // Another app in front, and back.
        ^{ keyed(false); },
        ^{ keyed(true); page(@"Switched", @"words"); },
        ^{ keyed(false); [NSApp hide:nil]; },
        ^{ [NSApp unhideWithoutActivation]; keyed(true); page(@"Hidden", @"words"); },
        // Minimised, without the picture of it that the Dock would show.
        ^{ keyed(false); tell(NSWindowWillMiniaturizeNotification, g_window); [g_window orderOut:nil]; tell(NSWindowDidMiniaturizeNotification, g_window); },
        ^{ [g_window orderBack:nil]; tell(NSWindowDidDeminiaturizeNotification, g_window); keyed(true); page(@"Minimised", @"words"); },
        ^{ choose(NSApp.mainMenu, @"New page"); },
        ^{ type(@"Chosen"); enter(); type(@"words"); },
        // Asking once is what has the tree made.
        ^{ (void)press_named(view, @"none"); },
        ^{ if (!press_named(view, @"Search")) fprintf(stderr, "nothing to press\n"); },
        ^{ type(@"zebra"); },
        ^{ if (!has_text(view, @"zebra")) fprintf(stderr, "what was typed after VoiceOver's press did not arrive\n"); escape(); },
        // As macOS hands over many letters at once.
        ^{ new_page(); },
        ^{ [view insertText:@"Many at once" replacementRange:NSMakeRange(NSNotFound, 0)]; enter(); },
        ^{ [view insertText:@"all of it" replacementRange:NSMakeRange(NSNotFound, 0)]; },
        ^{ page(@"Composed", @"a"); },
        ^{ [view setMarkedText:@"niwa" selectedRange:NSMakeRange(4, 0) replacementRange:NSMakeRange(NSNotFound, 0)]; },
        ^{ [view insertText:@"\u5ead" replacementRange:NSMakeRange(NSNotFound, 0)]; type(@"b"); },
        ^{ click(NSMakePoint(g_window.frame.size.width - 60, 60)); },
        ^{ page(@"Clicked", @"words"); },
    ];
}

static void run(NSArray<dispatch_block_t> *list, NSUInteger at) {
    if (g_queue.count) { wait_then(0.05, ^{ run(list, at); }); return; }
    if (at == list.count) { [g_window performClose:nil]; return; }
    list[at]();
    // Longer than a tick, and than the time a save waits.
    wait_then(0.4, ^{ run(list, at + 1); });
}

// ---- out of the person's way

__attribute__((constructor)) static void begin(void) {
    Method policy = class_getInstanceMethod(NSApplication.class, @selector(setActivationPolicy:));
    BOOL (*set_policy)(id, SEL, NSInteger) = (void *)method_getImplementation(policy);
    swap(NSApplication.class, @selector(setActivationPolicy:), ^BOOL(id app, NSInteger wanted) { return set_policy(app, @selector(setActivationPolicy:), NSApplicationActivationPolicyProhibited); });
    swap(NSApplication.class, @selector(activateIgnoringOtherApps:), ^(id app, BOOL other) {});
    swap(NSApplication.class, @selector(isActive), ^BOOL(id app) { return g_keyed; });
    swap(NSApplication.class, @selector(keyWindow), ^NSWindow *(id app) { return g_keyed ? g_window : nil; });
    swap(NSWindow.class, @selector(isKeyWindow), ^BOOL(NSWindow *w) { return g_keyed && w == g_window; });
    swap(NSWindow.class, @selector(makeKeyAndOrderFront:), ^(NSWindow *w, id sender) {
        if (g_window) return;
        g_window = w;
        g_queue = [NSMutableArray array];
        post_next();
        w.alphaValue = 0;
        w.collectionBehavior = NSWindowCollectionBehaviorTransient | NSWindowCollectionBehaviorIgnoresCycle;
        w.ignoresMouseEvents = YES;
        [w orderBack:nil];
        wait_then(strtod(getenv("TWIG_WAIT") ?: "1", NULL), ^{ run(steps(), 0); });
        // Ends it if it hangs.
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 40 * NSEC_PER_SEC), dispatch_get_global_queue(0, 0), ^{ fprintf(stderr, "took too long\n"); _exit(4); });
    });
}
