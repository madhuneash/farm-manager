package vault

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// The key file sits beside the database but is useless on its own: on Windows only the same Windows account on the same
// computer can open it. Elsewhere only its file permissions protect it, so there the key is better given in FARM_SHOP_KEY.

type keyFile struct {
	Version int    `json:"version"`
	Locked  string `json:"locked"` // "windows": by the Windows account; "file": by the file's permissions only
	Key     string `json:"key"`
}

// ErrNoKey means there is no key file.
var ErrNoKey = errors.New("there is no key file")

// Load reads the vault of a key file.
func Load(path string) (*Vault, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNoKey
	}
	if err != nil {
		return nil, err
	}
	var f keyFile
	if err := json.Unmarshal(raw, &f); err != nil || f.Version != 1 {
		return nil, errors.New("the key file is damaged")
	}
	key, err := base64.StdEncoding.DecodeString(f.Key)
	if err != nil {
		return nil, errors.New("the key file is damaged")
	}
	switch f.Locked {
	case "windows":
		if key, err = unprotect(key); err != nil {
			return nil, fmt.Errorf("this Windows account can't open the key file: %w", err)
		}
	case "file":
	default:
		return nil, errors.New("the key file is from a newer version")
	}
	return FromMaster(key)
}

// Save writes the key file and reads it back. It never replaces one that is there: that could lose the only copy of a key.
func (v *Vault) Save(path string) error {
	f := keyFile{Version: 1, Locked: "file"}
	key, err := protect(v.master[:])
	if err != nil {
		return err
	}
	if key != nil {
		f.Locked = "windows"
	} else {
		key = v.master[:]
	}
	f.Key = base64.StdEncoding.EncodeToString(key)
	raw, _ := json.MarshalIndent(f, "", "  ")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = out.Write(raw)
	if err == nil {
		err = out.Sync()
	}
	if e := out.Close(); err == nil {
		err = e
	}
	if err == nil {
		var back *Vault
		if back, err = Load(path); err == nil && back.master != v.master {
			err = errors.New("the key file could not be read back")
		}
	}
	return err
}
