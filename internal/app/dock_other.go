//go:build !darwin

package app

import "unsafe"

func setDockVisible(unsafe.Pointer, bool, []byte) {}

func activateApp() {}
