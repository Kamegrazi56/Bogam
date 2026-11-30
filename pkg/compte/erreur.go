package compte

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/alaingilbert/ogame/pkg/gameforge"
)

// Explication est une erreur de connexion présentée simplement.
type Explication struct {
	Message string // phrase simple en français
	Code    string // code d'erreur Gameforge (statut + raison), vide s'il n'y en a pas
}

// Expliquer transforme une erreur de connexion en phrase simple et code Gameforge.
// Les en-têtes de la réponse ne sont jamais repris.
func Expliquer(err error) Explication {
	var le *gameforge.LoginError
	switch {
	case errors.As(err, &le):
		code := fmt.Sprintf("%d", le.Status)
		if raison := raisonGameforge(le.Body); raison != "" {
			code += " – " + raison
		}
		switch le.Status {
		case 400, 401, 409:
			return Explication{"Gameforge a refusé la connexion : l'identifiant ou le mot de passe n'est pas accepté. Vérifiez-les avec le bouton « Afficher ».", code}
		case 403:
			return Explication{"Gameforge a refusé l'accès (interdit). Réessayez plus tard.", code}
		case 429:
			return Explication{"Gameforge a reçu trop de demandes. Patientez quelques minutes avant de réessayer.", code}
		}
		return Explication{"Gameforge a refusé la connexion.", code}
	case errors.Is(err, gameforge.ErrBadCredentials):
		return Explication{"Identifiant ou mot de passe refusé par Ogame.", ""}
	case errors.Is(err, gameforge.ErrOTPRequired):
		return Explication{"Gameforge demande un code de double authentification, que Bogam ne sait pas saisir ici.", "OTP_REQUIRED"}
	case errors.Is(err, gameforge.ErrOTPInvalid):
		return Explication{"Le code de double authentification est refusé.", "OTP_INVALID"}
	case errors.Is(err, gameforge.ErrForbidden):
		return Explication{"Gameforge a refusé l'accès (interdit). Réessayez plus tard.", "403"}
	}
	var cr *gameforge.CaptchaRequiredError
	if errors.As(err, &cr) {
		return Explication{"Gameforge demande de résoudre un captcha, ce que Bogam ne fait pas sans service de résolution.", "CAPTCHA"}
	}
	return Explication{"La connexion a échoué : " + court(err.Error()), ""}
}

// raisonGameforge cherche le motif d'un refus dans le corps JSON de la réponse.
func raisonGameforge(corps string) string {
	var v any
	if json.Unmarshal([]byte(corps), &v) != nil {
		return ""
	}
	return chercheTexte(v, 0)
}

func chercheTexte(v any, prof int) string {
	m, ok := v.(map[string]any)
	if !ok || prof > 2 {
		return ""
	}
	for _, k := range []string{"error", "reason", "message", "description"} {
		switch x := m[k].(type) {
		case string:
			if x != "" {
				return court(x)
			}
		case map[string]any:
			if s := chercheTexte(x, prof+1); s != "" {
				return s
			}
		}
	}
	return ""
}

func court(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if i := strings.Index(s, " | headers:"); i >= 0 {
		s = s[:i]
	}
	if utf8.RuneCountInString(s) > 160 {
		s = string([]rune(s)[:160]) + "…"
	}
	return s
}

// Diagnostic : informations non secrètes sur ce que Bogam envoie à Gameforge.
type Diagnostic struct {
	Identifiant        string `json:"identifiant"`
	LongueurMotDePasse int    `json:"longueurMotDePasse"`
	EspaceDebut        bool   `json:"espaceDebut"`
	EspaceFin          bool   `json:"espaceFin"`
	CaracteresSpeciaux bool   `json:"caracteresNonAscii"`
	MotDePasseConserve bool   `json:"motDePasseConserve"`
	EspacesIdentifiant bool   `json:"espacesDansIdentifiant"`
}

func diagnostiquer(c Config, conserve bool) Diagnostic {
	p := c.Password
	d := Diagnostic{Identifiant: c.Username, LongueurMotDePasse: utf8.RuneCountInString(p), MotDePasseConserve: conserve}
	if p != "" {
		r := []rune(p)
		d.EspaceDebut = unicode.IsSpace(r[0])
		d.EspaceFin = unicode.IsSpace(r[len(r)-1])
		for _, x := range r {
			if x > unicode.MaxASCII {
				d.CaracteresSpeciaux = true
			}
		}
	}
	d.EspacesIdentifiant = strings.ContainsAny(c.Username, " \t")
	return d
}
