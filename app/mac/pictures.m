// Pictures in notes: what a file holds, its pixels made ready away from the window's thread, and
// the pictures the clipboard has or that are dropped on the window. `pictures.blood` and
// `native.blood` call it; where a picture goes is decided in Blood. Nothing here reaches the
// network, and a file iCloud has not downloaded is never opened, which would download it.
#import <AppKit/AppKit.h>
#import <ImageIO/ImageIO.h>
#import <objc/runtime.h>
#include <errno.h>
#include <fcntl.h>
#include <math.h>
#include <stdint.h>
#include <string.h>
#include <sys/resource.h>
#include <sys/stat.h>
#include <unistd.h>

// As `Sight` in pictures.blood.
enum { PIC_READY = 0, PIC_MISSING, PIC_PIXELS, PIC_HEAVY, PIC_DAMAGED, PIC_FORMAT, PIC_BARRED, PIC_CLOUD };

static const double MOST_PIXELS = 64e6;
static const int64_t MOST_BYTES = 50 * 1000 * 1000;

static void wake(void) {
    NSEvent *e = [NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint modifierFlags:0 timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0];
    if (e && NSApp) [NSApp postEvent:e atStart:NO];
}

// Reading what is only in iCloud fails on this thread instead of downloading it.
static int stay_local(void) {
    int was = getiopolicy_np(IOPOL_TYPE_VFS_MATERIALIZE_DATALESS_FILES, IOPOL_SCOPE_THREAD);
    setiopolicy_np(IOPOL_TYPE_VFS_MATERIALIZE_DATALESS_FILES, IOPOL_SCOPE_THREAD, IOPOL_MATERIALIZE_DATALESS_FILES_OFF);
    return was;
}

static void as_before(int was) {
    if (was >= 0) setiopolicy_np(IOPOL_TYPE_VFS_MATERIALIZE_DATALESS_FILES, IOPOL_SCOPE_THREAD, was);
}

static bool barred(int err) { return err == EACCES || err == EPERM; }

// What stat has of a file: a PIC_ state, and a mark that changes when the file does.
static int file_state(const char *path, struct stat *st, uint64_t *mark) {
    memset(st, 0, sizeof *st);
    *mark = 0;
    if (stat(path, st) != 0) {
        if (barred(errno)) { *mark = 2; return PIC_BARRED; }
        // An older iCloud leaves `.name.icloud` in a file's place.
        NSString *p = [NSFileManager.defaultManager stringWithFileSystemRepresentation:path length:strlen(path)];
        NSString *stub = [p.stringByDeletingLastPathComponent stringByAppendingPathComponent:[NSString stringWithFormat:@".%@.icloud", p.lastPathComponent]];
        if (stub && access(stub.fileSystemRepresentation, F_OK) == 0) { *mark = 1; return PIC_CLOUD; }
        return PIC_MISSING;
    }
    uint64_t m = 14695981039346656037ull;
    const uint64_t of[] = { (uint64_t)st->st_mtimespec.tv_sec, (uint64_t)st->st_mtimespec.tv_nsec, (uint64_t)st->st_size, (uint64_t)st->st_ino, st->st_mode, st->st_flags & SF_DATALESS };
    for (size_t i = 0; i < sizeof of / sizeof *of; i++) m = (m ^ of[i]) * 1099511628211ull;
    *mark = m | 4;
    if (!S_ISREG(st->st_mode)) return PIC_MISSING;
    if (st->st_flags & SF_DATALESS) return PIC_CLOUD;
    return PIC_READY;
}

static bool known_name(NSString *path) {
    return [@[ @"png", @"jpg", @"jpeg", @"jpe", @"gif", @"webp", @"heic", @"heif", @"tif", @"tiff", @"bmp", @"avif" ] containsObject:path.pathExtension.lowercaseString];
}

