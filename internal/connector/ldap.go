package connector

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-ldap/ldap/v3"
)

// ldapDirectory reads people from LDAP or Active Directory. The connection
// is always encrypted: ldaps:// directly, ldap:// through StartTLS, so the
// bind password never crosses the network in the clear.
func ldapDirectory(ctx context.Context, c Connector) ([]Person, error) {
	u, err := url.Parse(c.Get("url"))
	if err != nil || (u.Scheme != "ldaps" && u.Scheme != "ldap") || u.Host == "" {
		return nil, errors.New("the LDAP URL must start with ldaps:// or ldap://")
	}
	if BlockPrivateNetworks {
		return nil, errors.New("LDAP sync is only available in a self-hosted console")
	}
	host := u.Hostname()
	tlsConfig := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(2 * time.Minute)
	}
	conn, err := ldap.DialURL(u.String(),
		ldap.DialWithDialer(&net.Dialer{Timeout: 10 * time.Second}),
		ldap.DialWithTLSConfig(tlsConfig))
	if err != nil {
		return nil, fmt.Errorf("connecting to the directory: %w", err)
	}
	defer conn.Close()
	conn.SetTimeout(time.Until(deadline))
	if u.Scheme == "ldap" {
		if err := conn.StartTLS(tlsConfig); err != nil {
			return nil, fmt.Errorf("the directory does not offer StartTLS: %w", err)
		}
	}
	if err := conn.Bind(c.Get("bind_dn"), c.Get("bind_password")); err != nil {
		return nil, fmt.Errorf("signing in to the directory: %w", err)
	}
	idAttr := c.Get("id_attribute")
	attrs := []string{idAttr, "mail", "displayName", "cn", "department", "userAccountControl"}
	req := ldap.NewSearchRequest(c.Get("base_dn"), ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 0, 0, false,
		c.Get("user_filter"), attrs, nil)
	result, err := conn.SearchWithPaging(req, 500)
	if err != nil {
		return nil, fmt.Errorf("searching the directory: %w", err)
	}
	people := make([]Person, 0, len(result.Entries))
	for _, e := range result.Entries {
		raw := e.GetRawAttributeValue(idAttr)
		id := string(raw)
		// objectGUID and other binary IDs are stored base64-encoded.
		if !utf8.Valid(raw) || strings.ContainsFunc(id, func(r rune) bool { return r < 0x20 }) {
			id = base64.StdEncoding.EncodeToString(raw)
		}
		active := true
		if uac, err := strconv.Atoi(e.GetAttributeValue("userAccountControl")); err == nil && uac&2 != 0 {
			active = false
		}
		people = append(people, Person{
			ID:         id,
			Email:      e.GetAttributeValue("mail"),
			Name:       firstNonEmpty(e.GetAttributeValue("displayName"), e.GetAttributeValue("cn")),
			Department: e.GetAttributeValue("department"),
			Active:     active,
		})
	}
	return people, nil
}
