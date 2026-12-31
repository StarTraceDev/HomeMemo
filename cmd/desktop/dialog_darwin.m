//go:build production

#import <Cocoa/Cocoa.h>
#include <stdio.h>
#include <sys/mount.h>

static void activate(void) {
    [NSApplication sharedApplication];
    [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
    [NSApp activateIgnoringOtherApps:YES];
}

int showSetup(const char *title, const char *body, const char *action, const char *change) {
    @autoreleasepool {
        activate();
        NSAlert *alert = [[NSAlert alloc] init];
        alert.messageText = [NSString stringWithUTF8String:title];
        alert.informativeText = [NSString stringWithUTF8String:body];
        [alert addButtonWithTitle:[NSString stringWithUTF8String:action]];
        if (*change) [alert addButtonWithTitle:[NSString stringWithUTF8String:change]];
        NSButton *cancel = [alert addButtonWithTitle:@"取消 / Cancel"];
        cancel.keyEquivalent = @"\033";
        NSInteger result = [alert runModal];
        [alert release];
        if (result == NSAlertFirstButtonReturn) return 1;
        if (*change && result == NSAlertSecondButtonReturn) return 2;
        return 0;
    }
}

char *chooseDirectory(const char *message) {
    @autoreleasepool {
        activate();
        NSOpenPanel *panel = [NSOpenPanel openPanel];
        panel.message = [NSString stringWithUTF8String:message];
        panel.canChooseDirectories = YES;
        panel.canChooseFiles = NO;
        panel.canCreateDirectories = NO;
        panel.allowsMultipleSelection = NO;
        if ([panel runModal] != NSModalResponseOK || !panel.URL.isFileURL) return NULL;
        return strdup(panel.URL.fileSystemRepresentation);
    }
}

int readOnlyMount(unsigned flags) { return (flags & MNT_RDONLY) != 0; }

// 安装并发时不能覆盖已有的应用包。
int installExclusive(const char *source, const char *target) {
    return renamex_np(source, target, RENAME_EXCL);
}

// AppKit 子窗口只在主线程操作。路径不经过 WebView，取消不会触发复制。
@interface HMStoragePanel : NSPanel
@property (copy) NSString *folder;
@end

@implementation HMStoragePanel
- (void)revealFolder:(id)sender {
    [[NSWorkspace sharedWorkspace] openURL:[NSURL fileURLWithPath:self.folder isDirectory:YES]];
}
- (void)cancelOperation:(id)sender { [NSApp stopModalWithCode:NSModalResponseCancel]; }
- (void)changeFolder:(id)sender { [NSApp stopModalWithCode:NSModalResponseOK]; }
- (void)performClose:(id)sender { [self cancelOperation:sender]; }
- (void)dealloc { [_folder release]; [super dealloc]; }
@end

static char *runStoragePanel(NSString *path, BOOL en) {
    NSWindow *owner = NSApp.mainWindow;
    HMStoragePanel *panel = [[HMStoragePanel alloc] initWithContentRect:NSMakeRect(0,0,486,262)
        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable backing:NSBackingStoreBuffered defer:NO];
    panel.releasedWhenClosed = NO;
    panel.title = en ? @"Settings" : @"设置";
    panel.folder = path;
    NSView *view = panel.contentView;

    NSTextField *title = [NSTextField labelWithString:en ? @"Archive storage" : @"档案存储位置"];
    title.font = [NSFont boldSystemFontOfSize:17];
    title.frame = NSMakeRect(24,211,434,26);
    [view addSubview:title];
    NSTextField *folder = [NSTextField wrappingLabelWithString:path];
    folder.frame = NSMakeRect(24,148,438,56);
    folder.selectable = YES;
    folder.lineBreakMode = NSLineBreakByCharWrapping;
    folder.toolTip = path;
    [view addSubview:folder];
    NSDictionary *disk = [[NSFileManager defaultManager] attributesOfFileSystemForPath:path error:nil];
    if (disk[NSFileSystemFreeSize]) {
        NSString *amount = [NSByteCountFormatter stringFromByteCount:[disk[NSFileSystemFreeSize] longLongValue] countStyle:NSByteCountFormatterCountStyleFile];
        NSTextField *space = [NSTextField labelWithString:[NSString stringWithFormat:en ? @"Available space  %@" : @"可用空间  %@", amount]];
        space.frame = NSMakeRect(24,123,438,20);
        space.textColor = NSColor.secondaryLabelColor;
        [view addSubview:space];
    }
    NSButton *show = [NSButton buttonWithTitle:en ? @"Open in Finder" : @"在访达中打开" target:panel action:@selector(revealFolder:)];
    show.frame = NSMakeRect(18,78,166,32);
    [view addSubview:show];
    NSButton *change = [NSButton buttonWithTitle:en ? @"Change location…" : @"更改存储位置…" target:panel action:@selector(changeFolder:)];
    change.frame = NSMakeRect(184,78,178,32);
    [view addSubview:change];
    NSBox *line = [[[NSBox alloc] initWithFrame:NSMakeRect(24,63,438,1)] autorelease];
    line.boxType = NSBoxSeparator;
    [view addSubview:line];
    NSButton *done = [NSButton buttonWithTitle:en ? @"Done" : @"完成" target:panel action:@selector(cancelOperation:)];
    done.frame = NSMakeRect(366,15,102,32);
    done.keyEquivalent = @"\r";
    [view addSubview:done];

    if (owner) {
        NSRect frame = owner.frame;
        [panel setFrameOrigin:NSMakePoint(NSMidX(frame) - NSWidth(panel.frame)/2,
                                          NSMidY(frame) - NSHeight(panel.frame)/2)];
    } else {
        [panel center];
    }
    [owner addChildWindow:panel ordered:NSWindowAbove];
    NSInteger result = [NSApp runModalForWindow:panel];
    [owner removeChildWindow:panel];
    [panel orderOut:nil];
    [panel release];
    if (result != NSModalResponseOK) return NULL;

    NSOpenPanel *pick = [NSOpenPanel openPanel];
    pick.message = en ? @"Choose a new parent folder on a local or attached drive outside cloud sync." : @"选择新位置的上级文件夹。请使用本机或直连磁盘，避开云同步目录。";
    pick.canChooseDirectories = YES;
    pick.canChooseFiles = NO;
    pick.canCreateDirectories = YES;
    if ([pick runModal] != NSModalResponseOK || !pick.URL.isFileURL) return NULL;
    NSURL *parent = pick.URL;
    NSAlert *confirm = [[[NSAlert alloc] init] autorelease];
    confirm.messageText = en ? @"Copy the archive and switch locations?" : @"复制档案并切换存储位置？";
    confirm.informativeText = [NSString stringWithFormat:@"%@\n\n%@",
        [parent URLByAppendingPathComponent:@"HomeMemo Data"].path,
        en ? @"The old folder will be kept. Sign in again after the copy is verified." : @"原目录会保留。复制并校验成功后，请重新登录。"];
    [confirm addButtonWithTitle:en ? @"Cancel" : @"取消"];
    [confirm addButtonWithTitle:en ? @"Copy and switch" : @"复制并切换"];
    if ([confirm runModal] != NSAlertSecondButtonReturn) return NULL;
    return strdup(parent.fileSystemRepresentation);
}

char *storagePanel(const char *path, int english) {
    __block char *chosen = NULL;
    void (^show)(void) = ^{
        @autoreleasepool {
            chosen = runStoragePanel([NSString stringWithUTF8String:path], english);
        }
    };
    if ([NSThread isMainThread]) show();
    else dispatch_sync(dispatch_get_main_queue(), show);
    return chosen;
}