static CGImageSourceRef open_source(const char *path) CF_RETURNS_RETAINED {
    NSURL *url = [NSURL fileURLWithFileSystemRepresentation:path isDirectory:NO relativeToURL:nil];
    return CGImageSourceCreateWithURL((__bridge CFURLRef)url, (__bridge CFDictionaryRef)@{ (id)kCGImageSourceShouldCache : @NO });
}

// What stands at a path: a PIC_ state; its width and height as shown, turned as its camera says, and
// its bytes, in `size`; its mark in `mark`. Only the head of a picture is read.
uint64_t twig_picture_look(const char *path, double *size, size_t size_len, uint64_t *mark, size_t mark_len) {
    @autoreleasepool {
        if (size_len < 3 || mark_len < 1) return PIC_MISSING;
        size[0] = size[1] = size[2] = 0;
        int was = stay_local();
        struct stat st;
        int state = file_state(path, &st, mark);
        size[2] = (double)st.st_size;
        if (state == PIC_READY) {
            int fd = open(path, O_RDONLY | O_NONBLOCK | O_CLOEXEC);
            if (fd < 0) state = barred(errno) ? PIC_BARRED : errno == EDEADLK ? PIC_CLOUD : PIC_DAMAGED;
            else close(fd);
        }
        if (state == PIC_READY && st.st_size > MOST_BYTES) state = PIC_HEAVY;
        if (state == PIC_READY) {
            NSString *name = [NSFileManager.defaultManager stringWithFileSystemRepresentation:path length:strlen(path)];
            CGImageSourceRef src = open_source(path);
            NSString *type = src ? (__bridge NSString *)CGImageSourceGetType(src) : nil;
            if (!type) state = known_name(name) || name.pathExtension.length == 0 ? PIC_DAMAGED : PIC_FORMAT;
            else if ([type isEqualToString:@"com.adobe.pdf"]) state = PIC_FORMAT;
            else {
                NSDictionary *is = CFBridgingRelease(CGImageSourceCopyPropertiesAtIndex(src, CGImageSourceGetPrimaryImageIndex(src), NULL));
                double w = [is[(id)kCGImagePropertyPixelWidth] doubleValue], h = [is[(id)kCGImagePropertyPixelHeight] doubleValue];
                bool turned = [is[(id)kCGImagePropertyOrientation] intValue] >= 5;
                size[0] = turned ? h : w;
                size[1] = turned ? w : h;
                if (!(w >= 1 && h >= 1)) state = PIC_DAMAGED;
                else if (w * h > MOST_PIXELS) state = PIC_PIXELS;
            }
            if (src) CFRelease(src);
        }
        as_before(was);
        return (uint64_t)state;
    }
}

// The mark twig_picture_look would give: whether a file changed, came or went, without reading it.
uint64_t twig_picture_mark(const char *path) {
    @autoreleasepool {
        int was = stay_local();
        struct stat st;
        uint64_t mark;
        file_state(path, &st, &mark);
        as_before(was);
        return mark;
    }
}

// ---- pixels

@interface TwigMade : NSObject
@property uint64_t key;
@property size_t w;
@property size_t h;
@property NSMutableData *pixels;
@end
@implementation TwigMade
@end

static dispatch_queue_t g_queue;
// Those asked for and not given up since, and those made and not taken yet. Held by @synchronized.
static NSMutableSet<NSNumber *> *g_asked;
static NSMutableArray<TwigMade *> *g_made;

static void set_up(void) {
    static dispatch_once_t once;
    dispatch_once(&once, ^{
        g_asked = [NSMutableSet set];
        g_made = [NSMutableArray array];
        g_queue = dispatch_queue_create("twig.pictures", dispatch_queue_attr_make_with_qos_class(DISPATCH_QUEUE_SERIAL, QOS_CLASS_USER_INITIATED, 0));
    });
}

// How much of a pixel is inside a corner of radius r whose middle is (r, r).
static double corner(double x, double y, double r) {
    double dx = r - (x + 0.5), dy = r - (y + 0.5);
    if (dx <= 0 || dy <= 0) return 1;
    double in = r - sqrt(dx * dx + dy * dy) + 0.5;
    return in < 0 ? 0 : in > 1 ? 1 : in;
}

