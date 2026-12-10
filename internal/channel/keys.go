package channel

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
)

// goneRetention is how long a deleted key is remembered, so usage read
// after it was deleted is still its member's.
const goneRetention = 3 * 24 * time.Hour

// ownedKey returns a live key the console made, by its ID.
func (m *Manager) ownedKey(id string) (Key, Channel, error) {
	d, err := m.load()
	if err != nil {
		return Key{}, Channel{}, err
	}
	for _, k := range d.Keys {
		if k.ID == id && k.GoneAt == nil {
			for _, c := range d.Channels {
				if c.ID == k.Channel {
					return k, c, nil
				}
			}
		}
	}
	return Key{}, Channel{}, ErrNotFound
}

// Key returns a key the console made.
func (m *Manager) Key(id string) (Key, error) {
	k, _, err := m.ownedKey(id)
	return k, err
}

// saveKey records a key the console made or what the channel now says
// about it.
func (m *Manager) saveKey(k Key) error {
	_, err := m.update(func(d *Data) error {
		for i := range d.Keys {
			if d.Keys[i].ID == k.ID {
				d.Keys[i] = k
				return nil
			}
		}
		d.Keys = append(d.Keys, k)
		return nil
	})
	return err
}

func (m *Manager) dropKey(id string) error {
	now := m.now().UTC()
	_, err := m.update(func(d *Data) error {
		for i := range d.Keys {
			if d.Keys[i].ID == id {
				d.Keys[i].GoneAt = &now
				d.Keys[i].Secret = ""
			}
		}
		return nil
	})
	return err
}

// CreateKey makes a key on a channel for a member.
func (m *Manager) CreateKey(ctx context.Context, channel, memberID string, in KeyChange) (Key, string, error) {
	c, err := m.Channel(channel)
	if err != nil {
		return Key{}, "", err
	}
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
		return Key{}, "", refuse("invalid_name", "name the key")
	}
	remote, secret, err := m.clientFor(c).create(ctx, in)
	if err != nil {
		return Key{}, "", err
	}
	k := Key{ID: KeyID(c.ID, remote.Remote), Channel: c.ID, Remote: remote.Remote, MemberID: memberID, RemoteKey: remote.RemoteKey}
	if c.Kind == KindSub2API {
		k.Secret = secret
	}
	if k.CreatedAt.IsZero() {
		k.CreatedAt = m.now().UTC()
	}
	return k, secret, m.saveKey(k)
}

// ChangeKey renames a key, turns it on or off or changes its limits.
func (m *Manager) ChangeKey(ctx context.Context, id string, in KeyChange) (Key, error) {
	k, c, err := m.ownedKey(id)
	if err != nil {
		return Key{}, err
	}
	remote, err := m.clientFor(c).change(ctx, k.Remote, in)
	if err != nil {
		return Key{}, m.goneIfMissing(k, err)
	}
	k.RemoteKey = keepMasked(remote.RemoteKey, k.Masked)
	if in.Enabled != nil {
		k.PausedForMember = false
	}
	return k, m.saveKey(k)
}

// keepMasked keeps the masked secret a channel shows only at creation.
func keepMasked(r RemoteKey, masked string) RemoteKey {
	if r.Masked == "" {
		r.Masked = masked
	}
	return r
}

// goneIfMissing forgets a key the channel no longer has.
func (m *Manager) goneIfMissing(k Key, err error) error {
	var re *remoteError
	if errors.As(err, &re) && (re.Status == 404 || strings.Contains(strings.ToLower(re.Message), "not found") || strings.Contains(re.Message, "不存在")) {
		_ = m.dropKey(k.ID)
		return ErrNotFound
	}
	return err
}

// RevokeKey deletes a key on its channel.
func (m *Manager) RevokeKey(ctx context.Context, id string) error {
	k, c, err := m.ownedKey(id)
	if err != nil {
		return err
	}
	if err := m.clientFor(c).remove(ctx, k.Remote); err != nil {
		if gone := m.goneIfMissing(k, err); errors.Is(gone, ErrNotFound) {
			return nil
		}
		return err
	}
	return m.dropKey(id)
}

