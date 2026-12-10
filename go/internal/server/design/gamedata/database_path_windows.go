package gamedata

import (
	"errors"
	"strings"

	"golang.org/x/sys/windows"
)

func resolveDatabaseRoot(path string) (string, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	handle, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer func() { _ = windows.CloseHandle(handle) }()

	// filepath.EvalSymlinks does not follow Windows directory junctions.
	buffer := make([]uint16, windows.MAX_PATH)
	for {
		length, err := windows.GetFinalPathNameByHandle(handle, &buffer[0], uint32(len(buffer)), 0)
		if err != nil {
			return "", err
		}
		if length < uint32(len(buffer)) {
			resolved := windows.UTF16ToString(buffer[:length])
			if share, ok := strings.CutPrefix(resolved, `\\?\UNC\`); ok {
				return `\\` + share, nil
			}
			return strings.TrimPrefix(resolved, `\\?\`), nil
		}
		if length > 32768 {
			return "", errors.New("gamedata: resolved database path is too long")
		}
		buffer = make([]uint16, length+1)
	}
}