// Whether a PNG or a JPEG goes on to its end: ImageIO draws what there is of one cut short, and says
// nothing of it. Other kinds fail by themselves.
static bool whole(NSData *d) {
    const uint8_t *b = d.bytes;
    size_t n = d.length;
    if (n >= 8 && memcmp(b, "\x89PNG\r\n\x1a\n", 8) == 0) {
        size_t i = 8;
        while (i + 12 <= n) {
            size_t len = (size_t)b[i] << 24 | (size_t)b[i + 1] << 16 | (size_t)b[i + 2] << 8 | b[i + 3];
            if (memcmp(b + i + 4, "IEND", 4) == 0) return true;
            i += 12 + len;
        }
        return false;
    }
    if (n >= 4 && b[0] == 0xff && b[1] == 0xd8) {
        // The parts before the pixels say how long they are; one can hold a small JPEG of its own.
        size_t i = 2;
        while (i + 4 <= n && b[i] == 0xff && b[i + 1] != 0xda) {
            if (b[i + 1] == 0xff) { i++; continue; }
            i += 2 + ((size_t)b[i + 2] << 8 | b[i + 3]);
        }
        for (; i + 1 < n; i++) if (b[i] == 0xff && b[i + 1] == 0xd9) return true;
        return false;
    }
    return true;
}

// The picture at w by h pixels, on white, its corners round. Nil when it cannot be read whole.
static NSMutableData *pixels_of(const char *path, size_t w, size_t h, double radius) {
    struct stat st;
    uint64_t mark;
    if (file_state(path, &st, &mark) != PIC_READY) return nil;
    @autoreleasepool {
        NSString *name = [NSFileManager.defaultManager stringWithFileSystemRepresentation:path length:strlen(path)];
        NSData *data = [NSData dataWithContentsOfFile:name options:0 error:nil];
        if (!data || !whole(data)) return nil;
    }
    CGImageSourceRef src = open_source(path);
    if (!src) return nil;
    size_t at = CGImageSourceGetPrimaryImageIndex(src);
    NSDictionary *how = @{
        (id)kCGImageSourceCreateThumbnailFromImageAlways : @YES,
        (id)kCGImageSourceCreateThumbnailWithTransform : @YES,
        (id)kCGImageSourceShouldCacheImmediately : @YES,
        (id)kCGImageSourceThumbnailMaxPixelSize : @(w > h ? w : h),
    };
    CGImageRef image = CGImageSourceCreateThumbnailAtIndex(src, at, (__bridge CFDictionaryRef)how);
    CFRelease(src);
    if (!image) return nil;
    NSMutableData *out = [NSMutableData dataWithLength:w * h * 4];
    CGColorSpaceRef space = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
    CGContextRef c = out ? CGBitmapContextCreate(out.mutableBytes, w, h, 8, w * 4, space, (CGBitmapInfo)kCGImageAlphaNoneSkipLast) : NULL;
    CGColorSpaceRelease(space);
    if (!c) { CGImageRelease(image); return nil; }
    CGContextSetRGBFillColor(c, 1, 1, 1, 1);
    CGContextFillRect(c, CGRectMake(0, 0, w, h));
    CGContextSetInterpolationQuality(c, kCGInterpolationHigh);
    CGContextDrawImage(c, CGRectMake(0, 0, w, h), image);
    CGContextRelease(c);
    CGImageRelease(image);
    uint8_t *p = out.mutableBytes;
    for (size_t y = 0; y < h; y++) {
        double ny = y < h - 1 - y ? y : h - 1 - y;
        for (size_t x = 0; x < w; x++) {
            double nx = x < w - 1 - x ? x : w - 1 - x;
            p[(y * w + x) * 4 + 3] = ny < radius && nx < radius ? (uint8_t)lround(255 * corner(nx, ny, radius)) : 255;
        }
    }
    return out;
}

