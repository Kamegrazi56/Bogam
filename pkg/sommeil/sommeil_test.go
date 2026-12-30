package sommeil

import (
	"errors"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/reglage"
	"github.com/alaingilbert/ogame/pkg/semaine"
)

func h(hh, mm int) time.Time { return time.Date(2026, 12, 1, hh, mm, 0, 0, time.UTC) }

// semaineJSON : planning de la semaine éveillé de debut à fin, tous les jours.
func semaineJSON(debut, fin string) string {
	j := `{"start":"` + debut + `","end":"` + fin + `"}`
	return `{"lun":[` + j + `],"mar":[` + j + `],"mer":[` + j + `],"jeu":[` + j + `],"ven":[` + j + `],"sam":[` + j + `],"dim":[` + j + `]}`
}

// semDefaut : éveillé de 07:05 (réveil) à 23:15 (coucher), tous les jours.
var semDefaut = semaineJSON("07:05", "23:15")

// uniforme : le même rythme tous les jours, sans variation (coucher puis réveil).
func uniforme(t *testing.T, coucher, reveil string) Horaire {
	t.Helper()
	sem, err := semaine.Lire(semaineJSON(reveil, coucher))
	if err != nil {
		t.Fatal(err)
	}
	return Horaire{Jours: sem}
}

func TestHoraireNuit(t *testing.T) {
	hr := uniforme(t, "23:15", "07:05")
	for _, c := range []struct {
		t    time.Time
		want bool
	}{{h(23, 14), false}, {h(23, 15), true}, {h(0, 0), true}, {h(7, 4), true}, {h(7, 5), false}, {h(12, 0), false}} {
		if got := hr.Dort(c.t); got != c.want {
			t.Errorf("%s : %v, attendu %v", c.t.Format("15:04"), got, c.want)
		}
	}
}

func TestHoraireJournee(t *testing.T) {
	hr := uniforme(t, "13:00", "15:30") // éveillé de 15:30 à 13:00 le lendemain
	if hr.Dort(h(14, 0)) != true || hr.Dort(h(12, 59)) || !hr.Dort(h(13, 0)) || hr.Dort(h(15, 30)) || hr.Dort(h(23, 0)) {
		t.Error("rythme dans la même journée mal calculé")
	}
}

func TestSecondesAvantReveil(t *testing.T) {
	hr := uniforme(t, "23:15", "07:05")
	if got := hr.SecondesAvantReveil(h(23, 15)); got != 7*3600+50*60 {
		t.Errorf("23:15 -> %d", got)
	}
	if got := hr.SecondesAvantReveil(h(6, 5)); got != 3600 {
		t.Errorf("06:05 -> %d", got)
	}
}

// Le 1er décembre 2026 est un mardi ; le 5 est un samedi.
func TestHoraireChaqueJour(t *testing.T) {
	hr := uniforme(t, "23:15", "07:05")
	// Samedi : éveillé de 10:00 à 01:00 (dimanche matin).
	hr.Jours[5] = []semaine.Tranche{{Debut: 10 * 60, Fin: 1 * 60}}
	dim := time.Date(2026, 12, 6, 0, 30, 0, 0, time.UTC)
	if hr.Dort(dim) {
		t.Error("dimanche 00:30 : la plage du samedi va jusqu'à 01:00, le robot doit être éveillé")
	}
	if !hr.Dort(dim.Add(45 * time.Minute)) { // 01:15
		t.Error("dimanche 01:15 : le robot doit dormir")
	}
	sam := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	if !hr.Dort(sam) || hr.Dort(sam.Add(61*time.Minute)) {
		t.Error("samedi : réveil à 10:00")
	}
	if got := hr.SecondesAvantReveil(sam); got != 3600 {
		t.Errorf("samedi 09:00 : réveil dans %d s, attendu 3600", got)
	}
	mar := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	if hr.Dort(mar) {
		t.Error("mardi 08:00 : éveillé (réveil 07:05)")
	}
	if got := hr.ProchainCoucher(mar); !got.Equal(time.Date(2026, 12, 1, 23, 15, 0, 0, time.UTC)) {
		t.Errorf("prochain coucher : %s", got)
	}
}

