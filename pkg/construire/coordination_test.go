package construire

import (
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/banque"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/transport"
)

func TestMinCargosCoherentAvecBanque(t *testing.T) {
	if MinCargos != banque.MinCargos || transport.MinCargos != banque.MinCargos {
		t.Fatalf("MinCargos incohérent : construire=%d transport=%d banque=%d", MinCargos, transport.MinCargos, banque.MinCargos)
	}
}

func TestCoordinationPrioriteEtReservationsConstruire(t *testing.T) {
	coord := transport.NewCoordinateur()
	reveilBat := 0
	coord.EnregistrerReveil(transport.SourceBatiments, func() { reveilBat++ })

	// 1. Verrou d'envoi tenu par Bâtiments : Construire attend sans rien envoyer.
	f := deuxPlanetes()
	p := planConfirme(t, f)
	if !coord.AcquerirEnvoi(transport.SourceBatiments) {
		t.Fatal("verrou attendu")
	}
	AvancerAvecCoord(f, &p, time.Now(), false, coord)
	if len(f.envois) != 0 || !strings.Contains(cible(t, p, "B").Message, "Bâtiments") {
		t.Fatalf("Construire doit attendre le verrou d'envoi : envois=%v cible=%+v", f.envois, cible(t, p, "B"))
	}
	coord.LibererEnvoi(transport.SourceBatiments)

	// 2. Bâtiments a une intention PLUS coûteuse (5 000 > 1 200) ET payable -> Construire cède et réveille Bâtiments.
	coord.DefinirIntentions(transport.SourceBatiments, []transport.Intention{
		{
			ID:             "batiments:1",
			Planete:        versPlaneteTransport(pl(1, "A")),
			Nom:            "Usine de nanites",
			Cout:           rs(3000, 2000, 0), // 5 000 > 1 200 (B)
			OccupeBatiment: true,
		},
	})
	AvancerAvecCoord(f, &p, time.Now(), false, coord)
	if len(f.envois) != 0 || reveilBat != 1 || !strings.Contains(cible(t, p, "B").Message, "priorité à Bâtiments") {
		t.Fatalf("Construire doit céder à Bâtiments plus coûteux et payable : envois=%v reveil=%d cible=%+v", f.envois, reveilBat, cible(t, p, "B"))
	}

	// 3. Bâtiments a une intention plus coûteuse (1 000 000) MAIS NON payable -> Construire (seul payable) part !
	coord.DefinirIntentions(transport.SourceBatiments, []transport.Intention{
		{
			ID:             "batiments:1",
			Planete:        versPlaneteTransport(pl(1, "A")),
			Nom:            "Usine de nanites",
			Cout:           rs(1000000, 0, 0),
			OccupeBatiment: true,
		},
	})
	t0 := time.Now()
	AvancerAvecCoord(f, &p, t0, false, coord)
	if len(f.envois) != 1 || cible(t, p, "B").Etat != CibleEnRoute {
		t.Fatalf("Bâtiments non payable ne doit pas bloquer Construire : envois=%v cible=%+v", f.envois, cible(t, p, "B"))
	}
	// La livraison en route réserve la file bâtiment et le coût complet sur B.
	if src, ok := coord.BatimentReserve(2, ""); !ok || src != transport.SourceConstruire {
		t.Fatalf("B doit être réservée par Construire pendant le vol : %v %v", src, ok)
	}
	if res := coord.RessourcesReservees(2, ""); res != rs(800, 400, 0) {
		t.Fatalf("coût complet attendu réservé sur B, obtenu %+v", res)
	}

	// À l'arrivée : lancement et libération de la réservation.
	f.livrer()
	AvancerAvecCoord(f, &p, t0.Add(time.Hour+time.Minute), false, coord)
	if cible(t, p, "B").Etat != CibleLancee {
		t.Fatalf("B doit être lancée : %+v", cible(t, p, "B"))
	}
	if _, ok := coord.BatimentReserve(2, ""); ok {
		t.Error("la réservation de B doit être libérée après le lancement")
	}
}

func TestCoordinationReservationBatimentsProtegeCibleEtDonneur(t *testing.T) {
	coord := transport.NewCoordinateur()
	f := deuxPlanetes()
	p := planConfirme(t, f)

	// Bâtiments a déjà une livraison bâtiment en route vers B : Construire attend sans rien envoyer.
	coord.Reserver(transport.Reservation{
		ID:             "batiments:2",
		Source:         transport.SourceBatiments,
		CibleID:        2,
		OccupeBatiment: true,
		Ressources:     map[ogame.CelestialID]ogame.Resources{2: rs(500, 0, 0)},
	})
	AvancerAvecCoord(f, &p, time.Now(), false, coord)
	if len(f.envois) != 0 || cible(t, p, "B").Etat != CiblePrevue || !strings.Contains(cible(t, p, "B").Message, "Bâtiments") {
		t.Fatalf("livraison Bâtiments sur B doit faire attendre Construire : envois=%v cible=%+v", f.envois, cible(t, p, "B"))
	}

	// Bâtiments réserve tout le métal du donneur A (pour une livraison vers A) : Construire ne vide pas A.
	coord.RemplacerReservations(transport.SourceBatiments, []transport.Reservation{{
		ID:             "batiments:1",
		Source:         transport.SourceBatiments,
		CibleID:        1,
		OccupeBatiment: true,
		Ressources:     map[ogame.CelestialID]ogame.Resources{1: rs(50000, 0, 0)},
	}})
	p.RepriseH = 2
	AvancerAvecCoord(f, &p, time.Now(), false, coord)
	if len(f.envois) != 0 || cible(t, p, "B").Etat != CibleAttente {
		t.Fatalf("ressources réservées sur A ne doivent pas être envoyées : envois=%v cible=%+v", f.envois, cible(t, p, "B"))
	}
}

