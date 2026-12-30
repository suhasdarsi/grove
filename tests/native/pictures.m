// The clipboard and drops of app/mac/pictures.m, on pasteboards of this program's own and a view in
// no window: the person's clipboard is not read or written, and nothing shows. Run by tests/pictures.py.
#import <AppKit/AppKit.h>

void twig_clip_board(const char *name);
void twig_clip_read(uint8_t *out, size_t cap, uint64_t *about, size_t about_len);
int64_t twig_clip_save(const char *path);
void twig_drop_take(NSView *view);
uint64_t twig_drop(double *at, size_t at_len);
void twig_drop_allow(uint64_t ok);
uint64_t twig_drop_files(uint8_t *out, size_t cap);

@interface Notes : NSView
@end
@implementation Notes
- (BOOL)isFlipped { return NO; }
@end

// What AppKit hands a view while something is dragged over it.
@interface Drag : NSObject
@property NSPoint draggingLocation;
@property NSPasteboard *draggingPasteboard;
@property NSDragOperation draggingSourceOperationMask;
@end
@implementation Drag
@end

static NSData *picture(NSBitmapImageFileType type) {
    NSBitmapImageRep *rep = [[NSBitmapImageRep alloc] initWithBitmapDataPlanes:NULL pixelsWide:12 pixelsHigh:8 bitsPerSample:8 samplesPerPixel:4 hasAlpha:YES isPlanar:NO colorSpaceName:NSCalibratedRGBColorSpace bytesPerRow:0 bitsPerPixel:0];
    memset(rep.bitmapData, 200, (size_t)rep.bytesPerRow * 8);
    return [rep representationUsingType:type properties:@{}];
}

static uint8_t g_out[4096];

static void say_files(const char *what, uint64_t n) {
    printf("%s:", what);
    for (uint64_t i = 0; i < n; i += strlen((char *)g_out + i) + 1) printf(" %s", strrchr((char *)g_out + i, '/') + 1);
    printf("\n");
}

static void say_clip(const char *what) {
    uint64_t about[2];
    twig_clip_read(g_out, sizeof g_out, about, 2);
    say_files(what, about[0]);
    printf("  a picture: %llu\n", about[1]);
}

static void say_saved(NSString *path) {
    int64_t got = twig_clip_save(path.UTF8String);
    NSData *d = [NSData dataWithContentsOfFile:path];
    NSBitmapImageRep *rep = d ? [NSBitmapImageRep imageRepWithData:d] : nil;
    printf("  saved: %lld, png %d, %ld by %ld\n", got, d.length > 8 && memcmp(d.bytes, "\x89PNG", 4) == 0, (long)rep.pixelsWide, (long)rep.pixelsHigh);
}

int main(int argc, char **argv) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        NSString *dir = @(argv[1]);
        NSPasteboard *mine = [NSPasteboard pasteboardWithUniqueName];
        twig_clip_board(mine.name.UTF8String);
        NSURL *a = [NSURL fileURLWithPath:[dir stringByAppendingPathComponent:@"a b.png"]], *t = [NSURL fileURLWithPath:[dir stringByAppendingPathComponent:@"list.txt"]];

        [mine clearContents];
        [mine setString:@"words" forType:NSPasteboardTypeString];
        say_clip("text");
        say_saved([dir stringByAppendingPathComponent:@"none.png"]);
        [mine clearContents];
        [mine writeObjects:@[ a, t, [NSURL URLWithString:@"https://a.com/x.png"] ]];
        say_clip("files");
        [mine clearContents];
        [mine setData:picture(NSBitmapImageFileTypePNG) forType:NSPasteboardTypePNG];
        say_clip("png");
        say_saved([dir stringByAppendingPathComponent:@"png.png"]);
        say_saved([dir stringByAppendingPathComponent:@"png.png"]);
        [mine clearContents];
        [mine setData:picture(NSBitmapImageFileTypeTIFF) forType:NSPasteboardTypeTIFF];
        say_clip("tiff");
        say_saved([dir stringByAppendingPathComponent:@"tiff.png"]);

        Notes *view = [[Notes alloc] initWithFrame:NSMakeRect(0, 0, 400, 300)];
        twig_drop_take(view);
        printf("takes files: %d\n", [view.registeredDraggedTypes containsObject:NSPasteboardTypeFileURL]);
        NSPasteboard *held = [NSPasteboard pasteboardWithUniqueName];
        [held clearContents];
        [held writeObjects:@[ a, t ]];
        Drag *drag = [Drag new];
        drag.draggingLocation = NSMakePoint(50, 280);
        drag.draggingPasteboard = held;
        drag.draggingSourceOperationMask = NSDragOperationCopy | NSDragOperationGeneric;
        id<NSDraggingInfo> info = (id)drag;
        double at[2];
        printf("before: %llu\n", twig_drop(at, 2));
        printf("entered, not allowed: %lu\n", (unsigned long)[view draggingEntered:info]);
        printf("over: %llu at %g,%g\n", twig_drop(at, 2), at[0], at[1]);
        printf("refused: %d\n", ![view prepareForDragOperation:info]);
        twig_drop_allow(1);
        printf("allowed: %d\n", [view draggingUpdated:info] == NSDragOperationCopy && [view prepareForDragOperation:info]);
        [view draggingExited:info];
        printf("left: %llu\n", twig_drop(at, 2));
        [view draggingEntered:info];
        twig_drop_allow(1);
        drag.draggingLocation = NSMakePoint(60, 200);
        printf("dropped: %d\n", [view performDragOperation:info]);
        uint64_t first = twig_drop(at, 2);
        printf("done: %llu at %g,%g, then %llu\n", first, at[0], at[1], twig_drop(at, 2));
        say_files("dropped files", twig_drop_files(g_out, sizeof g_out));
        [held clearContents];
        [held setData:picture(NSBitmapImageFileTypeTIFF) forType:NSPasteboardTypeTIFF];
        [view draggingEntered:info];
        [view performDragOperation:info];
        say_files("dropped picture", twig_drop_files(g_out, sizeof g_out));
        [held clearContents];
        say_saved([dir stringByAppendingPathComponent:@"dropped.png"]);
        [mine releaseGlobally];
        [held releaseGlobally];
    }
    return 0;
}