func TestHorairePlusieursPlagesEtJourVide(t *testing.T) {
	var hr Horaire
	hr.Jours[1] = []semaine.Tranche{{Debut: 8 * 60, Fin: 12 * 60}, {Debut: 18 * 60, Fin: 22 * 60}} // mardi
	mar := func(hh, mm int) time.Time { return time.Date(2026, 12, 1, hh, mm, 0, 0, time.UTC) }
	for _, c := range []struct {
		t    time.Time
		dort bool
	}{{mar(7, 59), true}, {mar(8, 0), false}, {mar(11, 59), false}, {mar(12, 0), true}, {mar(15, 0), true}, {mar(18, 0), false}, {mar(22, 0), true}} {
		if got := hr.Dort(c.t); got != c.dort {
			t.Errorf("mardi %s : dort=%v, attendu %v", c.t.Format("15:04"), got, c.dort)
		}
	}
	if hr.Dort(mar(9, 0).AddDate(0, 0, 7)) {
		t.Error("mardi suivant : mêmes plages")
	}
	if !hr.Dort(mar(9, 0).AddDate(0, 0, 1)) { // mercredi : aucun jour vide ne réveille le robot
		t.Error("mercredi : jour sans plage, le robot dort")
	}
	if got := hr.SecondesAvantReveil(mar(13, 0)); got != 5*3600 {
		t.Errorf("mardi 13:00 : réveil dans %d s, attendu 18000", got)
	}
	if hr.Vide() || !(Horaire{}).Vide() || !(Horaire{}).Dort(mar(12, 0)) {
		t.Error("une semaine sans plage dort toujours")
	}
}

func TestVariationFixeEtBornee(t *testing.T) {
	hr := uniforme(t, "23:15", "07:05")
	hr.VarMin, hr.VarMax = 10, 30
	jour := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	base := time.Date(2026, 12, 2, 7, 5, 0, 0, time.UTC)
	vu := map[time.Duration]bool{}
	for n := 0; n < 60; n++ {
		j := jour.AddDate(0, 0, n)
		fs := hr.fenetresDuJour(j)
		if len(fs) != 1 {
			t.Fatal("une période attendue")
		}
		f, f2 := fs[0], hr.fenetresDuJour(j)[0]
		if !f.debut.Equal(f2.debut) || !f.fin.Equal(f2.fin) {
			t.Fatal("la variation doit être la même pour un même jour")
		}
		d := f.debut.Sub(base.AddDate(0, 0, n))
		abs := d
		if abs < 0 {
			abs = -abs
		}
		if abs < 10*time.Minute || abs > 30*time.Minute {
			t.Fatalf("variation hors bornes : %s", d)
		}
		vu[d] = true
	}
	if len(vu) < 10 {
		t.Errorf("la variation devrait changer d'un jour à l'autre (%d valeurs)", len(vu))
	}
	hr.VarMin, hr.VarMax = 0, 0
	if f := hr.fenetresDuJour(jour); len(f) != 1 || !f[0].debut.Equal(base) {
		t.Error("sans variation, l'heure reste celle du réglage")
	}
}

func TestFlottesBloquantes(t *testing.T) {
	fl := []ogame.Fleet{
		{Mission: ogame.Expedition, BackIn: 3600},
		{Mission: ogame.Expedition, BackIn: 99999},      // rentre après le réveil
		{Mission: ogame.SearchForLifeforms, BackIn: 60}, // découverte ignorée
		{Mission: ogame.Park, ArriveIn: 1200},
		{Mission: ogame.Park, ArriveIn: 99999}, // arrive après le réveil
	}
	n, attente := FlottesBloquantes(fl, 8*3600)
	if n != 2 || attente != 3600 {
		t.Errorf("n=%d attente=%d", n, attente)
	}
	if n, _ := FlottesBloquantes(nil, 100); n != 0 {
		t.Error("aucune flotte ne bloque")
	}
}

type param struct {
	actif     bool
	semaine   string
	pasSiVols bool
	valeurs   map[string]any // autres réglages (variation_min…)
}

