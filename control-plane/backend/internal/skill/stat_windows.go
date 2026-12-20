package skill

import (
	"io/fs"
	"os"
	"syscall"
)

func special(st fs.FileInfo) bool {
	d, ok := st.Sys().(*syscall.Win32FileAttributeData)
	return !ok || d.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
func checkLinks(r *os.Root, p string, _ fs.FileInfo) error {
	f, err := r.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	if multipleLinks(f, nil) {
		return unsafePath
	}
	return nil
}
func multipleLinks(f *os.File, _ fs.FileInfo) bool {
	var d syscall.ByHandleFileInformation
	return syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &d) != nil || d.NumberOfLinks != 1
}
