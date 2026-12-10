// Package dirsync brings Modelflare members in line with a company
// directory: people who joined get an account, people who changed name,
// email or department are updated, and people who left are disabled, which
// stops their keys at once.
package dirsync

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/modelflare-ai/teamflare/internal/connector"
	"github.com/modelflare-ai/teamflare/internal/modelflare"
)

// Run is the outcome of one sync.
type Run struct {
	Connector  string    `json:"connector"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	People     int       `json:"people"`
	Created    int       `json:"created"`
	Linked     int       `json:"linked"`
	Updated    int       `json:"updated"`
	Disabled   int       `json:"disabled"`
	Enabled    int       `json:"enabled"`
	// Problems are changes that failed; the rest of the sync went ahead.
	Problems []string `json:"problems,omitempty"`
	// Error stopped the sync before it changed anything.
	Error string `json:"error,omitempty"`
}

func (r *Run) problem(format string, args ...any) {
	if len(r.Problems) < 20 {
		r.Problems = append(r.Problems, fmt.Sprintf(format, args...))
	}
}

// API is the part of the Admin API sync uses.
type API interface {
	AllMembers(ctx context.Context) ([]modelflare.Member, error)
	Departments(ctx context.Context) ([]modelflare.Department, error)
	CreateMember(ctx context.Context, in modelflare.MemberCreate) (modelflare.Member, error)
	PatchMember(ctx context.Context, id int, in modelflare.MemberPatch) (modelflare.Member, error)
	SetMemberEnabled(ctx context.Context, id int, enabled bool) (modelflare.Member, error)
	CreateDepartment(ctx context.Context, name string) (modelflare.Department, error)
}

// ExternalID is how a directory's person is stored on the member.
func ExternalID(typ, id string) string { return typ + ":" + id }

// displayName is the account name Modelflare keeps: at most 20 characters.
func displayName(name string) string {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > 20 {
		name = string([]rune(name)[:20])
	}
	return name
}

// Departments finds departments by name and creates missing ones.
type Departments struct {
	api    API
	byName map[string]int
	failed map[string]bool
}

// NewDepartments loads the enterprise's departments.
func NewDepartments(ctx context.Context, api API) (*Departments, error) {
	list, err := api.Departments(ctx)
	if err != nil {
		return nil, err
	}
	d := &Departments{api: api, byName: map[string]int{}, failed: map[string]bool{}}
	for _, dept := range list {
		d.byName[strings.ToLower(strings.TrimSpace(dept.Name))] = dept.ID
	}
	return d, nil
}

// Ensure returns the department's ID, creating it when it is new; 0 when
// name is empty or the department cannot be created.
func (d *Departments) Ensure(ctx context.Context, name string) (int, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" || d.failed[key] {
		return 0, nil
	}
	if id, ok := d.byName[key]; ok {
		return id, nil
	}
	dept, err := d.api.CreateDepartment(ctx, strings.TrimSpace(name))
	if err != nil {
		d.failed[key] = true
		return 0, err
	}
	d.byName[key] = dept.ID
	return dept.ID, nil
}

// Sync applies a full directory listing. disabledBySync holds the members
// this directory disabled earlier; they are re-enabled when the directory
// lists them as active again, while people an administrator disabled stay
// disabled. The updated set is returned.
func Sync(ctx context.Context, api API, typ string, people []connector.Person, disabledBySync map[int]bool) (Run, map[int]bool) {
	run := Run{Connector: connector.Directory + ":" + typ, StartedAt: time.Now(), People: len(people)}
	next := map[int]bool{}
	for id := range disabledBySync {
		next[id] = true
	}
	finish := func() (Run, map[int]bool) {
		run.FinishedAt = time.Now()
		return run, next
	}
	if len(people) == 0 {
		run.Error = "the directory listed nobody, so nothing was changed; check the app's permission to read the directory"
		return finish()
	}
	members, err := api.AllMembers(ctx)
	if err != nil {
		run.Error = "reading members: " + err.Error()
		return finish()
	}
	depts, err := NewDepartments(ctx, api)
	if err != nil {
		run.Error = "reading departments: " + err.Error()
		return finish()
	}
	byExternal := map[string]*modelflare.Member{}
	byEmail := map[string]*modelflare.Member{}
	for i := range members {
		m := &members[i]
		if m.ExternalID != "" {
			byExternal[m.ExternalID] = m
		}
		for _, e := range []string{m.Email, m.ContactEmail} {
			if e = strings.ToLower(strings.TrimSpace(e)); e != "" {
				byEmail[e] = m
			}
		}
	}
	listed := map[string]bool{}
	for _, p := range people {
		ext := ExternalID(typ, p.ID)
		listed[ext] = true
		m := byExternal[ext]
		if m == nil && p.Email != "" {
			if candidate := byEmail[p.Email]; candidate != nil && candidate.ExternalID == "" {
				if _, err := api.PatchMember(ctx, candidate.ID, modelflare.MemberPatch{ExternalID: &ext}); err != nil {
					run.problem("linking %s: %v", p.Email, err)
					continue
				}
				candidate.ExternalID = ext
				m = candidate
				run.Linked++
			}
		}
		if m == nil {
			if !p.Active {
				continue
			}
			deptID, err := depts.Ensure(ctx, p.Department)
			if err != nil {
				run.problem("creating department %q: %v", p.Department, err)
			}
			if _, err := api.CreateMember(ctx, modelflare.MemberCreate{
				ExternalID: ext, Name: firstNonEmpty(p.Name, p.Email, p.ID), Email: p.Email, DepartmentID: deptID,
			}); err != nil {
				run.problem("adding %s: %v", firstNonEmpty(p.Email, p.Name, p.ID), err)
				continue
			}
			run.Created++
			continue
		}
		if m.Role == "owner" {
			continue
		}
		var patch modelflare.MemberPatch
		changed := false
		if name := displayName(p.Name); name != "" && name != m.Name {
			patch.Name, changed = &name, true
		}
		if p.Email != "" && p.Email != strings.ToLower(m.ContactEmail) {
			email := p.Email
			patch.Email, changed = &email, true
		}
		if p.Department != "" {
			deptID, err := depts.Ensure(ctx, p.Department)
			if err != nil {
				run.problem("creating department %q: %v", p.Department, err)
			} else if deptID > 0 && deptID != m.DepartmentID {
				patch.DepartmentID, changed = &deptID, true
			}
		}
		if changed {
			if _, err := api.PatchMember(ctx, m.ID, patch); err != nil {
				run.problem("updating %s: %v", firstNonEmpty(m.Email, m.Name), err)
			} else {
				run.Updated++
			}
		}
		switch {
		case !p.Active && m.Status == "active":
			if _, err := api.SetMemberEnabled(ctx, m.ID, false); err != nil {
				run.problem("disabling %s: %v", firstNonEmpty(m.Email, m.Name), err)
			} else {
				next[m.ID] = true
				run.Disabled++
			}
		case p.Active && m.Status == "disabled" && next[m.ID]:
			if _, err := api.SetMemberEnabled(ctx, m.ID, true); err != nil {
				run.problem("re-enabling %s: %v", firstNonEmpty(m.Email, m.Name), err)
			} else {
				delete(next, m.ID)
				run.Enabled++
			}
		}
	}
	// People who are no longer listed have left the company.
	prefix := typ + ":"
	var gone []*modelflare.Member
	linked := 0
	for i := range members {
		m := &members[i]
		if !strings.HasPrefix(m.ExternalID, prefix) || m.Role == "owner" || m.Status != "active" {
			continue
		}
		linked++
		if !listed[m.ExternalID] {
			gone = append(gone, m)
		}
	}
	// A listing that suddenly misses most people is far more likely a
	// narrowed app permission than a mass departure.
	if len(gone) > 3 && len(gone)*2 > linked {
		run.problem("%d of %d synced people are missing from the directory; nobody was disabled. Check the app's permission to read the whole directory", len(gone), linked)
		return finish()
	}
	for _, m := range gone {
		if _, err := api.SetMemberEnabled(ctx, m.ID, false); err != nil {
			run.problem("disabling %s: %v", firstNonEmpty(m.Email, m.Name), err)
			continue
		}
		next[m.ID] = true
		run.Disabled++
	}
	return finish()
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
