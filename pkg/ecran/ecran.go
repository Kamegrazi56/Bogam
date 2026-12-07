// Package ecran : onglet « Écran » de Bogam. Un Chromium sans fenêtre tourne dans le conteneur ;
// ses images sont envoyées en continu à la page (WebSocket) et les clics, la molette et le clavier
// faits sur l'image sont rejoués dans ce navigateur. Sert à passer un captcha ou à se connecter à la main.
// Le profil du navigateur est gardé dans le dossier de données : la connexion survit au redémarrage.
package ecran

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
)

const (
	urlLobby     = "https://lobby.ogame.gameforge.com/"
	nomCookieJWT = "gf-token-production"
)

// Reprise est appelée avec le jeton de session trouvé dans le navigateur.
// Elle ne doit jamais écrire ce jeton dans un journal ni dans un message d'erreur.
type Reprise func(jeton string) error

// Manager pilote le navigateur.
type Manager struct {
	dossier   string
	binaire   string
	urlDepart string // adresse ouverte au démarrage (le lobby ; change seulement dans les tests)
	reprise   Reprise
	mu        sync.Mutex
	cmd       *exec.Cmd
	cdp       *cdp
	erreur    string
	cp        atomic.Pointer[cdp] // le même navigateur, lisible sans verrou (utilisé par la réception des images)
	fm        sync.Mutex          // protège derniere et abonnes ; ne jamais attendre le navigateur en le tenant
	derniere  []byte
	abonnes   map[chan []byte]struct{}
	vue       bool          // la vue en direct est allumée (images envoyées) ; éteinte par défaut pour ménager le serveur
	fichier   string        // où la vue est mémorisée (ecran.json, dans le dossier de données)
	fini      chan struct{} // fermé quand le processus du navigateur en cours s'est arrêté
	gpuMode   string        // auto, nvidia, intel ou logiciel (réglage BOGAM_GPU)
	gpu       etatGPU       // carte retenue au dernier lancement
}

// New crée le gestionnaire. dataDir : dossier de données ; reprise peut être nil.
func New(dataDir string, reprise Reprise) *Manager {
	bin := os.Getenv("BOGAM_CHROMIUM")
	if bin == "" {
		bin = "chromium"
	}
	m := &Manager{dossier: filepath.Join(dataDir, "navigateur"), binaire: bin, urlDepart: urlLobby, reprise: reprise,
		abonnes: map[chan []byte]struct{}{}, fichier: filepath.Join(dataDir, "ecran.json"),
		gpuMode: modeGPU(os.Getenv("BOGAM_GPU"))}
	m.vue = lireVue(m.fichier)
	return m
}

// lireVue lit la vue mémorisée ; absente ou illisible = éteinte.
func lireVue(chemin string) bool {
	b, err := os.ReadFile(chemin)
	if err != nil {
		return false
	}
	var v struct {
		Vue bool `json:"vue"`
	}
	return json.Unmarshal(b, &v) == nil && v.Vue
}

func ecrireVue(chemin string, vue bool) error {
	if err := os.MkdirAll(filepath.Dir(chemin), 0o700); err != nil {
		return err
	}
	b, _ := json.Marshal(map[string]bool{"vue": vue})
	tmp := chemin + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, chemin)
}

// VueAllumee dit si la vue en direct est allumée.
func (m *Manager) VueAllumee() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.vue
}

// ChangerVue allume ou éteint la vue en direct et s'en souvient. Éteinte, le navigateur n'envoie plus
// aucune image (c'est la partie qui coûte le plus au serveur) et les pages ouvertes sont déconnectées.
// Le navigateur lui-même n'est ni ouvert ni fermé : la session du bot n'en dépend pas.
func (m *Manager) ChangerVue(allumee bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ecrireVue(m.fichier, allumee); err != nil {
		return errors.New("Impossible d'enregistrer ce choix dans le dossier de données.")
	}
	m.vue = allumee
	if m.cdp == nil {
		return nil
	}
	if allumee {
		return m.lancerImagesLocked(m.cdp)
	}
	_, _ = m.cdp.appeler("Page.stopScreencast", map[string]any{})
	m.fm.Lock()
	defer m.fm.Unlock()
	m.derniere = nil
	for ch := range m.abonnes {
		close(ch)
		delete(m.abonnes, ch)
	}
	return nil
}

