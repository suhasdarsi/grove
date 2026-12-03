package core

import (
	"os"
	"path/filepath"
)

// WriteFileAtomic writes data to a temporary file beside path, then renames it
// over path, so a crash leaves either the old file or the new one, never
// half of one.
func WriteFileAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		if st, serr := os.Stat(path); serr == nil {
			_ = os.Chmod(tmp, st.Mode().Perm()) // keep the file's permissions
		} else {
			_ = os.Chmod(tmp, 0o644)
		}
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}
