package ecran

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gorilla/websocket"
)

// faux navigateur : répond « ok » à toute commande et note les commandes reçues.
type fauxNavigateur struct {
	mu        sync.Mutex
	commandes []string
}

func (f *fauxNavigateur) vues() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.commandes...)
}

func (f *fauxNavigateur) demarrer(t *testing.T) *cdp {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		for {
			var m struct {
				ID     int64  `json:"id"`
				Method string `json:"method"`
			}
			if ws.ReadJSON(&m) != nil {
				return
			}
			f.mu.Lock()
			f.commandes = append(f.commandes, m.Method)
			f.mu.Unlock()
			_ = ws.WriteJSON(map[string]any{"id": m.ID, "result": map[string]any{}})
		}
	}))
	t.Cleanup(srv.Close)
	c, err := ouvrirCDP(context.Background(), "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.fermer)
	return c
}

func TestVueEteinteParDefautEtMemorisee(t *testing.T) {
	dir := t.TempDir()
	m := New(dir, nil)
	if m.VueAllumee() || m.statut().Vue {
		t.Fatal("la vue doit être éteinte par défaut")
	}
	if err := m.ChangerVue(true); err != nil {
		t.Fatal(err)
	}
	if !New(dir, nil).VueAllumee() {
		t.Error("le choix « vue allumée » doit survivre à un redémarrage")
	}
	if err := m.ChangerVue(false); err != nil {
		t.Fatal(err)
	}
	if New(dir, nil).VueAllumee() {
		t.Error("le choix « vue éteinte » doit survivre à un redémarrage")
	}
	if err := os.WriteFile(filepath.Join(dir, "ecran.json"), []byte("pas du json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if New(dir, nil).VueAllumee() {
		t.Error("un fichier illisible doit donner la vue éteinte")
	}
}

func TestChangerVueArreteEtRelanceLesImages(t *testing.T) {
	f := &fauxNavigateur{}
	m := New(t.TempDir(), nil)
	m.cdp = f.demarrer(t)
	if ch, _ := m.abonner(); ch != nil {
		t.Fatal("vue éteinte : aucune page ne doit recevoir d'images")
	}
	if err := m.ChangerVue(true); err != nil {
		t.Fatal(err)
	}
	ch, _ := m.abonner()
	if ch == nil {
		t.Fatal("vue allumée : le flux doit être accepté")
	}
	if err := m.ChangerVue(false); err != nil {
		t.Fatal(err)
	}
	if _, ouvert := <-ch; ouvert {
		t.Error("les pages ouvertes doivent être déconnectées quand la vue est éteinte")
	}
	if ch, _ := m.abonner(); ch != nil {
		t.Error("vue éteinte : le flux doit être refusé")
	}
	cmds := strings.Join(f.vues(), ",")
	if cmds != "Page.startScreencast,Page.stopScreencast" {
		t.Fatalf("commandes envoyées au navigateur : %s", cmds)
	}
	m.cdp = nil // rien à fermer : le faux navigateur n'a pas de processus
}

func TestRouteVue(t *testing.T) {
	m, e := serveur(t, nil)
	post := func(corps string, entete bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/ecran/api/vue", strings.NewReader(corps))
		if entete {
			r.Header.Set("X-Bogam", "1")
		}
		w := httptest.NewRecorder()
		e.ServeHTTP(w, r)
		return w
	}
	if w := post(`{"vue":true}`, false); w.Code != http.StatusForbidden || m.VueAllumee() {
		t.Fatalf("sans en-tête : %d", w.Code)
	}
	if w := post(`pas du json`, true); w.Code != http.StatusBadRequest {
		t.Fatalf("corps illisible : %d", w.Code)
	}
	w := post(`{"vue":true}`, true)
	var s statut
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &s) != nil || !s.Vue || !m.VueAllumee() {
		t.Fatalf("allumer : %d %s", w.Code, w.Body.String())
	}
	if w := post(`{"vue":false}`, true); w.Code != http.StatusOK || m.VueAllumee() {
		t.Fatalf("éteindre : %d", w.Code)
	}
}

func TestSessionEnregistreeSansProfil(t *testing.T) {
	m := New(t.TempDir(), nil)
	if m.ProfilExiste() {
		t.Fatal("aucun profil au départ")
	}
	if _, err := m.SessionEnregistree(context.Background()); err == nil {
		t.Fatal("sans profil, il n'y a pas de session à reprendre")
	}
	if m.Actif() {
		t.Error("le navigateur ne doit pas être ouvert pour rien")
	}
}

func TestSessionEnregistreeNavigateurIntrouvable(t *testing.T) {
	m := New(t.TempDir(), nil)
	if err := os.MkdirAll(m.dossier, 0o700); err != nil {
		t.Fatal(err)
	}
	m.binaire = "/inexistant/chromium"
	if _, err := m.SessionEnregistree(context.Background()); err == nil {
		t.Fatal("un navigateur introuvable doit donner une erreur (le robot passera au mot de passe)")
	}
}