func (m *Manager) lancerImagesLocked(c *cdp) error {
	_, err := c.appeler("Page.startScreencast", map[string]any{"format": "jpeg", "quality": 60, "maxWidth": largeur, "maxHeight": hauteur, "everyNthFrame": 1})
	return err
}

// Actif indique si le navigateur est ouvert.
func (m *Manager) Actif() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cdp != nil
}

func portLibre() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// Demarrer ouvre le navigateur sur le lobby Ogame (sans effet s'il est déjà ouvert).
func (m *Manager) Demarrer() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cdp != nil {
		return nil
	}
	m.erreur = ""
	if err := m.demarrerLocked(); err != nil {
		m.erreur = err.Error()
		m.nettoyerLocked()
		return err
	}
	return nil
}

func (m *Manager) demarrerLocked() error {
	if err := os.MkdirAll(m.dossier, 0o700); err != nil {
		return errors.New("Impossible de créer le dossier du navigateur dans le dossier de données.")
	}
	for _, f := range []string{"SingletonLock", "SingletonCookie", "SingletonSocket"} { // restes d'un arrêt brutal
		_ = os.Remove(filepath.Join(m.dossier, f))
	}
	liste := candidats(m.gpuMode, nvidiaAttendue(), intelPossible())
	etat := etatGPU{}
	for i, c := range liste {
		carte, err := m.lancerCandidatLocked(c)
		if err == nil {
			etat.Mode, etat.Carte, etat.Libelle = c.nom, carte, libelles[c.nom]
			m.gpu = etat
			break
		}
		if i == len(liste)-1 { // le processeur lui-même échoue : rien d'autre à essayer
			m.gpu = etatGPU{Erreurs: etat.Erreurs}
			return err
		}
		etat.Erreurs = append(etat.Erreurs, erreurCandidat(c, err.Error()))
		m.nettoyerLocked()
		if c.nom == modeNvidia && i+1 < len(liste) && liste[i+1].nom != modeNvidia {
			if d := diagnosticNvidia(); d != "" {
				etat.Erreurs = append(etat.Erreurs, "NVIDIA : "+d)
			}
		}
	}
	m.gpu.Erreurs = erreursUtiles(m.gpu)
	return m.preparer(m.cdp)
}

// lancerCandidatLocked ouvre le navigateur avec un candidat et vérifie la carte réellement utilisée.
// Rend la carte annoncée par le navigateur. Une erreur de lancement du programme lui-même (introuvable) n'est pas
// propre à une carte : elle est rendue telle quelle.
func (m *Manager) lancerCandidatLocked(c candidat) (string, error) {
	port, err := portLibre()
	if err != nil {
		return "", errors.New("Aucun port libre pour le navigateur.")
	}
	cmd := newCmd(m.binaire, c, port, m.dossier)
	if err := cmd.Start(); err != nil {
		return "", errors.New("Chromium ne démarre pas : " + err.Error())
	}
	m.cmd = cmd
	fini := make(chan struct{})
	m.fini = fini
	go func() { // le navigateur s'est arrêté (fermé, planté) : on remet tout à zéro
		_ = cmd.Wait()
		close(fini)
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.cmd == cmd {
			m.nettoyerLocked()
		}
	}()
	wsURL, err := attendrePage(port)
	if err != nil {
		return "", err
	}
	cn, err := ouvrirCDP(context.Background(), wsURL, m.evenement)
	if err != nil {
		return "", errors.New("Connexion au navigateur impossible.")
	}
	m.cdp = cn
	m.cp.Store(cn)
	if c.nom == modeLogiciel {
		return carteAnnoncee(cn), nil
	}
	carte := carteAnnoncee(cn)
	if !carteValide(c, carte) {
		if carte == "" {
			carte = "aucune carte annoncée"
		}
		return "", fmt.Errorf("le navigateur n'utilise pas cette carte (il annonce « %s »)", carte)
	}
	return carte, nil
}