// Asks for a picture's pixels under a key: they come with twig_picture_next.
void twig_picture_ask(const char *path, uint64_t key, uint64_t w, uint64_t h, double radius) {
    @autoreleasepool {
        set_up();
        if (w == 0 || h == 0 || w > 8192 || h > 8192) return;
        @synchronized(g_made) { [g_asked addObject:@(key)]; }
        NSData *held = [NSData dataWithBytes:path length:strlen(path) + 1];
        dispatch_async(g_queue, ^{
            @autoreleasepool {
                @synchronized(g_made) { if (![g_asked containsObject:@(key)]) return; }
                int was = stay_local();
                TwigMade *made = [TwigMade new];
                made.key = key;
                made.w = w;
                made.h = h;
                made.pixels = pixels_of(held.bytes, w, h, radius);
                as_before(was);
                @synchronized(g_made) {
                    if (![g_asked containsObject:@(key)]) return;
                    [g_asked removeObject:@(key)];
                    [g_made addObject:made];
                }
                dispatch_async(dispatch_get_main_queue(), ^{ wake(); });
            }
        });
    }
}

// Gives up a picture asked for: it is not made if it was not begun.
void twig_picture_drop(uint64_t key) {
    @autoreleasepool {
        set_up();
        @synchronized(g_made) {
            [g_asked removeObject:@(key)];
            [g_made filterUsingPredicate:[NSPredicate predicateWithBlock:^BOOL(TwigMade *m, NSDictionary *b) { return m.key != key; }]];
        }
    }
}

// The next one made: its key, width and height in `about`, and how many bytes twig_picture_take
// gives; 0 bytes for one that could not be read. Gives 1, or 0 when none waits.
uint64_t twig_picture_next(uint64_t *about, size_t about_len) {
    @autoreleasepool {
        set_up();
        if (about_len < 4) return 0;
        @synchronized(g_made) {
            TwigMade *m = g_made.firstObject;
            if (!m) return 0;
            about[0] = m.key;
            about[1] = m.w;
            about[2] = m.h;
            about[3] = m.pixels.length;
            if (!m.pixels) [g_made removeObjectAtIndex:0];
            return 1;
        }
    }
}

// The pixels of the one twig_picture_next told of. Gives how many bytes.
uint64_t twig_picture_take(uint8_t *out, size_t cap) {
    @autoreleasepool {
        set_up();
        @synchronized(g_made) {
            TwigMade *m = g_made.firstObject;
            if (!m || m.pixels.length > cap) return 0;
            memcpy(out, m.pixels.bytes, m.pixels.length);
            [g_made removeObjectAtIndex:0];
            return m.pixels.length;
        }
    }
}

// Waits until everything asked for is made: only for a picture of the window, and checks.
void twig_picture_wait(void) {
    set_up();
    dispatch_sync(g_queue, ^{});
}

// ---- the clipboard, and what is dropped on the window

static NSString *g_board_name;
static NSData *g_png;

// Checks give a pasteboard of their own: the person's clipboard is never written or read by them.
void twig_clip_board(const char *name) { g_board_name = [NSString stringWithUTF8String:name]; }

static NSPasteboard *board(void) { return g_board_name ? [NSPasteboard pasteboardWithName:g_board_name] : NSPasteboard.generalPasteboard; }

static NSArray<NSPasteboardType> *picture_types(void) { return @[ NSPasteboardTypePNG, NSPasteboardTypeTIFF, @"public.jpeg", @"public.heic" ]; }

// The paths of the files a pasteboard holds, one after another, each ended by a 0.
static NSData *files_on(NSPasteboard *b) {
    NSMutableData *out = [NSMutableData data];
    for (NSURL *url in [b readObjectsForClasses:@[ NSURL.class ] options:@{ NSPasteboardURLReadingFileURLsOnlyKey : @YES }]) {
        const char *path = url.filePathURL.path.UTF8String;
        if (path) [out appendBytes:path length:strlen(path) + 1];
    }
    return out;
}

