package banque

import (
	"fmt"
	"log"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/semaine"
)

// On garde deux tours de contrôle avant la pose pour relire le vol et envoyer le rappel.
const margeRappel = 2 * intervalle

func choisirVolAvecRappel(options []Option, depart time.Time, sem semaine.Semaine) (Option, time.Time, bool) {
	retour, ok := premiereArrivee(sem, depart.Add(2*margeRappel))
	if !ok {
		return Option{}, time.Time{}, false
	}
	dureeAvantRappel := retour.Sub(depart) / 2
	var choix Option
	for _, option := range options {
		if option.Duree <= dureeAvantRappel+margeRappel {
			continue
		}
		if choix.Duree == 0 || option.Carburant < choix.Carburant {
			choix = option
		}
	}
	return choix, retour, choix.Duree != 0
}

func (t *Tache) rappelPrevu(id ogame.FleetID) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	_, ok := t.rappels[id]
	return ok
}

func (t *Tache) nettoyerRappels(vols []Vol) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id := range t.rappels {
		present := false
		for _, v := range vols {
			if v.ID == id {
				present = true
				break
			}
		}
		if !present {
			delete(t.rappels, id)
		}
	}
}

func (t *Tache) controlerRappel(jeu Jeu, sem semaine.Semaine, vol Vol, lu time.Time) (time.Duration, string) {
	now, ok := t.heureServeur(jeu)
	if !ok || vol.Depart.IsZero() || now.Before(vol.Depart) {
		return intervalle, "Rappel en attente : heure de départ ou heure du serveur indisponible."
	}
	avantPose := vol.Dans - t.local().Sub(lu)
	retour, ok := premiereArrivee(sem, now.Add(now.Sub(vol.Depart)))
	rappel := vol.Depart.Add(retour.Sub(vol.Depart) / 2)
	delai := rappel.Sub(now)
	if !ok || delai+margeRappel >= avantPose {
		return intervalle, "Aucun rappel possible dans un créneau autorisé avant la pose."
	}
	if delai > 0 {
		if delai > attenteMax {
			delai = attenteMax
		}
		return delai, fmt.Sprintf("Banque en vol : rappel prévu à %s pour un retour à %s (heure du serveur).", rappel.Format("15:04"), retour.Format("15:04"))
	}
	if t.arret() {
		return intervalle, "Arrêt demandé avant le rappel."
	}
	if err := jeu.Rappeler(vol.ID); err != nil {
		t.erreur("rappel", fmt.Sprintf("Banque : rappel du vol %d refusé (%v).", vol.ID, err))
		return intervalle, "Rappel refusé par le jeu, nouvelle lecture de la flotte au prochain contrôle."
	}
	log.Printf("Banque : rappel demandé pour le vol %d vers %s (retour visé à %s, heure du serveur).", vol.ID, texteLune(vol.Origine), retour.Format("15:04"))
	return intervalle, "Rappel demandé, vérification du retour au prochain contrôle."
}
