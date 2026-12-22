package ogame

import (
	"image/png"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

func TestLogoPublic(t *testing.T) {
	e := echo.New()
	e.Use(LogoPublic)
	e.Use(middleware.BasicAuth(func(string, string, echo.Context) (bool, error) { return false, nil }))
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/logo.png", 200},
		{"HEAD", "/logo.png", 200},
		{"POST", "/logo.png", 401},
		{"GET", "/logo.png/compte", 401},
		{"GET", "/compte", 401},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			e.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.status {
				t.Fatalf("statut %d, attendu %d", w.Code, tc.status)
			}
			if tc.status != 200 {
				return
			}
			if w.Header().Get("Content-Type") != "image/png" {
				t.Fatal("type PNG absent")
			}
			if tc.method == "HEAD" {
				if w.Body.Len() != 0 {
					t.Fatal("corps inattendu")
				}
				return
			}
			img, err := png.Decode(w.Body)
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds().Dx() != 512 || img.Bounds().Dy() != 512 {
				t.Fatal(img.Bounds())
			}
		})
	}
}
