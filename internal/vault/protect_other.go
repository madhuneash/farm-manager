//go:build !windows

package vault

import "errors"

// protect has nothing to lock a key with here: the file's permissions are all there is.
func protect([]byte) ([]byte, error) { return nil, nil }

func unprotect([]byte) ([]byte, error) {
	return nil, errors.New("it was made on Windows: enter the recovery key instead")
}