func TestCoordinationReveilPlanConstruireEnAttente(t *testing.T) {
	pauseLecture = 0
	coord := transport.NewCoordinateur()
	f := pauvre()
	// Rendre A déjà au niveau pour que seule B soit en attente.
	a := f.etats[1]
	a.Niveau, a.Ressources = 11, rs(0, 0, 0)
	f.etats[1] = a

	c := New(t.TempDir(), nil)
	c.Brancher(func() JeuAction { return f }, nil)
	c.Coordonner(coord)
	if err := c.preparerPlan(demMine); err != nil {
		t.Fatal(err)
	}
	lire := func() Plan { c.mu.Lock(); defer c.mu.Unlock(); return *copiePlan(c.plan) }
	attendre(t, func() bool { return !lire().ProchainEssai.IsZero() })

	// Les ressources arrivent sur A ; le coordinateur arbitre en faveur de Construire et le réveille aussitôt !
	c.mu.Lock()
	a.Ressources = rs(5000, 5000, 5000)
	f.etats[1] = a
	c.mu.Unlock()

	donneurs := []transport.Donneur{
		{Planete: versPlaneteTransport(pl(1, "A")), Ressources: rs(5000, 5000, 5000), Cargos: 10, CapCargo: 25000},
		{Planete: versPlaneteTransport(pl(2, "B")), Ressources: rs(0, 0, 0), Cargos: 0, CapCargo: 25000},
	}
	// Bâtiments demande 500 M (< 1 200 de Construire) : Construire gagne et est réveillé aussitôt !
	dec := coord.Arbitrer(transport.Candidat{
		Source:  transport.SourceBatiments,
		Planete: versPlaneteTransport(pl(1, "A")),
		Nom:     "Centrale solaire",
		Cout:    rs(500, 0, 0),
		Payable: true,
	}, donneurs, f, "")
	if dec.Autorise || dec.Gagnant.Source != transport.SourceConstruire {
		t.Fatalf("Construire devait gagner l'arbitrage : %+v", dec)
	}
	attendre(t, func() bool { return cible(t, lire(), "B").Etat == CiblePrevue || cible(t, lire(), "B").Etat == CibleEnRoute })
	_ = c.arreter()
}

func TestCoordinationConstruireAvecRecherches(t *testing.T) {
	coord := transport.NewCoordinateur()
	reveilRech := 0
	coord.EnregistrerReveil(transport.SourceRecherches, func() { reveilRech++ })

	// 1. Verrou d'envoi tenu par Recherches : Construire attend en citant Recherches.
	f := deuxPlanetes()
	p := planConfirme(t, f)
	if !coord.AcquerirEnvoi(transport.SourceRecherches) {
		t.Fatal("verrou attendu")
	}
	AvancerAvecCoord(f, &p, time.Now(), false, coord)
	if len(f.envois) != 0 || !strings.Contains(cible(t, p, "B").Message, "Recherches") {
		t.Fatalf("Construire doit attendre le verrou tenu par Recherches : envois=%v cible=%+v", f.envois, cible(t, p, "B"))
	}
	coord.LibererEnvoi(transport.SourceRecherches)

	// 2. Recherches a une intention PLUS coûteuse (5 000 > 1 200) ET payable -> Construire cède et réveille Recherches.
	coord.DefinirIntentions(transport.SourceRecherches, []transport.Intention{{
		ID:              "recherches:1",
		Planete:         versPlaneteTransport(pl(1, "A")),
		Nom:             "astrophysique",
		Cout:            rs(3000, 2000, 0),
		OccupeRecherche: true,
	}})
	AvancerAvecCoord(f, &p, time.Now(), false, coord)
	if len(f.envois) != 0 || reveilRech != 1 || !strings.Contains(cible(t, p, "B").Message, "priorité à Recherches") {
		t.Fatalf("Construire doit céder à Recherches plus coûteuse : envois=%v reveil=%d cible=%+v", f.envois, reveilRech, cible(t, p, "B"))
	}

	// 3. Plan Plasma de Construire : bloqué tant qu'une livraison de Recherches est en route.
	coord = transport.NewCoordinateur()
	coord.Reserver(transport.Reservation{
		ID:              "recherches:1",
		Source:          transport.SourceRecherches,
		CibleID:         1,
		OccupeRecherche: true,
		Ressources:      map[ogame.CelestialID]ogame.Resources{1: rs(100, 0, 0)},
	})
	fp := deuxPlanetes()
	demPlasma := Demande{Type: "plasma", ID: ogame.PlasmaTechnologyID, Niveau: 10, Nom: "Technologie plasma"}
	epA := fp.etats[1]
	epA.Niveau = 10
	fp.etats[1] = epA
	epB := fp.etats[2]
	epB.Niveau = 10
	fp.etats[2] = epB
	lus := []Lu{{Planete: fp.planetes[0], Etat: fp.etats[1]}, {Planete: fp.planetes[1], Etat: fp.etats[2]}}
	pp := PlanifierAvecCoord(demPlasma, lus, fp, time.Now(), coord)
	pp.Etape = EtapeEnCours
	AvancerAvecCoord(fp, &pp, time.Now(), false, coord)
	if len(fp.envois) != 0 || len(fp.lancees) != 0 {
		t.Fatalf("Plasma ne doit pas partir pendant une livraison Recherches : envois=%v lancees=%v", fp.envois, fp.lancees)
	}
	if !strings.Contains(cible(t, pp, "A").Message, "Recherches") {
		t.Errorf("message attendu mentionnant Recherches, obtenu %q", cible(t, pp, "A").Message)
	}
}
