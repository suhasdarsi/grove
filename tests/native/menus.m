// Puts Twig's menus over the ones Blood's window toolkit makes, in a program with no window, no
// Dock icon and no focus, and presses keys at them. Run by tests/menus.py.
#import <AppKit/AppKit.h>

uint64_t twig_menu_build(const char *text);
void twig_menu_item(const char *id, uint64_t state, const char *key, uint64_t mods);
uint64_t twig_menu_next(uint8_t *out, size_t cap);
uint64_t twig_displays(double *areas, size_t areas_len, uint64_t *marks, size_t marks_len);
uint64_t twig_window(double *place, size_t place_len, uint64_t *mark, size_t mark_len);

@interface Toolkit : NSObject
@property int quits;
@end
@implementation Toolkit
- (void)cmdQuit:(id)sender { self.quits++; }
@end

static NSMenu *add_menu(NSMenu *bar, NSString *name) {
    NSMenuItem *item = [[NSMenuItem alloc] init];
    [bar addItem:item];
    return item.submenu = [[NSMenu alloc] initWithTitle:name];
}

// As build_native_menus in the toolkit's shell_mac.m has them.
static void toolkit_menus(Toolkit *del) {
    NSMenu *bar = [[NSMenu alloc] init];
    NSApp.mainMenu = bar;
    NSMenu *app = add_menu(bar, @"Twig");
    [app addItemWithTitle:@"Hide Twig" action:@selector(hide:) keyEquivalent:@"h"];
    [app addItemWithTitle:@"Hide Others" action:@selector(hideOtherApplications:) keyEquivalent:@"h"].keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagOption;
    [app addItemWithTitle:@"Show All" action:@selector(unhideAllApplications:) keyEquivalent:@""];
    [app addItemWithTitle:@"Quit Twig" action:@selector(cmdQuit:) keyEquivalent:@"q"].target = del;
    NSMenu *edit = add_menu(bar, @"Edit");
    [edit addItemWithTitle:@"Undo" action:@selector(undo:) keyEquivalent:@"z"];
    NSMenu *view = add_menu(bar, @"View");
    [view addItemWithTitle:@"Enter Full Screen" action:@selector(toggleFullScreen:) keyEquivalent:@"f"].keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagControl;
    NSMenu *window = add_menu(bar, @"Window");
    [window addItemWithTitle:@"Minimize" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
    [window addItemWithTitle:@"Close" action:@selector(performClose:) keyEquivalent:@"w"];
    NSApp.windowsMenu = window;
}

static bool press(NSString *key, NSEventModifierFlags flags) {
    NSEvent *e = [NSEvent keyEventWithType:NSEventTypeKeyDown location:NSZeroPoint modifierFlags:flags timestamp:0 windowNumber:0 context:nil characters:key charactersIgnoringModifiers:key isARepeat:NO keyCode:0];
    for (NSMenuItem *top in NSApp.mainMenu.itemArray) if ([top.submenu performKeyEquivalent:e]) return true;
    return false;
}

static void show(NSMenu *menu, int depth) {
    for (NSMenuItem *item in menu.itemArray) {
        printf("%*s", depth * 2, "");
        if (item.isSeparatorItem) { printf("--\n"); continue; }
        printf("%s%s%s", item.title.UTF8String, item.enabled ? "" : " (off)", item.state == NSControlStateValueOn ? " (ticked)" : "");
        if (item.keyEquivalent.length) printf(" [%lx %s]", (unsigned long)item.keyEquivalentModifierMask >> 17, [item.keyEquivalent UTF8String]);
        printf("\n");
        if (item.submenu) show(item.submenu, depth + 1);
    }
}

static NSMenuItem *titled(NSMenu *menu, NSString *title) {
    for (NSMenuItem *item in menu.itemArray) {
        if ([item.title isEqualToString:title]) return item;
        NSMenuItem *under = item.submenu ? titled(item.submenu, title) : nil;
        if (under) return under;
    }
    return nil;
}

int main(int argc, char **argv) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyProhibited];
        NSData *text = [NSFileHandle.fileHandleWithStandardInput readDataToEndOfFile];
        NSString *said = [[NSString alloc] initWithData:text encoding:NSUTF8StringEncoding];
        printf("built with no menus to start from: %llu\n", twig_menu_build(said.UTF8String));
        Toolkit *del = [Toolkit new];
        toolkit_menus(del);
        printf("built: %llu\n", twig_menu_build(said.UTF8String));
        twig_menu_item("newPage", 1, "n", 1);
        twig_menu_item("renamePage", 0, "", 0);
        twig_menu_item("focusMode", 3, "\\", 3);
        twig_menu_item("moveUp", 1, "\uF700", 6);
        twig_menu_item("fullScreen", 5, "", 0);
        show(NSApp.mainMenu, 0);
        printf("a command's key is the window's: %d\n", !press(@"n", NSEventModifierFlagCommand));
        printf("quit's key is the menu's: %d, once: %d\n", press(@"q", NSEventModifierFlagCommand), del.quits == 1);
        twig_menu_item("fullScreen", 0, "", 0);
        printf("the full screen key while it is off is the window's: %d\n", !press(@"f", NSEventModifierFlagCommand | NSEventModifierFlagControl));
        NSMenuItem *item = titled(NSApp.mainMenu, @"New page");
        [item.menu performActionForItemAtIndex:[item.menu indexOfItem:item]];
        uint8_t id[64];
        uint64_t n = twig_menu_next(id, sizeof id);
        printf("chosen: %.*s, then %llu\n", (int)n, id, twig_menu_next(id, sizeof id));
        double at[128];
        uint64_t marks[16];
        printf("displays are told: %d\n", twig_displays(at, 128, marks, 16) == NSScreen.screens.count);
        printf("window: %llu\n", twig_window(at, 4, marks, 1));
    }
    return 0;
}
