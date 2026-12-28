// Package gains conserve les gains bruts par journée du serveur.
package gains

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	Expedition = iota
	Orion
)

// Butin utilise les noms des ressources et les identifiants numériques des vaisseaux.
type Butin map[string]int64
type Recu struct {
	ID    int64
	Jour  string
	Butin Butin
}
type Jour [2]Butin
type archive struct {
	Jours           map[string]Jour
	Vus             map[string]bool
	DerniereLecture string
}
type Historique struct {
	mu              sync.Mutex
	dossier, compte string
	donnees         archive
}

func Nouveau(dossier string) *Historique {
	return &Historique{dossier: filepath.Join(dossier, "gains")}
}

// charger est appelé sous verrou. Un fichier illisible ne doit jamais être écrasé.
func (h *Historique) charger(compte string) (string, error) {
	if compte == "" {
		return "", errors.New("compte inconnu")
	}
	chemin := filepath.Join(h.dossier, fmt.Sprintf("%x.json", sha256.Sum256([]byte(compte))))
	if h.compte == compte {
		return chemin, nil
	}
	a := archive{Jours: map[string]Jour{}, Vus: map[string]bool{}}
	contenu, err := os.ReadFile(chemin)
	if err == nil {
		if err = json.Unmarshal(contenu, &a); err != nil || a.Jours == nil || a.Vus == nil {
			return "", errors.New("historique illisible")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	h.compte, h.donnees = compte, a
	return chemin, nil
}

func (h *Historique) Enregistrer(compte string, source int, recus []Recu, lecture string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if source != Expedition && source != Orion {
		return errors.New("source de gains inconnue")
	}
	chemin, err := h.charger(compte)
	if err != nil {
		return err
	}
	a := h.donnees
	a.Jours = maps.Clone(a.Jours)
	a.Vus = maps.Clone(a.Vus)
	for _, r := range recus {
		if _, err := time.Parse(time.DateOnly, r.Jour); err != nil {
			return err
		}
		if r.ID <= 0 || len(r.Butin) == 0 {
			continue
		}
		cle := fmt.Sprintf("%d/%d", source, r.ID)
		if a.Vus[cle] {
			continue
		}
		jour := a.Jours[r.Jour]
		total := Butin{}
		maps.Copy(total, jour[source])
		for k, n := range r.Butin {
			if n > 0 {
				total[k] += n
			}
		}
		jour[source] = total
		a.Jours[r.Jour] = jour
		a.Vus[cle] = true
	}
	if lecture != "" {
		a.DerniereLecture = lecture
	}
	if len(a.Vus) == len(h.donnees.Vus) && a.DerniereLecture == h.donnees.DerniereLecture {
		return nil
	}
	if err = os.MkdirAll(h.dossier, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(h.dossier, ".gains-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(a)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(f.Name(), chemin)
	}
	if err == nil {
		h.donnees = a
	}
	return err
}

// Les données publiées ne sont jamais modifiées en place.
type Vue struct {
	Aujourdhui string          `json:"aujourdhui"`
	Lecture    string          `json:"lecture"`
	Jours      map[string]Jour `json:"jours"`
}

func (h *Historique) Vue(compte string, maintenant time.Time) (*Vue, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, err := h.charger(compte); err != nil {
		return nil, err
	}
	return &Vue{maintenant.Format(time.DateOnly), h.donnees.DerniereLecture, h.donnees.Jours}, nil
}
