package orion

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/require"
)

type testParam struct{ actif bool }

func (p testParam) Actif(string) bool      { return p.actif }
func (testParam) Texte(_, _ string) string { return "6:440:14" }
func (testParam) Booleen(_, cle string) bool {
	return cle == "livraisons_jce" || strings.HasPrefix(cle, "livraisons_jce_")
}
func (testParam) Entier(_, cle string) int {
	if cle == "portee_scan" {
		return 150
	}
	if cle == "orion" {
		return 1
	}
	return 0
}

type testPlanete struct{ wrapper.Celestial }

func (testPlanete) GetID() ogame.CelestialID { return 1 }

type testJeu struct {
	capacite      int
	portee        int
	erreurEnvoi   error
	erreurRetrait error
	retraitID     int64
	flottes       []ogame.Fleet
	erreurFlottes error
	slotsPris     int64
	activated     int64
	actions       []string
	missions      []wrapper.OrionMission
	livraisons    []wrapper.OrionDelivery
}

func (j *testJeu) GetCachedCelestial(wrapper.IntoCelestial) (wrapper.Celestial, error) {
	return testPlanete{}, nil
}
func (j *testJeu) GetOrionOverview(id ogame.CelestialID) ([]wrapper.OrionMission, bool, error) {
	return j.missions, len(j.missions) < max(1, j.capacite), nil
}
func (j *testJeu) GetOrionMissions(ogame.CelestialID) ([]wrapper.OrionMission, error) {
	return j.missions, nil
}
func (j *testJeu) GetOrionOffers(ogame.CelestialID) ([]wrapper.OrionOffer, error) {
	return []wrapper.OrionOffer{{Group: "combats_jce", Name: "Sauvetage"}}, nil
}
func (j *testJeu) GetOrionDeliveries(ogame.CelestialID) ([]wrapper.OrionDelivery, error) {
	return j.livraisons, nil
}

func (j *testJeu) ScanOrion(_ ogame.CelestialID, portee int, reserve func() int64) error {
	j.portee = portee
	if reserve() < 0 {
		return nil
	}
	j.actions = append(j.actions, "scan")
	return nil
}
func (j *testJeu) ActivateOrionMission(_ ogame.CelestialID, offer wrapper.OrionDelivery, _ func(string) bool, _ func() int64) error {
	j.activated = offer.ID
	j.actions = append(j.actions, "activation")
	return nil
}
func (j *testJeu) SendOrionMission(ogame.CelestialID, wrapper.OrionMission, ogame.ShipsInfos, func(string) bool) (ogame.Fleet, error) {
	j.actions = append(j.actions, "envoi")
	if j.erreurEnvoi != nil {
		return ogame.Fleet{}, j.erreurEnvoi
	}
	f := ogame.Fleet{ID: ogame.FleetID(99 + len(j.flottes)), Mission: ogame.VisitAnomaly, BackTime: time.Now().Add(time.Hour)}
	j.flottes = append(j.flottes, f)
	return f, nil
}
func (j *testJeu) GetFleets(...wrapper.Option) ([]ogame.Fleet, ogame.Slots, error) {
	return j.flottes, ogame.Slots{Total: 10, InUse: j.slotsPris}, j.erreurFlottes
}
func (j *testJeu) CollectOrionDelivery(_ ogame.CelestialID, id int64, _ func() int64) error {
	j.retraitID = id
	j.actions = append(j.actions, "retrait")
	return nil
}

func TestOrionCycle(t *testing.T) {
	j := &testJeu{}
	repos := true
	tache := New(t.TempDir(), testParam{actif: true}, func() Jeu { return j }, func() bool { return repos })
	require.NoError(t, tache.controler())
	require.Empty(t, j.actions)
	repos = false
	require.NoError(t, tache.controler())
	require.NoError(t, tache.controler())
	j.livraisons = []wrapper.OrionDelivery{{ID: 1, Level: 5, RewardLithiumCost: 200}}
	require.NoError(t, tache.controler())
	j.missions = []wrapper.OrionMission{{ID: 2, CanSend: true}}
	require.NoError(t, tache.controler())
	j.missions = []wrapper.OrionMission{{ID: 2}}
	require.NoError(t, tache.controler())
	j.missions[0].CanCollect = true
	require.NoError(t, tache.controler())
	require.Equal(t, 150, j.portee)
	require.Equal(t, []string{"scan", "activation", "envoi", "retrait"}, j.actions)
}

