//go:build !unix && !windows

package update

import "errors"

func isProcessAlive(int) (bool, error) {
	return false, errors.New("process status lookup is unsupported on this platform")
}
