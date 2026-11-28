package server

import (
	"errors"
	"io"
	"net/http"
	"strings"
)

// vpnMaxConfigBytes caps an uploaded .ovpn (they are small; inline certs push a
// few KiB). 2 MiB is generous and bounds the read.
const vpnMaxConfigBytes = 2 << 20

// vpnStart handles POST /api/vpn — a multipart upload of a .ovpn config under the
// field "config"; set form field "allow_scripts=true" to run a config that
// carries up/down script directives (root RCE if the config is untrusted).
func (s *Server) vpnStart(w http.ResponseWriter, r *http.Request) {
	if s.vpn == nil {
		writeErr(w, 503, "VPN handler is not available")
		return
	}
	if err := r.ParseMultipartForm(vpnMaxConfigBytes); err != nil {
		writeErr(w, 400, "expected a multipart upload with a 'config' file: "+err.Error())
		return
	}
	file, header, err := r.FormFile("config")
	if err != nil {
		writeErr(w, 400, "missing 'config' file (upload your .ovpn)")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, vpnMaxConfigBytes+1))
	if err != nil {
		writeErr(w, 400, "could not read the uploaded config: "+err.Error())
		return
	}
	if len(data) == 0 {
		writeErr(w, 400, "the uploaded config is empty")
		return
	}
	if len(data) > vpnMaxConfigBytes {
		writeErr(w, 400, "config is too large")
		return
	}
	allowScripts := strings.EqualFold(strings.TrimSpace(r.FormValue("allow_scripts")), "true")

	dto, err := s.vpn.Start(data, header.Filename, allowScripts)
	if err != nil {
		if errors.Is(err, ErrVPNDangerousConfig) {
			// 422: the upload was understood but refused on safety grounds.
			writeErr(w, 422, err.Error()+" — re-upload with allow_scripts=true only if you trust this config")
			return
		}
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 202, dto)
}

// vpnStatus handles GET /api/vpn.
func (s *Server) vpnStatus(w http.ResponseWriter, _ *http.Request) {
	if s.vpn == nil {
		writeErr(w, 503, "VPN handler is not available")
		return
	}
	writeJSON(w, 200, s.vpn.Status())
}

// vpnStop handles DELETE /api/vpn.
func (s *Server) vpnStop(w http.ResponseWriter, _ *http.Request) {
	if s.vpn == nil {
		writeErr(w, 503, "VPN handler is not available")
		return
	}
	s.vpn.Stop()
	writeJSON(w, 200, map[string]any{"ok": true})
}