type testSelection struct {
	testParam
	texte string
}

func (p testSelection) Texte(string, string) string { return p.texte }

type testSelectionJeu struct{ testJeu }
type testPlaneteID struct {
	wrapper.Celestial
	id ogame.CelestialID
}

func (c testPlaneteID) GetID() ogame.CelestialID { return c.id }

func (testSelectionJeu) GetCachedCelestial(v wrapper.IntoCelestial) (wrapper.Celestial, error) {
	coord := v.(ogame.Coordinate)
	if coord.System < 10 {
		return testPlaneteID{id: ogame.CelestialID(coord.System)}, nil
	}
	return nil, nil
}

func TestOrionChoisitUnDepartCoche(t *testing.T) {
	j := &testSelectionJeu{}
	param := testSelection{texte: "1:2:3 ; 1:4:3 ; 1:500:3 ; 1:6:3 lune ; 1:2:3"}
	tache := New(t.TempDir(), param, func() Jeu { return j }, func() bool { return false })
	for i := 0; i < 10; i++ {
		require.Contains(t, []ogame.CelestialID{2, 4}, tache.choisirDepart(j))
	}
	tache.departEnCours = 4
	require.EqualValues(t, 4, tache.choisirDepart(j))
	param.texte = "1:2:3"
	tache.param = param
	require.EqualValues(t, 2, tache.choisirDepart(j))
	require.Zero(t, tache.departEnCours)
}

type autorisationsTest struct {
	testParam
	choix map[string]bool
}

func (p autorisationsTest) Booleen(_, cle string) bool {
	v, ok := p.choix[cle]
	if !ok && (strings.HasPrefix(cle, "livraisons_jce_") || strings.HasPrefix(cle, "livraisons_jcj_")) {
		return true
	}
	return v
}

func TestOrionAutorisations(t *testing.T) {
	p := autorisationsTest{testParam{true}, map[string]bool{"combats_jce": true, "combats_jcj": true, "livraisons_jcj": false}}
	j := &testJeu{}
	task := New(t.TempDir(), p, func() Jeu { return j }, func() bool { return false })
	passage := func() { t.Helper(); require.NoError(t, task.controler()) }
	passage()
	j.livraisons = []wrapper.OrionDelivery{{ID: 2, Name: "Livraison encore inconnue"}}
	passage()
	require.Empty(t, j.actions)
	p.choix["livraisons_jce"] = true
	passage()
	require.Equal(t, int64(2), j.activated)
	j.missions = []wrapper.OrionMission{{ID: 3, Name: "Autre libellé", CanSend: true}}
	p.choix["livraisons_jce"] = false
	passage()
	require.Equal(t, []string{"activation"}, j.actions)
	p.choix["livraisons_jce"] = true
	passage()
	p.choix["livraisons_jce"] = false
	j.missions[0].CanCollect = true
	passage()
	require.Equal(t, []string{"activation", "envoi", "retrait"}, j.actions)
}

func TestOrionLectureSansScan(t *testing.T) {
	j := &testJeu{livraisons: []wrapper.OrionDelivery{{Name: "Métal"}, {Name: "Métal "}, {Name: "Cristal"}}}
	task := New(t.TempDir(), testParam{}, func() Jeu { return j }, func() bool { return false })
	e := echo.New()
	task.Routes(e)
	req := httptest.NewRequest("POST", "/reglage/orion/livraisons?origine=1:2:3", nil)
	req.Header.Set("X-Bogam", "1")
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	require.Equal(t, 200, w.Code)
	require.JSONEq(t, `["Cristal","Métal"]`, w.Body.String())
	require.Empty(t, j.actions)
}

func TestOrionCatalogueSansScan(t *testing.T) {
	j := &testJeu{}
	task := New(t.TempDir(), testParam{}, func() Jeu { return j }, func() bool { return false })
	e := echo.New()
	task.Routes(e)
	req := httptest.NewRequest("POST", "/reglage/orion/missions?origine=1:2:3", nil)
	req.Header.Set("X-Bogam", "1")
	w := httptest.NewRecorder()
	e.ServeHTTP(w, req)
	require.Equal(t, 200, w.Code)
	require.JSONEq(t, `[{"nom":"Sauvetage","groupe":"combats_jce"}]`, w.Body.String())
	require.Empty(t, j.actions)
}

