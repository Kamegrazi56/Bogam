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

// Uniquement les vols envoyés par cette tâche. Les autres ne sont jamais rappelés.
type planVol struct {
	Origine, Destination      ogame.Coordinate
	rappel, ponctuel, rappele bool
}

func (t *Tache) rappelPrevu(id ogame.FleetID) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.expedies[id].rappel
}

func (t *Tache) nettoyerRappels(vols []Vol) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id := range t.expedies {
		present := false
		for _, v := range vols {
			if v.ID == id {
				present = true
				break
			}
		}
		if !present {
			delete(t.expedies, id)
		}
	}
}

// Un changement de date annule le rappel ponctuel si l'aller reste autorisé.
func (t *Tache) doitRappeler(v Vol, now, cible time.Time, sem semaine.Semaine) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	plan, ok := t.expedies[v.ID]
	if !ok || plan.rappele || v.Retour || !MemeLune(plan.Origine, v.Origine) || !MemeLune(plan.Destination, v.Destination) {
		return false
	}
	if !now.IsZero() {
		pose := now.Add(v.Dans)
		_, possible := retourPourArret(v, now, cible, sem)
		if possible && pose.After(cible.Add(margeArret)) && !plan.rappel {
			plan.rappel, plan.ponctuel = true, true
		} else if plan.ponctuel && ArriveeAutorisee(sem, pose) && (cible.IsZero() || pose.Sub(cible).Abs() <= margeArret || (!possible && !v.Depart.IsZero())) {
			plan.rappel, plan.ponctuel = false, false
		}
		t.expedies[v.ID] = plan
	}
	return plan.rappel
}

func (t *Tache) controlerRappel(jeu Jeu, sem semaine.Semaine, vol Vol, lu, cible time.Time) (time.Duration, string) {
	now, ok := t.heureServeur(jeu)
	if !ok || vol.Depart.IsZero() || now.Before(vol.Depart) {
		return intervalle, "Rappel en attente : heure de départ ou heure du serveur indisponible."
	}
	avantPose := vol.Dans - t.local().Sub(lu)
	vol.Dans = avantPose
	retour, ok := retourPourArret(vol, now, cible, sem)
	if !ok {
		retour, ok = premiereArrivee(sem, now.Add(now.Sub(vol.Depart)))
	}
	rappel := vol.Depart.Add(retour.Sub(vol.Depart) / 2)
	delai := rappel.Sub(now)
	if !ok || delai+margeRappel >= avantPose {
		return intervalle, "Aucun rappel possible dans un créneau autorisé avant la pose."
	}
	if delai > 0 {
		if delai > attenteMax {
			delai = attenteMax
		}
		return delai, fmt.Sprintf("Banque en vol : rappel prévu à %s pour un retour à %s (heure du serveur).", rappel.In(now.Location()).Format("15:04"), retour.Format("15:04"))
	}
	if t.arret() || t.param.Texte(Section, CleArret) != t.dateArret {
		return intervalle, "Arrêt demandé avant le rappel."
	}
	if err := jeu.Rappeler(vol.ID); err != nil {
		t.erreur("rappel", fmt.Sprintf("Banque : rappel du vol %d refusé (%v).", vol.ID, err))
		return intervalle, "Rappel refusé par le jeu, nouvelle lecture de la flotte au prochain contrôle."
	}
	t.mu.Lock()
	plan := t.expedies[vol.ID]
	plan.rappele = true
	t.luneAttendue = &vol.Origine
	t.expedies[vol.ID] = plan
	t.mu.Unlock()
	log.Printf("Banque : rappel demandé pour le vol %d vers %s (retour visé à %s, heure du serveur).", vol.ID, texteLune(vol.Origine), retour.Format("15:04"))
	return intervalle, "Rappel demandé, vérification du retour au prochain contrôle."
}
