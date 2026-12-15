//go:build !unix

package update

func tryLock(string, bool) (func(), bool) { return func() {}, true }