func (p *param) Actif(string) bool { return p.actif }
func (p *param) Texte(_, cle string) string {
	if v, ok := p.valeurs[cle].(string); ok {
		return v
	}
	if cle == CleSemaine {
		return p.semaine
	}
	return ""
}
func (p *param) Booleen(_, cle string) bool {
	if v, ok := p.valeurs[cle].(bool); ok {
		return v
	}
	return cle == ClePasSiVols && p.pasSiVols
}
func (p *param) Entier(_, cle string) int { n, _ := p.valeurs[cle].(int); return n }

type jeuFaux struct {
	heure        time.Time
	flottes      []ogame.Fleet
	errFlottes   error
	appelsHeure  int
	appelsFlotte int
}

func (j *jeuFaux) HeureServeur() (time.Time, error) { j.appelsHeure++; return j.heure, nil }
func (j *jeuFaux) Flottes() ([]ogame.Fleet, error) {
	j.appelsFlotte++
	return j.flottes, j.errFlottes
}

func nouveau(p *param, j *jeuFaux, local *time.Time) *Gardien {
	g := New(p, func() Jeu {
		if j == nil {
			return nil
		}
		return j
	})
	g.local = func() time.Time { return *local }
	return g
}

func TestGardienEteintNeDortPas(t *testing.T) {
	loc := time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)
	j := &jeuFaux{heure: h(2, 0)}
	g := nouveau(&param{actif: false, semaine: semDefaut}, j, &loc)
	g.Controler()
	if g.Dort() || j.appelsHeure != 0 || j.appelsFlotte != 0 {
		t.Errorf("tâche éteinte : dort=%v, appels jeu=%d/%d", g.Dort(), j.appelsHeure, j.appelsFlotte)
	}
}

func TestGardienDortPuisSeReveille(t *testing.T) {
	loc := time.Date(2026, 12, 1, 23, 20, 0, 0, time.UTC)
	j := &jeuFaux{heure: h(23, 20)}
	g := nouveau(&param{actif: true, semaine: semDefaut}, j, &loc)
	g.Controler()
	if !g.Dort() {
		t.Fatal("à 23:20 le robot devrait dormir")
	}
	// 10 minutes plus tard : l'heure du serveur n'est pas relue, le robot dort toujours.
	loc = loc.Add(10 * time.Minute)
	g.Controler()
	if !g.Dort() || j.appelsHeure != 1 {
		t.Errorf("dort=%v, lectures de l'heure=%d (1 attendue)", g.Dort(), j.appelsHeure)
	}
	loc = loc.Add(8 * time.Hour) // 07:30 : l'heure du serveur est relue
	j.heure = h(7, 30)
	g.Controler()
	if g.Dort() {
		t.Error("à 07:30 le robot devrait être réveillé")
	}
}

func TestGardienUtiliseLeDecalageDuServeur(t *testing.T) {
	// L'horloge locale dit 22:00 mais le serveur dit 23:30 : le robot dort.
	loc := time.Date(2026, 12, 1, 22, 0, 0, 0, time.UTC)
	j := &jeuFaux{heure: h(23, 30)}
	g := nouveau(&param{actif: true, semaine: semDefaut}, j, &loc)
	g.Controler()
	if !g.Dort() {
		t.Error("l'heure du serveur doit primer sur l'heure locale")
	}
}

func TestGardienRetardeSiFlottes(t *testing.T) {
	loc := time.Date(2026, 12, 1, 23, 20, 0, 0, time.UTC)
	j := &jeuFaux{heure: h(23, 20), flottes: []ogame.Fleet{{Mission: ogame.Expedition, BackIn: 1800}}}
	g := nouveau(&param{actif: true, semaine: semDefaut, pasSiVols: true}, j, &loc)
	g.Controler()
	if g.Dort() {
		t.Fatal("une flotte rentre pendant la nuit : pas de sommeil")
	}
	g.Controler() // trop tôt pour relire les flottes
	if j.appelsFlotte != 1 {
		t.Errorf("les flottes ne doivent pas être relues à chaque tour (%d lectures)", j.appelsFlotte)
	}
	loc = loc.Add(31 * time.Minute)
	j.flottes = nil // la flotte est rentrée
	g.Controler()
	if !g.Dort() {
		t.Error("flotte rentrée : le robot doit s'endormir")
	}
}

