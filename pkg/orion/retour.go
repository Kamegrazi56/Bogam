package orion

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// Le retrait fait disparaître la mission Orion avant la fin du vol.
type suiviRetour struct {
	Cible           ogame.Coordinate
	Vagues          []time.Time
	Defense         bool
	PvP             bool
	Depart          ogame.CelestialID
	Mission         int64
	Flotte          ogame.FleetID
	Prevu           time.Time
	RetraitTente    bool
	Retire          bool
	FinVagues       time.Time
	RelaisIncertain bool
}

func heureRetour(f ogame.Fleet, now time.Time) time.Time {
	if f.BackTime.Unix() > 0 {
		return f.BackTime
	}
	if f.BackIn > 0 {
		return now.Add(time.Duration(f.BackIn) * time.Second)
	}
	return time.Time{}
}

// Le fichier historique contient un seul objet. Accepter ce format au
// redémarrage et remplacer atomiquement la liste à chaque modification.
func (t *Tache) chargerRetours() ([]suiviRetour, error) {
	body, err := os.ReadFile(t.retourPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	invalide := errors.New("suivi de retour Orion invalide, départ suspendu")
	var suivis []suiviRetour
	if json.Unmarshal(body, &suivis) != nil {
		var ancien suiviRetour
		if json.Unmarshal(body, &ancien) != nil {
			return nil, invalide
		}
		suivis = []suiviRetour{ancien}
	}
	if len(suivis) == 0 {
		return nil, invalide
	}
	vus := map[int64]bool{}
	for _, s := range suivis {
		if vus[s.Mission] || s.Depart <= 0 || s.Mission <= 0 || s.Flotte < 0 || (s.Flotte == 0 && s.FinVagues.IsZero()) {
			return nil, invalide
		}
		vus[s.Mission] = true
	}
	return suivis, nil
}

func (t *Tache) modifierRetour(id int64, nouveau *suiviRetour) error {
	suivis, err := t.chargerRetours()
	if err != nil {
		return err
	}
	for i, s := range suivis {
		if s.Mission != id {
			continue
		}
		if nouveau != nil {
			suivis[i] = *nouveau
		} else {
			if len(suivis) == 1 {
				return os.Remove(t.retourPath)
			}
			suivis = append(suivis[:i], suivis[i+1:]...)
		}
		return sauverJSON(t.retourPath, suivis)
	}
	if nouveau == nil {
		return nil
	}
	return sauverJSON(t.retourPath, append(suivis, *nouveau))
}

func (t *Tache) enregistrerRetour(s suiviRetour) error {
	t.retourNonSauve = &s
	if err := t.modifierRetour(s.Mission, &s); err != nil {
		return fmt.Errorf("mission Orion %d, suivi non enregistré : %w", s.Mission, err)
	}
	t.retourNonSauve = nil
	return nil
}

func (t *Tache) lireRetours() ([]suiviRetour, error) {
	if t.retourNonSauve != nil {
		if err := t.enregistrerRetour(*t.retourNonSauve); err != nil {
			return nil, err
		}
	}
	return t.chargerRetours()
}

func (t *Tache) controlerRetour(jeu Jeu, s suiviRetour, now time.Time) error {
	t.departEnCours = s.Depart
	if !s.Retire && !s.RetraitTente && !now.Before(s.FinVagues) && !s.expire(now) && choisirPlanete(jeu, t.param.Texte(Section, "origine"), s.Depart) == s.Depart {
		retire, err := jeu.CollectTrackedOrionMission(s.Depart, s.Mission, s.PvP, s.Defense, t.reserveLithium, func() error {
			if !t.peutAgir() || choisirPlanete(jeu, t.param.Texte(Section, "origine"), s.Depart) != s.Depart {
				return errors.New("départ Orion désactivé avant retrait")
			}
			// Mémoriser la tentative avant l'envoi pour éviter un double débit après une réponse perdue.
			t.actionSuivi = true
			s.RetraitTente = true
			if err := t.modifierRetour(s.Mission, &s); err != nil {
				return fmt.Errorf("retrait Orion suspendu avant envoi : %w", err)
			}
			return nil
		})
		if errors.Is(err, wrapper.ErrOrionReserve) {
			// Le solde peut remonter avant expiration, continuer à vérifier le retour.
			log.Println("Orion :", err)
		} else if err != nil {
			return err
		}
		if retire {
			s.Retire = true
			return t.enregistrerRetour(s)
		}
	}
	if s.Flotte == 0 {
		if s.Retire || s.expire(now) {
			t.departEnCours = 0
			return t.modifierRetour(s.Mission, nil)
		}
		return nil
	}
	flottes, slots, err := jeu.GetFleets()
	if err != nil {
		delete(t.absences, s.Flotte)
		return err
	}
	for _, f := range flottes {
		if f.ID != s.Flotte {
			continue
		}
		delete(t.absences, s.Flotte)
		if f.Mission != ogame.VisitAnomaly {
			return errors.New("mission de la flotte Orion incohérente")
		}
		if fin := heureRetour(f, now); !fin.IsZero() && !fin.Equal(s.Prevu) {
			s.Prevu = fin
			return t.enregistrerRetour(s)
		}
		return nil
	}
	// Une page incomplète ou une seule absence ne prouve pas le retour.
	if slots.Total <= 0 || slots.InUse > int64(len(flottes)) || s.Prevu.IsZero() || now.Before(s.Prevu) {
		delete(t.absences, s.Flotte)
		return fmt.Errorf("retour de la flotte Orion %d non confirmé", s.Flotte)
	}
	if !t.absences[s.Flotte] {
		t.absences[s.Flotte] = true
		return nil
	}
	if !s.Retire && !s.FinVagues.IsZero() && !s.expire(now) {
		// Le retour peut précéder la dernière vague ou le retrait.
		delete(t.absences, s.Flotte)
		s.Flotte = 0
		return t.enregistrerRetour(s)
	}
	if err := t.modifierRetour(s.Mission, nil); err != nil {
		return err
	}
	log.Printf("Orion : fin du vol %d vérifiée dans les mouvements", s.Flotte)
	delete(t.absences, s.Flotte)
	t.departEnCours = 0
	return nil
}
