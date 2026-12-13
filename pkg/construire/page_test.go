package construire

import (
	"strings"
	"testing"
)

// La page doit être servie complète : icônes injectées et zone de plan repliable.
func TestPageHTMLPlanReplie(t *testing.T) {
	p := string(pageHTML)
	for _, attendu := range []string{`id="pcorps"`, `id="pdeplier"`, `id="preplier"`, `function ligneCible(`, `function manques(`, `id="pbilan"`, `class="aide-dep"`, `"metal":"\u003csvg`, `"cristal":"\u003csvg`, `"deut":"\u003csvg`} {
		if !strings.Contains(p, attendu) {
			t.Fatalf("la page ne contient pas %q", attendu)
		}
	}
	for _, interdit := range []string{"/*ICONES_JSON*/", `id="ptab"`, "<!--ICO_"} {
		if strings.Contains(p, interdit) {
			t.Fatalf("la page contient encore %q", interdit)
		}
	}
}
