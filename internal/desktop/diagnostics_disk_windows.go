//go:build windows

package desktop

import "golang.org/x/sys/windows"

func diskAvailable(path string) (uint64, error) {
	directory, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var available uint64
	err = windows.GetDiskFreeSpaceEx(directory, &available, nil, nil)
	return available, err
}
