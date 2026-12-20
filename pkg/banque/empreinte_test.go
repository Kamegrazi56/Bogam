package banque

import (
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

func TestEmpreinteEtDesignation(t *testing.T) {
	dossier := t.TempDir()
	suivi := NouveauSuivi(dossier)
	p := &param{entiers: map[string]int{}, booleens: map[string]bool{}}
	flotte := ogame.Fleet{ID: 5, Mission: ogame.RecycleDebrisField, Origin: lune(1, 2, 3), Ships: ogame.ShipsInfos{LargeCargo: 1000000}}
	autre := flotte
	autre.ID = 6
	p.entiers["empreinte_vaisseau"] = int(ogame.LargeCargoID)
	p.entiers["empreinte_minimum"] = 1000000
	p.booleens["empreinte_quantite"] = true
	autre.Ships.LargeCargo--
	vols, err := suivi.VolsBanque([]ogame.Fleet{flotte, autre}, p)
	if err != nil || len(vols) != 1 || vols[0].ID != 5 {
		t.Fatalf("seuil inclusif : %v %v", vols, err)
	}
	if _, ok := vols[0].Pose(); ok {
		t.Fatal("destination débris retenue")
	}
	p.booleens["empreinte_quantite"] = false
	if _, err := suivi.VolsBanque([]ogame.Fleet{autre, flotte}, p); err == nil {
		t.Fatal("empreinte ambiguë acceptée")
	}
	for _, lecteur := range []*Suivi{suivi, NouveauSuivi(dossier)} {
		for _, candidats := range [][]ogame.Fleet{nil, {autre}} {
			if vols, err := lecteur.VolsBanque(candidats, p); err == nil || len(vols) != 0 {
				t.Fatal("attente perdue après disparition de la banque")
			}
		}
	}
	p.entiers["vol_designe"] = 5
	for _, mission := range []ogame.MissionID{Mission, ogame.Colonize, ogame.RecycleDebrisField} {
		flotte.Mission = mission
		flotte.ReturnFlight = true
		flotte.BackIn = 60
		vols, err = suivi.VolsBanque([]ogame.Fleet{autre, flotte}, p)
		if err != nil || len(vols) != 1 || vols[0].ID != 5 {
			t.Fatalf("désignation : %v %v", vols, err)
		}
		if pose, ok := vols[0].Pose(); !ok || pose != flotte.Origin || vols[0].Dans != time.Minute {
			t.Fatalf("retour mal identifié : %v", vols)
		}
	}
}

func TestSuiviManuelSansPlageNiTrajet(t *testing.T) {
	tache, p, j := nouveau()
	p.textes[CleSemaine] = ""
	p.textes[CleLunes] = ""
	p.entiers["vol_designe"] = 12
	j.etat.Vols = []Vol{{ID: 12, Manuel: true, Destination: lune(2, 20, 8), Dans: time.Hour}}
	tache.Controler()
	if len(j.envois) != 0 || !strings.Contains(tache.message, "Banque en vol") {
		t.Fatal(tache.message)
	}
}

func TestRapatRetourManuelSurPlanete(t *testing.T) {
	tache, p, j := nouveauRapat()
	p.textes[CleLunes] = ""
	p.entiers["vol_designe"] = 12
	pose := j.planetes[2].Coord
	j.etat.Vols = []Vol{{ID: 12, Manuel: true, Retour: true, Origine: pose, Dans: 10 * time.Minute}}
	tache.Controler()
	if !tache.cycle.actif || tache.cycle.dest != pose || len(j.transports) != 1 {
		t.Fatalf("retour planète : %s", tache.message)
	}
	j.etat.Vols[0].Origine = lune(3, 300, 8)
	if tache.poseConfirmee(j, &tache.cycle) {
		t.Fatal("ancien lieu de pose accepté")
	}
}
