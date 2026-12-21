package orion

import (
	"log"
	"math"
	"math/rand"
	"path/filepath"
	"strings"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

const Section = "orion"

type Parametres interface {
	Actif(section string) bool
	Booleen(section, cle string) bool
	Entier(section, cle string) int
	Texte(section, cle string) string
}

type Jeu interface {
	GetCachedCelestial(wrapper.IntoCelestial) (wrapper.Celestial, error)
	GetOrionMissions(ogame.CelestialID) ([]wrapper.OrionMission, error)
	GetOrionOffers(ogame.CelestialID) ([]wrapper.OrionOffer, error)
	GetOrionDeliveries(ogame.CelestialID) ([]wrapper.OrionDelivery, error)
	ServerTime() (time.Time, error)
	ScanOrion(ogame.CelestialID, func() (bool, error)) error
	ActivateOrionDelivery(ogame.CelestialID, int64, int64, func(string) bool) error
	SendOrionDelivery(ogame.CelestialID, int64, func(string) bool) (ogame.Fleet, error)
	CollectOrionDelivery(ogame.CelestialID, int64, int64) error
}

type Tache struct {
	Suivi         passage.Suivi
	param         Parametres
	jeu           func() Jeu
	auRepos       func() bool
	prochainScan  time.Time
	departEnCours ogame.CelestialID
	quotaPath     string
}

func New(dataDir string, param Parametres, jeu func() Jeu, auRepos func() bool) *Tache {
	return &Tache{param: param, jeu: jeu, auRepos: auRepos, quotaPath: filepath.Join(dataDir, "orion-scans.json")}
}

func (t *Tache) Lancer(done, manuel <-chan struct{}) {
	passage.Boucle(done, manuel, nil, time.Minute, func(force bool) {
		if err := t.controlerPassage(force); err != nil {
			log.Println("Orion :", err)
		}
	})
}

// controler effectue au plus une action par passage. Le jeu reste la source
// de l'état des missions, y compris au redémarrage du bot.
func (t *Tache) controler() error { return t.controlerPassage(false) }

func (t *Tache) controlerPassage(force bool) error {
	var echeance *time.Time
	defer func() { t.Suivi.Fin(echeance) }()
	if !t.peutAgir() {
		return nil
	}
	jeu := t.jeu()
	if jeu == nil {
		return nil
	}
	t.Suivi.Debut()
	echeance = &t.prochainScan
	id := t.choisirDepart(jeu)
	if id == 0 {
		return nil
	}
	missions, err := jeu.GetOrionMissions(id)
	if err != nil {
		return err
	}
	for _, mission := range missions {
		if mission.CanCollect && t.peutAgir() {
			return jeu.CollectOrionDelivery(id, mission.ID, math.MaxInt64)
		}
	}
	for _, mission := range missions {
		if mission.CanSend && t.autoriseLivraisonJcE(mission.Name) {
			t.departEnCours = id
			_, err := jeu.SendOrionDelivery(id, mission.ID, t.autoriseLivraisonJcE)
			return err
		}
	}
	if !t.selectionActive() {
		return nil
	}
	if len(missions) > 0 {
		t.departEnCours = id
		return nil
	}
	if t.departEnCours != 0 {
		t.departEnCours = 0
		return nil
	}
	livraisons, err := jeu.GetOrionDeliveries(id)
	if err != nil {
		return err
	}
	for _, livraison := range livraisons {
		if t.autoriseLivraisonJcE(livraison.Name) {
			if err := jeu.ActivateOrionDelivery(id, livraison.ID, math.MaxInt64, t.autoriseLivraisonJcE); err != nil {
				return err
			}
			t.departEnCours = id
			return nil
		}
	}
	if (!force && time.Now().Before(t.prochainScan)) || !t.peutAgir() {
		return nil
	}
	t.prochainScan = time.Now().Add(15 * time.Minute)
	serverTime, err := jeu.ServerTime()
	if err != nil {
		return err
	}
	started := time.Now()
	return jeu.ScanOrion(id, func() (bool, error) {
		if !t.peutAgir() || !t.selectionActive() {
			return false, nil
		}
		return reserveScan(t.quotaPath, serverTime.Add(time.Since(started)), t.param.Entier(Section, "scans_par_jour"))
	})
}

func (t *Tache) peutAgir() bool {
	return t.param.Actif(Section) && t.param.Entier(Section, "scans_par_jour") > 0 && !t.auRepos()
}

func (t *Tache) choisirDepart(jeu Jeu) ogame.CelestialID {
	id := choisirPlanete(jeu, t.param.Texte(Section, "origine"), t.departEnCours)
	if id != t.departEnCours {
		t.departEnCours = 0
	}
	return id
}

func choisirPlanete(jeu Jeu, origine string, enCours ogame.CelestialID) ogame.CelestialID {
	var ids []ogame.CelestialID
	vus := make(map[ogame.CelestialID]bool)
	for _, texte := range strings.FieldsFunc(origine, func(r rune) bool { return r == ';' || r == '\n' }) {
		coord, err := ogame.ParseCoord(strings.TrimSpace(texte))
		if err != nil || !coord.IsPlanet() {
			continue
		}
		celeste, err := jeu.GetCachedCelestial(coord)
		if err != nil || celeste == nil {
			continue
		}
		id := celeste.GetID()
		if id == enCours {
			return id
		}
		if id != 0 && !vus[id] {
			vus[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return 0
	}
	return ids[rand.Intn(len(ids))]
}
