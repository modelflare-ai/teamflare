package connector

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	saml2 "github.com/russellhaering/gosaml2"
	"github.com/russellhaering/gosaml2/types"
	dsig "github.com/russellhaering/goxmldsig"
)

type samlIDP struct {
	entityID string
	ssoURL   string
	certs    []*x509.Certificate
	fetched  time.Time
}

var (
	samlMu        sync.Mutex
	samlIDPs      = map[string]*samlIDP{}
	samlSeen      = map[string]time.Time{}
	samlSeenSwept time.Time
)

// samlMetadata reads the identity provider's metadata, from its URL or the
// pasted XML, and caches it for an hour.
func samlMetadata(ctx context.Context, c Connector) (*samlIDP, error) {
	source := c.Get("metadata_url") + "\n" + c.Get("metadata_xml")
	sum := sha256.Sum256([]byte(source))
	cacheKey := base64.RawURLEncoding.EncodeToString(sum[:])
	samlMu.Lock()
	idp := samlIDPs[cacheKey]
	samlMu.Unlock()
	if idp != nil && time.Since(idp.fetched) < time.Hour {
		return idp, nil
	}
	raw := []byte(c.Get("metadata_xml"))
	if len(raw) == 0 {
		var err error
		if raw, err = fetchText(ctx, c.Get("metadata_url")); err != nil {
			return nil, fmt.Errorf("reading the identity provider's metadata: %w", err)
		}
	}
	idp, err := parseSAMLMetadata(raw)
	if err != nil {
		return nil, err
	}
	samlMu.Lock()
	samlIDPs[cacheKey] = idp
	samlMu.Unlock()
	return idp, nil
}

func parseSAMLMetadata(raw []byte) (*samlIDP, error) {
	var md types.EntityDescriptor
	if err := xml.Unmarshal(raw, &md); err != nil || md.IDPSSODescriptor == nil {
		// Some providers wrap the descriptor in EntitiesDescriptor.
		var many struct {
			Entities []types.EntityDescriptor `xml:"EntityDescriptor"`
		}
		if xml.Unmarshal(raw, &many) != nil {
			return nil, errors.New("the metadata is not SAML 2.0 identity provider metadata")
		}
		found := false
		for _, e := range many.Entities {
			if e.IDPSSODescriptor != nil {
				md, found = e, true
				break
			}
		}
		if !found {
			return nil, errors.New("the metadata has no identity provider")
		}
	}
	idp := &samlIDP{entityID: md.EntityID, fetched: time.Now()}
	for _, s := range md.IDPSSODescriptor.SingleSignOnServices {
		if s.Binding == saml2.BindingHttpRedirect {
			idp.ssoURL = s.Location
			break
		}
	}
	for _, kd := range md.IDPSSODescriptor.KeyDescriptors {
		if kd.Use != "" && kd.Use != "signing" {
			continue
		}
		for _, c := range kd.KeyInfo.X509Data.X509Certificates {
			der, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(c.Data), ""))
			if err != nil {
				continue
			}
			cert, err := x509.ParseCertificate(der)
			if err == nil {
				idp.certs = append(idp.certs, cert)
			}
		}
	}
	switch {
	case idp.entityID == "":
		return nil, errors.New("the metadata names no identity provider")
	case idp.ssoURL == "":
		return nil, errors.New("the identity provider offers no HTTP-Redirect sign-in")
	case len(idp.certs) == 0:
		return nil, errors.New("the metadata has no signing certificate")
	}
	return idp, nil
}

func samlServiceProvider(idp *samlIDP, ep Endpoints) *saml2.SAMLServiceProvider {
	return &saml2.SAMLServiceProvider{
		IdentityProviderSSOURL:      idp.ssoURL,
		IdentityProviderSSOBinding:  saml2.BindingHttpRedirect,
		IdentityProviderIssuer:      idp.entityID,
		AssertionConsumerServiceURL: ep.SAMLACS,
		ServiceProviderIssuer:       ep.SAMLEntityID,
		AudienceURI:                 ep.SAMLEntityID,
		IDPCertificateStore:         &dsig.MemoryX509CertificateStore{Roots: idp.certs},
		AllowMissingAttributes:      true,
	}
}

// samlRequestID is the AuthnRequest ID a sign-in sends, so the assertion's
// InResponseTo can be tied back to it.
func samlRequestID(st LoginState) string { return "_" + st.Nonce }

