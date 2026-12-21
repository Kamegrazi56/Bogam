// Package slots distingue les fonctions qui partagent les missions Transporter et Stationner.
package slots

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

type Parametres interface{ Entier(string, string) int }

// Disponibles applique le plafond après déduction des places réservées au joueur.
// Zéro conserve le comportement antérieur, sans plafond supplémentaire.
func Disponibles(libres int64, plafond int, occupes int) int64 {
	if plafond > 0 {
		libres = min(libres, int64(plafond-occupes))
	}
	return max(0, libres)
}

type Suivi struct {
	mu               sync.Mutex
	param            Parametres
	fonction, chemin string
	ids              map[ogame.FleetID]bool
	err              error
}

func New(dir string, p Parametres, fonction string) *Suivi {
	s := &Suivi{param: p, fonction: fonction, chemin: filepath.Join(dir, "slots-"+fonction+".json"), ids: make(map[ogame.FleetID]bool)}
	b, err := os.ReadFile(s.chemin)
	if err == nil {
		err = json.Unmarshal(b, &s.ids)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		s.err = err
	}
	if s.ids == nil {
		s.err = errors.New("suivi des slots invalide")
	}
	return s
}

func (s *Suivi) compter(vols []ogame.Fleet) int {
	n := 0
	for _, f := range vols {
		if s.ids[f.ID] {
			n++
		}
	}
	return n
}

func (s *Suivi) Places(libres int64, vols []ogame.Fleet) int64 {
	if s == nil {
		return libres
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil && s.param.Entier("slots", s.fonction) > 0 {
		return 0
	}
	return Disponibles(libres, s.param.Entier("slots", s.fonction), s.compter(vols))
}

func (s *Suivi) sauver() error {
	b, err := json.Marshal(s.ids)
	if err != nil {
		return err
	}
	if err = os.WriteFile(s.chemin+".tmp", b, 0600); err != nil {
		return err
	}
	return os.Rename(s.chemin+".tmp", s.chemin)
}

// Envoyer sérialise contrôle et départ pour une même fonction. Conserver les ID
// même sans plafond permet d'activer la limite pendant un vol, y compris au retour.
func (s *Suivi) Envoyer(lire func() ([]ogame.Fleet, ogame.Slots, error), envoyer func() (ogame.Fleet, error)) error {
	if s == nil {
		_, err := envoyer()
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	plafond := s.param.Entier("slots", s.fonction)
	if s.err != nil {
		log.Printf("Suivi des slots %s indisponible : %v", s.fonction, s.err)
		if plafond > 0 {
			return s.err
		}
		_, err := envoyer()
		return err
	}
	if plafond > 0 || len(s.ids) >= 100 {
		vols, etat, err := lire()
		if err == nil && (etat.Total <= 0 || int64(len(vols)) < etat.InUse) {
			err = errors.New("liste des flottes incomplète")
		}
		// Sans plafond, un échec du nettoyage périodique ne bloque pas la flotte.
		if err != nil && plafond > 0 {
			return err
		}
		if err == nil {
			actifs := make(map[ogame.FleetID]bool)
			for _, f := range vols {
				if s.ids[f.ID] {
					actifs[f.ID] = true
				}
			}
			s.ids = actifs
			if plafond > 0 && len(actifs) >= plafond {
				return ogame.ErrAllSlotsInUse
			}
		}
	}
	f, err := envoyer()
	if err != nil {
		return err
	}
	// Un échec de sauvegarde après le départ ne doit jamais provoquer un second envoi.
	s.ids[f.ID] = true
	if err = s.sauver(); err != nil {
		log.Printf("Vol %d envoyé, suivi des slots %s non enregistré : %v", f.ID, s.fonction, err)
	}
	return nil
}
