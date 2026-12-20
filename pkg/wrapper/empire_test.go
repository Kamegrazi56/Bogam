package wrapper

import (
	"os"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestEmpirePagesVie(t *testing.T) {
	for _, tc := range []struct {
		chemin string
		tech   bool
		nom    string
		niveau int64
	}{
		{"v9.0.4/en/lfbuildings.html", false, "Residential Sector", 2},
		{"v9.0.4/en/lifeform/lfbuildings_rocktal.html", false, "Meditation Enclave", -1},
		{"v11.16.0/en/lfresearch_1.html", true, "Intergalactic Envoys", 0},
	} {
		t.Run(tc.chemin, func(t *testing.T) {
			f, err := os.Open("../../samples/" + tc.chemin)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			doc, err := goquery.NewDocumentFromReader(f)
			if err != nil {
				t.Fatal(err)
			}
			lignes := niveauxVie(doc, tc.tech)
			if len(lignes) == 0 || (!tc.tech && len(lignes) != 12) || len(lignes) > 18 || !strings.EqualFold(lignes[0].Nom, tc.nom) || (tc.niveau >= 0 && lignes[0].Niveau != tc.niveau) {
				t.Fatalf("niveaux lus %v", lignes)
			}
		})
	}
}
