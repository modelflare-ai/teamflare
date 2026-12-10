package httpapi

import (
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/modelflare-ai/teamflare/internal/modelflare"
	"github.com/modelflare-ai/teamflare/internal/plugin"
	"github.com/modelflare-ai/teamflare/internal/store"
)

// pendingConnect is a connect code waiting for approval on Modelflare. Only
// the newest one is kept.
type pendingConnect struct {
	pollToken   string
	instanceURL string
	expiresAt   time.Time
}

// ConnectStarted is what the console shows while waiting for approval.
type ConnectStarted struct {
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

// validInstanceURL: Modelflare only redirects sign-ins to https, or to http
// on this machine.
func validInstanceURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	host := u.Hostname()
	return u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1")
}

func (s *Server) connectStart(c *plugin.Call) (any, error) {
	if s.opts.DemoOnly || s.hosted() {
		return nil, plugin.Errorf(http.StatusForbidden, "connect_disabled",
			"this console does not connect; deploy your own Teamflare to connect your company")
	}
	if conn, _ := s.current(); conn != nil {
		return nil, plugin.Errorf(http.StatusConflict, "already_connected", "this console is already connected")
	}
	instanceURL := s.instanceURL(c.Request)
	if !validInstanceURL(instanceURL) {
		return nil, plugin.Errorf(http.StatusBadRequest, "insecure_instance_url",
			"serve the console over HTTPS (or set TEAMFLARE_PUBLIC_URL) before connecting")
	}
	started, err := modelflare.StartConnect(c.Context(), s.opts.ModelflareURL, s.opts.InstanceName, instanceURL)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.pending = &pendingConnect{
		pollToken:   started.PollToken,
		instanceURL: instanceURL,
		expiresAt:   time.Now().Add(time.Duration(started.ExpiresIn) * time.Second),
	}
	s.mu.Unlock()
	return ConnectStarted{
		UserCode:                started.UserCode,
		VerificationURI:         started.VerificationURI,
		VerificationURIComplete: started.VerificationURIComplete,
		ExpiresIn:               started.ExpiresIn,
		Interval:                max(started.Interval, 3),
	}, nil
}

// ConnectStatus is "pending", "connected", "denied" or "expired".
type ConnectStatus struct {
	Status string `json:"status"`
}

func (s *Server) connectPoll(c *plugin.Call) (any, error) {
	if conn, _ := s.current(); conn != nil {
		return ConnectStatus{Status: "connected"}, nil
	}
	s.mu.RLock()
	pending := s.pending
	s.mu.RUnlock()
	if pending == nil || time.Now().After(pending.expiresAt) {
		return ConnectStatus{Status: "expired"}, nil
	}
	result, err := modelflare.PollConnect(c.Context(), s.opts.ModelflareURL, pending.pollToken)
	switch {
	case modelflare.IsCode(err, "authorization_pending"), modelflare.IsCode(err, "slow_down"):
		return ConnectStatus{Status: "pending"}, nil
	case modelflare.IsCode(err, "access_denied"):
		s.clearPending(pending)
		return ConnectStatus{Status: "denied"}, nil
	case modelflare.IsCode(err, "expired_token"):
		s.clearPending(pending)
		return ConnectStatus{Status: "expired"}, nil
	case err != nil:
		return nil, err
	}
	conn := &store.Connection{
		ModelflareURL:  s.opts.ModelflareURL,
		InstanceURL:    pending.instanceURL,
		EnterpriseID:   result.Enterprise.ID,
		EnterpriseName: result.Enterprise.Name,
		KeyPrefix:      result.Enterprise.KeyPrefix,
		AdminKey:       result.AdminKey,
		Issuer:         result.OIDC.Issuer,
		ClientID:       result.OIDC.ClientID,
		ClientSecret:   result.OIDC.ClientSecret,
		ConnectedAt:    time.Now().UTC(),
	}
	if err := s.opts.Store.Save(conn); err != nil {
		// The secrets were returned once; without saving them the
		// administrator has to connect again.
		slog.Error("saving the connection failed", "err", err)
		return nil, plugin.Errorf(http.StatusInternalServerError, "save_failed",
			"connected, but the console could not save the connection; check the data directory and connect again")
	}
	s.clearPending(pending)
	s.setConnection(conn)
	slog.Info("console connected", "enterprise", conn.EnterpriseID, "name", conn.EnterpriseName)
	return ConnectStatus{Status: "connected"}, nil
}

func (s *Server) clearPending(p *pendingConnect) {
	s.mu.Lock()
	if s.pending == p {
		s.pending = nil
	}
	s.mu.Unlock()
}
