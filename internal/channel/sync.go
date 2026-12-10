package channel

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"
)

const (
	// backfillDays is how far back the first sync reads usage.
	backfillDays = 30
	// usageRetentionDays is how long daily usage is kept: a year for the
	// overview calendar, and a little more.
	usageRetentionDays = 400
	// recentDays and recentPerChannel bound the request log kept per channel.
	recentDays       = 7
	recentPerChannel = 5000
	// syncPages bounds the calls one sync makes to read a channel's usage.
	syncPages = 300
)

// UsageData is what channel-usage.enc keeps: per channel where reading
// stopped, daily sums, and the latest requests for the request log. Only
// keys the console made count; other keys on the same account are the
// account owner's business.
type UsageData struct {
	Cursors map[string]Cursor `json:"cursors"`
	// Days sums usage by day (in Zone), channel, member and model, keyed
	// "day|channel|member|model".
	Days   map[string]*Totals `json:"days"`
	Zone   string             `json:"zone"`
	Recent []Record           `json:"recent"`
}

// Totals add up requests.
type Totals struct {
	Requests   int64   `json:"n"`
	Input      int64   `json:"in"`
	Output     int64   `json:"out"`
	CacheRead  int64   `json:"cr,omitempty"`
	CacheWrite int64   `json:"cw,omitempty"`
	CostUSD    float64 `json:"usd"`
	LastAt     int64   `json:"last,omitempty"`
}

func (t *Totals) add(r Record) {
	t.Requests++
	t.Input += r.Input
	t.Output += r.Output
	t.CacheRead += r.CacheRead
	t.CacheWrite += r.CacheWrite
	t.CostUSD += r.CostUSD
	t.LastAt = max(t.LastAt, r.Time)
}

// Row is one day of one member's use of one model on one channel.
type Row struct {
	Day     string
	Channel string
	Member  string
	Model   string
	Totals
}

func (m *Manager) loadUsage() (UsageData, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.usageData == nil {
		u, err := m.usage.Load()
		if err != nil {
			return UsageData{}, err
		}
		m.usageData = &u
	}
	return *m.usageData, nil
}

func (m *Manager) updateUsage(fn func(u *UsageData) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, err := m.usage.Update(fn)
	if err != nil {
		return err
	}
	m.usageData = &u
	return nil
}

// forgetUsage drops what was read from a channel that was disconnected.
func (m *Manager) forgetUsage(id string) error {
	return m.updateUsage(func(u *UsageData) error {
		delete(u.Cursors, id)
		for k := range u.Days {
			if strings.Split(k, "|")[1] == id {
				delete(u.Days, k)
			}
		}
		u.Recent = slices.DeleteFunc(u.Recent, func(r Record) bool { return r.Channel == id })
		return nil
	})
}

// Rows lists daily usage on the channels keep says to keep, or on all.
func (m *Manager) Rows(keep func(channel string) bool) []Row {
	u, err := m.loadUsage()
	if err != nil {
		slog.Error("reading channel usage failed", "err", err)
		return nil
	}
	out := make([]Row, 0, len(u.Days))
	for k, t := range u.Days {
		parts := strings.SplitN(k, "|", 4)
		if len(parts) != 4 || (keep != nil && !keep(parts[1])) {
			continue
		}
		out = append(out, Row{Day: parts[0], Channel: parts[1], Member: parts[2], Model: parts[3], Totals: *t})
	}
	return out
}

// Recent lists the latest requests on a channel, newest first.
func (m *Manager) Recent(channel string) []Record {
	u, err := m.loadUsage()
	if err != nil {
		return nil
	}
	var out []Record
	for _, r := range u.Recent {
		if r.Channel == channel {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b Record) int { return int(b.Time - a.Time) })
	return out
}

// SyncAll refreshes every channel: balance, what each key the console made
// looks like now, and new usage. zone is the report time zone days are
// counted in.
func (m *Manager) SyncAll(ctx context.Context, zone string) {
	channels, err := m.Channels()
	if err != nil {
		slog.Error("reading channels failed", "err", err)
		return
	}
	for _, c := range channels {
		if err := m.Sync(ctx, c.ID, zone); err != nil {
			slog.Warn("syncing a channel failed", "channel", c.ID, "kind", c.Kind, "err", err)
		}
	}
}

