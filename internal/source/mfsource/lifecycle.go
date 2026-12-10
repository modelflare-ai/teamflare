package mfsource

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/modelflare-ai/teamflare/internal/modelflare"
	"github.com/modelflare-ai/teamflare/internal/source"
)

// ---- Routes ----

func (s *Source) Groups(ctx context.Context) ([]source.Group, error) {
	var list modelflare.List[modelflare.Group]
	if err := s.c.Get(ctx, "/groups", nil, &list); err != nil {
		return nil, err
	}
	out := make([]source.Group, 0, len(list.Items))
	for _, g := range list.Items {
		out = append(out, source.Group{
			ID: g.ID, Label: g.Label, Description: g.Description, Note: g.Note,
			Family: g.Family, ContentType: g.ContentType, Ratio: g.Ratio, ModelRatioOnly: g.ModelRatioOnly,
			Default: g.Default, Recommended: g.Recommended, RPM: g.RPM, Unlocked: g.Unlocked,
			FallbackRequired: g.FallbackRequired, UnlockTopupUSD: g.UnlockTopupUSD,
		})
	}
	return out, nil
}

// ---- Keys ----

func (s *Source) RevealKey(ctx context.Context, id string) (string, error) {
	n, err := parseID(id)
	if err != nil {
		return "", err
	}
	var out struct {
		Secret string `json:"secret"`
	}
	if err := s.c.Do(ctx, http.MethodPost, "/keys/"+strconv.Itoa(n)+"/reveal", nil, &out); err != nil {
		return "", mapErr(err)
	}
	return out.Secret, nil
}

func (s *Source) RotateKey(ctx context.Context, id string) (source.CreatedKey, error) {
	n, err := parseID(id)
	if err != nil {
		return source.CreatedKey{}, err
	}
	var out modelflare.CreatedKey
	if err := s.c.Do(ctx, http.MethodPost, "/keys/"+strconv.Itoa(n)+"/rotate", nil, &out); err != nil {
		return source.CreatedKey{}, mapErr(err)
	}
	members, err := s.memberNames(ctx)
	if err != nil {
		return source.CreatedKey{}, err
	}
	return source.CreatedKey{Key: keyOf(out.Key, members), Secret: out.Secret}, nil
}

