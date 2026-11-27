//go:build windows

package security

import (
	"encoding/base64"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// loadPlatformKey stores the random data-encryption key in a DPAPI-protected
// file. The key material is only decryptable by the current Windows user.
func loadPlatformKey(path string) ([]byte, error) {
	blobPath := path + ".dpapi"
	if raw, err := os.ReadFile(blobPath); err == nil {
		enc, err := base64.StdEncoding.DecodeString(string(raw))
		if err != nil {
			return nil, fmt.Errorf("decode DPAPI key: %w", err)
		}
		return dpapiUnprotect(enc)
	}
	key, err := randomBytes(32)
	if err != nil {
		return nil, err
	}
	protected, err := dpapiProtect(key)
	if err != nil {
		return nil, fmt.Errorf("protect key with DPAPI: %w", err)
	}
	if err := os.WriteFile(blobPath, []byte(base64.StdEncoding.EncodeToString(protected)), 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

func dpapiProtect(data []byte) ([]byte, error) {
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, nil, 0, nil, 0x1, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	// Copy before LocalFree: the returned slice must not reference memory that
	// is released by the deferred call.
	result := make([]byte, out.Size)
	copy(result, unsafe.Slice(out.Data, out.Size))
	return result, nil
}

func dpapiUnprotect(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("empty DPAPI blob")
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, 0x1, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	result := make([]byte, out.Size)
	copy(result, unsafe.Slice(out.Data, out.Size))
	return result, nil
}
