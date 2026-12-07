package ecran

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Carte graphique du navigateur : NVIDIA d'abord, Intel en secours, processeur en dernier recours.
//
// Sans carte, Chromium dessine avec le processeur (SwiftShader) et l'occupe en continu. On essaie donc chaque
// candidat dans l'ordre et on VÉRIFIE ce que le navigateur utilise vraiment (la carte que lui annonce WebGL) :
// une carte « acceptée » sans que le navigateur s'en serve ne compterait pour rien.
// Le message d'erreur de chaque carte écartée est gardé pour l'afficher sur la page Écran.
// Le processeur est toujours le dernier candidat : le navigateur s'ouvre quoi qu'il arrive.

// Modes du réglage BOGAM_GPU.
const (
	modeAuto     = "auto"
	modeNvidia   = "nvidia"
	modeIntel    = "intel"
	modeLogiciel = "logiciel"
)

var libelles = map[string]string{modeNvidia: "NVIDIA", modeIntel: "Intel", modeLogiciel: "processeur (sans carte graphique)"}

// Fichier EGL de Mesa : force le pilote Intel quand la NVIDIA est aussi installée.
const mesaEGL = "/usr/share/glvnd/egl_vendor.d/50_mesa.json"

const delaiNvidiaSMI = 5 * time.Second

// candidat est une façon de lancer Chromium.
type candidat struct {
	nom      string   // nvidia, intel ou logiciel
	options  []string // options Chromium ajoutées
	env      []string // variables d'environnement ajoutées
	variante string   // précision pour le message d'erreur (ex. « Vulkan »)
}

// etatGPU est ce qui a été retenu au dernier lancement, pour la page Écran.
type etatGPU struct {
	Mode    string   `json:"mode"` // vide tant que le navigateur n'a pas été lancé
	Libelle string   `json:"libelle,omitempty"`
	Carte   string   `json:"carte,omitempty"` // carte annoncée par le navigateur
	Erreurs []string `json:"erreurs,omitempty"`
}

// modeGPU lit BOGAM_GPU ; une valeur inconnue retombe sur « auto » (le navigateur s'ouvre quand même).
func modeGPU(brut string) string {
	switch v := strings.ToLower(strings.TrimSpace(brut)); v {
	case modeNvidia, modeIntel, modeLogiciel:
		return v
	}
	return modeAuto
}

func optionsGPU() []string { return []string{"--ignore-gpu-blocklist", "--enable-gpu-rasterization"} }

// optionsDessin : rendu par la carte, en EGL ou en Vulkan.
func optionsDessin(vulkan bool) []string {
	if vulkan {
		return append([]string{"--use-angle=vulkan", "--enable-features=Vulkan"}, optionsGPU()...)
	}
	return append([]string{"--use-gl=angle", "--use-angle=gl-egl"}, optionsGPU()...)
}

// nvidiaAttendue : vrai si le conteneur est censé voir une carte NVIDIA.
func nvidiaAttendue() bool {
	if _, err := os.Stat("/dev/nvidiactl"); err == nil {
		return true
	}
	if l, _ := filepath.Glob("/dev/nvidia[0-9]*"); len(l) > 0 {
		return true
	}
	v := strings.ToLower(strings.TrimSpace(os.Getenv("NVIDIA_VISIBLE_DEVICES")))
	return v != "" && v != "none" && v != "void"
}

// intelPossible : vrai si un périphérique de rendu est visible (seul cas où Mesa peut dessiner).
func intelPossible() bool {
	l, _ := filepath.Glob("/dev/dri/renderD*")
	return len(l) > 0
}

// candidats donne les candidats à essayer dans l'ordre ; le processeur est toujours le dernier.
func candidats(mode string, nvidia, intel bool) []candidat {
	var l []candidat
	if (mode == modeAuto || mode == modeNvidia) && (nvidia || mode == modeNvidia) {
		// Vulkan d'abord (mesuré sur le serveur de BoLeryos : EGL y retombe parfois sur le processeur), puis EGL.
		l = append(l, candidat{nom: modeNvidia, options: optionsDessin(true), variante: "Vulkan"},
			candidat{nom: modeNvidia, options: optionsDessin(false)})
	}
	if (mode == modeAuto || mode == modeIntel) && (intel || mode == modeIntel) {
		l = append(l, candidat{nom: modeIntel, options: optionsDessin(false), env: []string{"__EGL_VENDOR_LIBRARY_FILENAMES=" + mesaEGL}})
	}
	return append(l, candidat{nom: modeLogiciel})
}

