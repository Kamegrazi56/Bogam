package jeu

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/wrapper"
	"github.com/labstack/echo/v4"
)

const serveurTest = "https://s123-fr.ogame.gameforge.com"

type fauxTx struct {
	wrapper.Prioritizable
	b *fauxBot
}

func (t fauxTx) GetPageContent(url.Values) ([]byte, error) {
	t.b.viaTx.Add(1)
	return []byte(`<html><body>manuel</body></html>`), nil
}
func (t fauxTx) PostPageContent(url.Values, url.Values) ([]byte, error) {
	t.b.viaTx.Add(1)
	return []byte(`{"ok":true}`), nil
}
func (t fauxTx) Done() { t.b.fini.Add(1) }

type fauxBot struct {
	page         string
	err          error
	viaTx, fini  atomic.Int32
	debuts       atomic.Int32
	derniereVals url.Values
}

func (f *fauxBot) ServerURL() string { return serveurTest }
func (f *fauxBot) GetPageContent(v url.Values) ([]byte, error) {
	f.derniereVals = v
	return []byte(f.page), f.err
}
func (f *fauxBot) PostPageContent(v, _ url.Values) ([]byte, error) {
	f.derniereVals = v
	return []byte(f.page), f.err
}
func (f *fauxBot) BeginNamed(string) wrapper.Prioritizable {
	f.debuts.Add(1)
	return fauxTx{b: f}
}

func nouveau(b *fauxBot) (*Manager, *echo.Echo) {
	m := New(func() Bot {
		if b == nil {
			return nil
		}
		return b
	})
	e := echo.New()
	m.Routes(e)
	return m, e
}

func appel(e *echo.Echo, methode, chemin, corps string, entetes map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(methode, chemin, strings.NewReader(corps))
	r.Host = "192.168.1.210:1020"
	for k, v := range entetes {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	e.ServeHTTP(w, r)
	return w
}

func TestReecrireTroisEcritures(t *testing.T) {
	src := serveurTest + ` ` + strings.ReplaceAll(serveurTest, "/", `\/`) + ` ` + strings.ReplaceAll(serveurTest, "/", `\\\/`)
	got := string(reecrire([]byte(src), serveurTest, "http://h:1020"))
	if strings.Contains(got, "gameforge") || strings.Count(got, "h:1020") != 3 {
		t.Fatalf("adresse du serveur non remplacée : %s", got)
	}
	if string(reecrire([]byte("x"), "", "http://h")) != "x" {
		t.Error("serveur vide : la page doit rester telle quelle")
	}
}

func TestOrigine(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.Host = "bogam.exemple:1020"
	if o := origine(r); o != "http://bogam.exemple:1020" {
		t.Fatalf("origine = %q", o)
	}
	r.Header.Set("X-Forwarded-Proto", "https")
	if o := origine(r); o != "https://bogam.exemple:1020" {
		t.Fatalf("origine derrière un relais = %q", o)
	}
	r.Header.Set("X-Forwarded-Proto", "javascript")
	if o := origine(r); o != "http://bogam.exemple:1020" {
		t.Fatalf("schéma inconnu accepté : %q", o)
	}
}

func TestRelaisPagePleine(t *testing.T) {
	b := &fauxBot{page: `<html><head><script src="` + serveurTest + `/cdn/x.js"></script></head><body>jeu <script src="https://consent.gameforge.com/cookiebanner.js"></script></body></html>`}
	_, e := nouveau(b)
	w := appel(e, "GET", "/game/index.php?page=ingame&component=fleetdispatch&cp=5", "", nil)
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("code %d type %q", w.Code, w.Header().Get("Content-Type"))
	}
	s := w.Body.String()
	if strings.Contains(s, "gameforge.com/cookiebanner") || strings.Contains(s, serveurTest) {
		t.Errorf("adresse du serveur ou bandeau encore présents : %s", s)
	}
	if !strings.Contains(s, "http://192.168.1.210:1020/cdn/x.js") || !strings.Contains(s, retourJeuJS) || !strings.HasSuffix(s, "</body></html>") {
		t.Errorf("page mal réécrite : %s", s)
	}
	if b.derniereVals.Get("component") != "fleetdispatch" || b.derniereVals.Get("cp") != "5" {
		t.Errorf("paramètres non transmis : %v", b.derniereVals)
	}
}

func TestRelaisSansParametresOuvreLaVueGenerale(t *testing.T) {
	b := &fauxBot{page: "x"}
	_, e := nouveau(b)
	appel(e, "GET", "/game/index.php", "", nil)
	if b.derniereVals.Get("page") != "ingame" || b.derniereVals.Get("component") != "overview" {
		t.Fatalf("vue par défaut : %v", b.derniereVals)
	}
}

