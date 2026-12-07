package ecran

import (
	"os"
	"strings"
	"testing"
)

func noms(l []candidat) string {
	var n []string
	for _, c := range l {
		n = append(n, c.nom)
	}
	return strings.Join(n, ",")
}

func TestModeGPU(t *testing.T) {
	for brut, attendu := range map[string]string{"": "auto", "AUTO": "auto", " nvidia ": "nvidia", "Intel": "intel", "logiciel": "logiciel", "n'importe quoi": "auto"} {
		if got := modeGPU(brut); got != attendu {
			t.Errorf("modeGPU(%q) = %q, attendu %q", brut, got, attendu)
		}
	}
}

func TestCandidats(t *testing.T) {
	cas := []struct {
		mode          string
		nvidia, intel bool
		attendu       string
	}{
		{"auto", true, true, "nvidia,nvidia,intel,logiciel"}, // Vulkan puis EGL, puis Intel, puis processeur
		{"auto", false, true, "intel,logiciel"},
		{"auto", true, false, "nvidia,nvidia,logiciel"},
		{"auto", false, false, "logiciel"}, // aucune carte visible : un seul lancement, comme avant
		{"nvidia", false, false, "nvidia,nvidia,logiciel"},
		{"intel", true, true, "intel,logiciel"},
		{"logiciel", true, true, "logiciel"},
	}
	for _, c := range cas {
		if got := noms(candidats(c.mode, c.nvidia, c.intel)); got != c.attendu {
			t.Errorf("candidats(%s,%v,%v) = %s, attendu %s", c.mode, c.nvidia, c.intel, got, c.attendu)
		}
	}
}

func TestArgsNavigateur(t *testing.T) {
	soft := strings.Join(argsNavigateur(candidat{nom: modeLogiciel}, 9222, "/d"), " ")
	if !strings.Contains(soft, "--disable-gpu") {
		t.Error("le processeur doit garder --disable-gpu")
	}
	gpu := strings.Join(argsNavigateur(candidats("nvidia", true, false)[0], 9222, "/d"), " ")
	if strings.Contains(gpu, "--disable-gpu") || !strings.Contains(gpu, "--use-angle=vulkan") {
		t.Errorf("la NVIDIA ne doit pas couper la carte : %s", gpu)
	}
	if !strings.HasSuffix(gpu, "about:blank") || !strings.Contains(gpu, "--remote-debugging-port=9222") {
		t.Errorf("options de base absentes : %s", gpu)
	}
	intel := candidats("intel", false, true)[0]
	if len(intel.env) != 1 || !strings.Contains(intel.env[0], "50_mesa.json") {
		t.Errorf("l'Intel doit forcer Mesa : %v", intel.env)
	}
}

func TestCarteValide(t *testing.T) {
	nv, in, lo := candidat{nom: modeNvidia}, candidat{nom: modeIntel}, candidat{nom: modeLogiciel}
	if !carteValide(nv, "ANGLE (NVIDIA Corporation, NVIDIA GeForce RTX 2060, OpenGL)") {
		t.Error("NVIDIA annoncée : valide")
	}
	if carteValide(nv, "ANGLE (Google, Vulkan 1.3.0 (SwiftShader Device))") || carteValide(nv, "") {
		t.Error("SwiftShader ou rien n'est pas une NVIDIA")
	}
	if !carteValide(in, "ANGLE (Intel, Mesa Intel(R) UHD Graphics 630)") || carteValide(in, "llvmpipe") {
		t.Error("contrôle de l'Intel faux")
	}
	if !carteValide(lo, "SwiftShader") || !carteValide(lo, "") {
		t.Error("le processeur est toujours accepté")
	}
}

func TestErreursUtiles(t *testing.T) {
	e := etatGPU{Mode: modeNvidia, Erreurs: []string{"NVIDIA (Vulkan) : non utilisée", "Intel : refusée"}}
	got := erreursUtiles(e)
	if len(got) != 1 || !strings.HasPrefix(got[0], "Intel") {
		t.Errorf("la 1re variante de la carte retenue doit disparaître : %v", got)
	}
	if len(erreursUtiles(etatGPU{Mode: modeLogiciel, Erreurs: []string{"NVIDIA : x"}})) != 1 {
		t.Error("au processeur, l'erreur NVIDIA reste affichée")
	}
}

func TestStatutExposeLaCarte(t *testing.T) {
	m, _ := serveur(t, nil)
	m.gpu = etatGPU{Mode: modeIntel, Libelle: "Intel", Carte: "Mesa Intel", Erreurs: []string{"NVIDIA : absente"}}
	s := m.statut()
	if s.GPU.Mode != modeIntel || len(s.GPU.Erreurs) != 1 {
		t.Errorf("statut : %+v", s.GPU)
	}
}

// Essai avec un vrai Chromium : BOGAM_TEST_CHROMIUM=/chemin/vers/chrome (la carte dépend de la machine).
func TestChoixDeCarteAvecVraiNavigateur(t *testing.T) {
	bin := os.Getenv("BOGAM_TEST_CHROMIUM")
	if bin == "" {
		t.Skip("BOGAM_TEST_CHROMIUM non défini")
	}
	m, _ := serveur(t, nil)
	m.binaire = bin
	m.urlDepart = "about:blank"
	m.gpuMode = modeGPU(os.Getenv("BOGAM_TEST_GPU"))
	if err := m.Demarrer(); err != nil {
		t.Fatal(err)
	}
	defer m.Arreter()
	s := m.statut()
	t.Logf("mode retenu=%q carte=%q erreurs=%v", s.GPU.Mode, s.GPU.Carte, s.GPU.Erreurs)
	if s.GPU.Mode == "" || s.GPU.Carte == "" {
		t.Errorf("aucune carte annoncée : %+v", s.GPU)
	}
}