// attendrePage attend que le navigateur propose une page, et rend son adresse de pilotage.
func attendrePage(port int) (string, error) {
	cl := &http.Client{Timeout: 2 * time.Second}
	fin := time.Now().Add(20 * time.Second)
	for time.Now().Before(fin) {
		r, err := cl.Get(fmt.Sprintf("http://127.0.0.1:%d/json/list", port))
		if err == nil {
			var cibles []struct {
				Type string `json:"type"`
				WS   string `json:"webSocketDebuggerUrl"`
			}
			b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
			r.Body.Close()
			if json.Unmarshal(b, &cibles) == nil {
				for _, c := range cibles {
					if c.Type == "page" && c.WS != "" {
						return c.WS, nil
					}
				}
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return "", errors.New("Le navigateur n'a pas répondu à temps.")
}

func (m *Manager) preparer(c *cdp) error {
	if v, err := c.appeler("Browser.getVersion", map[string]any{}); err == nil {
		var info struct {
			UserAgent string `json:"userAgent"`
		}
		if json.Unmarshal(v, &info) == nil && info.UserAgent != "" { // un navigateur normal, pas « HeadlessChrome »
			_, _ = c.appeler("Emulation.setUserAgentOverride", map[string]any{
				"userAgent": strings.ReplaceAll(info.UserAgent, "HeadlessChrome", "Chrome"), "acceptLanguage": "fr-FR,fr"})
		}
	}
	_, _ = c.appeler("Emulation.setDeviceMetricsOverride", map[string]any{"width": largeur, "height": hauteur, "deviceScaleFactor": 1, "mobile": false})
	if _, err := c.appeler("Page.enable", map[string]any{}); err != nil {
		return err
	}
	if m.vue {
		if err := m.lancerImagesLocked(c); err != nil {
			return err
		}
	}
	_, err := c.appeler("Page.navigate", map[string]any{"url": m.urlDepart})
	return err
}

// evenement reçoit les images du navigateur et les distribue aux pages ouvertes.
func (m *Manager) evenement(methode string, params json.RawMessage) {
	if methode != "Page.screencastFrame" {
		return
	}
	var f struct {
		Data      string `json:"data"`
		SessionID int    `json:"sessionId"`
	}
	if json.Unmarshal(params, &f) != nil {
		return
	}
	if c := m.cp.Load(); c != nil {
		go func() { _, _ = c.appeler("Page.screencastFrameAck", map[string]any{"sessionId": f.SessionID}) }()
	}
	img, err := base64.StdEncoding.DecodeString(f.Data)
	if err != nil {
		return
	}
	m.fm.Lock()
	defer m.fm.Unlock()
	m.derniere = img
	for ch := range m.abonnes {
		select {
		case ch <- img:
		default: // page trop lente : on saute cette image
		}
	}
}

// Arreter ferme le navigateur. Le profil (donc la connexion) reste dans le dossier de données.
func (m *Manager) Arreter() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.erreur = ""
	m.nettoyerLocked()
}

func (m *Manager) nettoyerLocked() {
	if m.cdp != nil {
		_, _ = m.cdp.appeler("Browser.close", map[string]any{})
		m.cdp.fermer()
		m.cdp = nil
		m.cp.Store(nil)
	}
	if m.cmd != nil && m.cmd.Process != nil {
		// On laisse le navigateur se fermer proprement (il écrit alors la session dans le profil), puis on force.
		select {
		case <-m.fini:
		case <-time.After(5 * time.Second):
		}
		_ = m.cmd.Process.Kill()
	}
	m.cmd = nil
	m.fm.Lock()
	defer m.fm.Unlock()
	m.derniere = nil
	for ch := range m.abonnes {
		close(ch)
		delete(m.abonnes, ch)
	}
}

func (m *Manager) abonner() (chan []byte, []byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cdp == nil || !m.vue {
		return nil, nil
	}
	ch := make(chan []byte, 2)
	m.fm.Lock()
	defer m.fm.Unlock()
	m.abonnes[ch] = struct{}{}
	return ch, m.derniere
}

func (m *Manager) desabonner(ch chan []byte) {
	m.fm.Lock()
	defer m.fm.Unlock()
	if _, ok := m.abonnes[ch]; ok {
		delete(m.abonnes, ch)
		close(ch)
	}
}

func (m *Manager) saisir(s saisie) {
	m.mu.Lock()
	c := m.cdp
	m.mu.Unlock()
	if c == nil {
		return
	}
	if methode, p, ok := s.versCommande(); ok {
		_, _ = c.appeler(methode, p)
	}
}

// Jeton lit dans le navigateur le jeton de session Gameforge (cookie de connexion).
func (m *Manager) Jeton() (string, error) {
	m.mu.Lock()
	c := m.cdp
	m.mu.Unlock()
	if c == nil {
		return "", errors.New("Le navigateur est fermé.")
	}
	r, err := c.appeler("Network.getAllCookies", map[string]any{})
	if err != nil {
		return "", errors.New("Impossible de lire la session du navigateur.")
	}
	var res struct {
		Cookies []cookie `json:"cookies"`
	}
	if json.Unmarshal(r, &res) != nil {
		return "", errors.New("Réponse du navigateur illisible.")
	}
	if j := choisirJeton(res.Cookies); j != "" {
		return j, nil
	}
	return "", errors.New("Aucune connexion trouvée dans le navigateur : connectez-vous d'abord dans l'écran.")
}

type cookie struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Domain string `json:"domain"`
}

// choisirJeton ne retient que le cookie de connexion posé par Gameforge.
func choisirJeton(cookies []cookie) string {
	for _, ck := range cookies {
		if ck.Name == nomCookieJWT && ck.Value != "" && strings.HasSuffix("."+strings.TrimPrefix(ck.Domain, "."), ".gameforge.com") {
			return ck.Value
		}
	}
	return ""
}

type statut struct {
	Actif  bool    `json:"actif"`
	Vue    bool    `json:"vue"`
	Erreur string  `json:"error,omitempty"`
	GPU    etatGPU `json:"gpu"`
}

func (m *Manager) statut() statut {
	m.mu.Lock()
	defer m.mu.Unlock()
	return statut{Actif: m.cdp != nil, Vue: m.vue, Erreur: m.erreur, GPU: m.gpu}
}

var upgrader = websocket.Upgrader{
	ReadBufferSize: 4096, WriteBufferSize: 64 << 10,
	// Seule la page de Bogam elle-même peut ouvrir le flux (sinon un autre site pourrait piloter le navigateur).
	CheckOrigin: func(r *http.Request) bool {
		o := r.Header.Get("Origin")
		if o == "" {
			return false
		}
		u, err := url.Parse(o)
		return err == nil && u.Host == r.Host
	},
}

// actionAutorisee : les actions (ouvrir, fermer, reprendre) exigent un en-tête que seule notre page envoie.
func actionAutorisee(c echo.Context) bool { return c.Request().Header.Get("X-Bogam") == "1" }

// Routes ajoute les routes de l'onglet.
func (m *Manager) Routes(e *echo.Echo) {
	e.GET("/ecran", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		return c.HTMLBlob(http.StatusOK, pageHTML)
	})
	e.GET("/ecran/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		return c.JSON(http.StatusOK, m.statut())
	})
	action := func(f func(c echo.Context) error) echo.HandlerFunc {
		return func(c echo.Context) error {
			if !actionAutorisee(c) {
				return c.JSON(http.StatusForbidden, map[string]string{"error": "Action refusée."})
			}
			return f(c)
		}
	}
	e.POST("/ecran/api/demarrer", action(func(c echo.Context) error {
		if err := m.Demarrer(); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, m.statut())
	}))
	e.POST("/ecran/api/vue", action(func(c echo.Context) error {
		var corps struct {
			Vue bool `json:"vue"`
		}
		if err := json.NewDecoder(io.LimitReader(c.Request().Body, 1024)).Decode(&corps); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Demande illisible."})
		}
		if err := m.ChangerVue(corps.Vue); err != nil {
			return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, m.statut())
	}))
	e.POST("/ecran/api/arreter", action(func(c echo.Context) error {
		m.Arreter()
		return c.JSON(http.StatusOK, m.statut())
	}))
	e.POST("/ecran/api/reprendre", action(func(c echo.Context) error {
		if m.reprise == nil {
			return c.JSON(http.StatusNotImplemented, map[string]string{"error": "Non disponible."})
		}
		jeton, err := m.Jeton()
		if err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		if err := m.reprise(jeton); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": err.Error()})
		}
		return c.JSON(http.StatusOK, map[string]bool{"ok": true})
	}))
	e.GET("/ecran/flux", func(c echo.Context) error {
		ch, derniere := m.abonner()
		if ch == nil {
			return c.JSON(http.StatusConflict, map[string]string{"error": "Le navigateur est fermé ou la vue est éteinte."})
		}
		ws, err := upgrader.Upgrade(c.Response(), c.Request(), nil)
		if err != nil {
			m.desabonner(ch)
			return nil
		}
		defer ws.Close()
		defer m.desabonner(ch)
		ws.SetReadLimit(8192)
		fin := make(chan struct{})
		go func() { // ce que fait l'utilisateur sur l'image
			defer close(fin)
			for {
				_, b, err := ws.ReadMessage()
				if err != nil {
					return
				}
				if s, ok := decoderSaisie(b); ok {
					m.saisir(s)
				}
			}
		}()
		envoyer := func(img []byte) bool {
			_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
			return ws.WriteMessage(websocket.BinaryMessage, img) == nil
		}
		if derniere != nil && !envoyer(derniere) {
			return nil
		}
		for {
			select {
			case img, ok := <-ch:
				if !ok || !envoyer(img) {
					return nil
				}
			case <-fin:
				return nil
			}
		}
	})
}

