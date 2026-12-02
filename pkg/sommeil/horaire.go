package sommeil

import (
	"fmt"
	"hash/fnv"
	"math/rand"
	"time"
)

// Réglages de l'horaire (section « sommeil » de l'onglet Réglage).
const (
	CleParJour    = "par_jour"      // oui : une heure de réveil et de coucher pour chaque jour
	CleVariaMin   = "variation_min" // variation au hasard, minimum (minutes)
	CleVariaMax   = "variation_max" // variation au hasard, maximum (minutes)
	MaxVariation  = 120             // minutes
	prefixeCouche = "coucher_"      // coucher_lun … coucher_dim
	prefixeReveil = "reveil_"       // reveil_lun … reveil_dim
)

// Jours de la semaine, dans l'ordre d'affichage (lundi d'abord). Le premier mot est le suffixe
// des clés de réglage, le second le nom du jour.
var Jours = [7][2]string{
	{"lun", "lundi"}, {"mar", "mardi"}, {"mer", "mercredi"}, {"jeu", "jeudi"},
	{"ven", "vendredi"}, {"sam", "samedi"}, {"dim", "dimanche"},
}

// CleCoucherJour et CleReveilJour : clés de réglage du jour n (0 = lundi … 6 = dimanche).
func CleCoucherJour(n int) string { return prefixeCouche + Jours[n][0] }
func CleReveilJour(n int) string  { return prefixeReveil + Jours[n][0] }

// jourIndex : numéro du jour (0 = lundi … 6 = dimanche) d'un time.Weekday.
func jourIndex(w time.Weekday) int { return (int(w) + 6) % 7 }

// Horaire est le rythme de la semaine : pour chaque jour, le robot est éveillé de son réveil
// jusqu'à son coucher (qui peut tomber après minuit), et il dort le reste du temps. Chaque
// réveil et chaque coucher est décalé au hasard, avant ou après, de VarMin à VarMax minutes ;
// le décalage est fixe pour un jour donné.
type Horaire struct {
	Jours          [7]Plage // 0 = lundi … 6 = dimanche
	VarMin, VarMax int      // minutes
}

// LireHoraire lit l'horaire dans les réglages. Sans « par_jour », les mêmes heures valent pour tous les jours.
func LireHoraire(p Parametres) (Horaire, error) {
	var h Horaire
	if p.Booleen(Section, CleParJour) {
		for n := range Jours {
			pl, err := LirePlage(p.Texte(Section, CleCoucherJour(n)), p.Texte(Section, CleReveilJour(n)))
			if err != nil {
				return Horaire{}, fmt.Errorf("%s : %w", Jours[n][1], err)
			}
			h.Jours[n] = pl
		}
	} else {
		pl, err := LirePlage(p.Texte(Section, CleCoucher), p.Texte(Section, CleReveil))
		if err != nil {
			return Horaire{}, err
		}
		for n := range h.Jours {
			h.Jours[n] = pl
		}
	}
	h.VarMin, h.VarMax = p.Entier(Section, CleVariaMin), p.Entier(Section, CleVariaMax)
	if h.VarMin < 0 || h.VarMax > MaxVariation || h.VarMin > h.VarMax {
		return Horaire{}, fmt.Errorf("variation invalide : de %d à %d minutes (de 0 à %d, le minimum ne dépasse pas le maximum)", h.VarMin, h.VarMax, MaxVariation)
	}
	return h, nil
}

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

// fenetre : période d'éveil commencée le jour donné.
type fenetre struct{ debut, fin time.Time }

// fenetreDu donne la période d'éveil du jour (jour = minuit de ce jour, dans le fuseau du serveur).
// Vide (ok faux) si les variations rendent la période nulle.
func (h Horaire) fenetreDu(jour time.Time) (fenetre, bool) {
	p := h.Jours[jourIndex(jour.Weekday())]
	y, m, d := jour.Date()
	debut := time.Date(y, m, d, 0, p.Reveil, 0, 0, jour.Location())
	jourFin := d
	if p.Coucher <= p.Reveil { // le coucher tombe après minuit
		jourFin++
	}
	fin := time.Date(y, m, jourFin, 0, p.Coucher, 0, 0, jour.Location())
	debut = debut.Add(h.decalage(jour, "reveil"))
	fin = fin.Add(h.decalage(jour, "coucher"))
	return fenetre{debut, fin}, fin.After(debut)
}

// fenetres : périodes d'éveil des jours de t - 1 à t + jours.
func (h Horaire) fenetres(t time.Time, jours int) []fenetre {
	y, m, d := t.Date()
	var out []fenetre
	for n := -1; n <= jours; n++ {
		if f, ok := h.fenetreDu(time.Date(y, m, d+n, 0, 0, 0, 0, t.Location())); ok {
			out = append(out, f)
		}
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
