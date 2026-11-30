package sommeil

import (
	"errors"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

func h(hh, mm int) time.Time { return time.Date(2026, 12, 1, hh, mm, 0, 0, time.UTC) }

func TestPlageNuit(t *testing.T) {
	p, err := LirePlage("23:15", "07:05")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		t    time.Time
		want bool
	}{{h(23, 14), false}, {h(23, 15), true}, {h(0, 0), true}, {h(7, 4), true}, {h(7, 5), false}, {h(12, 0), false}} {
		if got := p.Dans(c.t); got != c.want {
			t.Errorf("%s : %v, attendu %v", c.t.Format("15:04"), got, c.want)
		}
	}
}

func TestPlageJournee(t *testing.T) {
	p, _ := LirePlage("13:00", "15:30")
	if !p.Dans(h(14, 0)) || p.Dans(h(12, 59)) || p.Dans(h(15, 30)) || p.Dans(h(23, 0)) {
		t.Error("plage dans la même journée mal calculée")
	}
}

func TestPlageInvalide(t *testing.T) {
	for _, c := range [][2]string{{"23:15", "23:15"}, {"25:00", "07:00"}, {"23:15", ""}, {"abc", "07:00"}} {
		if _, err := LirePlage(c[0], c[1]); err == nil {
			t.Errorf("%v devrait être refusé", c)
		}
	}
}

func TestSecondesAvantReveil(t *testing.T) {
	p, _ := LirePlage("23:15", "07:05")
	if got := p.SecondesAvantReveil(h(23, 15)); got != 7*3600+50*60 {
		t.Errorf("23:15 -> %d", got)
	}
	if got := p.SecondesAvantReveil(h(6, 5)); got != 3600 {
		t.Errorf("06:05 -> %d", got)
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
	actif           bool
	coucher, reveil string
	pasSiVols       bool
}

func (p *param) Actif(string) bool { return p.actif }
func (p *param) Texte(_, cle string) string {
	if cle == CleCoucher {
		return p.coucher
	}
	return p.reveil
}
func (p *param) Booleen(_, cle string) bool { return cle == ClePasSiVols && p.pasSiVols }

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
	g := nouveau(&param{actif: false, coucher: "23:15", reveil: "07:05"}, j, &loc)
	g.Controler()
	if g.Dort() || j.appelsHeure != 0 || j.appelsFlotte != 0 {
		t.Errorf("tâche éteinte : dort=%v, appels jeu=%d/%d", g.Dort(), j.appelsHeure, j.appelsFlotte)
	}
}

func TestGardienDortPuisSeReveille(t *testing.T) {
	loc := time.Date(2026, 12, 1, 23, 20, 0, 0, time.UTC)
	j := &jeuFaux{heure: h(23, 20)}
	g := nouveau(&param{actif: true, coucher: "23:15", reveil: "07:05"}, j, &loc)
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
	g := nouveau(&param{actif: true, coucher: "23:15", reveil: "07:05"}, j, &loc)
	g.Controler()
	if !g.Dort() {
		t.Error("l'heure du serveur doit primer sur l'heure locale")
	}
}

func TestGardienRetardeSiFlottes(t *testing.T) {
	loc := time.Date(2026, 12, 1, 23, 20, 0, 0, time.UTC)
	j := &jeuFaux{heure: h(23, 20), flottes: []ogame.Fleet{{Mission: ogame.Expedition, BackIn: 1800}}}
	g := nouveau(&param{actif: true, coucher: "23:15", reveil: "07:05", pasSiVols: true}, j, &loc)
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
	g := nouveau(&param{actif: true, coucher: "23:15", reveil: "07:05", pasSiVols: false}, j, &loc)
	g.Controler()
	if !g.Dort() || j.appelsFlotte != 0 {
		t.Errorf("option éteinte : dort=%v, lectures flottes=%d", g.Dort(), j.appelsFlotte)
	}
}

func TestGardienFlottesIllisibles(t *testing.T) {
	loc := time.Date(2026, 12, 1, 23, 20, 0, 0, time.UTC)
	j := &jeuFaux{heure: h(23, 20), errFlottes: errors.New("panne")}
	g := nouveau(&param{actif: true, coucher: "23:15", reveil: "07:05", pasSiVols: true}, j, &loc)
	g.Controler()
	if g.Dort() {
		t.Error("flottes illisibles : le robot reste éveillé par prudence")
	}
}

func TestGardienReglageInvalideOuJeuAbsent(t *testing.T) {
	loc := time.Date(2026, 12, 1, 23, 20, 0, 0, time.UTC)
	j := &jeuFaux{heure: h(23, 20)}
	g := nouveau(&param{actif: true, coucher: "07:00", reveil: "07:00"}, j, &loc)
	g.Controler()
	if g.Dort() || j.appelsHeure != 0 {
		t.Error("heures identiques : sommeil désactivé")
	}
	g2 := nouveau(&param{actif: true, coucher: "23:15", reveil: "07:05"}, nil, &loc)
	g2.Controler()
	if g2.Dort() {
		t.Error("jeu non connecté : pas de sommeil")
	}
}
