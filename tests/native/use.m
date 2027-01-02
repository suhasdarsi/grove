// Loaded into the real Twig by tests/use.py: moves, presses and types at it through the system's own
// queue of events, as a hand does, and tells what is on the screen from the tree a screen reader
// reads. It is told what to do a line at a time, and answers each. Nobody sees or feels it run: the
// program has no Dock icon and cannot come to the front, and its window is clear and behind all others.
#import <AppKit/AppKit.h>
#import <objc/runtime.h>

static NSWindow *g_window;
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

// An event every few milliseconds, as from a hand.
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

static void mouse(NSEventType of, NSPoint at, NSInteger clicks) {
    post([NSEvent mouseEventWithType:of location:at modifierFlags:0 timestamp:NSProcessInfo.processInfo.systemUptime windowNumber:g_window.windowNumber
                             context:nil eventNumber:0 clickCount:clicks pressure:clicks ? 1 : 0]);
}

static void key(NSString *name) {
    NSDictionary *codes = @{ @"Down": @[ @125, @"\uF701" ], @"Up": @[ @126, @"\uF700" ], @"Left": @[ @123, @"\uF702" ], @"Right": @[ @124, @"\uF703" ], @"Home": @[ @115, @"\uF729" ], @"End": @[ @119, @"\uF72B" ], @"PageUp": @[ @116, @"\uF72C" ], @"PageDown": @[ @121, @"\uF72D" ],
                              @"Enter": @[ @36, @"\r" ], @"Escape": @[ @53, @"\x1b" ], @"Space": @[ @49, @" " ], @"Tab": @[ @48, @"\t" ] };
    NSEventModifierFlags flags = 0;
    while ([name hasPrefix:@"Cmd+"] || [name hasPrefix:@"Shift+"]) {
        flags |= [name hasPrefix:@"Cmd+"] ? NSEventModifierFlagCommand : NSEventModifierFlagShift;
        name = [name substringFromIndex:[name rangeOfString:@"+"].location + 1];
    }
    NSArray *known = codes[name];
    NSUInteger letter = known ? NSNotFound : [@"asdfhgzxcv" rangeOfString:name].location;
    press(known ? [known[0] unsignedShortValue] : letter == NSNotFound ? 0 : (unsigned short)letter, known ? known[1] : name, flags);
}

// ---- what is on the screen

static NSString *flat(id x) { return x ? [[[x description] stringByReplacingOccurrencesOfString:@"\n" withString:@" "] stringByReplacingOccurrencesOfString:@"\t" withString:@" "] : @""; }

// Each part of the window: its kind, its name or words, whether it has the keys, and where it is from the window's top left.
static void tell_tree(id of, int deep, NSMutableString *out) {
    NSRect w = [g_window convertRectToScreen:[g_window.contentView convertRect:g_window.contentView.bounds toView:nil]];
    id keyed = [(id)g_window.firstResponder accessibilityFocusedUIElement];
    for (id x in [of accessibilityChildren]) {
        NSRect f = [x accessibilityFrame];
        NSString *name = [x accessibilityLabel], *words = flat([x accessibilityValue]);
        [out appendFormat:@"%d\t%@\t%@\t%@\t%d\t%.1f\t%.1f\t%.1f\t%.1f\n", deep, [x accessibilityIdentifier] ?: @"", flat(name), words, x == keyed,
             f.origin.x - w.origin.x, NSMaxY(w) - NSMaxY(f), f.size.width, f.size.height];
        tell_tree(x, deep + 1, out);
    }
}

static void answer(NSString *with) { fprintf(stderr, "%s=== done\n", with.UTF8String); fflush(stderr); }

// Answers once all it posted has been taken, and what that led to has been drawn.
static void when_done(void) {
    if (g_queue.count) { wait_then(0.004, ^{ when_done(); }); return; }
    wait_then(0.05, ^{ answer(@""); });
}

