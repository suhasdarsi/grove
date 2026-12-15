//go:build !unix

package main

func lockFile(string) func() { return func() {} }
