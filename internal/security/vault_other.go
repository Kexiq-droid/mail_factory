//go:build !windows

package security

// On macOS the file is protected by the user's home-directory permissions.
// A Keychain/secret-service backend can be layered on without changing callers.
func loadPlatformKey(path string) ([]byte, error) {
	return keyFromFile(path)
}
