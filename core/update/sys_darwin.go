package update

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"golang.org/x/sys/unix"
)

// exchange swaps the folders a and b in one step (renamex_np with
// RENAME_SWAP); on a volume without it, by two renames.
func exchange(a, b string) error {
	err := unix.RenamexNp(a, b, unix.RENAME_SWAP)
	if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EINVAL) {
		return exchangeTwoRenames(a, b)
	}
	return err
}

// mount attaches dmg read-only at a new temporary folder, out of the
// Finder's sight and opening nothing, and returns it and how to detach it.
func mount(dmg string) (string, func(), error) {
	mnt, err := os.MkdirTemp("", "grove-update-mnt-")
	if err != nil {
		return "", nil, err
	}
	out, err := exec.Command("hdiutil", "attach", "-readonly", "-nobrowse", "-noautoopen", "-noverify",
		"-mountpoint", mnt, dmg).CombinedOutput()
	if err != nil {
		os.Remove(mnt)
		return "", nil, fmt.Errorf("the disk image could not be opened: %s", strings.TrimSpace(string(out)))
	}
	return mnt, func() {
		if exec.Command("hdiutil", "detach", "-quiet", mnt).Run() != nil {
			exec.Command("hdiutil", "detach", "-quiet", "-force", mnt).Run()
		}
		os.Remove(mnt)
	}, nil
}
