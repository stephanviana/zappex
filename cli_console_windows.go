package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// A GUI executable can attach its CLI to an existing parent console. Redirected
// handles must remain intact because MCP and automation communicate over pipes.
func prepareCLIConsole() {
	streams := []struct {
		id     uint32
		file   **os.File
		handle windows.Handle
	}{
		{id: windows.STD_INPUT_HANDLE, file: &os.Stdin},
		{id: windows.STD_OUTPUT_HANDLE, file: &os.Stdout},
		{id: windows.STD_ERROR_HANDLE, file: &os.Stderr},
	}
	missing := false
	for i := range streams {
		streams[i].handle, _ = windows.GetStdHandle(streams[i].id)
		missing = missing || !validConsoleHandle(streams[i].handle)
	}
	if !missing {
		return
	}
	attach := windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole")
	attached, _, _ := attach.Call(uintptr(^uint32(0)))
	if attached == 0 {
		return
	}
	for _, stream := range streams {
		if validConsoleHandle(stream.handle) {
			_ = windows.SetStdHandle(stream.id, stream.handle)
			continue
		}
		handle, err := windows.GetStdHandle(stream.id)
		if err == nil && validConsoleHandle(handle) {
			*stream.file = os.NewFile(uintptr(handle), "console")
		}
	}
}

func validConsoleHandle(handle windows.Handle) bool {
	return handle != 0 && handle != windows.InvalidHandle
}
