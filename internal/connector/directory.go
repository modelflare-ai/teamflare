package connector

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Person is someone in a company directory. ID is the directory's own ID;
// the console stores it as "<type>:<ID>".
type Person struct {
	ID         string
	Email      string
	Name       string
	Department string
	Active     bool
}

// Pulls reports whether the console fetches the directory itself, as
// opposed to the directory pushing changes over SCIM.
func Pulls(typ string) bool {
	switch typ {
	case "google", "ldap", "feishu", "lark", "wecom", "dingtalk":
		return true
	}
	return false
}

// FetchDirectory reads everyone in a pulled directory.
func FetchDirectory(ctx context.Context, c Connector) ([]Person, error) {
	var (
		people []Person
		err    error
	)
	switch c.Type {
	case "feishu", "lark":
		people, err = feishuDirectory(ctx, c)
	case "wecom":
		people, err = wecomDirectory(ctx, c)
	case "dingtalk":
		people, err = dingtalkDirectory(ctx, c)
	case "google":
		people, err = googleDirectory(ctx, c)
	case "ldap":
		people, err = ldapDirectory(ctx, c)
	default:
		return nil, fmt.Errorf("%s does not support syncing from the console", c.Type)
	}
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := people[:0]
	for _, p := range people {
		p.ID = strings.TrimSpace(p.ID)
		if p.ID == "" || seen[p.ID] {
			continue
		}
		seen[p.ID] = true
		p.Email = strings.ToLower(strings.TrimSpace(p.Email))
		p.Name = strings.TrimSpace(p.Name)
		p.Department = strings.TrimSpace(p.Department)
		out = append(out, p)
	}
	return out, nil
}

// tokenCache keeps provider access tokens until shortly before they expire.
type tokenCache struct {
	mu     sync.Mutex
	tokens map[string]cachedToken
}

type cachedToken struct {
	value   string
	expires time.Time
}

var tokens = &tokenCache{tokens: map[string]cachedToken{}}

func (t *tokenCache) get(key string, fetch func() (string, time.Duration, error)) (string, error) {
	t.mu.Lock()
	cached, ok := t.tokens[key]
	t.mu.Unlock()
	if ok && time.Now().Before(cached.expires) {
		return cached.value, nil
	}
	value, ttl, err := fetch()
	if err != nil {
		return "", err
	}
	if ttl <= 0 {
		ttl = time.Hour
	}
	t.mu.Lock()
	t.tokens[key] = cachedToken{value: value, expires: time.Now().Add(ttl - 5*time.Minute)}
	t.mu.Unlock()
	return value, nil
}

// forget drops a cached token after the provider rejected it.
func (t *tokenCache) forget(key string) {
	t.mu.Lock()
	delete(t.tokens, key)
	t.mu.Unlock()
}