// carteValide : le navigateur dessine-t-il bien avec la carte demandée ? (le processeur est toujours accepté)
func carteValide(c candidat, carte string) bool {
	switch c.nom {
	case modeNvidia, modeIntel:
		return strings.Contains(strings.ToLower(carte), c.nom)
	}
	return true
}

// argsNavigateur : les options de lancement. Le processeur garde « --disable-gpu » comme avant.
func argsNavigateur(c candidat, port int, dossier string) []string {
	a := []string{"--headless=new", "--no-sandbox", "--disable-dev-shm-usage", "--mute-audio",
		"--no-first-run", "--no-default-browser-check", "--disable-features=Translate",
		"--lang=fr-FR", fmt.Sprintf("--window-size=%d,%d", largeur, hauteur),
		"--remote-debugging-address=127.0.0.1", fmt.Sprintf("--remote-debugging-port=%d", port),
		"--user-data-dir=" + dossier}
	if c.nom == modeLogiciel {
		a = append(a, "--disable-gpu")
	}
	a = append(a, c.options...)
	return append(a, "about:blank")
}

func newCmd(bin string, c candidat, port int, dossier string) *exec.Cmd {
	cmd := exec.Command(bin, argsNavigateur(c, port, dossier)...)
	if len(c.env) > 0 {
		cmd.Env = append(os.Environ(), c.env...)
	}
	return cmd
}

const jsCarte = `(()=>{const c=document.createElement('canvas');const g=c.getContext('webgl')||c.getContext('experimental-webgl');
if(!g)return 'WebGL indisponible';const e=g.getExtension('WEBGL_debug_renderer_info');
return String(e?g.getParameter(e.UNMASKED_RENDERER_WEBGL):g.getParameter(g.RENDERER));})()`

// carteAnnoncee demande au navigateur quelle carte WebGL il utilise (sur la page vide du lancement).
func carteAnnoncee(c *cdp) string {
	r, err := c.appeler("Runtime.evaluate", map[string]any{"expression": jsCarte, "returnByValue": true})
	if err != nil {
		return ""
	}
	var rep struct {
		Result struct {
			Value string `json:"value"`
		} `json:"result"`
	}
	if json.Unmarshal(r, &rep) != nil {
		return ""
	}
	return rep.Result.Value
}

// diagnosticNvidia : réponse de `nvidia-smi -L` quand elle est en erreur (vide si tout va bien).
func diagnosticNvidia() string {
	chemin, err := exec.LookPath("nvidia-smi")
	if err != nil {
		return "nvidia-smi absent du conteneur (kit NVIDIA non actif ?)"
	}
	ctx, annuler := context.WithTimeout(context.Background(), delaiNvidiaSMI)
	defer annuler()
	sortie, err := exec.CommandContext(ctx, chemin, "-L").CombinedOutput()
	if ctx.Err() != nil {
		return "nvidia-smi ne répond pas"
	}
	if err != nil {
		t := strings.TrimSpace(string(sortie))
		if len(t) > 300 {
			t = t[:300]
		}
		return "nvidia-smi : " + t
	}
	return ""
}

// rendusFermes : périphériques /dev/dri/renderD* que le processus ne peut pas ouvrir (groupe « render » absent).
func rendusFermes() (fermes []string, total int) {
	l, _ := filepath.Glob("/dev/dri/renderD*")
	for _, n := range l {
		f, err := os.OpenFile(n, os.O_RDWR, 0)
		if err != nil {
			fermes = append(fermes, n)
			continue
		}
		f.Close()
	}
	return fermes, len(l)
}

// erreurCandidat : phrase lisible pour la page ; pour l'Intel, ajoute la cause probable si le périphérique est fermé.
func erreurCandidat(c candidat, detail string) string {
	nom := libelles[c.nom]
	if c.variante != "" {
		nom += " (" + c.variante + ")"
	}
	if c.nom == modeIntel {
		if fermes, total := rendusFermes(); len(fermes) > 0 && len(fermes) == total {
			detail += " — cause probable : " + strings.Join(fermes, ", ") + " inaccessible (le conteneur n'a pas le groupe « render »)"
		}
	}
	return nom + " : " + detail
}

// erreursUtiles : les erreurs des cartes réellement écartées (la première variante d'une carte finalement utilisée n'en fait pas partie).
func erreursUtiles(e etatGPU) []string {
	var l []string
	for _, m := range e.Erreurs {
		if marque := libelles[e.Mode]; marque == "" || !strings.HasPrefix(m, marque) {
			l = append(l, m)
		}
	}
	return l
}
