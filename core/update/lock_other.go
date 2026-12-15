//go:build !unix

package update

func holdStage(string) func() { return func() {} }
func stageHeld(string) bool   { return false }
