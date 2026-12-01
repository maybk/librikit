//go:build darwin && cgo && !purego

package app

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>

static void setMacActivationPolicyOnMain(bool regular, const void *iconBytes, int iconLen) {
	if (NSApp == nil) {
		return;
	}
	if (regular) {
		[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
		static NSImage *cachedIcon = nil;
		if (cachedIcon == nil && iconBytes != NULL && iconLen > 0) {
			NSData *data = [[NSData alloc] initWithBytes:iconBytes length:(NSUInteger)iconLen];
			if (data != nil) {
				cachedIcon = [[NSImage alloc] initWithData:data];
				[data release];
			}
		}
		if (cachedIcon != nil) {
			[NSApp setApplicationIconImage:cachedIcon];
		}
		[NSApp unhide:nil];
		[NSApp activateIgnoringOtherApps:YES];
		return;
	}
	[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
}

static void activateMacAppOnMain(void) {
	if (NSApp == nil) {
		return;
	}
	[NSApp unhide:nil];
	[NSApp activateIgnoringOtherApps:YES];
}
*/
import "C"
import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// setDockVisible 在 macOS 主运行循环中同步切换 Dock 图标显隐与激活策略。
// 通过 Wails 的 InvokeSync（CFRunLoopCommonModes）执行，避免在菜单跟踪或模态弹窗期间死锁。
func setDockVisible(nativeWindow unsafe.Pointer, visible bool, appIcon []byte) {
	if nativeWindow == nil || application.Get() == nil {
		return
	}
	application.InvokeSync(func() {
		var ptr unsafe.Pointer
		var length C.int
		if len(appIcon) > 0 {
			ptr = unsafe.Pointer(&appIcon[0])
			length = C.int(len(appIcon))
		}
		C.setMacActivationPolicyOnMain(C.bool(visible), ptr, length)
	})
}

// activateApp 仅激活当前应用使子窗口前置，不改变主窗口隐藏时的 Dock 图标策略。
func activateApp() {
	if application.Get() == nil {
		return
	}
	application.InvokeSync(func() {
		C.activateMacAppOnMain()
	})
}
