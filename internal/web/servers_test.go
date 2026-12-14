package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestServers(t *testing.T) {
	h, _ := handler(t)
	access, _ := logIn(t, h)
	call := func(method, path, body string) int {
		return request(h, method, path, body, access).Code
	}

	if code := request(h, http.MethodGet, "/api/servers", "").Code; code != http.StatusUnauthorized {
		t.Errorf("without a login: %d", code)
	}

	steps := []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/api/servers", `{"name": "pi", "address": "10.0.0.2"}`, 204},
		{"POST", "/api/servers", `{"name": "pi", "address": "10.0.0.3"}`, 409},
		{"POST", "/api/servers", `{"name": "My Pi", "address": "10.0.0.3"}`, 400},
		{"POST", "/api/servers", `{"name": "gpu", "address": "root@10.0.0.3"}`, 400},
		{"PUT", "/api/servers/pi", `{"address": ""}`, 400},
		{"PUT", "/api/servers/pi", `{"address": "10.0.0.4:2222"}`, 204},
		{"PUT", "/api/servers/pi", `{"address": "10.0.0.4:2222"}`, 204},
		{"POST", "/api/servers", `{"name": "copy", "address": "10.0.0.4:2222"}`, 409},
		{"POST", "/api/servers", `{"name": "gpu", "address": "10.0.0.5"}`, 204},
		{"PUT", "/api/servers/pi", `{"address": "10.0.0.5:22"}`, 409},
		{"DELETE", "/api/servers/gpu", "", 204},
	}
	for _, step := range steps {
		if code := call(step.method, step.path, step.body); code != step.want {
			t.Errorf("%s %s %s: %d, want %d", step.method, step.path, step.body, code, step.want)
		}
	}

	list := request(h, http.MethodGet, "/api/servers", "", access).Body.String()
	for _, part := range []string{`"publicKey":"ssh-ed25519 `, `"servers":[{"name":"pi","address":"10.0.0.4:2222"}]`} {
		if !strings.Contains(list, part) {
			t.Errorf("list = %s", list)
		}
	}

	if code := call("DELETE", "/api/servers/pi", ""); code != 204 {
		t.Errorf("removal: %d", code)
	}
	if list := request(h, http.MethodGet, "/api/servers", "", access).Body.String(); !strings.Contains(list, `"servers":[]`) {
		t.Errorf("after removal: %s", list)
	}
}

func TestAddresses(t *testing.T) {
	for _, address := range []string{"10.0.0.2", "10.0.0.2:2222", "raspberry", "pi.local:22", "fe80::1", "[fe80::1]:22"} {
		if !isAddress(address) {
			t.Errorf("%q was refused", address)
		}
	}
	for _, address := range []string{"", "192", "192.168.1", "10.0.0.300", "10.0.0.2:0", "10.0.0.2:x", "root@pi", "a b", "[fe80::1]"} {
		if isAddress(address) {
			t.Errorf("%q was accepted", address)
		}
	}
}
