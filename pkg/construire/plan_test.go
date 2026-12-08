package construire

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// calcFixe : 100 de carburant par grand transporteur, 1 h de vol.
type calcFixe struct{}

func (calcFixe) Carburant(de, vers ogame.Coordinate, n int64) int64 { return 100 * n }
func (calcFixe) Duree(de, vers ogame.Coordinate) time.Duration      { return time.Hour }

func pl(id int64, nom string) Planete {
	return Planete{ID: ogame.CelestialID(id), Nom: nom, Coord: ogame.Coordinate{Galaxy: 1, System: id, Position: 8, Type: ogame.PlanetType}}
}

func rs(m, c, d int64) ogame.Resources { return ogame.Resources{Metal: m, Crystal: c, Deuterium: d} }

func etat(niv int64, cout, res ogame.Resources, cargos int64) EtatPlanete {
	return EtatPlanete{Concernee: true, Niveau: niv, ChampsLibres: 10, Cout: cout, Ressources: res, Cargos: cargos, CapCargo: 25000}
}

var demMine = Demande{Type: "mine", ID: ogame.MetalMineID, Niveau: 10, Nom: "Mine de métal"}

func cible(t *testing.T, p Plan, nom string) CiblePlan {
	t.Helper()
	for _, c := range p.Cibles {
		if strings.HasPrefix(c.Nom, nom) {
			return c
		}
	}
	t.Fatalf("planète %s absente du plan", nom)
	return CiblePlan{}
}

func TestDemandeValider(t *testing.T) {
	ok := []Demande{demMine, {Type: "plasma", ID: ogame.PlasmaTechnologyID, Niveau: 5}, {Type: "batiment_lf", ID: 11103}, {Type: "tech_lf", ID: 11202}}
	for _, d := range ok {
		if err := d.Valider(); err != nil {
			t.Errorf("%+v refusée : %v", d, err)
		}
	}
	ko := []Demande{{Type: "mine", ID: ogame.PlasmaTechnologyID}, {Type: "plasma", ID: ogame.MetalMineID}, {Type: "flotte", ID: 202}, {Type: "mine", ID: ogame.MetalMineID, Niveau: -1}}
	for _, d := range ko {
		if d.Valider() == nil {
			t.Errorf("%+v acceptée", d)
		}
	}
}

func TestPlanPayeSurPlaceEtEnvoi(t *testing.T) {
	lus := []Lu{
		{Planete: pl(1, "A"), Etat: etat(10, rs(1000, 500, 0), rs(50000, 20000, 10000), 10)},
		{Planete: pl(2, "B"), Etat: etat(8, rs(800, 400, 0), rs(100, 0, 0), 0)},
		{Planete: pl(3, "C"), Etat: etat(11, rs(1200, 600, 0), rs(0, 0, 0), 0)},
	}
	p := Planifier(demMine, lus, calcFixe{}, time.Now())
	a, b, c := cible(t, p, "A"), cible(t, p, "B"), cible(t, p, "C")
	if a.Etat != CiblePrevue || len(a.Envois) != 0 {
		t.Errorf("A doit être payée sur place : %+v", a)
	}
	if c.Etat != CibleEcartee || !strings.Contains(c.Message, "déjà le niveau") {
		t.Errorf("C a déjà le niveau : %+v", c)
	}
	if b.Etat != CiblePrevue || len(b.Envois) != 1 {
		t.Fatalf("B doit recevoir un envoi : %+v", b)
	}
	e := b.Envois[0]
	if e.DeNom[:1] != "A" || e.N != MinCargos || e.Charge != rs(700, 400, 0) || e.Carburant != 200 {
		t.Errorf("envoi inattendu : %+v", e)
	}
	if p.Cargos != 2 || p.Carburant != 200 {
		t.Errorf("totaux : %d cargos, %d carburant", p.Cargos, p.Carburant)
	}
	// Ordre : servies d'abord, la moins chère (B) avant A.
	if p.Cibles[0].Nom[:1] != "B" || p.Cibles[2].Etat != CibleEcartee {
		t.Errorf("ordre : %v %v %v", p.Cibles[0].Nom, p.Cibles[1].Nom, p.Cibles[2].Nom)
	}
}

