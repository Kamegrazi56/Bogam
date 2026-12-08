package wrapper

import (
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Forme observée sur le vrai jeu le 08/12/2026 (page « Paramétrage de la production », texte raccourci,
// chiffres inventés mais au même format : points pour les milliers, virgule pour les décimales,
// valeur exacte dans l'attribut title).
func ligneProd(id, libelle, m, c, d, e string) string {
	cell := func(r, v string) string {
		return `<td class="normalmark" data-resourceIdx="` + r + `"><span class="tooltipCustom " title="` + v + `">abrégé</span></td>`
	}
	return `<tr class=" ` + id + `" data-techid="` + id + `"><td class="label"> ` + libelle + ` </td><td></td>` +
		cell("metal", m) + cell("crystal", c) + cell("deuterium", d) + cell("energy", e) + `<td></td></tr>`
}

const htmlProduction = `<div id="inhalt"><table><tbody>` +
	`<tr><td class="label">Revenu de base</td><td data-resourceIdx="metal"><span title="300">300</span></td></tr>` +
	`<tr><td colspan="2">sans data-techid : ignorée</td></tr>` +
	`<tr class="hidden" data-techid="999"><td class="label">Ligne sans cellules</td></tr>` +
	`<!--LIGNES-->` +
	`</tbody></table></div>`

func pageProduction(lignes ...string) []byte {
	h := ""
	for _, l := range lignes {
		h += l
	}
	return []byte(replaceOnce(htmlProduction, "<!--LIGNES-->", h))
}

func replaceOnce(s, old, nouveau string) string {
	for i := 0; i+len(old) <= len(s); i++ {
		if s[i:i+len(old)] == old {
			return s[:i] + nouveau + s[i+len(old):]
		}
	}
	return s
}

func TestParseProduction(t *testing.T) {
	p, err := parseProduction(pageProduction(
		ligneProd("1", "Mine de métal (Niveau 47)", "1.243.584", "0", "0", "41.452"),
		ligneProd("12", "Centrale électrique de fusion (Niveau 24)", "0", "0", "-23.639", "152.465"),
		ligneProd("13110", "Synthétiseur à haut rendement (Niveau 14)", "0", "0", "152.498,360", "3.189"),
		ligneProd("217", "Foreuse (Nombre : 1.040/1.040)", "258.665,472", "66.753,232", "113.284,496", "52.000"),
		ligneProd("1006", "Bonus technologique de forme de vie", "1.558.065,501", "273.813,541", "748.324,266", "0"),
	))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Lignes) != 5 {
		t.Fatalf("5 lignes attendues, %d lues : %+v", len(p.Lignes), p.Lignes)
	}
	mine, ok := p.Ligne(ogame.MetalMineID)
	if !ok || mine.Niveau != 47 || !mine.APalier || mine.Metal != 1243584 || mine.Energie != 41452 || mine.Libelle != "Mine de métal" {
		t.Errorf("mine de métal : %+v", mine)
	}
	if f, _ := p.Ligne(ogame.FusionReactorID); f.Deuterium != -23639 {
		t.Errorf("consommation de la fusion : %+v", f)
	}
	if b, _ := p.Ligne(13110); b.Deuterium != 152498.36 || b.Niveau != 14 {
		t.Errorf("bâtiment de forme de vie : %+v", b)
	}
	if f, _ := p.Ligne(217); f.APalier || f.Niveau != 0 || f.Metal != 258665.472 || f.Libelle != "Foreuse" {
		t.Errorf("foreuses (un nombre, pas un niveau) : %+v", f)
	}
	if l, _ := p.Ligne(1006); l.Metal != 1558065.501 || l.Ressource("crystal") != 273813.541 || l.Ressource("deuterium") != 748324.266 || l.Ressource("autre") != 0 {
		t.Errorf("bonus de forme de vie : %+v", l)
	}
	if _, ok := p.Ligne(999); ok {
		t.Error("une ligne sans cellules ne doit pas être gardée")
	}
}

func TestParseProductionRefuse(t *testing.T) {
	if _, err := parseProduction([]byte(`<html><body>Connexion</body></html>`)); err == nil {
		t.Error("une page sans ligne de production doit être refusée")
	}
	bad := pageProduction(ligneProd("1", "Mine de métal (Niveau 1)", "abc", "0", "0", "0"))
	if _, err := parseProduction(bad); err == nil {
		t.Error("une valeur illisible doit être refusée")
	}
}

func TestNombreJeu(t *testing.T) {
	for entree, attendu := range map[string]float64{
		"152.498,360": 152498.36, "0": 0, "-23.639": -23639, "1.558.065,501": 1558065.501, " 12 ": 12, "1,29": 1.29,
	} {
		if v, err := nombreJeu(entree); err != nil || v != attendu {
			t.Errorf("%q : %v, %v (attendu %v)", entree, v, err, attendu)
		}
	}
	if _, err := nombreJeu("1M"); err == nil {
		t.Error("« 1M » (texte abrégé) ne doit pas être lu comme un nombre")
	}
}

// Forme observée sur le vrai jeu le 08/12/2026 (page « Tous les bonus forme de vie ») : l'identifiant de
// la technologie est un NOM d'attribut (lifeformTech11202), pas une classe.
func ligneBonus(cas, niveau, id, nom, total string) string {
	return `<space-object-technology>` +
		`<space-object-technology-item w50>` + cas + `</space-object-technology-item>` +
		`<space-object-technology-item w50>` + niveau + `</space-object-technology-item>` +
		`<space-object-technology-item w450><technology-icon  lifeform lifeformTech` + id + ` sq20 bordered class=tooltip title="` + nom + `"></technology-icon><div ml4>` + nom + `</div></space-object-technology-item>` +
		`<space-object-technology-item w68>` + total + `</space-object-technology-item>` +
		`</space-object-technology>`
}

func blocPlanete(id, lignes string) string {
	return `<bonus-category><inner-bonus-item-heading data-toggable="` + id + `"><div class="subCategoryTitle">G1 [1:1:1]</div></inner-bonus-item-heading>` +
		`<bonus-item-content data-toggable-target="` + id + `"><bonus-item-content-holder>` +
		`<space-object-technology><space-object-technology-item>Case</space-object-technology-item><space-object-technology-item>Niveau</space-object-technology-item><space-object-technology-item>Technologie</space-object-technology-item><space-object-technology-item>Total</space-object-technology-item></space-object-technology>` +
		lignes + `</bonus-item-content-holder></bonus-item-content></bonus-category>`
}

func pageBonus() []byte {
	section := func(res, lignes string) string {
		return `<inner-bonus-item-heading data-toggable="` + res + `"><div class="subCategoryTitle">x</div></inner-bonus-item-heading>` +
			`<bonus-item-content data-toggable-target="` + res + `"><bonus-item-content-holder>` + lignes + `</bonus-item-content-holder></bonus-item-content>`
	}
	return []byte(`<div class="lfsettingsContentWrapper"><lifeform-technology-bonuses>` +
		`<technology-bonus-category><bonus-item-heading class="toggable" data-toggable="resources"><div>Bonus de ressources</div></bonus-item-heading>` +
		`<bonus-item-content class="toggableTarget" data-toggable-target="resources" block><bonus-item-content-holder>` +
		section("metal", blocPlanete("100", ligneBonus("2", "18", "11202", "Extracteurs à haute performance", "1,29%")+ligneBonus("8", "15", "11208", "Technologies d`extraction améliorées", "1,07%"))+
			blocPlanete("200", ligneBonus("2", "18", "11202", "Extracteurs à haute performance", "1,30%"))) +
		section("crystal", blocPlanete("100", ligneBonus("2", "18", "11202", "Extracteurs à haute performance", "1,29%"))) +
		section("deuterium", blocPlanete("100", ligneBonus("3", "17", "13201", "Technique de catalyse", "1,72%"))) +
		`</bonus-item-content-holder></bonus-item-content></technology-bonus-category>` +
		`<technology-bonus-category><bonus-item-heading class="toggable" data-toggable="ships"><div>Bonus vaisseaux</div></bonus-item-heading>` +
		`<bonus-item-content data-toggable-target="ships"><bonus-item-content-holder>` +
		`<inner-bonus-item-heading data-toggable="metal"></inner-bonus-item-heading>` +
		blocPlanete("100", ligneBonus("1", "5", "11201", "Autre catégorie", "9,00%")) +
		`</bonus-item-content-holder></bonus-item-content></technology-bonus-category>` +
		`</lifeform-technology-bonuses></div>`)
}

func TestParseBonusTechs(t *testing.T) {
	b, err := parseBonusTechs(pageBonus())
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 5 {
		t.Fatalf("5 lignes attendues (seule la catégorie « ressources » compte), %d lues : %+v", len(b), b)
	}
	premier := b[0]
	if premier.Planete != 100 || premier.Ressource != "metal" || premier.Case != 2 || premier.Niveau != 18 || premier.ID != 11202 ||
		premier.Nom != "Extracteurs à haute performance" || premier.Total < 0.0128999 || premier.Total > 0.0129001 {
		t.Errorf("première ligne : %+v", premier)
	}
	var sur200, catalyse bool
	for _, x := range b {
		if x.Planete == 200 && x.Ressource == "metal" && x.Total > 0.0129999 && x.Total < 0.0130001 {
			sur200 = true
		}
		if x.ID == 13201 && x.Ressource == "deuterium" && x.Niveau == 17 {
			catalyse = true
		}
		if x.ID == 11201 {
			t.Error("la catégorie « vaisseaux » ne doit pas être lue")
		}
	}
	if !sur200 || !catalyse {
		t.Errorf("planète 200 ou deutérium non lus : %+v", b)
	}
}

func TestParseBonusTechsRefuse(t *testing.T) {
	if _, err := parseBonusTechs([]byte(`<html><body>rien</body></html>`)); err == nil {
		t.Error("une page sans bonus de ressources doit être refusée")
	}
}

// Forme observée sur le vrai jeu le 08/12/2026 : « Technologie d'expédition » a trois sous-parties
// (DMBooster, ResultBooster, ShipResultBooster) ; seule ResultBooster (ressources trouvées) est lue.
func TestParseBonusTechsExpedition(t *testing.T) {
	sous := func(cle, lignes string) string {
		return `<inner-bonus-item-heading data-toggable="` + cle + `"><div class="subCategoryTitle">x</div></inner-bonus-item-heading>` +
			`<bonus-item-content data-toggable-target="` + cle + `"><bonus-item-content-holder>` + lignes + `</bonus-item-content-holder></bonus-item-content>`
	}
	html := `<lifeform-technology-bonuses>` +
		`<technology-bonus-category><bonus-item-heading data-toggable="resources"><div>Bonus de ressources</div></bonus-item-heading>` +
		`<bonus-item-content data-toggable-target="resources"><bonus-item-content-holder>` +
		sous("metal", blocPlanete("100", ligneBonus("2", "18", "11202", "Extracteurs", "1,29%"))) +
		`</bonus-item-content-holder></bonus-item-content></technology-bonus-category>` +
		`<technology-bonus-category><bonus-item-heading data-toggable="expedition"><div>Technologie d'expédition</div></bonus-item-heading>` +
		`<bonus-item-content data-toggable-target="expedition"><bonus-item-content-holder>` +
		sous("DMBooster", blocPlanete("100", ligneBonus("15", "8", "14215", "Capteurs gravitationnels", "0,95%"))) +
		sous("ResultBooster", blocPlanete("100", ligneBonus("5", "18", "14205", "Détection améliorée", "4,31%")+ligneBonus("11", "16", "14211", "Sixième sens", "3,83%"))+
			blocPlanete("200", ligneBonus("5", "18", "14205", "Détection améliorée", "4,32%"))) +
		sous("ShipResultBooster", blocPlanete("100", ligneBonus("1", "2", "14299", "Épaves", "9,99%"))) +
		`</bonus-item-content-holder></bonus-item-content></technology-bonus-category></lifeform-technology-bonuses>`
	b, err := parseBonusTechs([]byte(html))
	if err != nil {
		t.Fatal(err)
	}
	var exp, prod int
	somme := 0.0
	for _, x := range b {
		switch x.Ressource {
		case RessourceExpedition:
			exp++
			somme += x.Total
			if x.ID == 14215 || x.ID == 14299 {
				t.Errorf("seule la sous-partie « ressources trouvées » doit être lue : %+v", x)
			}
		case "metal":
			prod++
		}
	}
	if exp != 3 || prod != 1 || somme < 0.1245 || somme > 0.1247 {
		t.Errorf("expédition %d (3 attendues), production %d, somme %.4f (0,1246 attendu) : %+v", exp, prod, somme, b)
	}
}
