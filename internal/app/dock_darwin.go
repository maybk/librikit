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

static bool isMacWindowPresentedOnMain(void *windowPtr) {
	if (windowPtr == NULL || NSApp == nil || [NSApp isHidden]) {
		return false;
	}
	NSWindow *nsWindow = (__bridge NSWindow *)windowPtr;
	return [nsWindow isVisible] && ![nsWindow isMiniaturized];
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

// platformWindowPresented 读取 AppKit 真实窗口状态（未隐藏应用、窗口在窗口列表中且未最小化），
// 避免 Wails 默认 IsVisible() 基于 occlusionState 在 Show() 后异步滞后或被遮挡时误判。
func platformWindowPresented(nativeWindow unsafe.Pointer) (bool, bool) {
	if nativeWindow == nil || application.Get() == nil {
		return false, false
	}
	return application.InvokeSyncWithResult(func() bool {
		return bool(C.isMacWindowPresentedOnMain(nativeWindow))
	}), true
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
