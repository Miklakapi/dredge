package web

import (
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/Miklakapi/dredge/internal/remote"
	"github.com/Miklakapi/dredge/internal/store"
)

var (
	// The name ends up in addresses of the page and in log lines.
	serverName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	// The last part has a letter, so a cut off IP address is not taken for a name.
	hostName = regexp.MustCompile(`^([a-zA-Z0-9-]+\.)*[a-zA-Z0-9-]*[a-zA-Z][a-zA-Z0-9-]*$`)
)

type serversResponse struct {
	PublicKey string           `json:"publicKey"` // Goes to authorized_keys of every server.
	Servers   []serverResponse `json:"servers"`
}

type serverResponse struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

type serverRequest serverResponse

func (s server) servers(w http.ResponseWriter, _ *http.Request) {
	key, err := s.store.SSHKey()
	if err != nil {
		fail(w, "cannot read the key", err)
		return
	}
	servers, err := s.store.Servers()
	if err != nil {
		fail(w, "cannot read the servers", err)
		return
	}

	response := serversResponse{
		PublicKey: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key.PublicKey()))),
		Servers:   []serverResponse{},
	}
	for _, server := range servers {
		response.Servers = append(response.Servers, serverResponse{Name: server.Name, Address: server.Address})
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	// It fails only when the browser is gone.
	_ = json.NewEncoder(w).Encode(response)
}

func (s server) addServer(w http.ResponseWriter, r *http.Request) {
	var request serverRequest
	if !decode(w, r, &request) || !validAddress(w, request.Address) {
		return
	}
	if !serverName.MatchString(request.Name) {
		http.Error(w, "a name has lowercase letters, digits, - and _", http.StatusBadRequest)
		return
	}

	others, err := s.store.Servers()
	if err != nil {
		fail(w, "server not added", err)
		return
	}
	if slices.ContainsFunc(others, func(other store.Server) bool { return other.Name == request.Name }) {
		http.Error(w, "there is a server of this name", http.StatusConflict)
		return
	}
	if !freeAddress(w, request.Address, others) {
		return
	}

	if err := s.store.AddServer(request.Name, request.Address); err != nil {
		fail(w, "server not added", err)
		return
	}
	slog.Info("server added", "server", request.Name, "address", request.Address)

	w.WriteHeader(http.StatusNoContent)
}

func (s server) moveServer(w http.ResponseWriter, r *http.Request) {
	var request serverRequest
	if !decode(w, r, &request) || !validAddress(w, request.Address) {
		return
	}

	name := r.PathValue("name")
	servers, err := s.store.Servers()
	if err != nil {
		fail(w, "address not changed", err)
		return
	}
	others := slices.DeleteFunc(servers, func(other store.Server) bool { return other.Name == name })
	if !freeAddress(w, request.Address, others) {
		return
	}

	if err := s.store.MoveServer(name, request.Address); err != nil {
		fail(w, "address not changed", err)
		return
	}
	slog.Info("server moved", "server", name, "address", request.Address)

	w.WriteHeader(http.StatusNoContent)
}

func (s server) removeServer(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.store.RemoveServer(name); err != nil {
		fail(w, "server not removed", err)
		return
	}
	slog.Info("server removed", "server", name)

	w.WriteHeader(http.StatusNoContent)
}

// One machine twice would show every finding twice.
func freeAddress(w http.ResponseWriter, address string, others []store.Server) bool {
	i := slices.IndexFunc(others, func(other store.Server) bool {
		return strings.EqualFold(remote.WithPort(other.Address), remote.WithPort(address))
	})
	if i >= 0 {
		http.Error(w, others[i].Name+" has this address already", http.StatusConflict)
	}

	return i < 0
}

func validAddress(w http.ResponseWriter, address string) bool {
	valid := isAddress(address)
	if !valid {
		http.Error(w, "an address is an IP or a host name, with an optional :port", http.StatusBadRequest)
	}

	return valid
}

func isAddress(address string) bool {
	host := address
	if before, port, err := net.SplitHostPort(address); err == nil {
		if number, err := strconv.ParseUint(port, 10, 16); err != nil || number == 0 {
			return false
		}
		host = before
	}

	_, err := netip.ParseAddr(host)
	return err == nil || hostName.MatchString(host)
}
