package core

import "golang.org/x/sys/unix"

// File Provider can expose an undownloaded item under its normal name.
// Reading or replacing it can block while a remote version is fetched.
func Dataless(path string) bool {
	var st unix.Stat_t
	return unix.Lstat(path, &st) == nil && st.Flags&unix.SF_DATALESS != 0
}
