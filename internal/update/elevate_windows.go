//go:build windows

package update

import (
	"context"
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	errElevationCancelled = errors.New("administrator authorization cancelled")
	errElevationRequired  = errors.New("administrator privileges required")
)

type shellExecuteInfo struct {
	Size, Mask                        uint32
	Window                            windows.Handle
	Verb, File, Parameters, Directory *uint16
	Show                              int32
	Instance                          windows.Handle
	IDList                            uintptr
	Class                             *uint16
	ClassKey                          windows.Handle
	HotKey                            uint32
	Icon                              uintptr
	Process                           windows.Handle
}

func runElevatedWindows(ctx context.Context, file, parameters, directory string) (uint32, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	verbPtr, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return 0, err
	}
	filePtr, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return 0, err
	}
	argsPtr, err := windows.UTF16PtrFromString(parameters)
	if err != nil {
		return 0, err
	}
	var dirPtr *uint16
	if directory != "" {
		dirPtr, err = windows.UTF16PtrFromString(directory)
		if err != nil {
			return 0, err
		}
	}
	info := shellExecuteInfo{
		Mask:       0x40 | 0x100, // SEE_MASK_NOCLOSEPROCESS | SEE_MASK_NOASYNC
		Verb:       verbPtr,
		File:       filePtr,
		Parameters: argsPtr,
		Directory:  dirPtr,
		Show:       windows.SW_HIDE,
	}
	info.Size = uint32(unsafe.Sizeof(info))
	proc := windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")
	result, _, callErr := proc.Call(uintptr(unsafe.Pointer(&info)))
	if result == 0 {
		if errors.Is(callErr, windows.ERROR_CANCELLED) {
			return 0, errElevationCancelled
		}
		return 0, fmt.Errorf("%w: Windows UAC elevation failed: %w", errElevationRequired, callErr)
	}
	if info.Process == 0 {
		return 0, fmt.Errorf("%w: elevated process handle unavailable", errElevationRequired)
	}
	defer func() { _ = windows.CloseHandle(info.Process) }()
	for {
		status, err := windows.WaitForSingleObject(info.Process, 50)
		if err != nil {
			return 0, err
		}
		if status == windows.WAIT_OBJECT_0 {
			var code uint32
			if err := windows.GetExitCodeProcess(info.Process, &code); err != nil {
				return 0, err
			}
			return code, nil
		}
		if err := ctx.Err(); err != nil {
			return 0, err
		}
	}
}
