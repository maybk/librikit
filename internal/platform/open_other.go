//go:build !darwin && !linux && !windows

package platform

import "errors"

var errUnsupportedPlatform = errors.New("operation is unsupported on this platform")

func openDirectory(string) error { return errUnsupportedPlatform }
func revealPath(string) error    { return errUnsupportedPlatform }
func openPath(string) error      { return errUnsupportedPlatform }
