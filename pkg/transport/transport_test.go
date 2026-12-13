package transport

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

type calcFixe struct{}

func (calcFixe) Carburant(de, vers ogame.Coordinate, n int64) int64 { return 100 * n }
func (calcFixe) Duree(de, vers ogame.Coordinate) time.Duration      { return time.Hour }

func pl(id int64, nom string) Planete {
	return Planete{ID: ogame.CelestialID(id), Nom: nom, Coord: ogame.Coordinate{Galaxy: 1, System: id, Position: 8, Type: ogame.PlanetType}}
}

func lune(id int64, nom string) Planete {
	return Planete{ID: ogame.CelestialID(id), Nom: nom, Coord: ogame.Coordinate{Galaxy: 1, System: id, Position: 8, Type: ogame.MoonType}}
}

func rs(m, c, d int64) ogame.Resources { return ogame.Resources{Metal: m, Crystal: c, Deuterium: d} }

func TestCalculerEnvoisSurPlaceEtTransport(t *testing.T) {
	pA, pB := pl(1, "A"), pl(2, "B")
	donneurs := []Donneur{
		{Planete: pA, Ressources: rs(50000, 20000, 10000), Cargos: 10, CapCargo: 25000},
		{Planete: pB, Ressources: rs(100, 0, 0), Cargos: 0, CapCargo: 25000},
	}
	libres := map[ogame.CelestialID]ogame.Resources{1: rs(50000, 20000, 10000), 2: rs(100, 0, 0)}
	cargos := map[ogame.CelestialID]int64{1: 10, 2: 0}

	// B a besoin de 800 M, 400 C : utilise 100 M sur place + 700 M et 400 C depuis A avec MinCargos (2) GT.
	r := CalculerEnvois(pB, rs(800, 400, 0), donneurs, libres, cargos, calcFixe{})
	if !r.Couvert || len(r.Envois) != 1 {
		t.Fatalf("B doit être couverte en 1 envoi : %+v", r)
	}
	env := r.Envois[0]
	if env.De.ID != pA.ID || env.Vers.ID != pB.ID || env.N != MinCargos || env.Charge != rs(700, 400, 0) || env.Carburant != 200 {
		t.Fatalf("envoi inattendu : %+v", env)
	}
	if r.Propre != rs(100, 0, 0) {
		t.Errorf("propre attendu 100 M, obtenu %+v", r.Propre)
	}
	// Les ressources et cargos engagés sont bien déduits des cartes libres/cargos.
	if libres[1] != rs(49300, 19600, 9800) || cargos[1] != 8 || libres[2] != rs(0, 0, 0) {
		t.Errorf("réservations inattendues : libres=%+v cargos=%+v", libres, cargos)
	}

	// A paye sur place : aucun envoi.
	rA := CalculerEnvois(pA, rs(1000, 500, 0), donneurs, libres, cargos, calcFixe{})
	if !rA.Couvert || len(rA.Envois) != 0 || rA.Propre != rs(1000, 500, 0) {
		t.Fatalf("A doit être payée sur place : %+v", rA)
	}
}

func TestCalculerEnvoisRefusSansReservationPartielle(t *testing.T) {
	pA, pB, pC := pl(1, "A"), pl(2, "B"), pl(3, "C")

	// 1. Ressources globales insuffisantes.
	donneurs := []Donneur{
		{Planete: pA, Ressources: rs(500, 0, 1000), Cargos: 10, CapCargo: 25000},
		{Planete: pB, Ressources: rs(200, 0, 0), Cargos: 0, CapCargo: 25000},
	}
	libres := map[ogame.CelestialID]ogame.Resources{1: rs(500, 0, 1000), 2: rs(200, 0, 0)}
	cargos := map[ogame.CelestialID]int64{1: 10, 2: 0}
	r := CalculerEnvois(pB, rs(1000, 0, 0), donneurs, libres, cargos, calcFixe{})
	if r.Couvert || !strings.Contains(r.Raison, "ne suffisent pas") {
		t.Fatalf("refus attendu : %+v", r)
	}
	if libres[1] != rs(500, 0, 1000) || libres[2] != rs(200, 0, 0) || cargos[1] != 10 {
		t.Errorf("aucune réservation en cas de refus : libres=%+v cargos=%+v", libres, cargos)
	}

	// 2. Moins de 2 grands transporteurs : refusé, rien réservé.
	donneurs[0].Ressources = rs(5000, 0, 1000)
	donneurs[0].Cargos = 1
	libres[1], cargos[1] = rs(5000, 0, 1000), 1
	r = CalculerEnvois(pB, rs(1000, 0, 0), donneurs, libres, cargos, calcFixe{})
	if r.Couvert || !strings.Contains(r.Raison, "grands transporteurs") {
		t.Fatalf("refus < 2 GT attendu : %+v", r)
	}
	if libres[1] != rs(5000, 0, 1000) || cargos[1] != 1 {
		t.Errorf("aucune réservation quand cargos insuffisants")
	}

	// 3. Pas assez de deutérium pour le carburant (charge + carburant) : refusé, rien réservé.
	donneurs = []Donneur{
		{Planete: pA, Ressources: rs(60000, 0, 100), Cargos: 10, CapCargo: 25000},
		{Planete: pB, Ressources: rs(0, 0, 0), Cargos: 0, CapCargo: 25000},
		{Planete: pC, Ressources: rs(10000, 0, 500), Cargos: 5, CapCargo: 25000},
	}
	libres = map[ogame.CelestialID]ogame.Resources{1: rs(60000, 0, 100), 2: rs(0, 0, 0), 3: rs(10000, 0, 500)}
	cargos = map[ogame.CelestialID]int64{1: 10, 2: 0, 3: 5}
	r = CalculerEnvois(pB, rs(60000, 0, 0), donneurs, libres, cargos, calcFixe{})
	if r.Couvert || !strings.Contains(r.Raison, "deutérium") {
		t.Fatalf("refus carburant attendu : %+v", r)
	}
	// C aurait pu livrer 10 000 mais le total n'est pas couvert : C ne doit PAS être réservé !
	if libres[3] != rs(10000, 0, 500) || cargos[3] != 5 {
		t.Errorf("C ne doit pas être partiellement réservé : libres=%+v cargos=%+v", libres, cargos)
	}
}

