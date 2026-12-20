package banque

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

func suiviManuel(p Parametres) bool {
	return p.Entier(Section, "vol_designe") > 0 || p.Entier(Section, "empreinte_vaisseau") > 0
}

// Suivi partage la décision entre la banque et les deux tâches de rapatriement.
// Le marqueur dans le dossier de données conserve la demande de choix après redémarrage.
type Suivi struct {
	mu       sync.Mutex
	marqueur string
	attente  bool
}

func NouveauSuivi(dossier string) *Suivi {
	return &Suivi{marqueur: filepath.Join(dossier, "banque-choix-en-attente")}
}

func (s *Suivi) VolsBanque(fleets []ogame.Fleet, p Parametres) ([]Vol, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := os.Stat(s.marqueur)
	if err == nil {
		s.attente = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var choisi ogame.FleetID
	var repere ogame.ID
	var minimum int64 = 1
	if p != nil {
		choisi = ogame.FleetID(p.Entier(Section, "vol_designe"))
		repere = ogame.ID(p.Entier(Section, "empreinte_vaisseau"))
		if p.Booleen(Section, "empreinte_quantite") {
			minimum = int64(p.Entier(Section, "empreinte_minimum"))
		}
	}
	manuel := choisi > 0 || repere > 0
	var vols []Vol
	for _, f := range fleets {
		if manuel {
			if f.Mission != Mission && f.Mission != ogame.Colonize && f.Mission != ogame.RecycleDebrisField {
				continue
			}
		} else if f.Mission != Mission || f.Origin.Type != ogame.MoonType || f.Destination.Type != ogame.MoonType {
			continue
		}
		reste := f.ArriveIn
		if f.ReturnFlight {
			reste = f.BackIn
		}
		v := Vol{ID: f.ID, Depart: f.StartTime, Origine: f.Origin, Destination: f.Destination, Retour: f.ReturnFlight,
			Dans: time.Duration(reste) * time.Second, Manuel: manuel, AttendreRetour: f.Mission != Mission && !f.ReturnFlight}
		if choisi > 0 && f.ID == choisi {
			if s.attente {
				if err := os.Remove(s.marqueur); err != nil && !errors.Is(err, os.ErrNotExist) {
					return nil, err
				}
				s.attente = false
			}
			return []Vol{v}, nil
		}
		if !manuel || (repere > 0 && minimum > 0 && f.Ships.ByID(repere) >= minimum) {
			vols = append(vols, v)
		}
	}
	if manuel && len(vols) > 1 {
		s.attente = true
		if err := os.Mkdir(s.marqueur, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	if s.attente {
		return nil, errors.New("plusieurs flottes ont correspondu : désignez votre banque dans les réglages")
	}
	return vols, nil
}

func (v Vol) Pose() (ogame.Coordinate, bool) {
	if v.AttendreRetour {
		return ogame.Coordinate{}, false
	}
	if v.Retour {
		return v.Origine, v.Manuel
	}
	return v.Destination, true
}
