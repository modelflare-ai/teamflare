package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelflare-ai/teamflare/internal/connector"
	"github.com/modelflare-ai/teamflare/internal/dirsync"
	"github.com/modelflare-ai/teamflare/internal/modelflare"
	"github.com/modelflare-ai/teamflare/internal/plugin"
	"github.com/modelflare-ai/teamflare/internal/source/mfsource"
	"github.com/modelflare-ai/teamflare/internal/store"
)

const (
	jobInterval    = 5 * time.Minute
	syncInterval   = time.Hour
	maxRuns        = 50
	maxDeliveries  = 50
	alertRetention = 60 * 24 * time.Hour
)

// State is what the console's background jobs remember between runs.
type State struct {
	Runs     []dirsync.Run        `json:"runs"`
	LastSync map[string]time.Time `json:"last_sync"`
	// DisabledBySync lists, per directory, the members it disabled.
	DisabledBySync map[string][]int `json:"disabled_by_sync"`
	// Alerts records when each alert was sent, so it is sent once.
	Alerts map[string]int64 `json:"alerts"`
	// BlockedSince is where the next check for blocked requests starts.
	BlockedSince int64      `json:"blocked_since"`
	Deliveries   []Delivery `json:"deliveries"`
}

// Delivery is one alert sent through a channel.
type Delivery struct {
	Channel string    `json:"channel"`
	Event   string    `json:"event"`
	Time    time.Time `json:"time"`
	Error   string    `json:"error,omitempty"`
}

type runningJobs struct {
	mu      sync.Mutex
	running map[string]bool
}

func (r *runningJobs) start(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running == nil {
		r.running = map[string]bool{}
	}
	if r.running[key] {
		return false
	}
	r.running[key] = true
	return true
}

func (r *runningJobs) done(key string) {
	r.mu.Lock()
	delete(r.running, key)
	r.mu.Unlock()
}

// runJobs syncs pulled directories every hour and checks for alerts every
// five minutes, for as long as the process runs.
func (s *Server) runJobs() {
	select {
	case <-time.After(30 * time.Second):
	case <-s.stop:
		return
	}
	ticker := time.NewTicker(jobInterval)
	defer ticker.Stop()
	for {
		s.jobTick()
		select {
		case <-ticker.C:
		case <-s.stop:
			return
		}
	}
}

func (s *Server) jobTick() {
	defer func() {
		if p := recover(); p != nil {
			slog.Error("background job panicked", "panic", p)
		}
	}()
	conn, live := s.current()
	if conn == nil {
		return
	}
	settings, err := s.opts.Settings.Load()
	if err != nil {
		slog.Error("reading integrations failed", "err", err)
		return
	}
	state, err := s.opts.State.Load()
	if err != nil {
		slog.Error("reading job state failed", "err", err)
		return
	}
	ctx := context.Background()
	for _, c := range settings.ByCategory(connector.Directory) {
		if !connector.Pulls(c.Type) || time.Since(state.LastSync[c.Key()]) < syncInterval {
			continue
		}
		if _, err := s.syncDirectory(ctx, live, c); err != nil {
			slog.Warn("directory sync skipped", "connector", c.Key(), "err", err)
		}
	}
	if channels := settings.ByCategory(connector.Notify); len(channels) > 0 {
		s.checkAlerts(ctx, conn, live, channels)
	}
	if s.opts.Channels != nil && s.opts.Channels.Any() {
		cctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
		s.opts.Channels.Wrap(live, live).AlignMembers(cctx)
		s.opts.Channels.SyncAll(cctx, s.reportZone(cctx))
		cancel()
	}
}