func keyIDs(ids []string) []int {
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if n, err := parseID(id); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func (s *Source) RevealKeys(ctx context.Context, ids []string) (map[string]string, error) {
	var out struct {
		Secrets map[string]string `json:"secrets"`
	}
	if err := s.c.Do(ctx, http.MethodPost, "/keys/reveal", map[string]any{"ids": keyIDs(ids)}, &out); err != nil {
		return nil, mapErr(err)
	}
	if out.Secrets == nil {
		out.Secrets = map[string]string{}
	}
	return out.Secrets, nil
}

func (s *Source) RevokeKeys(ctx context.Context, ids []string) (source.KeyBatchResult, error) {
	var out struct {
		Revoked []int             `json:"revoked"`
		Failed  map[string]string `json:"failed"`
	}
	if err := s.c.Do(ctx, http.MethodPost, "/keys/revoke", map[string]any{"ids": keyIDs(ids)}, &out); err != nil {
		return source.KeyBatchResult{}, mapErr(err)
	}
	result := source.KeyBatchResult{Revoked: []string{}, Failed: out.Failed}
	if result.Failed == nil {
		result.Failed = map[string]string{}
	}
	for _, id := range out.Revoked {
		result.Revoked = append(result.Revoked, idString(id))
	}
	return result, nil
}

// ---- Invitations ----

func (s *Source) invitationOf(inv modelflare.Invitation) source.PendingInvitation {
	return source.PendingInvitation{
		ID: idString(inv.ID), Email: inv.Email, Role: inv.Role, BudgetMode: inv.BudgetMode,
		BudgetLimitUSD: inv.BudgetLimitUSD, Status: inv.Status, InvitedBy: idString(inv.InvitedBy),
		CreatedAt: unixTime(inv.CreatedAt), ExpiresAt: unixTime(inv.ExpiresAt),
	}
}

func (s *Source) Invitations(ctx context.Context) ([]source.PendingInvitation, error) {
	var list modelflare.List[modelflare.Invitation]
	if err := s.c.Get(ctx, "/invitations", url.Values{"status": {"open"}}, &list); err != nil {
		return nil, err
	}
	out := make([]source.PendingInvitation, 0, len(list.Items))
	for _, inv := range list.Items {
		out = append(out, s.invitationOf(inv))
	}
	return out, nil
}

func (s *Source) ResendInvitation(ctx context.Context, id string) (source.PendingInvitation, error) {
	n, err := parseID(id)
	if err != nil {
		return source.PendingInvitation{}, err
	}
	var out struct {
		Invitation modelflare.Invitation `json:"invitation"`
	}
	body := map[string]any{"locale": inviteLocale(source.Lang(ctx))}
	if err := s.c.Do(ctx, http.MethodPost, "/invitations/"+strconv.Itoa(n)+"/resend", body, &out); err != nil {
		return source.PendingInvitation{}, mapErr(err)
	}
	return s.invitationOf(out.Invitation), nil
}

func (s *Source) RevokeInvitation(ctx context.Context, id string) error {
	n, err := parseID(id)
	if err != nil {
		return err
	}
	return mapErr(s.c.Do(ctx, http.MethodPost, "/invitations/"+strconv.Itoa(n)+"/revoke", nil, nil))
}

// ---- Offboarding ----

func (s *Source) OffboardMember(ctx context.Context, id string) (source.Offboarded, error) {
	n, err := parseID(id)
	if err != nil {
		return source.Offboarded{}, err
	}
	var out struct {
		Member      modelflare.Member `json:"member"`
		KeysRevoked int               `json:"keys_revoked"`
	}
	if err := s.c.Do(ctx, http.MethodPost, "/members/"+strconv.Itoa(n)+"/offboard", nil, &out); err != nil {
		return source.Offboarded{}, mapErr(err)
	}
	return source.Offboarded{Member: memberOf(out.Member), KeysRevoked: out.KeysRevoked}, nil
}

// ---- Creations ----

func (s *Source) Creations(ctx context.Context, q source.CreationQuery) (source.CreationPage, error) {
	query := url.Values{}
	if q.MemberID != "" {
		query.Set("member_id", q.MemberID)
	}
	if q.Cursor != "" {
		query.Set("cursor", q.Cursor)
	}
	if q.Limit > 0 {
		query.Set("limit", strconv.Itoa(q.Limit))
	}
	var (
		page struct {
			Items      []modelflare.Creation `json:"items"`
			NextCursor string                `json:"next_cursor"`
		}
		members map[string]modelflare.Member
	)
	err := parallel(
		func() error { return s.c.Get(ctx, "/creations", query, &page) },
		func() (err error) { members, err = s.memberNames(ctx); return },
	)
	if err != nil {
		return source.CreationPage{}, err
	}
	out := source.CreationPage{Items: make([]source.Creation, 0, len(page.Items)), NextCursor: page.NextCursor}
	for _, c := range page.Items {
		memberID := idString(c.MemberID)
		item := source.Creation{
			ID: c.ID, MemberID: memberID, MemberName: members[memberID].Name, Type: c.Type,
			Model: c.Model, Prompt: c.Prompt, CostUSD: c.CostUSD, CreatedAt: unixTime(c.CreatedAt),
			Outputs: make([]source.CreationOutput, 0, len(c.Outputs)),
		}
		for _, o := range c.Outputs {
			item.Outputs = append(item.Outputs, source.CreationOutput{
				ID: o.ID, Type: o.Type, URL: o.URL, CoverURL: o.CoverURL, Width: o.Width, Height: o.Height, Saving: o.Saving,
			})
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (s *Source) DeleteCreation(ctx context.Context, id string) error {
	if id == "" {
		return source.ErrNotFound
	}
	return mapErr(s.c.Do(ctx, http.MethodDelete, "/creations/"+url.PathEscape(id), nil, nil))
}

// ---- Invoices ----

func (s *Source) TopupInvoice(ctx context.Context, tradeNo string) ([]byte, error) {
	if tradeNo == "" {
		return nil, source.ErrNotFound
	}
	data, err := s.c.Download(ctx, "/wallet/topups/"+url.PathEscape(tradeNo)+"/invoice")
	return data, mapErr(err)
}
