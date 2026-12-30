// Asks the tree that app/mac/native.m gives macOS what a screen reader asks, on a view in no
// window, in a program with no Dock icon and no focus. Run by tests/screen_reader.py.
#import <AppKit/AppKit.h>

uint64_t twig_ax_wanted(void);
void twig_ax_tree(const char *text);
void twig_ax_say(const char *text, uint64_t now);
uint64_t twig_ax_next(uint8_t *out, size_t cap);

// native.m is built to post here, to see what macOS is told.
static NSMutableArray<NSString *> *told;
void posted(id of, NSAccessibilityNotificationName name) {
    if (!told) told = [NSMutableArray array];
    [told addObject:[NSString stringWithFormat:@"%@ of %@", name, [of respondsToSelector:@selector(accessibilityLabel)] ? ([of accessibilityLabel] ?: @"the view") : @"?"]];
}

static void hand_over(const char *what, NSString *tree) {
    [told removeAllObjects];
    twig_ax_tree(tree.UTF8String);
    printf("%s: %s\n", what, [told componentsJoinedByString:@", "].UTF8String);
}

// The toolkit's view, by its name.
@interface UiMetalView : NSView
@end
@implementation UiMetalView
@end

static void show(NSArray *all, int depth) {
    for (id<NSAccessibility> n in all) {
        NSRect r = n.accessibilityFrame;
        printf("%*s%s", depth * 2, "", n.accessibilityRole.UTF8String);
        if (n.accessibilitySubrole) printf("/%s", n.accessibilitySubrole.UTF8String);
        printf(" (%s) %s", n.accessibilityRoleDescription.UTF8String, n.accessibilityLabel.UTF8String ?: "-");
        if (n.accessibilityValue) printf(" = %s", [n.accessibilityValue description].UTF8String);
        printf(" [%g %g %g %g]", r.origin.x, r.origin.y, r.size.width, r.size.height);
        printf("%s%s\n", n.isAccessibilityFocused ? " focused" : "", n.isAccessibilityEnabled ? "" : " off");
        show(n.accessibilityChildren, depth + 1);
    }
}

static id named(NSArray *all, NSString *name) {
    for (id<NSAccessibility> n in all) {
        if ([n.accessibilityLabel isEqualToString:name] || [n.accessibilityValue isEqual:name]) return n;
        id under = named(n.accessibilityChildren, name);
        if (under) return under;
    }
    return nil;
}

static void asked(const char *what) {
    uint8_t out[256];
    printf("%s:", what);
    uint64_t n;
    while ((n = twig_ax_next(out, sizeof out)) > 0) {
        for (uint64_t i = 0; i < n; i++) if (out[i] == '\t') out[i] = ' ';
        printf(" <%.*s>", (int)n, out);
    }
    printf("\n");
}

static void range(const char *what, NSRange r) { printf("%s: %lu+%lu\n", what, (unsigned long)r.location, (unsigned long)r.length); }

int main(int argc, char **argv) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyProhibited];
        NSString *all = [[NSString alloc] initWithData:[NSFileHandle.fileHandleWithStandardInput readDataToEndOfFile] encoding:NSUTF8StringEncoding];
        NSArray<NSString *> *trees = [all componentsSeparatedByString:@"\f"];
        UiMetalView *view = [[UiMetalView alloc] initWithFrame:NSMakeRect(0, 0, 800, 600)];
        printf("wanted before anything asks: %llu\n", twig_ax_wanted());
        printf("children then: %lu\n", (unsigned long)view.accessibilityChildren.count);
        printf("wanted after: %llu\n", twig_ax_wanted());
        twig_ax_tree(trees[0].UTF8String);
        show(view.accessibilityChildren, 0);
        id<NSAccessibility> text = view.accessibilityFocusedUIElement;
        printf("the keys are on: %s\n", text.accessibilityLabel.UTF8String);
        range("chosen", text.accessibilitySelectedTextRange);
        printf("chosen text: %s\n", text.accessibilitySelectedText.UTF8String);
        range("line 1", [text accessibilityRangeForLine:1]);
        range("the character at 8", [text accessibilityRangeForIndex:8]);
        printf("the caret's line: %ld\n", (long)text.accessibilityInsertionPointLineNumber);
        printf("past the end: %s\n", [text accessibilityStringForRange:NSMakeRange(99, 1)] ? "some" : "none");
        NSRect at = [text accessibilityFrameForRange:NSMakeRange(6, 1)];
        printf("line 1 is at: %g %g %g %g\n", at.origin.x, at.origin.y, at.size.width, at.size.height);
        // 30, 105 from the top of a view that counts from its foot.
        printf("under the pointer: %s\n", [[view accessibilityHitTest:NSMakePoint(30, 495)] accessibilityLabel].UTF8String);
        id<NSAccessibility> button = named(view.accessibilityChildren, @"Status, active");
        printf("a press is taken: %d\n", [button accessibilityPerformPress]);
        printf("the menu is taken: %d\n", [button accessibilityPerformShowMenu]);
        button.accessibilityFocused = YES;
        asked("then");
        id<NSAccessibility> off = named(view.accessibilityChildren, @"Forward");
        printf("a press on what is off: %d\n", [off accessibilityPerformPress]);
        text.accessibilitySelectedTextRange = NSMakeRange(2, 3);
        text.accessibilitySelectedTextRange = NSMakeRange(2, 300);
        asked("a caret, and one past the end");
        // The same thing stays the same object, and what has gone is gone.
        twig_ax_tree(trees[1].UTF8String);
        printf("kept: %d\n", named(view.accessibilityChildren, @"Status, done") == button);
        printf("gone: %d\n", named(view.accessibilityChildren, @"Forward") == nil);
        printf("the keys are now on: %s\n", [view.accessibilityFocusedUIElement accessibilityLabel].UTF8String);
        hand_over("in Find", trees[2]);
        hand_over("on to Replace, as empty", trees[3]);
        hand_over("typed there", trees[4]);
        hand_over("one block", trees[5]);
        hand_over("the block below", trees[6]);
        // In no window there is nobody to say it to: it is only let go.
        twig_ax_say("Level 2", 1);
        twig_ax_tree("");
        printf("nothing left: %lu\n", (unsigned long)view.accessibilityChildren.count);
        printf("the keys are on the view: %d\n", view.accessibilityFocusedUIElement == view);
    }
    return 0;
}