// A pasteboard's picture as a PNG: its own when it has one.
static NSData *png_on(NSPasteboard *b) {
    NSPasteboardType type = [b availableTypeFromArray:picture_types()];
    NSData *data = type ? [b dataForType:type] : nil;
    if (!data.length || [type isEqualToString:NSPasteboardTypePNG]) return data.length ? data : nil;
    CGImageSourceRef src = CGImageSourceCreateWithData((__bridge CFDataRef)data, NULL);
    if (!src) return nil;
    NSMutableData *png = [NSMutableData data];
    CGImageDestinationRef to = CGImageDestinationCreateWithData((__bridge CFMutableDataRef)png, CFSTR("public.png"), 1, NULL);
    bool made = false;
    if (to && CGImageSourceGetCount(src) > 0) {
        CGImageDestinationAddImageFromSource(to, src, CGImageSourceGetPrimaryImageIndex(src), NULL);
        made = CGImageDestinationFinalize(to);
    }
    if (to) CFRelease(to);
    CFRelease(src);
    return made ? png : nil;
}

static uint64_t give(NSData *d, uint8_t *out, size_t cap) {
    if (!d || d.length > cap) return 0;
    memcpy(out, d.bytes, d.length);
    return d.length;
}

// What the clipboard has besides text: the paths of its files in `out`, how long they are in
// about[0], and whether it has a picture in about[1].
void twig_clip_read(uint8_t *out, size_t cap, uint64_t *about, size_t about_len) {
    @autoreleasepool {
        if (about_len < 2) return;
        g_png = nil;
        about[0] = give(files_on(board()), out, cap);
        about[1] = [board() availableTypeFromArray:picture_types()] ? 1 : 0;
    }
}

// Finishes a new file: gives 0, or an errno with the file taken away again.
static int64_t finish(int fd, const char *path, int failed) {
    if (!failed && fsync(fd) != 0) failed = errno;
    if (close(fd) != 0 && !failed) failed = errno;
    if (failed) unlink(path);
    return failed;
}

static int put_all(int fd, const uint8_t *p, size_t left) {
    while (left > 0) {
        ssize_t n = write(fd, p, left);
        if (n < 0) { if (errno == EINTR) continue; return errno; }
        p += n;
        left -= (size_t)n;
    }
    return 0;
}

// Copies a file's bytes to a new file, never over one that is there, on a disk of any kind. Gives 0
// or an errno.
int64_t twig_picture_copy(const char *from, const char *to) {
    int was = stay_local();
    int in = open(from, O_RDONLY | O_NONBLOCK | O_CLOEXEC);
    int out = in < 0 ? -1 : open(to, O_WRONLY | O_CREAT | O_EXCL | O_CLOEXEC, 0644);
    int failed = out < 0 ? errno : 0;
    static uint8_t held[1 << 20];
    while (!failed) {
        ssize_t n = read(in, held, sizeof held);
        if (n < 0) { if (errno == EINTR) continue; failed = errno; break; }
        if (n == 0) break;
        failed = put_all(out, held, (size_t)n);
    }
    if (in >= 0) close(in);
    as_before(was);
    return out < 0 ? failed : finish(out, to, failed);
}

// Writes the clipboard's picture, or the one dropped, to a new file. Gives 0, an errno, or -1 when
// there is no picture that can be read.
int64_t twig_clip_save(const char *path) {
    @autoreleasepool {
        NSData *png = g_png ?: png_on(board());
        if (!png) return -1;
        int fd = open(path, O_WRONLY | O_CREAT | O_EXCL | O_CLOEXEC, 0644);
        if (fd < 0) return errno;
        return finish(fd, path, put_all(fd, png.bytes, png.length));
    }
}

// A drag over the window: where it is, from the top left, and how far it has come.
enum { DROP_NONE = 0, DROP_OVER = 1, DROP_DONE = 2 };
static uint64_t g_drop = DROP_NONE;
static NSPoint g_drop_at;
static bool g_drop_ok = false;
static NSData *g_dropped;
static bool g_taking = false;

