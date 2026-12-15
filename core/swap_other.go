//go:build !darwin && !linux

package core

import "errors"

func swapFilesOS(a, b string) error { return errors.ErrUnsupported }
