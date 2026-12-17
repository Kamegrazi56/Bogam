package orion

import (
	"log"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

const Section = "orion"

type Parametres interface {
	Actif(section string) bool
	Entier(section, cle string) int
	Texte(section, cle string) string
}

type Jeu interface {
	GetCachedCelestial(wrapper.IntoCelestial) (wrapper.Celestial, error)
	GetOrionMissions(ogame.CelestialID) ([]wrapper.OrionMission, error)
	GetOrionDeliveries(ogame.CelestialID) ([]wrapper.OrionDelivery, error)
	ScanOrion(ogame.CelestialID, int64, int64, int64) error
	ActivateOrionDelivery(ogame.CelestialID, int64, int64) error
	SendOrionDelivery(ogame.CelestialID, int64, int64, int64) (ogame.Fleet, error)
	CollectOrionDelivery(ogame.CelestialID, int64, int64) error
}

type Tache struct {
	param        Parametres
	jeu          func() Jeu
	auRepos      func() bool
	prochainScan time.Time
}

func New(param Parametres, jeu func() Jeu, auRepos func() bool) *Tache {
	return &Tache{param: param, jeu: jeu, auRepos: auRepos}
}

func (t *Tache) Lancer(done <-chan struct{}) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		if err := t.controler(); err != nil {
			log.Println("Orion :", err)
		}
		select {
		case <-done:
			return
		case <-tick.C:
		}
	}
}

// controler effectue au plus une action par passage. Le jeu reste la source
// de l'état des missions, y compris au redémarrage du bot.
func (t *Tache) controler() error {
	if !t.param.Actif(Section) || t.auRepos() {
		return nil
	}
	coord, err := ogame.ParseCoord(t.param.Texte(Section, "origine"))
	if err != nil || !coord.IsPlanet() {
		return nil
	}
	jeu := t.jeu()
	if jeu == nil {
		return nil
	}
	origine, err := jeu.GetCachedCelestial(coord)
	if err != nil || origine == nil {
		return err
	}
	id := origine.GetID()
	niveau := int64(t.param.Entier(Section, "niveau"))
	portee := int64(t.param.Entier(Section, "portee"))
	petits := int64(t.param.Entier(Section, "petits"))
	grands := int64(t.param.Entier(Section, "grands"))
	plafondScan := int64(t.param.Entier(Section, "plafond_scan"))
	plafondRetrait := int64(t.param.Entier(Section, "plafond_retrait"))
	missions, err := jeu.GetOrionMissions(id)
	if err != nil {
		return err
	}
	for _, mission := range missions {
		if mission.CanCollect && plafondRetrait > 0 && t.peutAgir() {
			return jeu.CollectOrionDelivery(id, mission.ID, plafondRetrait)
		}
	}
	if niveau <= 0 || plafondRetrait <= 0 || (petits <= 0 && grands <= 0) {
		return nil
	}
	for _, mission := range missions {
		if mission.CanSend && mission.Level > 0 && mission.Level <= niveau && t.peutAgir() {
			_, err := jeu.SendOrionDelivery(id, mission.ID, petits, grands)
			return err
		}
	}
	if len(missions) > 0 {
		return nil
	}
	livraisons, err := jeu.GetOrionDeliveries(id)
	if err != nil {
		return err
	}
	for _, livraison := range livraisons {
		if livraison.Level <= niveau && livraison.RewardLithiumCost <= plafondRetrait && t.peutAgir() {
			return jeu.ActivateOrionDelivery(id, livraison.ID, plafondRetrait)
		}
	}
	if plafondScan <= 0 || portee <= 0 || time.Now().Before(t.prochainScan) || !t.peutAgir() {
		return nil
	}
	t.prochainScan = time.Now().Add(15 * time.Minute)
	return jeu.ScanOrion(id, niveau, portee, plafondScan)
}

func (t *Tache) peutAgir() bool {
	return t.param.Actif(Section) && !t.auRepos()
}