func TestRelaisReponseAjaxResteEnTexte(t *testing.T) {
	b := &fauxBot{page: `{"a":1}`}
	_, e := nouveau(b)
	w := appel(e, "POST", "/game/index.php?page=ingame&component=chat&asJson=1", "a=1", map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	// Le jeu décode lui-même ses données : elles doivent arriver en « texte », jamais déclarées en JSON.
	if !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") || w.Body.String() != `{"a":1}` {
		t.Fatalf("réponse de données altérée : %q %q", w.Header().Get("Content-Type"), w.Body.String())
	}
	b.page = `<div>fragment ` + serveurTest + `</div>`
	w = appel(e, "GET", "/game/index.php?page=ingame&component=eventlist&ajax=1", "", nil)
	if strings.Contains(w.Body.String(), retourJeuJS) || !strings.Contains(w.Body.String(), "http://192.168.1.210:1020") {
		t.Errorf("fragment Ajax : redirection ajoutée ou adresse non réécrite : %s", w.Body.String())
	}
}

func TestRelaisBloqueLaDeconnexion(t *testing.T) {
	b := &fauxBot{page: "x"}
	_, e := nouveau(b)
	w := appel(e, "GET", "/game/index.php?page=logout", "", nil)
	if w.Code != http.StatusForbidden || b.derniereVals != nil {
		t.Fatalf("la déconnexion aurait fermé la session du robot : code %d vals %v", w.Code, b.derniereVals)
	}
}

func TestRelaisErreurEtRobotAbsent(t *testing.T) {
	b := &fauxBot{err: errors.New("secret-interne")}
	_, e := nouveau(b)
	w := appel(e, "GET", "/game/index.php", "", nil)
	if w.Code != http.StatusBadGateway || strings.Contains(w.Body.String(), "secret-interne") {
		t.Fatalf("erreur : code %d corps %q", w.Code, w.Body.String())
	}
	_, e = nouveau(nil)
	if w := appel(e, "GET", "/game/index.php", "", nil); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("robot absent : code %d", w.Code)
	}
}

func TestModeManuel(t *testing.T) {
	b := &fauxBot{page: `<html><body>normal</body></html>`}
	m, e := nouveau(b)
	if w := appel(e, "POST", "/jeu/api/manuel", `{"actif":true}`, nil); w.Code != http.StatusForbidden || m.Actif() {
		t.Fatalf("action sans en-tête X-Bogam acceptée : %d", w.Code)
	}
	h := map[string]string{"X-Bogam": "1"}
	if w := appel(e, "POST", "/jeu/api/manuel", `{"actif":true}`, h); w.Code != 200 || !m.Actif() || b.debuts.Load() != 1 {
		t.Fatalf("activation : code %d actif %v débuts %d", w.Code, m.Actif(), b.debuts.Load())
	}
	appel(e, "POST", "/jeu/api/manuel", `{"actif":true}`, h)
	if b.debuts.Load() != 1 {
		t.Fatal("une seconde transaction a été ouverte")
	}
	w := appel(e, "GET", "/game/index.php?page=ingame&component=overview", "", nil)
	if !strings.Contains(w.Body.String(), "manuel") || b.viaTx.Load() != 1 || !m.Actif() {
		t.Fatalf("la page doit passer par la transaction : %s", w.Body.String())
	}
	if w := appel(e, "POST", "/jeu/api/manuel", `{"actif":false}`, h); w.Code != 200 || m.Actif() || b.fini.Load() != 1 {
		t.Fatalf("arrêt : code %d actif %v fini %d", w.Code, m.Actif(), b.fini.Load())
	}
	m.Desactiver()
	if b.fini.Load() != 1 {
		t.Fatal("la transaction a été terminée deux fois")
	}
}

func TestModeManuelS_eteintSeul(t *testing.T) {
	b := &fauxBot{page: "x"}
	m, _ := nouveau(b)
	m.delai = 80 * time.Millisecond
	if !m.Activer() {
		t.Fatal("activation refusée")
	}
	time.Sleep(40 * time.Millisecond)
	if _, err := m.demander(b, false, url.Values{}, nil); err != nil { // une action repousse l'arrêt
		t.Fatal(err)
	}
	time.Sleep(60 * time.Millisecond)
	if !m.Actif() {
		t.Fatal("éteint trop tôt malgré une action")
	}
	time.Sleep(120 * time.Millisecond)
	if m.Actif() || b.fini.Load() != 1 {
		t.Fatalf("le mode manuel doit s'éteindre seul : actif %v fini %d", m.Actif(), b.fini.Load())
	}
}