func TestCalculerEnvoisExclutLesLunes(t *testing.T) {
	pA := pl(1, "Planète A")
	mLune := lune(9, "Lune riche")

	// 1. Une lune ne peut jamais être cible d'un échange.
	r := SimulerEnvois(mLune, rs(100, 0, 0), []Donneur{
		{Planete: pA, Ressources: rs(50000, 50000, 50000), Cargos: 20, CapCargo: 25000},
		{Planete: mLune, Ressources: rs(50000, 50000, 50000), Cargos: 20, CapCargo: 25000},
	}, calcFixe{})
	if r.Couvert || !strings.Contains(r.Raison, "lunes") {
		t.Fatalf("une lune en cible doit être refusée : %+v", r)
	}

	// 2. Une lune riche ne doit jamais être comptée ni utilisée comme donneuse pour une planète.
	r = SimulerEnvois(pA, rs(10000, 0, 0), []Donneur{
		{Planete: pA, Ressources: rs(100, 0, 0), Cargos: 0, CapCargo: 25000},
		{Planete: mLune, Ressources: rs(999999, 999999, 999999), Cargos: 100, CapCargo: 25000},
	}, calcFixe{})
	if r.Couvert || !strings.Contains(r.Raison, "ne suffisent pas") {
		t.Fatalf("les ressources d'une lune ne doivent pas couvrir une planète : %+v", r)
	}
}

func TestVerifierDonneursEtSlots(t *testing.T) {
	pA, pB := pl(1, "A"), pl(2, "B")
	envois := []Envoi{{
		De: pA, Vers: pB, DeNom: NomCoord(pA), VersNom: NomCoord(pB),
		N: 2, Charge: rs(1000, 0, 0), Carburant: 200, Duree: time.Hour,
	}}
	stock := rs(1000, 0, 200)
	cargos := int64(2)
	slots := int64(1)
	var errStock, errSlots error

	lireStock := func(Planete) (ogame.Resources, int64, error) { return stock, cargos, errStock }
	lireSlots := func() (int64, error) { return slots, errSlots }

	if v := VerifierDonneursEtSlots(envois, lireStock, lireSlots, nil, ""); v.Etat != VerifOK {
		t.Fatalf("devrait passer : %+v", v)
	}

	// Réservation concurrente sur le donneur : stock libre insuffisant.
	coord := NewCoordinateur()
	coord.Reserver(Reservation{
		ID: "autre:1", Source: SourceConstruire, CibleID: pA.ID,
		Ressources: map[ogame.CelestialID]ogame.Resources{pA.ID: rs(500, 0, 0)},
	})
	if v := VerifierDonneursEtSlots(envois, lireStock, lireSlots, coord, ""); v.Etat != VerifRessources {
		t.Errorf("réservation sur le donneur doit bloquer : %+v", v)
	}
	// Mais en excluant sa propre réservation, ça passe.
	if v := VerifierDonneursEtSlots(envois, lireStock, lireSlots, coord, "autre:1"); v.Etat != VerifOK {
		t.Errorf("sa propre réservation ne doit pas bloquer : %+v", v)
	}

	// Cargos absents.
	cargos = 1
	if v := VerifierDonneursEtSlots(envois, lireStock, lireSlots, nil, ""); v.Etat != VerifCargos {
		t.Errorf("cargos insuffisants attendus : %+v", v)
	}
	cargos = 2

	// Emplacements de flotte insuffisants.
	slots = 0
	if v := VerifierDonneursEtSlots(envois, lireStock, lireSlots, nil, ""); v.Etat != VerifSlots {
		t.Errorf("emplacements insuffisants attendus : %+v", v)
	}
	slots = 1

	// Erreur de lecture.
	errStock = errors.New("timeout")
	if v := VerifierDonneursEtSlots(envois, lireStock, lireSlots, nil, ""); v.Etat != VerifErreur {
		t.Errorf("erreur attendue : %+v", v)
	}
	errStock = nil
	errSlots = errors.New("timeout")
	if v := VerifierDonneursEtSlots(envois, lireStock, lireSlots, nil, ""); v.Etat != VerifErreur {
		t.Errorf("erreur slots attendue : %+v", v)
	}

	// Lune interdite même à l'étape de vérification.
	envoisLune := []Envoi{{De: lune(9, "L"), Vers: pB, N: 2, Charge: rs(100, 0, 0), Carburant: 200}}
	if v := VerifierDonneursEtSlots(envoisLune, lireStock, lireSlots, nil, ""); v.Etat != VerifErreur || !strings.Contains(v.Message, "lune") {
		t.Errorf("lune doit être refusée : %+v", v)
	}
}