// ProfilExiste dit si le navigateur a déjà été ouvert une fois (son profil est dans le dossier de données).
func (m *Manager) ProfilExiste() bool {
	_, err := os.Stat(m.dossier)
	return err == nil
}

// SessionEnregistree cherche la session Gameforge gardée dans le profil du navigateur, pour que le
// robot s'en serve au démarrage au lieu de l'identifiant et du mot de passe (qui peuvent valoir un captcha).
// Le navigateur est ouvert le temps de lire le cookie, puis refermé si la vue est éteinte.
// Le jeton rendu ne doit jamais être écrit dans un journal.
func (m *Manager) SessionEnregistree(ctx context.Context) (string, error) {
	if !m.ProfilExiste() {
		return "", errors.New("Le navigateur n'a jamais été ouvert : pas de session gardée.")
	}
	dejaOuvert := m.Actif()
	if err := m.Demarrer(); err != nil {
		return "", err
	}
	var derniere error
	fin := time.Now().Add(20 * time.Second)
	for {
		jeton, err := m.Jeton()
		if err == nil {
			if !dejaOuvert && !m.VueAllumee() {
				m.Arreter()
			}
			return jeton, nil
		}
		derniere = err
		if time.Now().After(fin) {
			break
		}
		select {
		case <-ctx.Done():
			derniere = ctx.Err()
			fin = time.Now()
		case <-time.After(500 * time.Millisecond):
		}
	}
	if !dejaOuvert && !m.VueAllumee() {
		m.Arreter()
	}
	return "", derniere
}
