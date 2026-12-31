package banque

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/reglage"
)

func TestArretQuaiDirect(t *testing.T) {
	for _, ecart := range []time.Duration{-2 * time.Minute, 2 * time.Minute} {
		b, p, j := nouveau()
		p.textes[CleArret] = "2026-12-07T12:00"
		j.duree = func(_ ogame.Coordinate, v ogame.Speed) time.Duration {
			if v == 5 {
				return 2*time.Hour + ecart
			}
			return time.Hour
		}
		b.Controler()
		if len(j.envois) != 1 || j.envois[0].vitesse != 5 || b.rappelPrevu(1) {
			t.Fatalf("mauvais vol direct %v", j.envois)
		}
	}
}

func TestArretQuaiRetourEtSauvegarde(t *testing.T) {
	b, p, j := nouveau()
	dossier := t.TempDir()
	r := reglage.New(dossier)
	date := "2026-12-07T11:00"
	if err := r.Enregistrer(reglage.Valeurs{Section: {"actif": true, CleLunes: p.textes[CleLunes], CleSemaine: p.textes[CleSemaine], CleArret: date, CleVaisseau(ogame.LargeCargoID): true}}); err != nil {
		t.Fatal(err)
	}
	b.param = r
	var alertes []string
	b.ProgrammerArret(r.ArreterBanque, func(msg string) { alertes = append(alertes, msg) })
	b.Controler()
	if len(j.envois) != 1 || !b.rappelPrevu(1) {
		t.Fatal(b.message)
	}
	j.etat.Vols = []Vol{{ID: 1, Origine: j.lunes[0].Coord, Destination: j.envois[0].dest, Depart: lundi10h, Dans: 91 * time.Minute}}
	avancer(b, j, 29*time.Minute)
	b.Controler()
	if len(j.rappels) != 0 || !strings.Contains(b.message, "10:30") {
		t.Fatal(b.message)
	}
	avancer(b, j, time.Minute+intervalle)
	j.etat.Vols[0].Dans -= time.Minute + intervalle
	b.Controler()
	if len(j.rappels) != 1 || j.rappels[0] != 1 {
		t.Fatal(b.message)
	}
	j.etat.Vols[0].Retour = true
	j.etat.Vols[0].Dans = time.Minute
	avancer(b, j, 30*time.Minute)
	b.Controler()
	if len(alertes) != 0 || !r.Actif(Section) {
		t.Fatal("arrêt en vol")
	}
	j.etat.Vols = nil
	j.etat.Total = 0
	avancer(b, j, 2*time.Minute)
	b.Controler()
	b.Controler()
	if len(j.envois) != 1 || len(alertes) != 1 || !strings.Contains(alertes[0], "3:100:8") || !strings.Contains(alertes[0], "11:02:15") {
		t.Fatalf("%v %s", alertes, b.message)
	}
	relu := reglage.New(dossier)
	if ok, err := relu.Charger(); err != nil || !ok || relu.Actif(Section) || relu.Texte(Section, CleArret) != "" {
		t.Fatalf("arrêt non enregistré %v", err)
	}
}

func TestArretQuaiAnnulation(t *testing.T) {
	b, p, j := nouveau()
	p.textes[CleArret] = "2026-12-07T11:00"
	b.Controler()
	j.etat.Vols = []Vol{{ID: 1, Origine: j.lunes[0].Coord, Destination: j.envois[0].dest, Depart: lundi10h, Dans: 90 * time.Minute}}
	p.textes[CleArret] = ""
	avancer(b, j, 30*time.Minute)
	b.Controler()
	if len(j.rappels) > 0 || b.rappelPrevu(1) {
		t.Fatal("rappel après annulation")
	}
}

func TestArretQuaiSansConfirmation(t *testing.T) {
	b, p, j := nouveau()
	p.textes[CleArret] = "2026-12-07T09:00"
	appels := 0
	b.ProgrammerArret(func(string) (bool, error) { appels++; return false, errors.New("écriture impossible") }, func(string) { t.Fatal("notification prématurée") })
	inv := j.inv[1]
	j.inv[1] = Inventaire{}
	b.Controler()
	if appels != 0 {
		t.Fatal("aucun vaisseau détecté")
	}
	j.inv[1] = inv
	avancer(b, j, time.Minute*2)
	b.Controler()
	if appels != 1 || len(j.envois) > 0 {
		t.Fatal(b.message)
	}
}

func TestArretQuaiVolEnCours(t *testing.T) {
	for _, manuel := range []bool{false, true} {
		b, p, j := nouveau()
		if !manuel {
			b.Controler()
		}
		j.etat.Vols = []Vol{{ID: 1, Manuel: manuel, Origine: j.lunes[0].Coord, Destination: j.lunes[1].Coord, Depart: lundi10h, Dans: 90 * time.Minute}}
		avancer(b, j, 30*time.Minute)
		p.textes[CleArret] = "2026-12-07T11:00"
		b.Controler()
		if (len(j.rappels) == 1) == manuel {
			t.Fatalf("manuel=%v, rappels=%v", manuel, j.rappels)
		}
	}
}

func TestArretQuaiLuneAttendue(t *testing.T) {
	b, p, j := nouveau()
	p.textes[CleArret] = "2026-12-07T10:01"
	j.etat.Vols = []Vol{{ID: 7, Origine: j.lunes[0].Coord, Destination: j.lunes[1].Coord, Dans: time.Minute}}
	var message string
	b.ProgrammerArret(func(string) (bool, error) { p.actif = false; return true, nil }, func(m string) { message = m })
	b.Controler()
	avancer(b, j, 2*time.Minute)
	j.etat.Vols = nil
	b.Controler()
	if !p.actif || len(j.envois) != 0 {
		t.Fatal("cargos de la mauvaise lune")
	}
	j.inv[2] = j.inv[1]
	avancer(b, j, 2*time.Minute)
	b.Controler()
	if !strings.Contains(message, "3:200:8") {
		t.Fatal(message)
	}
}
