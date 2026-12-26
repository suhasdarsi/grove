//go:build !darwin

package core

// Listed is how to read the names a listing of dir returns: as they are.
// Only macOS changes them on the way out of a drive.
func Listed(dir string) func(name string) string {
	return func(name string) string { return name }
}
