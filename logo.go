package ogame

import (
	"bytes"
	_ "embed"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
)

//go:embed bogam.png
var logoPNG []byte

// LogoPublic sert uniquement le logo avant les contrôles de compte et de mot de passe.
func LogoPublic(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		r := c.Request()
		if r.URL.Path != "/logo.png" || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			return next(c)
		}
		c.Response().Header().Set("Content-Type", "image/png")
		http.ServeContent(c.Response(), r, "logo.png", time.Time{}, bytes.NewReader(logoPNG))
		return nil
	}
}
