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