// RevealKey returns a key's secret.
func (m *Manager) RevealKey(ctx context.Context, id string) (string, error) {
	k, c, err := m.ownedKey(id)
	if err != nil {
		return "", err
	}
	if k.Secret != "" {
		return k.Secret, nil
	}
	s, err := m.clientFor(c).reveal(ctx, k.Remote)
	if err != nil {
		return "", m.goneIfMissing(k, err)
	}
	return s, nil
}

// RotateKey replaces a key with a new one like it and deletes the old one.
// The new key may spend what the old one had left.
func (m *Manager) RotateKey(ctx context.Context, id string) (Key, string, error) {
	k, c, err := m.ownedKey(id)
	if err != nil {
		return Key{}, "", err
	}
	name := k.Name
	group := k.Group
	in := KeyChange{Name: &name, Group: &group}
	if k.LimitUSD != nil {
		left := max(*k.LimitUSD-k.SpendUSD, 0.01)
		in.LimitUSD = &left
	}
	if k.ExpiresAt != nil {
		exp := k.ExpiresAt.Unix()
		in.ExpiresAt = &exp
	}
	if len(k.Models) > 0 {
		models := slices.Clone(k.Models)
		in.Models = &models
	}
	if len(k.AllowedIPs) > 0 {
		ips := slices.Clone(k.AllowedIPs)
		in.AllowedIPs = &ips
	}
	if k.Status == "disabled" {
		off := false
		in.Enabled = &off
	}
	created, secret, err := m.CreateKey(ctx, c.ID, k.MemberID, in)
	if err != nil {
		return Key{}, "", err
	}
	if err := m.RevokeKey(ctx, id); err != nil {
		return created, secret, err
	}
	return created, secret, nil
}

// MemberKeys lists a member's live keys on channels.
func (m *Manager) MemberKeys(memberID string) []Key {
	keys, _ := m.Keys()
	var out []Key
	for _, k := range keys {
		if k.MemberID == memberID {
			out = append(out, k)
		}
	}
	return out
}

// RevokeMemberKeys deletes every key a member has on channels, for
// offboarding. It returns how many it deleted and the first error.
func (m *Manager) RevokeMemberKeys(ctx context.Context, memberID string) (int, error) {
	n := 0
	var first error
	for _, k := range m.MemberKeys(memberID) {
		if err := m.RevokeKey(ctx, k.ID); err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		n++
	}
	return n, first
}

// PauseMemberKeys turns a disabled member's active keys off, or back on the
// ones it turned off when the member is enabled again.
func (m *Manager) PauseMemberKeys(ctx context.Context, memberID string, pause bool) error {
	var first error
	for _, k := range m.MemberKeys(memberID) {
		if pause && k.Status != "active" || !pause && !k.PausedForMember {
			continue
		}
		on := !pause
		changed, err := m.ChangeKey(ctx, k.ID, KeyChange{Enabled: &on})
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		changed.PausedForMember = pause
		if err := m.saveKey(changed); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// Options are what a key on a channel may use: its pricing groups and, for
// a channel that limits keys by model, the models. Models is nil where
// keys are limited by group only.
type Options struct {
	Groups []Group  `json:"groups"`
	Models []string `json:"models"`
	Kind   string   `json:"kind"`
}

// Options reads a channel's groups and models.
func (m *Manager) Options(ctx context.Context, c Channel) (Options, error) {
	cl := m.clientFor(c)
	groups, err := cl.groups(ctx)
	if err != nil {
		return Options{}, err
	}
	models, err := cl.models(ctx)
	if err != nil {
		return Options{}, err
	}
	return Options{Groups: groups, Models: models, Kind: c.Kind}, nil
}
