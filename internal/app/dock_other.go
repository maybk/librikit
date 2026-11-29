//go:build !darwin

package app

import "unsafe"

func setDockVisible(unsafe.Pointer, bool, []byte) {}

func platformWindowPresented(unsafe.Pointer) (bool, bool) {
	return false, false
}

func activateApp() {}