// Les ressources promises à une planète ne servent plus aux suivantes.
func TestPlanReservationsEtEcartee(t *testing.T) {
	lus := []Lu{
		{Planete: pl(1, "A"), Etat: etat(9, rs(1000, 0, 0), rs(0, 0, 1000), 0)},
		{Planete: pl(2, "B"), Etat: etat(9, rs(2000, 0, 0), rs(0, 0, 0), 0)},
		{Planete: pl(3, "D"), Etat: EtatPlanete{Concernee: true, Niveau: 15, Ressources: rs(2500, 0, 1000), Cargos: 4, CapCargo: 25000, ChampsLibres: 3}},
	}
	p := Planifier(demMine, lus, calcFixe{}, time.Now())
	a, b := cible(t, p, "A"), cible(t, p, "B")
	if a.Etat != CiblePrevue || len(a.Envois) != 1 || a.Envois[0].Charge.Metal != 1000 {
		t.Fatalf("A (la moins chère) doit être servie par D : %+v", a)
	}
	if b.Etat != CibleEcartee || !strings.Contains(b.Message, "ne suffisent pas") {
		t.Errorf("B doit être écartée (il ne reste que 1500 de métal) : %+v", b)
	}
	if len(b.Envois) != 0 {
		t.Error("rien ne doit partir vers une planète écartée")
	}
}

func TestPlanSansCargosRienReserve(t *testing.T) {
	lus := []Lu{
		{Planete: pl(1, "A"), Etat: etat(9, rs(1000, 0, 0), rs(0, 0, 0), 0)},
		{Planete: pl(2, "B"), Etat: etat(11, rs(1000, 0, 0), rs(5000, 0, 1000), 1)},
		{Planete: pl(3, "E"), Etat: EtatPlanete{Concernee: true, Niveau: 9, Occupee: "bâtiment en construction (Usine de robots)", Ressources: rs(10, 0, 0), ChampsLibres: 1}},
	}
	p := Planifier(demMine, lus, calcFixe{}, time.Now())
	a := cible(t, p, "A")
	if a.Etat != CibleEcartee || !strings.Contains(a.Message, "transportées") || !strings.Contains(a.Message, "grands transporteurs") {
		t.Errorf("A : %+v", a)
	}
	if e := cible(t, p, "E"); e.Etat != CibleEcartee || !strings.Contains(e.Message, "file occupée") {
		t.Errorf("E : %+v", e)
	}
	if !strings.Contains(p.Message, "Aucune planète") {
		t.Errorf("message : %s", p.Message)
	}
}

func TestPlanCarburantEtSoute(t *testing.T) {
	// 60 000 à transporter, 25 000 par cargo : 3 cargos (charge + 300 de carburant).
	lus := []Lu{
		{Planete: pl(1, "A"), Etat: etat(9, rs(60000, 0, 0), rs(0, 0, 0), 0)},
		{Planete: pl(2, "B"), Etat: etat(10, rs(1, 0, 0), rs(100000, 0, 500), 10)},
	}
	p := Planifier(demMine, lus, calcFixe{}, time.Now())
	a := cible(t, p, "A")
	if a.Etat != CiblePrevue || len(a.Envois) != 1 {
		t.Fatalf("A : %+v", a)
	}
	e := a.Envois[0]
	if e.N != 3 || e.Carburant != 300 || e.Charge.Metal != 60000 {
		t.Errorf("envoi : %+v", e)
	}
	if e.Charge.Metal+e.Charge.Crystal+e.Charge.Deuterium+e.Carburant > e.N*25000 {
		t.Error("la soute déborde")
	}
	// Pas assez de deutérium pour le vol : écartée.
	lus[1].Etat.Ressources.Deuterium = 100
	if a := cible(t, Planifier(demMine, lus, calcFixe{}, time.Now()), "A"); a.Etat != CibleEcartee || !strings.Contains(a.Message, "deutérium") {
		t.Errorf("sans carburant : %+v", a)
	}
}

func TestPlanRechercheUnique(t *testing.T) {
	d := Demande{Type: "plasma", ID: ogame.PlasmaTechnologyID, Niveau: 12, Nom: "Plasma"}
	cout := rs(1000, 2000, 500)
	lus := []Lu{
		{Planete: pl(1, "A"), Etat: etat(12, cout, rs(100, 600, 2000), 5)},
		{Planete: pl(2, "B"), Etat: etat(12, cout, rs(1000, 2000, 100), 5)},
		{Planete: pl(3, "C"), Etat: EtatPlanete{Concernee: false, Raison: "pas de laboratoire de recherche", Niveau: 12}},
		{Planete: pl(4, "F"), Err: errors.New("délai dépassé")},
	}
	p := Planifier(d, lus, calcFixe{}, time.Now())
	servies := 0
	for _, c := range p.Cibles {
		if c.Etat == CiblePrevue {
			servies++
		}
	}
	if servies != 1 || cible(t, p, "B").Etat != CiblePrevue {
		t.Fatalf("une seule recherche, sur B (le plus de ressources utiles) : %+v", p.Cibles)
	}
	if a := cible(t, p, "A"); !strings.Contains(a.Message, "autre planète") {
		t.Errorf("A : %+v", a)
	}
	if f := cible(t, p, "F"); f.Etat != CibleEcartee || !strings.Contains(f.Message, "illisible") {
		t.Errorf("F : %+v", f)
	}
}
