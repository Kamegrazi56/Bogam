package ecran

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
)

func TestSaisieSouris(t *testing.T) {
	m, p, ok := saisie{T: "mouse", Type: "mousePressed", X: 5000, Y: -3, Button: "left", Clics: 1}.versCommande()
	if !ok || m != "Input.dispatchMouseEvent" || p["x"].(float64) != largeur || p["y"].(float64) != 0 {
		t.Fatalf("coordonnées non bornées : %v %v %v", m, p, ok)
	}
	if _, _, ok := (saisie{T: "mouse", Type: "autre", Button: "left"}).versCommande(); ok {
		t.Error("type de souris inconnu accepté")
	}
	if _, _, ok := (saisie{T: "mouse", Type: "mousePressed", Button: "x"}).versCommande(); ok {
		t.Error("bouton inconnu accepté")
	}
}

func TestSaisieClavier(t *testing.T) {
	_, p, ok := saisie{T: "key", Type: "keyDown", Key: "a", Code: "KeyA"}.versCommande()
	if !ok || p["type"] != "keyDown" || p["text"] != "a" || p["windowsVirtualKeyCode"] != int('A') {
		t.Fatalf("lettre : %v", p)
	}
	_, p, _ = saisie{T: "key", Type: "keyDown", Key: "Enter", Code: "Enter"}.versCommande()
	if p["text"] != "\r" || p["windowsVirtualKeyCode"] != 13 {
		t.Fatalf("entrée : %v", p)
	}
	_, p, _ = saisie{T: "key", Type: "keyDown", Key: "Backspace"}.versCommande()
	if p["type"] != "rawKeyDown" || p["text"] != nil || p["windowsVirtualKeyCode"] != 8 {
		t.Fatalf("effacer : %v", p)
	}
	_, p, _ = saisie{T: "key", Type: "keyDown", Key: "a", Mods: 2}.versCommande()
	if p["text"] != nil || p["commands"] == nil {
		t.Fatalf("Ctrl+A : %v", p)
	}
	_, p, _ = saisie{T: "key", Type: "keyUp", Key: "a"}.versCommande()
	if p["type"] != "keyUp" {
		t.Fatalf("relâcher : %v", p)
	}
	if _, _, ok := (saisie{T: "key", Type: "keyDown"}).versCommande(); ok {
		t.Error("touche vide acceptée")
	}
}

func TestCollage(t *testing.T) {
	m, p, ok := saisie{T: "paste", Text: "bonjour"}.versCommande()
	if !ok || m != "Input.insertText" || p["text"] != "bonjour" {
		t.Fatal("collage refusé")
	}
	if _, _, ok := (saisie{T: "paste", Text: strings.Repeat("x", 5000)}).versCommande(); ok {
		t.Error("collage trop long accepté")
	}
	if _, ok := decoderSaisie([]byte("pas du json")); ok {
		t.Error("message illisible accepté")
	}
}

func serveur(t *testing.T, reprise Reprise) (*Manager, *echo.Echo) {
	m := New(t.TempDir(), reprise)
	e := echo.New()
	m.Routes(e)
	return m, e
}

func TestActionsExigentEnTete(t *testing.T) {
	_, e := serveur(t, func(string) error { return nil })
	for _, chemin := range []string{"/ecran/api/demarrer", "/ecran/api/arreter", "/ecran/api/reprendre"} {
		w := httptest.NewRecorder()
		e.ServeHTTP(w, httptest.NewRequest("POST", chemin, nil))
		if w.Code != http.StatusForbidden {
			t.Errorf("%s sans en-tête : %d", chemin, w.Code)
		}
	}
}

func TestReprendreSansNavigateur(t *testing.T) {
	appele := false
	_, e := serveur(t, func(string) error { appele = true; return nil })
	r := httptest.NewRequest("POST", "/ecran/api/reprendre", nil)
	r.Header.Set("X-Bogam", "1")
	w := httptest.NewRecorder()
	e.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest || appele {
		t.Fatalf("code %d, appelé=%v", w.Code, appele)
	}
}

func TestFluxRefuseSiFerme(t *testing.T) {
	_, e := serveur(t, nil)
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest("GET", "/ecran/flux", nil))
	if w.Code != http.StatusConflict {
		t.Fatalf("code %d", w.Code)
	}
}

