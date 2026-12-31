package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/alaingilbert/ogame/pkg/reglage"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

const sectionMarchand = "import_export"

type jeuMarchand interface {
	ServerTime() (time.Time, error)
	AccountKey() string
	BuyOfferIf(func(int64) error) error
}

type tacheMarchand struct {
	reglages *reglage.Reglages
	dossier  string
	repos    func() bool
	jeu      func() jeuMarchand
}

func (m tacheMarchand) lancer(fin, manuel <-chan struct{}, suivi *passage.Suivi) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-fin:
			return
		case <-manuel:
		case <-timer.C:
		}
		delai, err := m.passage(suivi)
		if err != nil {
			log.Printf("Import/Export — %v", err)
		}
		timer.Reset(delai)
		prochain := time.Now().Add(delai)
		suivi.Fin(&prochain)
	}
}

func (m tacheMarchand) passage(suivi *passage.Suivi) (time.Duration, error) {
	const reprise = 30 * time.Minute
	if !m.reglages.Actif(sectionMarchand) || m.repos() {
		return time.Minute, nil
	}
	jeu := m.jeu()
	if jeu == nil {
		return time.Minute, nil
	}
	suivi.Debut()
	suivi.Depense(0, passage.Inconnue)
	debut := time.Now()
	maintenant, err := jeu.ServerTime()
	if err != nil {
		return reprise, err
	}
	compte := jeu.AccountKey()
	if maintenant.IsZero() || compte == "" {
		return reprise, errors.New("heure ou compte du jeu inconnu")
	}
	demain := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day()+1, 0, 1, 0, 0, maintenant.Location()).Sub(maintenant)
	if demain < 3*time.Minute {
		suivi.Depense(0, passage.Aucune)
		return demain, nil
	}
	dir := filepath.Join(m.dossier, "import-export")
	nom := fmt.Sprintf("%x-%s", sha256.Sum256([]byte(compte)), maintenant.Format(time.DateOnly))
	chemin := filepath.Join(dir, nom)
	if _, err := os.Stat(chemin); err == nil {
		suivi.Depense(0, passage.Aucune)
		return demain, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return reprise, err
	}

	var paiement int64
	err = jeu.BuyOfferIf(func(prix int64) error {
		if m.repos() || !m.reglages.Actif(sectionMarchand) || m.jeu() != jeu || jeu.AccountKey() != compte || time.Since(debut) >= demain-time.Minute {
			return errors.New("échange interrompu avant paiement")
		}
		if plafond := m.reglages.Entier(sectionMarchand, "prix_max"); plafond > 0 && prix > int64(plafond) {
			suivi.Depense(0, passage.Aucune)
			return fmt.Errorf("offre de %d points au-dessus du plafond de %d", prix, plafond)
		}
		// Création exclusive avant envoi. Même sans réponse, ne jamais repayer ce jour.
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		f, err := os.OpenFile(chemin, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		paiement = prix
		return nil
	})
	if paiement == 0 {
		var offre *wrapper.OffreNonFinancable
		if errors.As(err, &offre) {
			plafond := m.reglages.Entier(sectionMarchand, "prix_max")
			suivi.Depense(0, passage.Besoin(plafond <= 0 || offre.Prix <= int64(plafond)))
		}
		return min(demain, reprise), err
	}
	if err != nil {
		return demain, fmt.Errorf("échange de %d points non confirmé, vérifiez le marchand. Aucun nouvel essai aujourd’hui (%w)", paiement, err)
	}
	log.Printf("Import/Export — objet récupéré pour %d points.", paiement)
	suivi.Depense(0, passage.Aucune)
	return demain, nil
}