func TestGardienOptionFlottesEteinte(t *testing.T) {
	loc := time.Date(2026, 12, 1, 23, 20, 0, 0, time.UTC)
	j := &jeuFaux{heure: h(23, 20), flottes: []ogame.Fleet{{Mission: ogame.Expedition, BackIn: 1800}}}
	g := nouveau(&param{actif: true, semaine: semDefaut, pasSiVols: false}, j, &loc)
	g.Controler()
	if !g.Dort() || j.appelsFlotte != 0 {
		t.Errorf("option éteinte : dort=%v, lectures flottes=%d", g.Dort(), j.appelsFlotte)
	}
}

func TestGardienFlottesIllisibles(t *testing.T) {
	loc := time.Date(2026, 12, 1, 23, 20, 0, 0, time.UTC)
	j := &jeuFaux{heure: h(23, 20), errFlottes: errors.New("panne")}
	g := nouveau(&param{actif: true, semaine: semDefaut, pasSiVols: true}, j, &loc)
	g.Controler()
	if g.Dort() {
		t.Error("flottes illisibles : le robot reste éveillé par prudence")
	}
}

func TestGardienReglageInvalideOuJeuAbsent(t *testing.T) {
	loc := time.Date(2026, 12, 1, 23, 20, 0, 0, time.UTC)
	j := &jeuFaux{heure: h(23, 20)}
	g := nouveau(&param{actif: true, semaine: semaineJSON("07:00", "07:00")}, j, &loc)
	g.Controler()
	if g.Dort() || j.appelsHeure != 0 {
		t.Error("heures identiques : sommeil désactivé")
	}
	g2 := nouveau(&param{actif: true, semaine: semDefaut}, nil, &loc)
	g2.Controler()
	if g2.Dort() {
		t.Error("jeu non connecté : pas de sommeil")
	}
}

func TestGardienHorairePourChaqueJour(t *testing.T) {
	// Mardi 1er décembre 2026, 07:30 : éveillé seulement de 09:00 à 23:00 ce jour-là.
	sem := `{"lun":[{"start":"07:00","end":"23:00"}],"mar":[{"start":"09:00","end":"23:00"}]}`
	loc := time.Date(2026, 12, 1, 7, 30, 0, 0, time.UTC)
	j := &jeuFaux{heure: h(7, 30)}
	g := nouveau(&param{actif: true, semaine: sem}, j, &loc)
	g.Controler()
	if !g.Dort() {
		t.Fatal("mardi 07:30 : le réveil du mardi est à 09:00, le robot doit dormir")
	}
	loc = loc.Add(31 * time.Minute) // 08:01 : l'heure du serveur est relue
	j.heure = h(8, 1)
	g.Controler()
	if !g.Dort() {
		t.Error("mardi 08:01 : toujours endormi")
	}
	loc = loc.Add(61 * time.Minute) // 09:02
	j.heure = h(9, 2)
	g.Controler()
	if g.Dort() {
		t.Error("mardi 09:02 : le robot doit être réveillé")
	}
}

func TestGardienSemaineInvalide(t *testing.T) {
	loc := time.Date(2026, 12, 1, 23, 20, 0, 0, time.UTC)
	j := &jeuFaux{heure: h(23, 20)}
	g := nouveau(&param{actif: true, semaine: `{"lun":[{"start":"25:00","end":"07:00"}]}`}, j, &loc)
	g.Controler()
	if g.Dort() || j.appelsHeure != 0 {
		t.Error("planning de la semaine invalide : sommeil désactivé")
	}
}

func TestGardienSemaineVideDortToujours(t *testing.T) {
	loc := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	j := &jeuFaux{heure: h(12, 0)}
	g := nouveau(&param{actif: true, semaine: ""}, j, &loc)
	g.Controler()
	if !g.Dort() || g.message == "" {
		t.Errorf("aucune plage d'éveil : le robot dort (dort=%v, %q)", g.Dort(), g.message)
	}
}

func TestGardienVariationInvalide(t *testing.T) {
	loc := time.Date(2026, 12, 1, 23, 20, 0, 0, time.UTC)
	j := &jeuFaux{heure: h(23, 20)}
	g := nouveau(&param{actif: true, semaine: semDefaut, valeurs: map[string]any{CleVariaMin: 30, CleVariaMax: 10}}, j, &loc)
	g.Controler()
	if g.Dort() || j.appelsHeure != 0 {
		t.Error("variation minimale > maximale : sommeil désactivé")
	}
}