func TestChromiumIntrouvable(t *testing.T) {
	m, _ := serveur(t, nil)
	m.binaire = "/inexistant/chromium"
	if err := m.Demarrer(); err == nil || m.Actif() {
		t.Fatal("devrait échouer proprement")
	}
	if m.statut().Erreur == "" {
		t.Error("l'erreur devrait être affichée")
	}
}

// Essai avec un vrai Chromium : BOGAM_TEST_CHROMIUM=/chemin/vers/chrome
func TestAvecVraiNavigateur(t *testing.T) {
	bin := os.Getenv("BOGAM_TEST_CHROMIUM")
	if bin == "" {
		t.Skip("BOGAM_TEST_CHROMIUM non défini")
	}
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Set-Cookie", "gf-token-production=abc123; Path=/")
		w.Write([]byte(`<html><body style="background:#fa0"><input id=i autofocus style="position:absolute;left:100px;top:100px;width:300px;height:40px"><button id=b style="position:absolute;left:100px;top:200px" onclick="document.title='clic'">ok</button></body></html>`))
	}))
	defer page.Close()
	m, e := serveur(t, nil)
	m.binaire = bin
	m.urlDepart = page.URL
	if err := m.ChangerVue(true); err != nil { // la vue est éteinte par défaut : sans elle, aucune image
		t.Fatal(err)
	}
	if err := m.Demarrer(); err != nil {
		t.Fatal(err)
	}
	defer m.Arreter()
	srv := httptest.NewServer(e)
	defer srv.Close()
	hdr := http.Header{"Origin": {srv.URL}}
	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ecran/flux", hdr)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	ws.SetReadDeadline(time.Now().Add(15 * time.Second))
	_, img, err := ws.ReadMessage()
	if err != nil || len(img) < 500 || img[0] != 0xFF || img[1] != 0xD8 {
		t.Fatalf("pas d'image JPEG reçue (%d octets, %v)", len(img), err)
	}
	// un clic dans le champ, puis de la frappe : doit apparaître dans la page
	ws.WriteJSON(map[string]any{"t": "mouse", "type": "mousePressed", "x": 150, "y": 120, "button": "left", "clicks": 1})
	ws.WriteJSON(map[string]any{"t": "mouse", "type": "mouseReleased", "x": 150, "y": 120, "button": "left", "clicks": 1})
	for _, k := range "hi" {
		ws.WriteJSON(map[string]any{"t": "key", "type": "keyDown", "key": string(k), "code": "Key" + strings.ToUpper(string(k))})
		ws.WriteJSON(map[string]any{"t": "key", "type": "keyUp", "key": string(k), "code": "Key" + strings.ToUpper(string(k))})
	}
	ws.WriteJSON(map[string]any{"t": "paste", "text": "!"})
	var val string
	for i := 0; i < 30 && val != "hi!"; i++ {
		time.Sleep(200 * time.Millisecond)
		r, err := m.cdp.appeler("Runtime.evaluate", map[string]any{"expression": "document.getElementById('i').value", "returnByValue": true})
		if err == nil {
			val = string(r)
		}
		if strings.Contains(val, `"hi!"`) {
			val = "hi!"
		}
	}
	if val != "hi!" {
		t.Fatalf("frappe non reçue : %s", val)
	}
	// le jeton est trouvé dans les cookies (domaine de test : refusé car pas gameforge.com)
	if _, err := m.Jeton(); err == nil {
		t.Error("un cookie hors gameforge.com ne doit pas être pris")
	}
	// mauvaise origine refusée
	if _, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/ecran/flux", http.Header{"Origin": {"http://evil.example"}}); err == nil {
		t.Error("origine étrangère acceptée")
	}
	m.Arreter()
	if m.Actif() {
		t.Error("devrait être fermé")
	}
}

func TestChoisirJeton(t *testing.T) {
	cs := []cookie{
		{"gf-token-production", "pirate", "gameforge.com.evil.example"},
		{"gf-token-production", "faux", "evilgameforge.com"},
		{"autre", "x", ".gameforge.com"},
		{"gf-token-production", "bon", ".gameforge.com"},
	}
	if j := choisirJeton(cs); j != "bon" {
		t.Fatalf("jeton retenu : %q", j)
	}
	if choisirJeton(cs[:3]) != "" {
		t.Error("aucun jeton valide, rien ne devrait être retenu")
	}
}
