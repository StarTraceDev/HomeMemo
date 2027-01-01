//go:build production

// 原生安装和设置窗口。Native setup and preferences panels.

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
        en ? @"The original is kept. A retry after interruption uses a new folder with a suffix. Sign in again after verification." : @"原目录会保留。若上次复制中断，将在同名目录后加上唯一后缀。校验成功后请重新登录。"];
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

// 独立设置窗口只返回显示偏好和操作意图。The panel never receives a token or a file path.
@interface HMPreferences : NSPanel
@property BOOL english, dark, admin, linked, blocked;
@property NSInteger section, action;
@end

@implementation HMPreferences
- (void)cancelOperation:(id)sender { [NSApp stopModalWithCode:NSModalResponseCancel]; }
- (void)performClose:(id)sender { [self cancelOperation:sender]; }
- (void)apply:(NSButton *)sender {
    self.action = self.section;
    [NSApp stopModalWithCode:NSModalResponseOK];
}
- (void)selectSection:(NSButton *)sender { self.section = sender.tag; [self refresh]; }
- (void)switchLanguage:(id)sender { self.english = !self.english; [self refresh]; }
- (void)switchTheme:(id)sender { self.dark = !self.dark; [self refresh]; }
- (NSButton *)button:(NSString *)label action:(SEL)selector frame:(NSRect)frame {
    NSButton *button = [NSButton buttonWithTitle:label target:self action:selector];
    button.frame = frame;
    [self.contentView addSubview:button];
    return button;
}
- (void)refresh {
    BOOL en = self.english;
    self.title = en ? @"Settings" : @"设置";
    self.appearance = [NSAppearance appearanceNamed:self.dark ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua];
    NSView *view = self.contentView;
    for (NSView *child in [[view.subviews copy] autorelease]) [child removeFromSuperview];
    NSArray *labels = en ? @[@"Appearance", @"My profile", @"Storage"] : @[@"外观与语言", @"个人信息", @"存储位置"];
    for (NSInteger i=0; i<(self.admin ? 3 : 1); i++) {
        NSButton *item = [self button:labels[i] action:@selector(selectSection:) frame:NSMakeRect(14,218-40*i,136,34)];
        item.tag = i;
        item.bezelStyle = NSBezelStyleRounded;
        if (i == self.section) item.bezelColor = NSColor.controlAccentColor;
    }
    NSBox *line = [[[NSBox alloc] initWithFrame:NSMakeRect(162,0,1,270)] autorelease];
    line.boxType = NSBoxSeparator;
    [view addSubview:line];
    NSTextField *title = [NSTextField labelWithString:labels[self.section]];
    title.font = [NSFont boldSystemFontOfSize:18];
    title.frame = NSMakeRect(190,222,330,26);
    [view addSubview:title];
    if (!self.section) {
        for (NSInteger i=0;i<2;i++) {
            NSTextField *label = [NSTextField labelWithString:i ? (en ? @"Theme" : @"主题") : (en ? @"Language" : @"语言")];
            label.frame = NSMakeRect(190,162-46*i,110,24);
            [view addSubview:label];
        }
        [self button:en ? @"简体中文" : @"English" action:@selector(switchLanguage:) frame:NSMakeRect(308,158,218,34)];
        NSString *theme = self.dark ? (en ? @"Switch to light theme" : @"切换到浅色模式") : (en ? @"Switch to dark theme" : @"切换到深色模式");
        [self button:theme action:@selector(switchTheme:) frame:NSMakeRect(308,112,218,34)];
    } else {
        BOOL profile = self.section == 1;
        NSString *hint = en ? @"Archive operations pause while copying. If interrupted, reopen the original and retry. The original folder is kept." : @"迁移期间暂停档案操作，原目录会保留。若复制中断，请重新打开软件，从原目录重试。";
        if (profile) hint = self.linked ? (en ? @"Edit your linked person, dates and portraits." : @"编辑本人档案中的姓名、日期、肖像和其他信息。") :
            (en ? @"Create a person and link yourself in access management." : @"先创建本人的人物档案，再到资料权限中绑定本人。");
        if (self.blocked) hint = en ? @"Finish the current task first." : @"请先完成当前操作。";
        NSTextField *note = [NSTextField wrappingLabelWithString:hint];
        note.frame = NSMakeRect(190,130,330,74);
        [view addSubview:note];
        NSString *action = en ? @"View or change location…" : @"查看或更改位置…";
        if (profile) action = self.linked ? (en ? @"Edit my profile" : @"编辑个人信息") : (en ? @"Link my profile" : @"设置本人");
        NSButton *go = [self button:action action:@selector(apply:) frame:NSMakeRect(182,84,222,34)];
        go.enabled = !self.blocked;
    }
    NSButton *done = [self button:en ? @"Done" : @"完成" action:@selector(cancelOperation:) frame:NSMakeRect(420,16,110,34)];
    done.keyEquivalent = @"\r";
}
@end

// 主线程创建并销毁子窗口。Create and release the child on the AppKit thread.
int preferencesPanel(int flags) {
    __block int result = 0;
    void (^show)(void) = ^{
        @autoreleasepool {
            NSWindow *owner = NSApp.mainWindow;
            HMPreferences *panel = [[HMPreferences alloc] initWithContentRect:NSMakeRect(0,0,552,270)
                styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable backing:NSBackingStoreBuffered defer:NO];
            panel.releasedWhenClosed = NO;
            panel.english = !!(flags & 1);
            panel.dark = !!(flags & 2);
            panel.admin = !!(flags & 4);
            panel.linked = !!(flags & 8);
            panel.blocked = !!(flags & 16);
            [panel refresh];
            [panel center];
            [owner addChildWindow:panel ordered:NSWindowAbove];
            [NSApp runModalForWindow:panel];
            result = panel.english | (panel.dark << 1) | (panel.action << 2);
            [owner removeChildWindow:panel];
            [panel orderOut:nil];
            [panel release];
        }
    };
    if ([NSThread isMainThread]) show();
    else dispatch_sync(dispatch_get_main_queue(), show);
    return result;
}