func (*testJeu) Distance(a, b ogame.Coordinate) int64 {
	return wrapper.Distance(a, b, 9, 499, 0, false, false)
}
func (*testJeu) CheckOrionMissionDeparture(ogame.CelestialID, wrapper.OrionDelivery, ogame.ShipsInfos) error {
	return nil
}

func TestOrionPrioriteDistance(t *testing.T) {
	j := &testSelectionJeu{}
	task := New(t.TempDir(), testSelection{texte: "1:2:3;1:4:3"}, func() Jeu { return j }, func() bool { return false })
	var essais []ogame.CelestialID
	cible := ogame.NewPlanetCoordinate(1, 5, 3)
	err := task.avecDepart(j, cible, func(id ogame.CelestialID) error {
		essais = append(essais, id)
		if id == 4 {
			return wrapper.ErrOrionDeparture
		}
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, []ogame.CelestialID{4, 2}, essais)
	require.EqualValues(t, 2, task.departEnCours)
	essais = nil
	require.Error(t, task.avecDepart(j, cible, func(id ogame.CelestialID) error { essais = append(essais, id); return ogame.ErrAllSlotsInUse }))
	require.Equal(t, []ogame.CelestialID{4}, essais)
}

func TestOrionRepriseDepuisAutrePlanete(t *testing.T) {
	j := &testSelectionJeu{}
	j.missions = []wrapper.OrionMission{{ID: 7, Origin: ogame.NewPlanetCoordinate(1, 4, 3)}}
	task := New(t.TempDir(), testSelection{testParam{true}, "1:2:3;1:4:3"}, func() Jeu { return j }, func() bool { return false })
	require.NoError(t, task.controler())
	require.EqualValues(t, 4, task.departEnCours)
	require.Empty(t, j.actions)
	j.missions[0].CanCollect = true
	require.NoError(t, task.controler())
	require.Equal(t, []string{"retrait"}, j.actions)
}

func TestOrionRetraitPlaneteAvantDepart(t *testing.T) {
	j := &testSelectionJeu{}
	param := testSelection{testParam{true}, "1:2:3;1:4:3"}
	task := New(t.TempDir(), &param, func() Jeu { return j }, func() bool { return false })
	autorise := task.autorisationDepart(j, 4, false, false, 0, ogame.ShipsInfos{})
	require.True(t, autorise("Cristal"))
	param.texte = "1:2:3"
	require.False(t, autorise("Cristal"))
}

func (j *testJeu) CollectTrackedOrionMission(origin ogame.CelestialID, id int64, pvp, defense bool, reserve func() int64, before func() error) (bool, error) {
	for _, m := range j.missions {
		if m.ID == id && m.PvP == pvp && m.CanCollect {
			if err := before(); err != nil {
				return false, err
			}
			j.retraitID = id
			j.actions = append(j.actions, "retrait")
			return j.erreurRetrait == nil, j.erreurRetrait
		}
	}
	return false, nil
}

type zeroSlots struct{ testParam }

func (zeroSlots) Entier(s, k string) int {
	if s == "slots" {
		return 0
	}
	return 1
}
func TestSlotsOrion(t *testing.T) {
	j := &testJeu{missions: []wrapper.OrionMission{{ID: 2, CanSend: true}}}
	tache := New(t.TempDir(), zeroSlots{testParam{true}}, func() Jeu { return j }, func() bool { return false })
	require.NoError(t, tache.controler())
	require.Empty(t, j.actions)
}

func TestOrionChoixJcJEtReprise(t *testing.T) {
	p := autorisationsTest{testParam{true}, map[string]bool{"livraisons_jcj": true}}
	j := &testJeu{livraisons: []wrapper.OrionDelivery{
		{ID: 1, Name: "Livraison précieuse"},
		{ID: 2, Name: "Livraison précieuse", PvP: true, Level: 552},
	}}
	dir := t.TempDir()
	nouveau := func() *Tache { return New(dir, p, func() Jeu { return j }, func() bool { return false }) }
	task := nouveau()
	require.NoError(t, task.controler())
	require.EqualValues(t, 2, j.activated)
	j.missions = []wrapper.OrionMission{{ID: 3, PvP: true, CanSend: true, LastWaveIn: 6964}}
	check := task.autorisationDepart(j, 1, true, false, 0, ogame.ShipsInfos{})
	p.choix["livraisons_jcj"] = false
	require.False(t, check("Livraison précieuse"))
	require.NoError(t, task.controler())
	require.Equal(t, []string{"activation"}, j.actions)
	p.choix["livraisons_jcj"] = true
	require.NoError(t, task.controler())
	require.Equal(t, []string{"activation", "envoi"}, j.actions)
	task = nouveau()
	s, err := task.lireRetour()
	require.NoError(t, err)
	require.NotNil(t, s)
	require.True(t, s.PvP)
	j.missions[0].CanCollect = true
	require.NoError(t, task.controlerRetour(j, *s, s.FinVagues.Add(time.Second)))
	require.EqualValues(t, 3, j.retraitID)
}

func (j *testJeu) GetOrionCandidates(ogame.CelestialID, bool) ([]wrapper.OrionDelivery, error) {
	return j.livraisons, nil
}

type paramDefense struct {
	autorisationsTest
	nombre int
}

func (p *paramDefense) Entier(section, cle string) int {
	if cle == "defense_traqueurs" {
		return p.nombre
	}
	return p.testParam.Entier(section, cle)
}

func TestOrionDefenseCycle(t *testing.T) {
	for _, incertain := range []bool{false, true} {
		p := &paramDefense{autorisationsTest: autorisationsTest{testParam{true}, map[string]bool{"combats_jce": true}}}
		j := &testJeu{livraisons: []wrapper.OrionDelivery{{Defense: true, Name: wrapper.OrionDefense, ID: 184733}}}
		dir := t.TempDir()
		nouveau := func() *Tache { return New(dir, p, func() Jeu { return j }, func() bool { return false }) }
		task := nouveau()
		require.NoError(t, task.controler())
		require.Empty(t, j.actions)
		p.nombre = 75
		require.NoError(t, task.controler())
		require.EqualValues(t, 184733, j.activated)
		j.missions = []wrapper.OrionMission{{Defense: true, ID: 33746180, Name: wrapper.OrionDefense, CanSend: true, LastWaveIn: 5084}}
		check := task.autorisationDepart(j, 1, false, true, 0, ogame.ShipsInfos{Battlecruiser: 75})
		require.True(t, check(wrapper.OrionDefense))
		require.False(t, check("Sauvetage"))
		p.nombre = 74
		require.False(t, check(wrapper.OrionDefense))
		if incertain {
			j.erreurEnvoi = wrapper.ErrOrionDispatchUnconfirmed
			require.ErrorIs(t, task.controler(), j.erreurEnvoi)
		} else {
			require.NoError(t, task.controler())
		}
		task = nouveau()
		require.NoError(t, task.controler())
		require.Equal(t, []string{"activation", "envoi"}, j.actions)
		s, e := task.lireRetour()
		require.NoError(t, e)
		require.NotNil(t, s)
		require.True(t, s.Defense)
		require.Equal(t, incertain, s.RelaisIncertain)
		if !incertain {
			j.missions[0].CanCollect = true
			require.NoError(t, task.controlerRetour(j, *s, s.FinVagues.Add(time.Second)))
			require.EqualValues(t, 33746180, j.retraitID)
		}
	}
}

type paramNavires struct {
	testParam
	valeurs map[string]int
}

func (p paramNavires) Entier(_, cle string) int   { return p.valeurs[cle] }
func (p paramNavires) Booleen(_, cle string) bool { return cle == "combats_jce" }

func TestOrionDefenseNavires(t *testing.T) {
	p := paramNavires{testParam{true}, map[string]int{}}
	task := Tache{param: p}
	require.False(t, task.combatActif(false))
	for _, v := range NaviresDefense(false) {
		require.True(t, v.ID.IsFlyableShip())
		p.valeurs[v.Cle] = int(v.ID)
		require.True(t, task.combatActif(false))
	}
	f := task.flotte(true, false)
	for _, ship := range ogame.Ships {
		id := ship.GetID()
		if id.IsFlyableShip() {
			require.EqualValues(t, id, f.ByID(id))
		} else {
			require.Zero(t, f.ByID(id))
		}
	}
	require.Empty(t, task.flotte(false, false))
}

type paramEmbuscade struct {
	paramNavires
	actifJcJ bool
}

func (p *paramEmbuscade) Booleen(_, cle string) bool { return cle == "combats_jcj" && p.actifJcJ }
func TestOrionEmbuscade(t *testing.T) {
	p := &paramEmbuscade{paramNavires{testParam{true}, map[string]int{"orion": 1, "defense_bataille": 50}}, true}
	j := &testJeu{livraisons: []wrapper.OrionDelivery{{Defense: true, Name: wrapper.OrionDefense, ID: 1}, {Defense: true, PvP: true, Name: wrapper.OrionAmbush, ID: 188150}}}
	task := New(t.TempDir(), p, func() Jeu { return j }, func() bool { return false })
	require.NoError(t, task.controler())
	require.Empty(t, j.actions)
	p.valeurs["jcj_defense_croiseurs"] = 23
	p.actifJcJ = false
	require.NoError(t, task.controler())
	require.Empty(t, j.actions)
	p.actifJcJ = true
	require.NoError(t, task.controler())
	require.EqualValues(t, 188150, j.activated)
	ships := task.flotte(true, true)
	require.Equal(t, ogame.ShipsInfos{Cruiser: 23}, ships)
	check := task.autorisationDepart(j, 1, true, true, 0, ships)
	require.True(t, check(wrapper.OrionAmbush))
	require.False(t, check(wrapper.OrionDefense))
	j.missions = []wrapper.OrionMission{{Defense: true, PvP: true, Name: wrapper.OrionAmbush, ID: 33746382, LastWaveIn: 5388, CanSend: true}}
	require.NoError(t, task.controler())
	s, e := task.lireRetour()
	require.NoError(t, e)
	require.NotNil(t, s)
	require.True(t, s.Defense && s.PvP)
	require.Equal(t, []string{"activation", "envoi"}, j.actions)
	p.actifJcJ = false
	require.False(t, check(wrapper.OrionAmbush))
}

func TestOrionFiltreRessources(t *testing.T) {
	p := autorisationsTest{testParam{true}, map[string]bool{
		"livraisons_jce": true, "livraisons_jcj": true,
		"livraisons_jce_metal": false, "livraisons_jcj_cristal": false,
	}}
	j := &testJeu{livraisons: []wrapper.OrionDelivery{
		{ID: 1, Resources: wrapper.OrionAllResources, PvP: true},
		{ID: 2, Resources: wrapper.OrionMetal},
		{ID: 3},
		{ID: 4, Resources: wrapper.OrionCrystal | wrapper.OrionDeuterium},
	}}
	task := New(t.TempDir(), p, func() Jeu { return j }, func() bool { return false })
	require.NoError(t, task.controler())
	require.EqualValues(t, 4, j.activated)
	require.True(t, task.autorise(true, false, wrapper.OrionMetal))
	require.False(t, task.autorise(true, false, wrapper.OrionCrystal))
	check := task.autorisationDepart(j, 1, false, false, j.livraisons[3].Resources, ogame.ShipsInfos{})
	require.True(t, check("Livraison"))
	p.choix["livraisons_jce_cristal"] = false
	require.False(t, check("Livraison"))
	m := wrapper.OrionMission{ID: 5, CanSend: true, LastWaveIn: 500, Resources: wrapper.OrionCrystal}
	j.missions = []wrapper.OrionMission{m}
	require.NoError(t, task.controler())
	require.NoError(t, task.relayer(j, suiviRetour{}, m))
	require.Equal(t, []string{"activation"}, j.actions)
	p.choix["livraisons_jce_deuterium"] = false
	p.choix["livraisons_jcj"] = false
	j.missions = nil
	require.NoError(t, task.controlerPassage(true))
	require.Equal(t, []string{"activation"}, j.actions)
}

type paramSommeil struct{ testParam }

func (p paramSommeil) Entier(section, cle string) int {
	if cle == "heures_avant_sommeil" {
		return 2
	}
	return p.testParam.Entier(section, cle)
}

func TestOrionAvantSommeil(t *testing.T) {
	j := &testJeu{}
	task := New(t.TempDir(), paramSommeil{testParam{true}}, func() Jeu { return j }, func() bool { return false })
	proche := true
	task.SommeilPrevu = func(d time.Duration) bool { require.Equal(t, 2*time.Hour, d); return proche }
	require.NoError(t, task.controlerPassage(true))
	j.livraisons = []wrapper.OrionDelivery{{ID: 1, Level: 5}}
	require.NoError(t, task.controler())
	j.missions = []wrapper.OrionMission{{ID: 2, CanSend: true}}
	require.NoError(t, task.controler())
	require.Empty(t, j.actions)
	j.missions = []wrapper.OrionMission{{ID: 2, CanCollect: true}}
	require.NoError(t, task.controler())
	require.Equal(t, []string{"retrait"}, j.actions)
	j.missions = nil
	j.livraisons = nil
	proche = false
	require.NoError(t, task.controler())
	require.Equal(t, []string{"retrait", "scan"}, j.actions)
	check := task.nouveauDepart(func(string) bool { return true })
	require.True(t, check(""))
	proche = true
	require.False(t, check(""))
}

type jeuSeuil struct {
	*testJeu
	proche bool
}

func (j *jeuSeuil) ScanOrion(id ogame.CelestialID, portee int, reserve func() int64) error {
	j.proche = true
	return j.testJeu.ScanOrion(id, portee, reserve)
}

func (j *jeuSeuil) SendOrionMission(id ogame.CelestialID, m wrapper.OrionMission, ships ogame.ShipsInfos, autorise func(string) bool) (ogame.Fleet, error) {
	if !autorise(m.Name) {
		return ogame.Fleet{}, wrapper.ErrOrionReserve
	}
	return j.testJeu.SendOrionMission(id, m, ships, autorise)
}

func TestOrionSeuilPendantScanEtRelais(t *testing.T) {
	j := &jeuSeuil{testJeu: &testJeu{}}
	task := New(t.TempDir(), paramSommeil{testParam{true}}, func() Jeu { return j }, func() bool { return false })
	task.SommeilPrevu = func(time.Duration) bool { return j.proche }
	require.NoError(t, task.controler())
	require.True(t, j.proche)
	require.Empty(t, j.actions)
	j.missions = []wrapper.OrionMission{{ID: 12345, HasFleet: true, Origin: ogame.NewPlanetCoordinate(6, 440, 14), LastWaveIn: 3600, CanSend: true}}
	require.NoError(t, task.controler())
	require.Equal(t, []string{"envoi"}, j.actions)
}

type paramSerie struct{ testParam }

func (p paramSerie) Entier(s, k string) int {
	if k == "intervalle_min" {
		return 2
	}
	if k == "intervalle_max" {
		return 4
	}
	return p.testParam.Entier(s, k)
}

func TestOrionSerie(t *testing.T) {
	j := &testJeu{}
	task := New(t.TempDir(), paramSerie{testParam{true}}, func() Jeu { return j }, func() bool { return false })
	for i := 1; i <= 3; i++ {
		avant := time.Now()
		require.NoError(t, task.controler())
		require.Len(t, j.actions, i)
		if i < 3 {
			require.False(t, task.prochainScan.Before(avant.Add(5*time.Second)))
			require.False(t, task.prochainScan.After(time.Now().Add(20*time.Second)))
			require.LessOrEqual(t, task.attente(), 20*time.Second)
			require.NoError(t, task.controlerPassage(true))
			require.Len(t, j.actions, i)
			task.prochainScan = time.Time{}
		} else {
			require.False(t, task.prochainScan.Before(avant.Add(2*time.Minute)))
			require.False(t, task.prochainScan.After(time.Now().Add(4*time.Minute)))
			require.Equal(t, 5*time.Second, task.attente())
		}
	}
	require.NoError(t, task.controler())
	require.Len(t, j.actions, 3)
	task.prochainScan = time.Time{}
	require.NoError(t, task.controler())
	require.Equal(t, 1, task.scansSerie)
	j.livraisons = []wrapper.OrionDelivery{{ID: 1, Level: 5}}
	require.NoError(t, task.controler())
	require.Zero(t, task.scansSerie)
	require.Equal(t, []string{"scan", "scan", "scan", "scan", "activation"}, j.actions)
}

type jeuSansReserve struct{ testJeu }

func (j *jeuSansReserve) ScanOrion(ogame.CelestialID, int, func() int64) error {
	return wrapper.ErrOrionReserve
}
func TestOrionSerieReserve(t *testing.T) {
	j := &jeuSansReserve{}
	task := New(t.TempDir(), paramSerie{testParam{true}}, func() Jeu { return j }, func() bool { return false })
	require.NoError(t, task.controler())
	require.Zero(t, task.scansSerie)
	require.Greater(t, time.Until(task.prochainScan), time.Minute)
	require.Empty(t, j.actions)
}
