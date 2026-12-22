package sommeil

import (
	"fmt"
	"hash/fnv"
	"math/rand"
	"sort"
	"time"

	"github.com/alaingilbert/ogame/pkg/semaine"
)

// Réglages de l'horaire (section « sommeil » de l'onglet Réglage).
const (
	CleSemaine   = "semaine"       // planning de la semaine : plages d'éveil de chaque jour (voir pkg/semaine)
	CleVariaMin  = "variation_min" // variation au hasard, minimum (minutes)
	CleVariaMax  = "variation_max" // variation au hasard, maximum (minutes)
	MaxVariation = 120             // minutes
)

// Horaire est le rythme de la semaine : pour chaque jour, des plages où le robot est éveillé
// (une plage peut passer minuit) ; le reste du temps, il dort. Le début et la fin de chaque plage
// sont décalés au hasard, avant ou après, de VarMin à VarMax minutes ; le décalage est fixe pour
// une plage et un jour donnés.
type Horaire struct {
	Jours          semaine.Semaine // plages d'éveil, 0 = lundi … 6 = dimanche
	VarMin, VarMax int             // minutes
}

// jourIndex : numéro du jour (0 = lundi … 6 = dimanche) d'un time.Weekday.
func jourIndex(w time.Weekday) int { return (int(w) + 6) % 7 }

// LireHoraire lit l'horaire dans les réglages : la grille de la semaine et la variation au hasard.
func LireHoraire(p Parametres) (Horaire, error) {
	var h Horaire
	sem, err := semaine.Lire(p.Texte(Section, CleSemaine))
	if err != nil {
		return Horaire{}, err
	}
	h.Jours = sem
	h.VarMin, h.VarMax = p.Entier(Section, CleVariaMin), p.Entier(Section, CleVariaMax)
	if h.VarMin < 0 || h.VarMax > MaxVariation || h.VarMin > h.VarMax {
		return Horaire{}, fmt.Errorf("variation invalide : de %d à %d minutes (de 0 à %d, le minimum ne dépasse pas le maximum)", h.VarMin, h.VarMax, MaxVariation)
	}
	return h, nil
}

// Vide dit si le robot n'a aucune plage d'éveil dans la semaine (il dort alors tout le temps).
func (h Horaire) Vide() bool { return h.Jours.Vide() }

// decalage : variation tirée au hasard entre VarMin et VarMax minutes, avant ou après.
// Toujours la même pour un même jour et un même moment (« reveil » ou « coucher »).
func (h Horaire) decalage(jour time.Time, quoi string) time.Duration {
	if h.VarMax <= 0 {
		return 0
	}
	f := fnv.New64a()
	fmt.Fprintf(f, "%s|%s|%d|%d", jour.Format("2006-01-02"), quoi, h.VarMin, h.VarMax)
	rng := rand.New(rand.NewSource(int64(f.Sum64())))
	m := float64(h.VarMin) + rng.Float64()*float64(h.VarMax-h.VarMin)
	if rng.Intn(2) == 0 {
		m = -m
	}
	return time.Duration(m * float64(time.Minute))
}

// fenetre : période d'éveil.
type fenetre struct{ debut, fin time.Time }

// fenetresDuJour donne les périodes d'éveil commencées ce jour-là (jour = minuit de ce jour, dans
// le fuseau du serveur). Une période rendue vide par les variations est ignorée.
func (h Horaire) fenetresDuJour(jour time.Time) []fenetre {
	var out []fenetre
	y, m, d := jour.Date()
	for i, tr := range h.Jours[jourIndex(jour.Weekday())] {
		jourFin := d
		if tr.Fin <= tr.Debut { // la plage passe minuit
			jourFin++
		}
		debut := time.Date(y, m, d, 0, tr.Debut, 0, 0, jour.Location()).Add(h.decalage(jour, fmt.Sprintf("%d|debut", i)))
		fin := time.Date(y, m, jourFin, 0, tr.Fin, 0, 0, jour.Location()).Add(h.decalage(jour, fmt.Sprintf("%d|fin", i)))
		if fin.After(debut) {
			out = append(out, fenetre{debut, fin})
		}
	}
	return out
}

// fenetres : périodes d'éveil commencées de la veille de t jusqu'à t + jours.
func (h Horaire) fenetres(t time.Time, jours int) []fenetre {
	y, m, d := t.Date()
	var out []fenetre
	for n := -1; n <= jours; n++ {
		out = append(out, h.fenetresDuJour(time.Date(y, m, d+n, 0, 0, 0, 0, t.Location()))...)
	}
	return out
}

// Dort dit si le robot doit dormir à l'heure t : aucune période d'éveil ne la contient.
func (h Horaire) Dort(t time.Time) bool {
	for _, f := range h.fenetres(t, 1) {
		if !t.Before(f.debut) && t.Before(f.fin) {
			return false
		}
	}
	return true
}

// Repérer la première interruption d’éveil, même brève, en réunissant
// les plages contiguës ou décalées par les variations du planning.
func (h Horaire) sommeilDans(now time.Time, delai time.Duration) bool {
	plages := h.fenetres(now, int(delai/(24*time.Hour))+2)
	sort.Slice(plages, func(i, j int) bool { return plages[i].debut.Before(plages[j].debut) })
	fin := now
	limite := now.Add(delai)
	for _, p := range plages {
		if p.debut.After(fin) {
			break
		}
		if p.fin.After(fin) {
			fin = p.fin
		}
		if fin.After(limite) {
			return false
		}
	}
	return true
}

// ProchainReveil donne le début de la prochaine période d'éveil après t (dans 24 h si aucune n'est trouvée).
func (h Horaire) ProchainReveil(t time.Time) time.Time {
	best := t.Add(24 * time.Hour)
	trouve := false
	for _, f := range h.fenetres(t, 3) {
		if f.debut.After(t) && (!trouve || f.debut.Before(best)) {
			best, trouve = f.debut, true
		}
	}
	return best
}

// ProchainCoucher donne l'heure où le robot s'endormira : la fin de la période d'éveil qui contient t,
// ou, si le robot dort, celle de la prochaine période d'éveil.
func (h Horaire) ProchainCoucher(t time.Time) time.Time {
	var best time.Time
	for _, f := range h.fenetres(t, 3) {
		if f.fin.After(t) && !f.debut.After(t) && (best.IsZero() || f.fin.After(best)) {
			best = f.fin // période en cours : on garde la plus tardive (les périodes se chevauchent)
		}
	}
	if !best.IsZero() {
		return best
	}
	next := h.ProchainReveil(t)
	for _, f := range h.fenetres(t, 3) {
		if f.debut.Equal(next) {
			return f.fin
		}
	}
	return next
}

// SecondesAvantReveil : secondes entre t et le prochain réveil.
func (h Horaire) SecondesAvantReveil(t time.Time) int64 {
	return int64(h.ProchainReveil(t).Sub(t) / time.Second)
}
