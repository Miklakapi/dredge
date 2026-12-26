package web

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

// enableTOTP turns the second step on the way the page does.
func enableTOTP(t *testing.T, h http.Handler, access *http.Cookie) {
	t.Helper()

	response := request(h, http.MethodPost, "/api/totp", password, access)
	var given struct{ Secret string }
	if err := json.Unmarshal(response.Body.Bytes(), &given); err != nil {
		t.Fatalf("new secret: %d %s", response.Code, response.Body)
	}
	code, err := totp.GenerateCode(given.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if status := request(h, http.MethodPost, "/api/totp/enable", `{"code": "`+code+`"}`, access).Code; status != http.StatusNoContent {
		t.Fatalf("enable: %d", status)
	}
}

func TestTheSecondStepStaysOnAfterAResetOfThePassword(t *testing.T) {
	h, db := handler(t)
	access, _ := logIn(t, h)
	enableTOTP(t, h, access)

	asksForTheCode := func(path string) {
		t.Helper()
		response := request(h, http.MethodPost, path, password)
		if response.Code != http.StatusUnauthorized || strings.TrimSpace(response.Body.String()) != "code required" {
			t.Errorf("%s: %d %s", path, response.Code, response.Body)
		}
	}
	asksForTheCode("/api/login")

	if err := db.ResetPassword(); err != nil {
		t.Fatal(err)
	}
	asksForTheCode("/api/account")
}
