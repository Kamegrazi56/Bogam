// Package semaine : le planning d'une semaine, sous la forme réglée dans la grille de l'onglet Réglage
// (comme le Planning de BoLeryos) : pour chaque jour, des plages d'heures « début -> fin ».
//
// Format enregistré (texte JSON) :
//
//	{"lun":[{"start":"07:05","end":"23:15"}],"mar":[],...,"dim":[{"start":"22:00","end":"02:00"}]}
//
// Une plage peut passer minuit (fin avant début). Un jour sans plage reste vide.
package semaine

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Jours : clés JSON et noms des jours, de lundi (0) à dimanche (6).
var Jours = [7][2]string{
	{"lun", "lundi"}, {"mar", "mardi"}, {"mer", "mercredi"}, {"jeu", "jeudi"},
	{"ven", "vendredi"}, {"sam", "samedi"}, {"dim", "dimanche"},
}

// MaxParJour : nombre maximum de plages par jour.
const MaxParJour = 10

// Tranche est une plage d'heures, en minutes depuis minuit. Fin <= Debut : la plage passe minuit.
type Tranche struct{ Debut, Fin int }

// Semaine : les plages de chaque jour (0 = lundi … 6 = dimanche).
type Semaine [7][]Tranche

var reHeure = regexp.MustCompile(`^([01][0-9]|2[0-3]):([0-5][0-9])$`)

func minutes(s string) (int, bool) {
	m := reHeure.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	var h, mn int
	fmt.Sscanf(m[1]+" "+m[2], "%d %d", &h, &mn)
	return h*60 + mn, true
}

type plageJSON struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// Lire lit le texte JSON de la grille. Un texte vide est une semaine sans aucune plage.
func Lire(texte string) (Semaine, error) {
	var s Semaine
	if strings.TrimSpace(texte) == "" {
		return s, nil
	}
	var brut map[string][]plageJSON
	if err := json.Unmarshal([]byte(texte), &brut); err != nil {
		return s, fmt.Errorf("planning de la semaine illisible")
	}
	for k := range brut {
		trouve := false
		for _, j := range Jours {
			trouve = trouve || j[0] == k
		}
		if !trouve {
			return Semaine{}, fmt.Errorf("jour inconnu : %q", k)
		}
	}
	for n, j := range Jours {
		plages := brut[j[0]]
		if len(plages) > MaxParJour {
			return Semaine{}, fmt.Errorf("%s : %d plages au plus", j[1], MaxParJour)
		}
		for _, p := range plages {
			d, ok1 := minutes(p.Start)
			f, ok2 := minutes(p.End)
			if !ok1 || !ok2 {
				return Semaine{}, fmt.Errorf("%s : heures au format HH:MM", j[1])
			}
			if d == f {
				return Semaine{}, fmt.Errorf("%s : une plage doit avoir un début et une fin différents (%s)", j[1], p.Start)
			}
			s[n] = append(s[n], Tranche{d, f})
		}
	}
	return s, nil
}

// Vide dit si aucun jour n'a de plage.
func (s Semaine) Vide() bool {
	for _, j := range s {
		if len(j) > 0 {
			return false
		}
	}
	return true
}

// minuteDe : minutes écoulées depuis minuit à l'heure t (dans son fuseau).
func minuteDe(t time.Time) int { return t.Hour()*60 + t.Minute() }

// Contient dit si l'instant t tombe dans une plage de la semaine. Le jour et l'heure sont lus dans
// le fuseau de t. Début compris, fin exclue ; une plage qui passe minuit déborde sur le jour suivant.
func (s Semaine) Contient(t time.Time) bool {
	jour, m := (int(t.Weekday())+6)%7, minuteDe(t)
	for _, tr := range s[jour] {
		if tr.Fin > tr.Debut && m >= tr.Debut && m < tr.Fin { // plage du jour
			return true
		}
		if tr.Fin <= tr.Debut && m >= tr.Debut { // début d'une plage qui passe minuit
			return true
		}
	}
	for _, tr := range s[(jour+6)%7] { // fin d'une plage commencée la veille
		if tr.Fin <= tr.Debut && m < tr.Fin {
			return true
		}
	}
	return false
}

// ProchainDebut donne la prochaine minute (après t) où la semaine entre dans une plage, cherchée sur
// huit jours. ok est faux si aucune plage ne s'ouvre (semaine vide).
func (s Semaine) ProchainDebut(t time.Time) (time.Time, bool) {
	t = t.Truncate(time.Minute)
	for i := 1; i <= 8*1440; i++ {
		c := t.Add(time.Duration(i) * time.Minute)
		if s.Contient(c) {
			return c, true
		}
	}
	return time.Time{}, false
}

// Pas : la grille de la page se règle au quart d'heure.
const Pas = 15

// CasesParSemaine : nombre de quarts d'heure d'une semaine.
const CasesParSemaine = 7 * 1440 / Pas

// Cases donne les quarts d'heure allumés de la semaine (0 = lundi 00:00), arrondis comme la grille de
// la page : le début et la fin de chaque plage sont ramenés au quart d'heure le plus proche.
func (s Semaine) Cases() [CasesParSemaine]bool {
	var out [CasesParSemaine]bool
	for n, tranches := range s {
		for _, tr := range tranches {
			fin := tr.Fin
			if fin <= tr.Debut {
				fin += 1440
			}
			for i := (tr.Debut + Pas/2) / Pas; i < (fin+Pas/2)/Pas; i++ {
				out[(n*1440/Pas+i)%CasesParSemaine] = true
			}
		}
	}
	return out
}

// HorsDe cherche un quart d'heure allumé dans s mais pas dans autre. Il donne le jour (0 = lundi) et
// l'heure en minutes du premier trouvé ; ok est faux si s tient entièrement dans autre.
func (s Semaine) HorsDe(autre Semaine) (jour, minute int, ok bool) {
	a, b := s.Cases(), autre.Cases()
	for k := range a {
		if a[k] && !b[k] {
			return k / (1440 / Pas), k % (1440 / Pas) * Pas, true
		}
	}
	return 0, 0, false
}

// NomJour : nom du jour (0 = lundi) en français.
func NomJour(n int) string { return Jours[n%7][1] }
