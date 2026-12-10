// Package plugin is the server half of Teamflare's plugin system. Built-in
// features and third-party plugins register the same way: a plugin returns
// its manifest and adds routes to a Router. Built-in plugins are mounted at
// /api/v1/, every other plugin at /api/v1/plugins/<id>/.
//
// A plugin is source code: put its directory under plugins/, add it to the
// list in cmd/teamflare, rebuild.
package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/modelflare-ai/teamflare/internal/source"
)

// Manifest describes a plugin. Category is one of "core", "insights",
// "productivity", "security" or "integration".
type Manifest struct {
	ID       string `json:"id"`
	Version  string `json:"version"`
	Builtin  bool   `json:"builtin"`
	Category string `json:"category"`
	// Options are the plugin's own switches, set by an administrator in
	// the plugin's settings dialog. The console labels each one from the
	// plugin's locale: options.<key>.label and options.<key>.hint.
	Options []Option `json:"options,omitempty"`
}

// Option is one on/off switch a plugin offers, with its value until an
// administrator changes it.
type Option struct {
	Key     string `json:"key"`
	Default bool   `json:"default"`
}

// Plugin is a unit of console functionality.
type Plugin interface {
	Manifest() Manifest
	Register(r Router)
}

// Handler answers one API call. The returned value is written as JSON; a
// returned *Error becomes an error response.
type Handler func(c *Call) (any, error)

// Router collects a plugin's routes. Paths are relative to the plugin's
// mount point and may use net/http wildcards such as "{id}". Routes that
// change data must be registered as writes: the guest workspace rejects
// them before the handler runs.
//
// Get and Write routes are for owners and admins. Self routes are for
// everyone signed in, ordinary members included: they act for the caller
// only, named by Call.Self, and a Self route that changes data is refused in
// the guest workspace like a write.
type Router interface {
	Get(path string, h Handler)
	Write(method, path string, h Handler)
	Self(method, path string, h Handler)
}

// Call is one API call as a plugin sees it.
type Call struct {
	Request *http.Request
	// Source is the workspace's data: the demo company for guests, the
	// connected Modelflare enterprise otherwise.
	Source source.Source
	// Writer changes the workspace. It is nil in the demo workspace, where
	// write routes are refused before the handler runs.
	Writer source.Writer
	// Guest is true in the read-only demo workspace.
	Guest bool
	// Actor is who is signed in; nil for guests.
	Actor *Actor
	// Self is the member ID a Self route acts for: the signed-in member, or
	// a sample member of the demo company for guests.
	Self string
	// Lang is "en" or "zh-CN".
	Lang string
	// Options holds the plugin's switches as the workspace set them, its
	// defaults where it did not.
	Options map[string]bool
}

// Option reports one of the plugin's switches.
func (c *Call) Option(key string) bool { return c.Options[key] }

// Actor is who is signed in to a connected workspace. Via is how they
// signed in: "modelflare" or a sign-in connector such as "okta".
type Actor struct {
	MemberID string `json:"member_id"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Via      string `json:"via"`
}

// IsAdmin reports whether the actor manages the workspace.
func (a *Actor) IsAdmin() bool { return a != nil && (a.Role == "owner" || a.Role == "admin") }

// Context returns the request context, carrying the viewer's language.
func (c *Call) Context() context.Context { return c.Request.Context() }

// Query returns a query parameter.
func (c *Call) Query(name string) string { return c.Request.URL.Query().Get(name) }

// IntQuery returns an integer query parameter, or def when absent or invalid.
func (c *Call) IntQuery(name string, def int) int {
	v, err := strconv.Atoi(c.Query(name))
	if err != nil {
		return def
	}
	return v
}

// PathValue returns a wildcard from the route path.
func (c *Call) PathValue(name string) string { return c.Request.PathValue(name) }

// DecodeJSON reads the request body into v, rejecting unknown fields and
// bodies over 1 MiB.
func (c *Call) DecodeJSON(v any) error {
	dec := json.NewDecoder(io.LimitReader(c.Request.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return Errorf(http.StatusBadRequest, "invalid_body", "invalid request body: %v", err)
	}
	return nil
}

// PageQuery reads page and page_size.
func (c *Call) PageQuery() source.PageQuery {
	return source.PageQuery{Page: c.IntQuery("page", 1), PageSize: c.IntQuery("page_size", 20)}.Normalize()
}

// Responder is a handler result that writes its own response, such as a
// file to download or a stream, instead of JSON.
type Responder interface {
	Respond(w http.ResponseWriter, r *http.Request)
}

// File is a download.
type File struct {
	Name        string
	ContentType string
	Data        []byte
}

// Respond sends the file as an attachment.
func (f File) Respond(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(f.Data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(f.Data)
}

// Error is an API error with a stable code the console can translate.
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Errorf builds an *Error.
func Errorf(status int, code, format string, args ...any) *Error {
	return &Error{Status: status, Code: code, Message: fmt.Sprintf(format, args...)}
}