// syncDirectory reads a pulled directory and applies it. A sync already
// running for the directory is not started twice.
func (s *Server) syncDirectory(ctx context.Context, live *mfsource.Source, c connector.Connector) (dirsync.Run, error) {
	key := c.Key()
	if !s.running.start(key) {
		return dirsync.Run{}, plugin.Errorf(409, "sync_running", "a sync of this directory is already running")
	}
	defer s.running.done(key)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	state, err := s.opts.State.Load()
	if err != nil {
		return dirsync.Run{}, err
	}
	disabled := map[int]bool{}
	for _, id := range state.DisabledBySync[key] {
		disabled[id] = true
	}
	started := time.Now()
	people, err := connector.FetchDirectory(ctx, c)
	var run dirsync.Run
	if err != nil {
		run = dirsync.Run{Connector: key, StartedAt: started, FinishedAt: time.Now(), Error: err.Error()}
	} else {
		run, disabled = dirsync.Sync(ctx, live.Client(), c.Type, people, disabled)
	}
	ids := make([]int, 0, len(disabled))
	for id := range disabled {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	_, err = s.opts.State.Update(func(st *State) error {
		st.Runs = append([]dirsync.Run{run}, st.Runs...)
		if len(st.Runs) > maxRuns {
			st.Runs = st.Runs[:maxRuns]
		}
		if st.LastSync == nil {
			st.LastSync = map[string]time.Time{}
		}
		st.LastSync[key] = run.FinishedAt
		if st.DisabledBySync == nil {
			st.DisabledBySync = map[string][]int{}
		}
		st.DisabledBySync[key] = ids
		return nil
	})
	if err != nil {
		slog.Error("saving a sync run failed", "err", err)
	}
	slog.Info("directory sync", "connector", key, "people", run.People, "created", run.Created,
		"updated", run.Updated, "disabled", run.Disabled, "problems", len(run.Problems), "error", run.Error)
	conn, _ := s.current()
	if conn != nil {
		if msg, ok := syncMessage(conn, c.Type, run); ok {
			s.broadcast(ctx, live, msg)
		}
	}
	return run, nil
}

// broadcast sends a message through every notification channel.
func (s *Server) broadcast(ctx context.Context, live *mfsource.Source, msg connector.Message) {
	settings, err := s.opts.Settings.Load()
	if err != nil {
		return
	}
	channels := settings.ByCategory(connector.Notify)
	if len(channels) == 0 {
		return
	}
	var admins []string
	for _, ch := range channels {
		if ch.Type == "email" && admins == nil {
			admins, _ = adminEmails(ctx, live.Client())
		}
		err := connector.Send(ctx, ch, msg, admins)
		if err != nil {
			slog.Warn("sending an alert failed", "channel", ch.Type, "event", msg.Event, "err", err)
		}
		s.recordDelivery(ch.Type, msg.Event, err)
	}
}

func (s *Server) recordDelivery(channel, event string, err error) {
	d := Delivery{Channel: channel, Event: event, Time: time.Now().UTC()}
	if err != nil {
		d.Error = err.Error()
	}
	_, _ = s.opts.State.Update(func(st *State) error {
		st.Deliveries = append([]Delivery{d}, st.Deliveries...)
		if len(st.Deliveries) > maxDeliveries {
			st.Deliveries = st.Deliveries[:maxDeliveries]
		}
		return nil
	})
}

// adminEmails are where an email channel without its own recipients
// sends alerts: every active owner and admin.
func adminEmails(ctx context.Context, api *modelflare.Client) ([]string, error) {
	members, err := api.AllMembers(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, m := range members {
		if (m.Role == "owner" || m.Role == "admin") && m.Status == "active" {
			if email := firstNonEmpty(m.Email, m.ContactEmail); email != "" {
				out = append(out, email)
			}
		}
	}
	return out, nil
}

// alertOnce sends a message unless the alert with the key was sent before.
func (s *Server) alertOnce(ctx context.Context, live *mfsource.Source, key string, msg connector.Message) {
	state, err := s.opts.State.Load()
	if err != nil || state.Alerts[key] != 0 {
		return
	}
	_, _ = s.opts.State.Update(func(st *State) error {
		if st.Alerts == nil {
			st.Alerts = map[string]int64{}
		}
		st.Alerts[key] = time.Now().Unix()
		return nil
	})
	s.broadcast(ctx, live, msg)
}

func budgetLevel(b modelflare.Budget) int {
	if b.Mode == "unlimited" || b.LimitUSD <= 0 {
		return 0
	}
	switch {
	case b.UsedUSD >= b.LimitUSD:
		return 100
	case b.UsedUSD >= 0.8*b.LimitUSD:
		return 80
	}
	return 0
}

// budgetPeriod names the allocation a budget alert is for, so a new month
// or a changed limit can alert again.
func budgetPeriod(b modelflare.Budget) string {
	if b.Mode == "monthly" {
		return strconv.Itoa(b.Period)
	}
	return b.Mode + "-" + strconv.FormatFloat(b.LimitUSD, 'f', 2, 64)
}

// checkAlerts looks for a low balance, departments at 80% or 100% of their
// budget, members who used up theirs, and requests blocked for sensitive
// data.
func (s *Server) checkAlerts(ctx context.Context, conn *store.Connection, live *mfsource.Source, _ []connector.Connector) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	api := live.Client()
	var wallet modelflare.Wallet
	if err := api.Get(ctx, "/wallet", nil, &wallet); err == nil {
		if wallet.AlertBelowUSD > 0 && wallet.BalanceUSD < wallet.AlertBelowUSD {
			s.alertOnce(ctx, live, "balance_low", balanceMessage(conn, wallet))
		} else {
			s.clearAlert("balance_low")
		}
	}
	if depts, err := api.Departments(ctx); err == nil {
		for _, d := range depts {
			if level := budgetLevel(d.Budget); level > 0 {
				key := fmt.Sprintf("department:%d:%s:%d", d.ID, budgetPeriod(d.Budget), level)
				s.alertOnce(ctx, live, key, departmentBudgetMessage(conn, d, level))
			}
		}
	}
	if members, err := api.AllMembers(ctx); err == nil {
		for _, m := range members {
			if m.Status == "active" && budgetLevel(m.Budget) == 100 {
				key := fmt.Sprintf("member:%d:%s:100", m.ID, budgetPeriod(m.Budget))
				s.alertOnce(ctx, live, key, memberBudgetMessage(conn, m))
			}
		}
	}
	s.checkBlocked(ctx, conn, live)
	s.pruneAlerts()
}

func (s *Server) clearAlert(key string) {
	state, err := s.opts.State.Load()
	if err != nil || state.Alerts[key] == 0 {
		return
	}
	_, _ = s.opts.State.Update(func(st *State) error {
		delete(st.Alerts, key)
		return nil
	})
}

func (s *Server) pruneAlerts() {
	cutoff := time.Now().Add(-alertRetention).Unix()
	_, _ = s.opts.State.Update(func(st *State) error {
		for k, at := range st.Alerts {
			if at < cutoff && k != "balance_low" {
				delete(st.Alerts, k)
			}
		}
		return nil
	})
}

// checkBlocked sums up requests blocked since the last check. The first
// check only starts the clock.
func (s *Server) checkBlocked(ctx context.Context, conn *store.Connection, live *mfsource.Source) {
	state, err := s.opts.State.Load()
	if err != nil {
		return
	}
	now := time.Now().Unix()
	since := state.BlockedSince
	if since == 0 {
		_, _ = s.opts.State.Update(func(st *State) error { st.BlockedSince = now; return nil })
		return
	}
	var page modelflare.Page[modelflare.RedactionEvent]
	q := url.Values{"action": {"block"}, "from": {strconv.FormatInt(since, 10)}, "to": {strconv.FormatInt(now, 10)}, "page_size": {"100"}}
	if err := live.Client().Get(ctx, "/redaction/events", q, &page); err != nil {
		return
	}
	_, _ = s.opts.State.Update(func(st *State) error { st.BlockedSince = now; return nil })
	if page.Total == 0 {
		return
	}
	s.broadcast(ctx, live, blockedMessage(conn, page))
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
