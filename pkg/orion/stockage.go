package orion

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

func sauverJSON(path string, value any) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".orion-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(value)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err := errors.Join(err, closeErr); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
