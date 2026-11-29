//go:build darwin && (!cgo || purego)

package app

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type macDockBridge struct {
	ready             bool
	nsAppClass        objc.Class
	nsDataClass       objc.Class
	nsImageClass      objc.Class
	sharedAppSel      objc.SEL
	setPolicySel      objc.SEL
	allocSel          objc.SEL
	initBytesSel      objc.SEL
	initDataSel       objc.SEL
	setIconSel        objc.SEL
	releaseSel        objc.SEL
	unhideSel         objc.SEL
	activateSel       objc.SEL
	isHiddenSel       objc.SEL
	isVisibleSel      objc.SEL
	isMiniaturizedSel objc.SEL
}

var (
	loadMacDockBridge = sync.OnceValue(func() macDockBridge {
		if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			return macDockBridge{}
		}
		return macDockBridge{
			ready:             true,
			nsAppClass:        objc.GetClass("NSApplication"),
			nsDataClass:       objc.GetClass("NSData"),
			nsImageClass:      objc.GetClass("NSImage"),
			sharedAppSel:      objc.RegisterName("sharedApplication"),
			setPolicySel:      objc.RegisterName("setActivationPolicy:"),
			allocSel:          objc.RegisterName("alloc"),
			initBytesSel:      objc.RegisterName("initWithBytes:length:"),
			initDataSel:       objc.RegisterName("initWithData:"),
			setIconSel:        objc.RegisterName("setApplicationIconImage:"),
			releaseSel:        objc.RegisterName("release"),
			unhideSel:         objc.RegisterName("unhide:"),
			activateSel:       objc.RegisterName("activateIgnoringOtherApps:"),
			isHiddenSel:       objc.RegisterName("isHidden"),
			isVisibleSel:      objc.RegisterName("isVisible"),
			isMiniaturizedSel: objc.RegisterName("isMiniaturized"),
		}
	})

	cachedDockIconOnce sync.Once
	cachedDockIcon     objc.ID
)

// setDockVisible 在 macOS 主运行循环中同步更新 Dock 图标显隐与激活策略，
// 保证与随后的 Show/Hide/托盘刷新严格保序且在菜单跟踪期间不死锁。
func setDockVisible(nativeWindow unsafe.Pointer, visible bool, appIcon []byte) {
	if nativeWindow == nil || application.Get() == nil {
		return
	}
	b := loadMacDockBridge()
	if !b.ready {
		return
	}
	application.InvokeSync(func() {
		app := objc.ID(b.nsAppClass).Send(b.sharedAppSel)
		if app == 0 {
			return
		}
		if !visible {
			app.Send(b.setPolicySel, 1) // NSApplicationActivationPolicyAccessory
			return
		}
		app.Send(b.setPolicySel, 0) // NSApplicationActivationPolicyRegular
		if len(appIcon) > 0 {
			cachedDockIconOnce.Do(func() {
				data := objc.ID(b.nsDataClass).Send(b.allocSel)
				data = data.Send(b.initBytesSel, unsafe.Pointer(&appIcon[0]), uintptr(len(appIcon)))
				if data != 0 {
					defer data.Send(b.releaseSel)
					img := objc.ID(b.nsImageClass).Send(b.allocSel)
					cachedDockIcon = img.Send(b.initDataSel, data)
				}
			})
			if cachedDockIcon != 0 {
				app.Send(b.setIconSel, cachedDockIcon)
			}
		}
		app.Send(b.unhideSel, objc.ID(0))
		app.Send(b.activateSel, true)
	})
}

// platformWindowPresented 读取 AppKit 真实窗口状态（未隐藏应用、窗口在窗口列表中且未最小化），
// 避免 Wails 默认 IsVisible() 基于 occlusionState 在 Show() 后异步滞后或被遮挡时误判。
func platformWindowPresented(nativeWindow unsafe.Pointer) (bool, bool) {
	if nativeWindow == nil || application.Get() == nil {
		return false, false
	}
	b := loadMacDockBridge()
	if !b.ready {
		return false, false
	}
	return application.InvokeSyncWithResult(func() bool {
		app := objc.ID(b.nsAppClass).Send(b.sharedAppSel)
		if app == 0 || objc.Send[bool](app, b.isHiddenSel) {
			return false
		}
		win := objc.ID(uintptr(nativeWindow))
		return objc.Send[bool](win, b.isVisibleSel) && !objc.Send[bool](win, b.isMiniaturizedSel)
	}), true
}

// activateApp 仅激活当前应用使子窗口前置，不改变主窗口隐藏时的 Dock 图标策略。
func activateApp() {
	if application.Get() == nil {
		return
	}
	b := loadMacDockBridge()
	if !b.ready {
		return
	}
	application.InvokeSync(func() {
		app := objc.ID(b.nsAppClass).Send(b.sharedAppSel)
		if app == 0 {
			return
		}
		app.Send(b.unhideSel, objc.ID(0))
		app.Send(b.activateSel, true)
	})
}
