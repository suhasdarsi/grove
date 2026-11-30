//go:build !darwin

package update

import "errors"

func exchange(a, b string) error { return exchangeTwoRenames(a, b) }

func mount(string) (string, func(), error) {
	return "", nil, errors.New("updates install on macOS only")
}
