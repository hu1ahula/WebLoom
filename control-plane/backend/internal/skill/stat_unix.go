//go:build unix

package skill

import (
	"io/fs"
	"os"
	"syscall"
)

func special(st fs.FileInfo) bool { return st.Mode()&fs.ModeSymlink != 0 }
func checkLinks(_ *os.Root, _ string, st fs.FileInfo) error {
	if multipleLinks(nil, st) {
		return unsafePath
	}
	return nil
}
func multipleLinks(_ *os.File, st fs.FileInfo) bool {
	d, ok := st.Sys().(*syscall.Stat_t)
	return !ok || d.Nlink != 1
}
