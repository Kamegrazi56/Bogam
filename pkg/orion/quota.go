package orion

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

type scanQuota struct {
	Day   string
	Count int
}

// reserveScan records the attempt before sending it. A lost response must
// never allow an extra scan. Only the Orion task writes this file.
func reserveScan(path string, now time.Time, limit int) (bool, error) {
	if limit <= 0 {
		return false, nil
	}
	today := now.Format(time.DateOnly)
	quota := scanQuota{Day: today}
	body, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(body, &quota); err != nil {
			return false, err
		}
		date, err := time.Parse(time.DateOnly, quota.Day)
		if err != nil || quota.Count < 0 {
			return false, errors.New("compteur Orion invalide")
		}
		if date.Format(time.DateOnly) < today {
			quota = scanQuota{Day: today}
		} else if quota.Day != today {
			return false, errors.New("date du jeu antérieure au compteur Orion")
		}
	case !errors.Is(err, os.ErrNotExist):
		return false, err
	}
	if quota.Count >= limit {
		return false, nil
	}

	quota.Count++
	err = sauverJSON(path, quota)
	return err == nil, err
}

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