static void act_on(NSString *line) {
    NSArray<NSString *> *p = [line componentsSeparatedByString:@"\t"];
    NSString *what = p[0];
    NSSize size = g_window.contentView.frame.size;
    NSPoint at = p.count > 2 ? NSMakePoint(p[1].doubleValue, size.height - p[2].doubleValue) : NSZeroPoint;
    if ([what isEqual:@"tree"]) { NSMutableString *out = [NSMutableString string]; tell_tree(g_window.firstResponder, 0, out); answer(out); return; }
    if ([what isEqual:@"size"]) { answer([NSString stringWithFormat:@"%.0f\t%.0f\n", size.width, size.height]); return; }
    if ([what isEqual:@"close"]) { answer(@""); [g_window performClose:nil]; return; }
    if ([what isEqual:@"resize"]) { NSRect f = g_window.frame; f.size = NSMakeSize(p[1].doubleValue, p[2].doubleValue); [g_window setFrame:f display:YES]; }
    if ([what isEqual:@"move"] || [what isEqual:@"press"] || [what isEqual:@"slip"]) mouse(NSEventTypeMouseMoved, at, 0);
    if ([what isEqual:@"press"]) { mouse(NSEventTypeLeftMouseDown, at, 1); mouse(NSEventTypeLeftMouseUp, at, 1); }
    // A hand that moves a few points between the button going down and coming up.
    if ([what isEqual:@"slip"]) {
        mouse(NSEventTypeLeftMouseDown, at, 1);
        for (int k = 1; k < 4; k++) mouse(NSEventTypeLeftMouseDragged, NSMakePoint(at.x + k, at.y + k), 1);
        mouse(NSEventTypeLeftMouseUp, NSMakePoint(at.x + 3, at.y + 3), 1);
    }
    if ([what isEqual:@"type"]) type(p[1]);
    if ([what isEqual:@"key"]) key(p[1]);
    when_done();
}

// A line of what to do from tests/use.py at a time; when it has gone, so does this.
static void take_orders(void) {
    dispatch_async(dispatch_get_global_queue(0, 0), ^{
        char *line = NULL;
        size_t room = 0;
        ssize_t n;
        while ((n = getline(&line, &room, stdin)) > 0) {
            NSString *s = [[NSString alloc] initWithBytes:line length:(NSUInteger)(n - 1) encoding:NSUTF8StringEncoding];
            dispatch_sync(dispatch_get_main_queue(), ^{ act_on(s); });
            // Reading on would hold stdin, which a program that ends waits for.
            if ([s isEqual:@"close"]) return;
        }
        _exit(5);
    });
}

// ---- out of the person's way

__attribute__((constructor)) static void begin(void) {
    // Only asked whether it is there.
    if (getenv("TWIG_THERE")) _exit(7);
    Method policy = class_getInstanceMethod(NSApplication.class, @selector(setActivationPolicy:));
    BOOL (*set_policy)(id, SEL, NSInteger) = (void *)method_getImplementation(policy);
    swap(NSApplication.class, @selector(setActivationPolicy:), ^BOOL(id app, NSInteger wanted) { return set_policy(app, @selector(setActivationPolicy:), NSApplicationActivationPolicyProhibited); });
    swap(NSApplication.class, @selector(activateIgnoringOtherApps:), ^(id app, BOOL other) {});
    swap(NSApplication.class, @selector(isActive), ^BOOL(id app) { return YES; });
    swap(NSApplication.class, @selector(keyWindow), ^NSWindow *(id app) { return g_window; });
    swap(NSWindow.class, @selector(isKeyWindow), ^BOOL(NSWindow *w) { return w == g_window; });
    swap(NSWindow.class, @selector(makeKeyAndOrderFront:), ^(NSWindow *w, id sender) {
        if (g_window) return;
        g_window = w;
        g_queue = [NSMutableArray array];
        post_next();
        w.alphaValue = 0;
        w.collectionBehavior = NSWindowCollectionBehaviorTransient | NSWindowCollectionBehaviorIgnoresCycle;
        w.ignoresMouseEvents = YES;
        [w orderBack:nil];
        take_orders();
        // Ends it if it hangs.
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 60 * NSEC_PER_SEC), dispatch_get_global_queue(0, 0), ^{ fprintf(stderr, "took too long\n"); _exit(4); });
    });
}