// Sync refreshes one channel.
func (m *Manager) Sync(ctx context.Context, id, zone string) error {
	m.syncMu.Lock()
	defer m.syncMu.Unlock()
	c, err := m.Channel(id)
	if err != nil {
		return err
	}
	if _, err := m.check(ctx, c); err != nil {
		return err
	}
	c, _ = m.Channel(id)
	cl := m.clientFor(c)
	if err := m.refreshKeys(ctx, c, cl); err != nil {
		m.remember(id, func(h *Health) { h.Error = errorText(err) })
		return err
	}
	if err := m.readUsage(ctx, c, cl, zone); err != nil {
		m.remember(id, func(h *Health) { h.Error = errorText(err) })
		return err
	}
	now := m.now().UTC()
	m.remember(id, func(h *Health) { h.SyncedAt = &now })
	return nil
}

// refreshKeys takes what the channel says about the keys the console made,
// and forgets the ones deleted there.
func (m *Manager) refreshKeys(ctx context.Context, c Channel, cl client) error {
	remote, err := cl.keys(ctx)
	if err != nil {
		return err
	}
	byID := map[int64]Key{}
	for _, k := range remote {
		byID[k.Remote] = k
	}
	now := m.now().UTC()
	_, err = m.update(func(d *Data) error {
		for i := range d.Keys {
			k := &d.Keys[i]
			if k.Channel != c.ID || k.GoneAt != nil {
				continue
			}
			if r, ok := byID[k.Remote]; ok {
				k.RemoteKey = keepMasked(r.RemoteKey, k.Masked)
			} else {
				k.GoneAt = &now
				k.Secret = ""
			}
		}
		d.Keys = slices.DeleteFunc(d.Keys, func(k Key) bool { return k.GoneAt != nil && now.Sub(*k.GoneAt) > goneRetention })
		return nil
	})
	return err
}

// readUsage reads new requests and adds those on the console's keys.
func (m *Manager) readUsage(ctx context.Context, c Channel, cl client, zone string) error {
	u, err := m.loadUsage()
	if err != nil {
		return err
	}
	cursor := u.Cursors[c.ID]
	if cursor == (Cursor{}) && c.Kind == KindNewAPI {
		cursor.Time = m.now().AddDate(0, 0, -backfillDays).Unix()
	}
	records, next, readErr := cl.usage(ctx, cursor, syncPages)
	d, err := m.load()
	if err != nil {
		return err
	}
	owners := map[int64]Key{}
	for _, k := range d.Keys {
		if k.Channel == c.ID {
			owners[k.Remote] = k
		}
	}
	loc := loadZone(zone)
	err = m.updateUsage(func(u *UsageData) error {
		if u.Cursors == nil {
			u.Cursors = map[string]Cursor{}
		}
		if u.Days == nil {
			u.Days = map[string]*Totals{}
		}
		u.Zone = zone
		for _, r := range records {
			k, ok := owners[r.Key]
			if !ok {
				continue
			}
			r.Channel, r.MemberID = c.ID, k.MemberID
			if r.KeyName == "" {
				r.KeyName = k.Name
			}
			day := time.Unix(r.Time, 0).In(loc).Format(time.DateOnly)
			key := day + "|" + c.ID + "|" + k.MemberID + "|" + r.Model
			t := u.Days[key]
			if t == nil {
				t = &Totals{}
				u.Days[key] = t
			}
			t.add(r)
			u.Recent = append(u.Recent, r)
		}
		if next != (Cursor{}) {
			u.Cursors[c.ID] = next
		}
		prune(u, m.now())
		return nil
	})
	if readErr != nil {
		return readErr
	}
	return err
}

// prune drops daily sums past the retention and keeps the request log to
// the latest requests of each channel.
func prune(u *UsageData, now time.Time) {
	oldest := now.AddDate(0, 0, -usageRetentionDays).Format(time.DateOnly)
	for k := range u.Days {
		if k[:min(len(k), 10)] < oldest {
			delete(u.Days, k)
		}
	}
	since := now.AddDate(0, 0, -recentDays).Unix()
	u.Recent = slices.DeleteFunc(u.Recent, func(r Record) bool { return r.Time < since })
	slices.SortFunc(u.Recent, func(a, b Record) int { return int(b.Time - a.Time) })
	count := map[string]int{}
	u.Recent = slices.DeleteFunc(u.Recent, func(r Record) bool {
		count[r.Channel]++
		return count[r.Channel] > recentPerChannel
	})
}

// loadZone reads a report time zone; empty or unknown is UTC.
func loadZone(name string) *time.Location {
	if name == "" || name == "UTC" {
		return time.UTC
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}
