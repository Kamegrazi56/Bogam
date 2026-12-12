package habillage

import (
	"embed"
	"encoding/json"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"
)

//go:embed polices/*.woff2
var policesFS embed.FS

//go:embed icones/*.svg
var iconesFS embed.FS

// Routes expose les polices locales embarquées pour fonctionner sans accès Internet.
func Routes(e *echo.Echo) {
	e.GET("/habillage/polices/:fichier", func(c echo.Context) error {
		nom := c.Param("fichier")
		if !strings.HasSuffix(nom, ".woff2") || strings.ContainsAny(nom, `/\`) || path.Base(nom) != nom {
			return c.NoContent(http.StatusNotFound)
		}
		b, err := policesFS.ReadFile("polices/" + nom)
		if err != nil {
			return c.NoContent(http.StatusNotFound)
		}
		c.Response().Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		return c.Blob(http.StatusOK, "font/woff2", b)
	})
}

// Icone renvoie une icône SVG de la charte (pkg/habillage/icones/<nom>.svg)
// dimensionnée à taille x taille (24 px par défaut) et marquée décorative (aria-hidden).
func Icone(nom string, taille int) string {
	if taille <= 0 {
		taille = 24
	}
	raw, err := iconesFS.ReadFile("icones/" + nom + ".svg")
	if err != nil {
		return ""
	}
	s := strings.Join(strings.Fields(string(raw)), " ")
	s = strings.ReplaceAll(s, "> <", "><")
	sz := strconv.Itoa(taille)
	attrs := ` width="` + sz + `" height="` + sz + `" aria-hidden="true"`
	return strings.Replace(s, "<svg ", "<svg"+attrs+" ", 1)
}

// IconesJSON renvoie un objet JSON {cle: "<svg ...>"} pour injecter des icônes côté page
// sans dupliquer les dessins SVG dans chaque paquet.
func IconesJSON(correspondance map[string]string, taille int) string {
	m := make(map[string]string, len(correspondance))
	for cle, nom := range correspondance {
		m[cle] = Icone(nom, taille)
	}
	b, err := json.Marshal(m)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// lienFavicon génère la balise <link rel="icon"> directement à partir du logo SVG officiel.
func lienFavicon() string {
	raw, err := iconesFS.ReadFile("icones/bogam-logo.svg")
	if err != nil {
		return ""
	}
	s := strings.Join(strings.Fields(string(raw)), " ")
	s = strings.ReplaceAll(s, "> <", "><")
	return `<link rel="icon" type="image/svg+xml" href="data:image/svg+xml,` + url.PathEscape(s) + `">`
}
