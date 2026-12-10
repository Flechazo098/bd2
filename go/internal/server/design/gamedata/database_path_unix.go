//go:build !windows

package gamedata

import "path/filepath"

func resolveDatabaseRoot(path string) (string, error) {
	return filepath.EvalSymlinks(path)
}
