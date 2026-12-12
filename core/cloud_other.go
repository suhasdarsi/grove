//go:build !darwin

package core

func Dataless(path string) bool { return false }