func TestModeManuelSansRobot(t *testing.T) {
	m, e := nouveau(nil)
	if m.Activer() {
		t.Fatal("mode manuel allumé sans robot")
	}
	w := appel(e, "POST", "/jeu/api/manuel", `{"actif":true}`, map[string]string{"X-Bogam": "1"})
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("code %d", w.Code)
	}
	if w := appel(e, "GET", "/jeu/api", "", nil); !strings.Contains(w.Body.String(), `"connecte":false`) {
		t.Fatalf("état : %s", w.Body.String())
	}
}

func TestPageJeuAfficheLeJeuDansLaPage(t *testing.T) {
	_, e := nouveau(&fauxBot{})
	w := appel(e, "GET", "/jeu", "", nil)
	s := w.Body.String()
	if w.Code != 200 || !strings.Contains(s, `href="/jeu" class="cur"`) {
		t.Fatalf("page Jeu : %d", w.Code)
	}
	if !strings.Contains(s, `<iframe id="jeu"`) || !strings.Contains(s, "/game/index.php?page=ingame&component=overview") {
		t.Error("le jeu doit s'afficher dans un cadre de la page")
	}
	if strings.Contains(s, `target="_blank"`) || strings.Contains(s, "Ouvrir le jeu") {
		t.Error("la page ne doit plus ouvrir le jeu dans un nouvel onglet")
	}
}

func TestRetourJeuHorsDuCadre(t *testing.T) {
	_, e := nouveau(&fauxBot{page: `<html><body>jeu</body></html>`})
	w := appel(e, "GET", "/game/index.php", "", nil)
	s := w.Body.String()
	if !strings.Contains(s, "if (window.top === window.self)") || !strings.Contains(s, "window.location.replace('/jeu'") {
		t.Fatal("seule la page ouverte hors du cadre doit revenir dans Bogam")
	}
	if !strings.Contains(string(pageHTML), `<button id="manuel"`) {
		t.Fatal("le mode manuel doit rester accessible dans Bogam")
	}
}

// botVerrouille imite le robot : la file normale attend que la transaction du mode manuel soit finie.
type botVerrouille struct {
	fauxBot
	debut chan struct{} // fermé quand le mode manuel a pris la main sur le robot
	fin   chan struct{} // fermé quand le mode manuel l'a rendue
}

func (f *botVerrouille) GetPageContent(url.Values) ([]byte, error) {
	<-f.debut
	<-f.fin
	return []byte(`<html><body>jeu</body></html>`), nil
}
func (f *botVerrouille) BeginNamed(string) wrapper.Prioritizable {
	close(f.debut)
	return fauxTx{b: &f.fauxBot}
}

// Régression (GRAZI-140) : une page demandée pendant l'allumage du mode manuel attend le robot, et
// l'allumage ne doit pas attendre cette page (blocage mutuel : robot et pages de Bogam figés).
func TestModeManuelSansBlocageAvecUnePageEnAttente(t *testing.T) {
	b := &botVerrouille{debut: make(chan struct{}), fin: make(chan struct{})}
	m, e := nouveau(&b.fauxBot)
	m.bot = func() Bot { return b }
	fini := make(chan struct{})
	go func() { appel(e, "GET", "/game/index.php?page=ingame&component=overview", "", nil); close(fini) }()
	time.Sleep(50 * time.Millisecond) // la page attend le robot
	allume := make(chan bool)
	go func() { allume <- m.Activer() }()
	select {
	case ok := <-allume:
		if !ok {
			t.Fatal("mode manuel refusé")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocage : l'allumage du mode manuel attend la page en cours")
	}
	statut := make(chan int)
	go func() { statut <- appel(e, "GET", "/jeu/api", "", nil).Code }()
	select {
	case <-statut:
	case <-time.After(2 * time.Second):
		t.Fatal("blocage : /jeu/api ne répond plus")
	}
	m.Desactiver()
	close(b.fin)
	select {
	case <-fini:
	case <-time.After(2 * time.Second):
		t.Fatal("la page en attente ne reçoit jamais de réponse")
	}
}

// Une demande encore en cours dans la transaction : elle n'est rendue au robot qu'à la fin de la demande.
func TestModeManuelRendEnFinDeDemande(t *testing.T) {
	b := &fauxBot{}
	m, _ := nouveau(b)
	m.Activer()
	m.mu.Lock()
	s := m.sess
	s.n++ // une demande utilise la transaction
	m.mu.Unlock()
	m.Desactiver()
	if b.fini.Load() != 0 {
		t.Fatal("transaction rendue alors qu'une demande s'en sert encore")
	}
	m.mu.Lock()
	s.n--
	s.finir()
	m.mu.Unlock()
	if b.fini.Load() != 1 {
		t.Fatalf("transaction non rendue à la fin de la demande (%d)", b.fini.Load())
	}
}