func samlBegin(ctx context.Context, c Connector, ep Endpoints, st LoginState) (string, error) {
	idp, err := samlMetadata(ctx, c)
	if err != nil {
		return "", err
	}
	sp := samlServiceProvider(idp, ep)
	doc, err := sp.BuildAuthRequestDocument()
	if err != nil {
		return "", err
	}
	doc.Root().CreateAttr("ID", samlRequestID(st))
	return sp.BuildAuthURLFromDocument(st.State, doc)
}

var samlEmailAttributes = []string{
	"email", "mail", "Email", "emailaddress",
	"http://schemas.xmlsoap.org/ws/2005/05/identity/claims/emailaddress",
	"urn:oid:0.9.2342.19200300.100.1.3",
}

var samlNameAttributes = []string{
	"displayName", "name", "cn",
	"http://schemas.microsoft.com/identity/claims/displayname",
	"http://schemas.xmlsoap.org/ws/2005/05/identity/claims/name",
	"urn:oid:2.16.840.1.113730.3.1.241",
}

func samlFinish(ctx context.Context, c Connector, ep Endpoints, r *http.Request, st LoginState) (Identity, error) {
	encoded := r.PostFormValue("SAMLResponse")
	if encoded == "" {
		return Identity{}, ErrDenied
	}
	idp, err := samlMetadata(ctx, c)
	if err != nil {
		return Identity{}, err
	}
	info, err := samlServiceProvider(idp, ep).RetrieveAssertionInfo(encoded)
	if err != nil {
		return Identity{}, fmt.Errorf("the identity provider's answer was refused: %w", err)
	}
	if info.WarningInfo != nil && (info.WarningInfo.InvalidTime || info.WarningInfo.NotInAudience) {
		return Identity{}, errors.New("the identity provider's answer is expired or meant for another application")
	}
	for _, a := range info.Assertions {
		if a.Subject == nil || a.Subject.SubjectConfirmation == nil || a.Subject.SubjectConfirmation.SubjectConfirmationData == nil ||
			a.Subject.SubjectConfirmation.SubjectConfirmationData.InResponseTo != samlRequestID(st) {
			return Identity{}, errors.New("the identity provider's answer does not belong to this sign-in")
		}
		if !samlFirstUse(a.ID) {
			return Identity{}, errors.New("the identity provider's answer was already used")
		}
	}
	if info.NameID == "" {
		return Identity{}, errors.New("the identity provider named nobody")
	}
	id := Identity{ExternalID: "saml:" + info.NameID, EmailVerified: true}
	for _, k := range samlEmailAttributes {
		if v := info.Values.Get(k); v != "" {
			id.Email = v
			break
		}
	}
	if id.Email == "" && strings.Contains(info.NameID, "@") {
		id.Email = info.NameID
	}
	for _, k := range samlNameAttributes {
		if v := info.Values.Get(k); v != "" {
			id.Name = v
			break
		}
	}
	return id, nil
}

// samlFirstUse records an assertion ID and reports whether it is new, so
// an intercepted answer cannot be replayed while it is still valid.
func samlFirstUse(assertionID string) bool {
	samlMu.Lock()
	defer samlMu.Unlock()
	now := time.Now()
	if now.Sub(samlSeenSwept) > 10*time.Minute {
		for k, t := range samlSeen {
			if now.Sub(t) > time.Hour {
				delete(samlSeen, k)
			}
		}
		samlSeenSwept = now
	}
	if assertionID == "" {
		return false
	}
	if _, ok := samlSeen[assertionID]; ok {
		return false
	}
	samlSeen[assertionID] = now
	return true
}

// SAMLMetadata is this console's service provider metadata.
func SAMLMetadata(ep Endpoints) []byte {
	var b strings.Builder
	b.WriteString(xml.Header)
	b.WriteString(`<md:EntityDescriptor xmlns:md="urn:oasis:names:tc:SAML:2.0:metadata" entityID="`)
	_ = xml.EscapeText(&b, []byte(ep.SAMLEntityID))
	b.WriteString(`"><md:SPSSODescriptor AuthnRequestsSigned="false" WantAssertionsSigned="true" protocolSupportEnumeration="urn:oasis:names:tc:SAML:2.0:protocol">`)
	b.WriteString(`<md:NameIDFormat>urn:oasis:names:tc:SAML:1.1:nameid-format:emailAddress</md:NameIDFormat>`)
	b.WriteString(`<md:AssertionConsumerService Binding="urn:oasis:names:tc:SAML:2.0:bindings:HTTP-POST" index="1" Location="`)
	_ = xml.EscapeText(&b, []byte(ep.SAMLACS))
	b.WriteString(`"/></md:SPSSODescriptor></md:EntityDescriptor>`)
	return []byte(b.String())
}
