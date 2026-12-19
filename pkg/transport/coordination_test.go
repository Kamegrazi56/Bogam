package transport

import (
	"strings"
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

func TestChoisirPrioritaire(t *testing.T) {
	pA, pB := pl(1, "A"), pl(2, "B")

	// 1. Premier payable uniquement : Construire non payable ne bloque pas Bâtiments.
	g, ok := ChoisirPrioritaire([]Candidat{
		{Source: SourceConstruire, Planete: pA, Nom: "Mine 30", Cout: rs(10000, 5000, 0), Payable: false},
		{Source: SourceBatiments, Planete: pB, Nom: "Robots 10", Cout: rs(1000, 500, 0), Payable: true},
	})
	if !ok || g.Source != SourceBatiments {
		t.Fatalf("Bâtiments (seul payable) doit passer : %+v %v", g, ok)
	}

	// 2. Inverse : seul Construire payable.
	g, ok = ChoisirPrioritaire([]Candidat{
		{Source: SourceConstruire, Planete: pA, Nom: "Mine 15", Cout: rs(500, 200, 0), Payable: true},
		{Source: SourceBatiments, Planete: pB, Nom: "Nanites 3", Cout: rs(50000, 20000, 10000), Payable: false},
	})
	if !ok || g.Source != SourceConstruire {
		t.Fatalf("Construire (seul payable) doit passer : %+v %v", g, ok)
	}

	// 3. Les deux payables : celui qui consomme le plus de ressources (M+C+D) gagne — ici Bâtiments.
	g, ok = ChoisirPrioritaire([]Candidat{
		{Source: SourceConstruire, Planete: pA, Nom: "Mine 12", Cout: rs(1000, 500, 0), Payable: true},     // 1500
		{Source: SourceBatiments, Planete: pB, Nom: "Nanites 1", Cout: rs(1000, 500, 100), Payable: true}, // 1600
	})
	if !ok || g.Source != SourceBatiments {
		t.Fatalf("Bâtiments (1600 > 1500) doit gagner : %+v", g)
	}

	// 4. Les deux payables : total brut M+C+D (pas d'équivalent métal pondéré) — ici Construire (1000 > 900).
	g, ok = ChoisirPrioritaire([]Candidat{
		{Source: SourceConstruire, Planete: pA, Nom: "Mine M", Cout: rs(1000, 0, 0), Payable: true},  // 1000
		{Source: SourceBatiments, Planete: pB, Nom: "Synth D", Cout: rs(0, 0, 900), Payable: true},   // 900
	})
	if !ok || g.Source != SourceConstruire {
		t.Fatalf("Construire (1000 > 900 total brut) doit gagner : %+v", g)
	}

	// 5. Égalité parfaite de coût total : Construire départage.
	g, ok = ChoisirPrioritaire([]Candidat{
		{Source: SourceBatiments, Planete: pB, Nom: "B", Cout: rs(500, 500, 500), Payable: true},  // 1500
		{Source: SourceConstruire, Planete: pA, Nom: "C", Cout: rs(1000, 500, 0), Payable: true},  // 1500
	})
	if !ok || g.Source != SourceConstruire {
		t.Fatalf("égalité parfaite : Construire doit départager : %+v", g)
	}

	// 6. Aucune payable ou uniquement une lune : rien ne part.
	if _, ok := ChoisirPrioritaire([]Candidat{
		{Source: SourceBatiments, Planete: lune(9, "L"), Nom: "Base", Cout: rs(5000, 5000, 0), Payable: true},
		{Source: SourceConstruire, Planete: pA, Nom: "Mine", Cout: rs(5000, 0, 0), Payable: false},
	}); ok {
		t.Error("une lune ou un candidat non payable ne doivent jamais être choisis")
	}
}

func TestCoordinateurArbitrageEtReveils(t *testing.T) {
	pA, pB, pC := pl(1, "A"), pl(2, "B"), pl(3, "C")
	coord := NewCoordinateur()
	reveilConstruire, reveilBatiments := 0, 0
	coord.EnregistrerReveil(SourceConstruire, func() { reveilConstruire++ })
	coord.EnregistrerReveil(SourceBatiments, func() { reveilBatiments++ })

	// Cas 1 : Construire attend 10 000 M sur A (non payable : total planètes = 3 000 M).
	// Bâtiments veut 1 000 M sur B (payable) -> Bâtiments passe sans être bloqué par Construire !
	coord.DefinirIntentions(SourceConstruire, []Intention{
		{ID: "c:1", Planete: Planete{ID: pA.ID, Nom: "A"}, Nom: "Mine de métal", Cout: rs(10000, 0, 0), OccupeBatiment: true},
	})
	donneurs := []Donneur{
		{Planete: pA, Ressources: rs(1000, 0, 1000), Cargos: 10, CapCargo: 25000},
		{Planete: pB, Ressources: rs(0, 0, 0), Cargos: 0, CapCargo: 25000},
		{Planete: pC, Ressources: rs(2000, 0, 1000), Cargos: 10, CapCargo: 25000},
	}
	dec := coord.Arbitrer(Candidat{Source: SourceBatiments, Planete: pB, Nom: "Usine de robots", Cout: rs(1000, 0, 0), Payable: true}, donneurs, calcFixe{}, "")
	if !dec.Autorise || reveilConstruire != 0 {
		t.Fatalf("Construire non payable ne doit pas bloquer Bâtiments : %+v (réveils=%d)", dec, reveilConstruire)
	}

	// Cas 2 : les ressources augmentent (C a 12 000 M) -> Construire (10 000) ET Bâtiments (1 000) sont payables.
	// Construire coûte plus cher (10 000 > 1 000) -> Bâtiments cède la priorité et réveille Construire !
	// Note : l'intention Construire n'avait pas de Coord (cas reprise après redémarrage), résolue via donneurs.
	donneurs[2].Ressources = rs(12000, 0, 2000)
	dec = coord.Arbitrer(Candidat{Source: SourceBatiments, Planete: pB, Nom: "Usine de robots", Cout: rs(1000, 0, 0), Payable: true}, donneurs, calcFixe{}, "")
	if dec.Autorise || dec.Gagnant.Source != SourceConstruire || reveilConstruire != 1 || !strings.Contains(dec.Raison, "Construire") {
		t.Fatalf("Construire (10 000 > 1 000) doit gagner et être réveillé : %+v (réveils=%d)", dec, reveilConstruire)
	}

	// Cas 3 : Bâtiments veut 11 000 M (payable) et Construire veut 10 000 M (payable) -> Bâtiments (11 000 > 10 000) gagne !
	dec = coord.Arbitrer(Candidat{Source: SourceBatiments, Planete: pB, Nom: "Nanites", Cout: rs(11000, 0, 0), Payable: true}, donneurs, calcFixe{}, "")
	if !dec.Autorise {
		t.Fatalf("Bâtiments (11 000 > 10 000) doit passer devant Construire : %+v", dec)
	}

	// Cas 4 : Construire demande à partir (10 000), mais Bâtiments a déclaré 11 000 (payable) -> Construire cède et réveille Bâtiments !
	coord.DefinirIntentions(SourceBatiments, []Intention{
		{ID: "b:2", Planete: pB, Nom: "Nanites", Cout: rs(11000, 0, 0), OccupeBatiment: true},
	})
	if !coord.AutrePlusCouteux(SourceConstruire, rs(10000, 0, 0)) {
		t.Error("AutrePlusCouteux doit détecter Bâtiments à 11 000")
	}
	dec = coord.Arbitrer(Candidat{Source: SourceConstruire, Planete: pA, Nom: "Mine de métal", Cout: rs(10000, 0, 0), Payable: true}, donneurs, calcFixe{}, "")
	if dec.Autorise || dec.Gagnant.Source != SourceBatiments || reveilBatiments != 1 {
		t.Fatalf("Bâtiments (11 000 > 10 000) doit gagner face à Construire : %+v (réveils=%d)", dec, reveilBatiments)
	}
}

func TestCoordinateurVerrouEtReservations(t *testing.T) {
	pA, pB := pl(1, "A"), pl(2, "B")
	coord := NewCoordinateur()

	// Verrou d'envoi non bloquant.
	if !coord.AcquerirEnvoi(SourceConstruire) {
		t.Fatal("Construire doit acquérir le verrou libre")
	}
	if coord.AcquerirEnvoi(SourceBatiments) {
		t.Fatal("Bâtiments ne doit pas acquérir pendant un envoi de Construire")
	}
	if coord.EnvoiEnCours() != SourceConstruire {
		t.Errorf("source attendue Construire, obtenu %q", coord.EnvoiEnCours())
	}
	coord.LibererEnvoi(SourceBatiments) // mauvaise source : ignoré
	if coord.EnvoiEnCours() != SourceConstruire {
		t.Error("une autre source ne doit pas libérer le verrou")
	}
	coord.LibererEnvoi(SourceConstruire)
	if !coord.AcquerirEnvoi(SourceBatiments) {
		t.Fatal("Bâtiments doit acquérir après libération")
	}
	coord.LibererEnvoi(SourceBatiments)

	// Réservations de ressources, cargos et file bâtiment.
	coord.Reserver(Reservation{
		ID:             "construire:2",
		Source:         SourceConstruire,
		CibleID:        pB.ID,
		OccupeBatiment: true,
		Ressources:     map[ogame.CelestialID]ogame.Resources{pB.ID: rs(5000, 2000, 0)},
		Cargos:         map[ogame.CelestialID]int64{pA.ID: 4},
	})
	if src, ok := coord.BatimentReserve(pB.ID, ""); !ok || src != SourceConstruire {
		t.Fatalf("file bâtiment de B doit être réservée par Construire : %v %v", src, ok)
	}
	filtres := coord.AppliquerReservations("", []Donneur{
		{Planete: pA, Ressources: rs(10000, 0, 1000), Cargos: 6, CapCargo: 25000},
		{Planete: pB, Ressources: rs(3000, 5000, 0), Cargos: 2, CapCargo: 25000},
		{Planete: lune(9, "L"), Ressources: rs(99999, 0, 0), Cargos: 50, CapCargo: 25000},
	})
	if len(filtres) != 2 {
		t.Fatalf("lune doit être filtrée : %d", len(filtres))
	}
	if filtres[0].Cargos != 2 {
		t.Errorf("cargos libres sur A : attendu 2, obtenu %d", filtres[0].Cargos)
	}
	if filtres[1].Ressources != rs(0, 3000, 0) {
		t.Errorf("ressources libres sur B : attendu 0/3000/0, obtenu %+v", filtres[1].Ressources)
	}

	// RemplacerReservations remplace uniquement la source concernée.
	coord.Reserver(Reservation{ID: "batiments:1", Source: SourceBatiments, CibleID: pA.ID, OccupeBatiment: true})
	coord.RemplacerReservations(SourceConstruire, nil)
	if _, ok := coord.BatimentReserve(pB.ID, ""); ok {
		t.Error("la réservation Construire devait être supprimée")
	}
	if src, ok := coord.BatimentReserve(pA.ID, ""); !ok || src != SourceBatiments {
		t.Error("la réservation Bâtiments devait rester intacte")
	}
}

func TestCoordinationTroisSourcesEtFilesRechercheLabo(t *testing.T) {
	pA, pB, pC := pl(1, "A"), pl(2, "B"), pl(3, "C")
	coord := NewCoordinateur()
	reveilC, reveilB, reveilR := 0, 0, 0
	coord.EnregistrerReveil(SourceConstruire, func() { reveilC++ })
	coord.EnregistrerReveil(SourceBatiments, func() { reveilB++ })
	coord.EnregistrerReveil(SourceRecherches, func() { reveilR++ })

	donneurs := []Donneur{
		{Planete: pA, Ressources: rs(20000, 10000, 10000), Cargos: 10, CapCargo: 25000},
		{Planete: pB, Ressources: rs(0, 0, 0), Cargos: 0, CapCargo: 25000},
		{Planete: pC, Ressources: rs(0, 0, 0), Cargos: 0, CapCargo: 25000},
	}

	// 1. Ordre de départage à coût strictement égal : Construire > Bâtiments > Recherches.
	g, ok := ChoisirPrioritaire([]Candidat{
		{Source: SourceRecherches, Planete: pC, Nom: "Astrophysique", Cout: rs(5000, 0, 0), Payable: true},
		{Source: SourceBatiments, Planete: pB, Nom: "Mine", Cout: rs(5000, 0, 0), Payable: true},
	})
	if !ok || g.Source != SourceBatiments {
		t.Fatalf("égalité Bâtiments vs Recherches : Bâtiments attendu, obtenu %+v", g)
	}
	g, ok = ChoisirPrioritaire([]Candidat{
		{Source: SourceRecherches, Planete: pC, Nom: "Astrophysique", Cout: rs(6000, 0, 0), Payable: true},
		{Source: SourceConstruire, Planete: pA, Nom: "Mine", Cout: rs(5000, 0, 0), Payable: true},
		{Source: SourceBatiments, Planete: pB, Nom: "Robots", Cout: rs(5500, 0, 0), Payable: true},
	})
	if !ok || g.Source != SourceRecherches {
		t.Fatalf("Recherches plus coûteuse (6000) doit battre Construire (5000) et Bâtiments (5500) : %+v", g)
	}

	// 2. Arbitrage à 3 sources : Bâtiments (3 000) face à Construire (non payable 999 999) et Recherches (payable 8 000).
	// Recherches (8 000) doit gagner et être réveillée, pas Construire !
	coord.DefinirIntentions(SourceConstruire, []Intention{
		{ID: "construire:1", Planete: pA, Nom: "Mine 40", Cout: rs(999999, 0, 0), OccupeBatiment: true},
	})
	coord.DefinirIntentions(SourceRecherches, []Intention{
		{ID: "recherches:3", Planete: pC, Nom: "technologie plasma", Cout: rs(4000, 4000, 0), OccupeRecherche: true},
	})
	if !coord.AutrePlusCouteux(SourceBatiments, rs(3000, 0, 0)) {
		t.Fatal("AutrePlusCouteux doit voir Recherches à 8 000")
	}
	dec := coord.Arbitrer(Candidat{Source: SourceBatiments, Planete: pB, Nom: "Usine de robots", Cout: rs(3000, 0, 0), Payable: true}, donneurs, calcFixe{}, "")
	if dec.Autorise || dec.Gagnant.Source != SourceRecherches || reveilR != 1 || reveilC != 0 || !strings.Contains(dec.Raison, "Recherches") {
		t.Fatalf("Recherches (8 000 payable) devait gagner et être réveillée : dec=%+v rR=%d rC=%d", dec, reveilR, reveilC)
	}

	// 3. Réservation de file recherche : une livraison Recherches en cours empêche une intention Plasma/Labo de gagner l'arbitrage.
	coord.Reserver(Reservation{
		ID:              "recherches:3",
		Source:          SourceRecherches,
		CibleID:         pC.ID,
		OccupeRecherche: true,
		Ressources:      map[ogame.CelestialID]ogame.Resources{pC.ID: rs(2000, 0, 0)},
	})
	if src, ok := coord.RechercheReservee(""); !ok || src != SourceRecherches {
		t.Fatalf("RechercheReservee attendue pour Recherches : %v %v", src, ok)
	}
	// Construire déclare Plasma (10 000) et Bâtiments déclare Laboratoire (12 000) : bloqués par la recherche réservée !
	coord.DefinirIntentions(SourceConstruire, []Intention{
		{ID: "construire:1", Planete: pA, Nom: "Technologie plasma", Cout: rs(10000, 0, 0), OccupeRecherche: true},
	})
	coord.DefinirIntentions(SourceBatiments, []Intention{
		{ID: "batiments:2", Planete: pB, Nom: "laboratoire de recherche", Cout: rs(12000, 0, 0), OccupeBatiment: true, OccupeLabo: true},
	})
	// Une mine normale sur B (2 000) de Bâtiments n'est pas bloquée par la recherche et gagne face à Plasma/Labo réservés.
	dec = coord.Arbitrer(Candidat{Source: SourceBatiments, Planete: pB, Nom: "mine de métal", Cout: rs(2000, 0, 0), Payable: true}, donneurs, calcFixe{}, "")
	if !dec.Autorise {
		t.Fatalf("une mine ne doit pas être bloquée par Plasma déjà bloqué par RechercheReservee : %+v", dec)
	}

	// 4. Réservation de laboratoire : LaboReserve bloque une intention recherche à l'arbitrage.
	coord.RemplacerReservations(SourceRecherches, nil)
	coord.Reserver(Reservation{
		ID:             "batiments:2",
		Source:         SourceBatiments,
		CibleID:        pB.ID,
		OccupeBatiment: true,
		OccupeLabo:     true,
		Ressources:     map[ogame.CelestialID]ogame.Resources{pB.ID: rs(1000, 0, 0)},
	})
	if src, ok := coord.LaboReserve(""); !ok || src != SourceBatiments {
		t.Fatalf("LaboReserve attendue pour Bâtiments : %v %v", src, ok)
	}
	coord.DefinirIntentions(SourceRecherches, []Intention{
		{ID: "recherches:3", Planete: pC, Nom: "astrophysique", Cout: rs(10000, 0, 0), OccupeRecherche: true},
	})
	dec = coord.Arbitrer(Candidat{Source: SourceConstruire, Planete: pA, Nom: "Mine de métal", Cout: rs(3000, 0, 0), Payable: true}, donneurs, calcFixe{}, "")
	if !dec.Autorise {
		t.Fatalf("une intention recherche bloquée par LaboReserve ne doit pas bloquer Construire : %+v", dec)
	}
}

func TestRessourcesProtegeesReservationsEtIntentions(t *testing.T) {
	c := NewCoordinateur()
	pA, pB := pl(1, "A"), pl(2, "B")
	c.Reserver(Reservation{ID: "construire:1", Source: SourceConstruire, CibleID: pA.ID,
		Ressources: map[ogame.CelestialID]ogame.Resources{pA.ID: rs(100, 50, 10)}})
	c.DefinirIntentions(SourceBatiments, []Intention{
		{ID: "batiments:1", Planete: pA, Nom: "Mine", Cout: rs(1000, 0, 0)},
		{ID: "batiments:2", Planete: pB, Nom: "Mine", Cout: rs(7, 0, 0)},
	})
	// Les intentions de Construire ne bloquent pas le rapatriement.
	c.DefinirIntentions(SourceConstruire, []Intention{{ID: "construire:1", Planete: pA, Cout: rs(100, 50, 10)},
		{ID: "construire:2", Planete: pB, Cout: rs(9000, 0, 0)},
	})
	if r := c.RessourcesProtegees(pA.ID); r.Metal != 1100 || r.Crystal != 50 || r.Deuterium != 10 {
		t.Errorf("protégé sur A : %v", r)
	}
	if r := c.RessourcesProtegees(pB.ID); r.Metal != 7 {
		t.Errorf("protégé sur B : %v", r)
	}
	var nul *Coordinateur
	if r := nul.RessourcesProtegees(1); Positif(r) {
		t.Errorf("coordinateur nil : rien à protéger, obtenu %v", r)
	}
}