static NSArray<NSPasteboardType> *drop_types(void) { return [@[ NSPasteboardTypeFileURL ] arrayByAddingObjectsFromArray:picture_types()]; }

static NSDragOperation drag_over(NSView *self, SEL _cmd, id<NSDraggingInfo> info) {
    NSPoint p = [self convertPoint:info.draggingLocation fromView:nil];
    if (!self.isFlipped) p.y = self.bounds.size.height - p.y;
    if (g_drop != DROP_OVER || !NSEqualPoints(p, g_drop_at)) wake();
    if (g_drop == DROP_NONE) g_drop_ok = false;
    g_drop = DROP_OVER;
    g_drop_at = p;
    return g_drop_ok && (info.draggingSourceOperationMask & NSDragOperationCopy) ? NSDragOperationCopy : NSDragOperationNone;
}

static void drag_out(NSView *self, SEL _cmd, id<NSDraggingInfo> info) {
    if (g_drop == DROP_OVER) g_drop = DROP_NONE;
    wake();
}

static BOOL drag_ready(NSView *self, SEL _cmd, id<NSDraggingInfo> info) { return g_drop_ok; }

static BOOL drag_done(NSView *self, SEL _cmd, id<NSDraggingInfo> info) {
    drag_over(self, _cmd, info);
    g_dropped = files_on(info.draggingPasteboard);
    g_png = g_dropped.length ? nil : png_on(info.draggingPasteboard);
    if (!g_dropped.length && !g_png) { g_drop = DROP_NONE; return NO; }
    g_drop = DROP_DONE;
    wake();
    return YES;
}

static NSView *notes_view(NSView *v, Class of) {
    if ([v isKindOfClass:of]) return v;
    for (NSView *w in v.subviews) { NSView *found = notes_view(w, of); if (found) return found; }
    return nil;
}

// Has a view take pictures dropped on it.
void twig_drop_take(NSView *view) {
    Class c = view.class;
    class_replaceMethod(c, @selector(draggingEntered:), (IMP)drag_over, "Q@:@");
    class_replaceMethod(c, @selector(draggingUpdated:), (IMP)drag_over, "Q@:@");
    class_replaceMethod(c, @selector(draggingExited:), (IMP)drag_out, "v@:@");
    class_replaceMethod(c, @selector(prepareForDragOperation:), (IMP)drag_ready, "c@:@");
    class_replaceMethod(c, @selector(performDragOperation:), (IMP)drag_done, "c@:@");
    [view registerForDraggedTypes:drop_types()];
}

// How far a drag has come, and in `at` where: DROP_DONE once for each drop. The first calls look for
// the window's view, which takes drops from then on.
uint64_t twig_drop(double *at, size_t at_len) {
    @autoreleasepool {
        if (at_len < 2) return DROP_NONE;
        if (!g_taking && NSApp) {
            Class of = NSClassFromString(@"UiMetalView");
            for (NSWindow *w in NSApp.windows) {
                NSView *v = of ? notes_view(w.contentView, of) : nil;
                if (v) { twig_drop_take(v); g_taking = true; break; }
            }
        }
        at[0] = g_drop_at.x;
        at[1] = g_drop_at.y;
        uint64_t now = g_drop;
        if (now == DROP_DONE) g_drop = DROP_NONE;
        return now;
    }
}

// Whether a drop would be taken where the drag is now.
void twig_drop_allow(uint64_t ok) { g_drop_ok = ok != 0; }

// The paths of the files dropped last, as twig_clip_read gives them; none for a picture that is no
// file, which twig_clip_save writes; more than `cap` when they do not fit.
uint64_t twig_drop_files(uint8_t *out, size_t cap) {
    @autoreleasepool {
        uint64_t n = g_dropped.length > cap ? cap + 1 : give(g_dropped, out, cap);
        g_dropped = nil;
        return n;
    }
}
