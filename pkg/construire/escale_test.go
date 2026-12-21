package construire

import (
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/transport"
)

type fauxJeuEscale struct{ *fauxJeu }

func (f fauxJeuEscale) EmplacementsEscale() (int64, error) { return max(0, f.libres-1), nil }

func (f fauxJeuEscale) CapaciteGT() int64 { return 25_000 }

func (f fauxJeuEscale) TransporterEscale(de, vers Planete, n int64, charge ogame.Resources) error {
	return f.Transporter(de, vers, n, charge)
}

func TestFinancerEscale(t *testing.T) {
	for _, cas := range []struct {
		nom          string
		metalBanque  int64
		metalAutre   int64
		slots        int64
		carburant    int64
		garderGT     int64
		autreLune    bool
		volsAttendus int
	}{
		{nom: "juste le manque", metalBanque: 1000, slots: 2, volsAttendus: 1},
		{nom: "plusieurs donneurs", metalBanque: 400, metalAutre: 300, slots: 3, volsAttendus: 2},
		{nom: "coût non couvert", metalBanque: 400, metalAutre: 299, slots: 3},
		{nom: "planète non liée", metalBanque: 1000, slots: 2, autreLune: true},
		{nom: "emplacement de départ", metalBanque: 1000, slots: 1},
		{nom: "emplacement de départ avec plusieurs donneurs", metalBanque: 400, metalAutre: 300, slots: 2},
		{nom: "carburant de départ", metalBanque: 1000, slots: 2, carburant: 900},
		{nom: "transporteurs de départ", metalBanque: 1000, slots: 2, garderGT: 2},
	} {
		t.Run(cas.nom, func(t *testing.T) {
			f := fauxJeuEscale{deuxPlanetes()}
			cible, donneur := f.planetes[1], f.planetes[0]
			lune := cible.Coord
			lune.Type = ogame.MoonType
			if cas.autreLune {
				lune.Position++
			}
			const luneID = ogame.CelestialID(99)
			f.etats[donneur.ID] = etat(10, rs(1000, 0, 0), rs(cas.metalAutre, 0, 1000), 2)
			f.etats[cible.ID] = etat(8, rs(800, 0, 0), rs(100, 0, 0), 0)
			f.etats[luneID] = etat(0, rs(0, 0, 0), rs(cas.metalBanque, 0, 1000), 3)
			f.libres = cas.slots

			c := New(t.TempDir(), nil)
			c.Brancher(func() JeuAction { return f }, nil)
			c.Coordonner(transport.NewCoordinateur())
			c.plan = &Plan{
				Demande: demMine, Etape: EtapeEnCours, RepriseH: 2, ProchainEssai: time.Now().Add(time.Hour),
				Cibles: []CiblePlan{{Planete: cible, ID: cible.ID, De: 8, Vers: 9, Etat: CibleAttente}},
			}
			parti := c.FinancerEscale(luneID, lune, cas.carburant, cas.garderGT, ogame.ShipsInfos{})
			if parti != (cas.volsAttendus > 0) || len(f.envois) != cas.volsAttendus {
				t.Fatalf("parti %t, envois %v, attendu %d", parti, f.envois, cas.volsAttendus)
			}
			protege := c.coord.RessourcesProtegees(cible.ID)
			if !parti {
				if protege.Metal != 0 || c.plan.Cibles[0].Etat != CibleAttente {
					t.Fatalf("attente sans protection attendue : %v, %v", protege, c.plan.Cibles[0])
				}
				return
			}
			if protege.Metal != 800 || !c.plan.ProchainEssai.IsZero() {
				t.Fatalf("livraison engagée mal suivie : %v, %v", protege, c.plan.ProchainEssai)
			}
			if e := f.envois[0]; e.de != luneID || e.vers != cible.ID || e.charge.Metal != 700-cas.metalAutre {
				t.Fatalf("apport de la banque : %+v", e)
			}
			if c.FinancerEscale(luneID, lune, cas.carburant, cas.garderGT, ogame.ShipsInfos{}) {
				t.Fatal("livraison déjà en route")
			}
			f.livrer()
			AvancerAvecCoord(f, c.plan, c.plan.Cibles[0].Arrivee.Add(time.Minute), false, c.coord)
			if len(f.lancees) != 1 || f.lancees[0] != cible.ID || c.coord.RessourcesProtegees(cible.ID).Metal != 0 {
				t.Fatalf("construction ou libération de la réservation manquante : %v", f.lancees)
			}
		})
	}
}

func (f fauxJeuEscale) CapaciteFlotte(flotte ogame.ShipsInfos) int64 {
	return flotte.LargeCargo * f.CapaciteGT()
}

func TestApportAutomatiqueSansPlan(t *testing.T) {
	for _, cas := range []struct {
		nom                          string
		metal, deut, slots, attaques int64
		attendu                      bool
	}{
		{"complément", 1000, 1200, 2, 0, true},
		{"coût incomplet", 699, 1200, 2, 0, false},
		{"carburant insuffisant", 1000, 1199, 2, 0, false},
		{"dernier emplacement", 1000, 1200, 1, 0, false},
		{"soute restante insuffisante", 50000, 1200, 2, 0, false},
		{"attaque", 1000, 1200, 2, 1, false},
	} {
		t.Run(cas.nom, func(t *testing.T) {
			f := fauxJeuEscale{deuxPlanetes()}
			cible := versPlaneteTransport(f.planetes[1])
			lune := cible.Coord
			lune.Type = ogame.MoonType
			f.etats[99] = etat(0, ogame.Resources{}, rs(cas.metal, 400, cas.deut), 3)
			f.libres = cas.slots
			f.attaques = int(cas.attaques)
			c := New(t.TempDir(), nil)
			c.Coordonner(transport.NewCoordinateur())
			c.Brancher(func() JeuAction { return f }, nil)
			demander := func(_ ogame.Coordinate, apporter transport.ApportEscale) bool {
				_, parti := apporter(cible, f.etats[2].Cout)
				return parti
			}
			financer := c.AvecTaches(demander, demander)
			parti := financer(99, lune, 1000, 1, ogame.ShipsInfos{LargeCargo: 3})
			if parti != cas.attendu || len(f.envois) > 1 || (!parti && len(f.envois) != 0) {
				t.Fatalf("envois : %+v", f.envois)
			}
			if parti && (f.envois[0].de != 99 || f.envois[0].vers != 2 || f.envois[0].charge != rs(700, 400, 0)) {
				t.Fatalf("montant ou destination : %+v", f.envois)
			}
		})
	}
}