// Les clés du catalogue (onglet Réglage) et celles lues par la tâche doivent rester les mêmes.
func TestClesDuCatalogue(t *testing.T) {
	var champs map[string]bool
	for _, s := range reglage.Catalogue() {
		if s.Cle == Section {
			champs = map[string]bool{}
			for _, c := range s.Champs {
				champs[c.Cle] = true
			}
		}
	}
	cles := []string{ClePasSiVols, CleSemaine, CleVariaMin, CleVariaMax}
	for _, k := range cles {
		if !champs[k] {
			t.Errorf("clé %q absente du catalogue", k)
		}
	}
	if len(champs) != len(cles) {
		t.Errorf("%d champs dans le catalogue, %d clés lues par la tâche", len(champs), len(cles))
	}
}

func TestHorairesSommeil(t *testing.T) {
	fin := make(chan struct{})
	g := New(&param{actif: true, semaine: semDefaut}, func() Jeu {
		close(fin) // Sortir de la boucle après ce premier contrôle.
		return &jeuFaux{heure: h(12, 0)}
	})
	debut := time.Now()
	g.Lancer(fin, nil)
	h := g.Suivi.Horaires()
	if h.EnCours || h.Dernier == nil || h.Prochain == nil || h.Dernier.Before(debut) ||
		h.Prochain.Before(debut.Add(intervalle)) || h.Prochain.After(time.Now().Add(intervalle)) {
		t.Fatalf("horaires du premier contrôle du sommeil : %+v", h)
	}
}

func TestSommeilPrevuOrion(t *testing.T) {
	local := h(13, 0)
	p := &param{actif: true, semaine: semaineJSON("17:00", "01:00")}
	j := &jeuFaux{heure: h(22, 59)}
	g := nouveau(p, j, &local)
	if !g.SommeilPrevu(2 * time.Hour) {
		t.Fatal("heure inconnue")
	}
	g.Controler()
	if g.SommeilPrevu(2 * time.Hour) {
		t.Fatal("trop tôt")
	}
	local = local.Add(time.Minute)
	if !g.SommeilPrevu(2 * time.Hour) {
		t.Fatal("seuil à 23 h serveur")
	}
	p.semaine = `{"mar":[{"start":"17:00","end":"00:00"}],"mer":[{"start":"00:00","end":"02:00"}]}`
	if g.SommeilPrevu(2 * time.Hour) {
		t.Fatal("éveil continu à minuit")
	}
	local = local.Add(3 * time.Hour)
	if !g.SommeilPrevu(time.Hour) {
		t.Fatal("coucher déjà prévu")
	}
	p.actif = false
	if g.SommeilPrevu(time.Hour) || j.appelsHeure != 1 {
		t.Fatal("sommeil éteint ou lecture supplémentaire")
	}
}

func TestAvantSommeilApresFlottesUneFoisParCoucher(t *testing.T) {
	loc := h(23, 20)
	j := &jeuFaux{heure: loc, flottes: []ogame.Fleet{{Mission: ogame.Expedition, BackIn: 1800}}}
	g := nouveau(&param{actif: true, semaine: semDefaut, pasSiVols: true}, j, &loc)
	passages := 0
	g.AvantSommeil = func() {
		if _, dort, _ := g.Resume(); dort || len(j.flottes) != 0 {
			t.Fatal("passage pendant le sommeil ou avant le retour de la flotte")
		}
		passages++
	}
	g.Controler()
	if passages != 0 || g.Dort() {
		t.Fatal("coucher prématuré")
	}
	j.flottes = nil
	loc = loc.Add(31 * time.Minute)
	g.Controler()
	g.Controler()
	if passages != 1 || !g.Dort() {
		t.Fatalf("premier coucher : %d passage(s), dort=%v", passages, g.Dort())
	}
	loc = loc.Add(8 * time.Hour)
	j.heure = h(7, 51)
	g.Controler()
	loc = loc.Add(16 * time.Hour)
	j.heure = h(23, 51)
	g.Controler()
	if passages != 2 || !g.Dort() {
		t.Fatalf("second coucher : %d passage(s), dort=%v", passages, g.Dort())
	}
}
