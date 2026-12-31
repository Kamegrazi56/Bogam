package banque

import (
	"fmt"
	"log"
	"time"

	"github.com/alaingilbert/ogame/pkg/semaine"
)

const (
	formatArret = "2006-01-02T15:04"
	margeArret  = 3 * time.Minute
)

// ProgrammerArret branche la sauvegarde et la notification avant le lancement.
func (t *Tache) ProgrammerArret(arreter func(string) (bool, error), notifier func(string)) {
	t.arreterBanque, t.notifier = arreter, notifier
}

func (t *Tache) arreterAQuai(date string, c Cible, maintenant time.Time) (time.Duration, string) {
	if t.arret() || t.arreterBanque == nil {
		return intervalle, "Arrêt à quai en attente."
	}
	fait, err := t.arreterBanque(date)
	if err != nil {
		t.erreur("arret", "Banque : arrêt à quai impossible, nouvel essai. "+err.Error())
		return intervalle, "Banque à quai, enregistrement de l’arrêt impossible."
	}
	if !fait {
		return intervalle, "Consigne d’arrêt modifiée, nouvelle vérification."
	}
	msg := fmt.Sprintf("Flotte détectée sur %s le %s (heure du serveur). Banque désactivée.", c, maintenant.Format("02/01/2006 à 15:04:05"))
	log.Println(msg)
	if t.notifier != nil {
		t.notifier(msg)
	}
	return intervalle, msg
}

// À portée de l'arrêt, préférer un aller simple dans la marge. Sinon,
// le temps de l'aller jusqu'au rappel est la moitié du temps avant la cible.
func volPourArret(options []Option, depart, cible time.Time, sem semaine.Semaine) (Option, time.Time, bool) {
	var direct, rappel Option
	reste := cible.Sub(depart)
	if reste <= margeArret || !ArriveeAutorisee(sem, cible) {
		return Option{}, time.Time{}, false
	}
	meilleur := margeArret
	for _, o := range options {
		ecart := (o.Duree - reste).Abs()
		if ecart <= meilleur && ArriveeAutorisee(sem, depart.Add(o.Duree)) && (direct.Duree == 0 || ecart < meilleur || o.Carburant < direct.Carburant) {
			direct, meilleur = o, ecart
		}
		if o.Duree > reste/2+margeRappel && (rappel.Duree == 0 || o.Carburant < rappel.Carburant) {
			rappel = o
		}
	}
	if direct.Duree != 0 {
		return direct, time.Time{}, true
	}
	if rappel.Duree != 0 {
		return rappel, cible, true
	}
	return Option{}, time.Time{}, false
}

// Le temps écoulé à l'aller sera aussi celui du retour.
func retourPourArret(v Vol, maintenant, cible time.Time, sem semaine.Semaine) (time.Time, bool) {
	if cible.IsZero() || v.Retour || v.Depart.IsZero() || maintenant.Before(v.Depart) {
		return time.Time{}, false
	}
	retour := cible
	if possible := maintenant.Add(maintenant.Sub(v.Depart)); possible.After(retour) {
		retour = possible
	}
	delai := v.Depart.Add(retour.Sub(v.Depart) / 2).Sub(maintenant)
	return retour, !retour.After(cible.Add(margeArret)) && ArriveeAutorisee(sem, retour) && delai+margeRappel < v.Dans
}
