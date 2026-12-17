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
	f, err := os.CreateTemp(filepath.Dir(path), ".orion-scans-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(quota)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err := errors.Join(err, closeErr); err != nil {
		return false, err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return false, err
	}
	return true, nil
}
