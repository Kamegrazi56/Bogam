package empire

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/alaingilbert/ogame/pkg/wrapper"
)

type session struct {
	bot    *wrapper.OGame
	compte string
}

// Les relevés publiés sont immuables. La session seule suffit en l'absence
// d'identité confirmée, mais aucun fichier ne doit alors être partagé.
type memoire struct {
	mu       sync.Mutex
	dossier  string
	active   session
	planetes map[int64]releve
}

func (m *memoire) ouvrir(s session) {
	if m.active != s || m.planetes == nil {
		m.active = s
		m.planetes = make(map[int64]releve)
	}
}

func (m *memoire) fichier(id int64) string {
	if m.dossier == "" || m.active.compte == "" {
		return ""
	}
	return filepath.Join(m.dossier, "empire", fmt.Sprintf("%x", sha256.Sum256([]byte(m.active.compte))), fmt.Sprintf("%d.json", id))
}

func (m *memoire) noter(s session, id int64, v releve) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ouvrir(s)
	m.planetes[id] = v
	if chemin := m.fichier(id); chemin != "" {
		if err := enregistrer(chemin, v); err != nil {
			log.Printf("Empire : sauvegarde impossible : %v", err)
		}
	}
}

func enregistrer(chemin string, v releve) error {
	dir := filepath.Dir(chemin)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".releve-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(v)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), chemin)
}

func (m *memoire) derniers(s session, liste []entete) map[int64]releve {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ouvrir(s)
	resultat := make(map[int64]releve)
	for _, p := range liste {
		v, ok := m.planetes[p.ID]
		if !ok {
			chemin := m.fichier(p.ID)
			if chemin == "" {
				continue
			}
			data, err := os.ReadFile(chemin)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err == nil {
				err = json.Unmarshal(data, &v)
			}
			if err != nil {
				log.Printf("Empire : lecture impossible : %v", err)
				continue
			}
			if len(v.Niveaux) == 0 || v.Date.IsZero() {
				continue
			}
			m.planetes[p.ID] = v
		}
		resultat[p.ID] = v
	}
	return resultat
}
