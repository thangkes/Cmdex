package webdex

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/thangkes/cmdex/internal/store"
)

// A project is a session saved to a file the user chooses: the history
// (with WebSocket messages), the scope, the rules, the certificates
// trusted, and the page's own state (Repeater tabs). It is plain JSON, or
// sealed with a password (Argon2id + AES-256-GCM, as Cmdex's backups). It
// never goes into Cmdex's database.

const (
	ProjectFormat       = "webdex-project"
	SealedProjectFormat = "webdex-project-sealed"
	// MaxProjectFile is the largest project file opened.
	MaxProjectFile = 1 << 30
	// MaxProjectUI is the most page state a project keeps.
	MaxProjectUI = 16 << 20
)

type projectFile struct {
	Format  string            `json:"format"`
	Version int               `json:"version"`
	Saved   time.Time         `json:"saved"`
	App     string            `json:"app"`
	Scope   []string          `json:"scope"`
	Rules   []Rule            `json:"rules"`
	Trust   map[string]string `json:"trust"`
	Entries []projectEntry    `json:"entries"`
	UI      json.RawMessage   `json:"ui,omitempty"`
}

type projectEntry struct {
	ID       int64     `json:"id"`
	Time     time.Time `json:"time"`
	Method   string    `json:"method"`
	Scheme   string    `json:"scheme"`
	Host     string    `json:"host"`
	Path     string    `json:"path"`
	Status   int       `json:"status"`
	Mime     string    `json:"mime"`
	Req      []byte    `json:"req"`
	Resp     []byte    `json:"resp"`
	ReqLen   int       `json:"reqLen"`
	RespLen  int       `json:"respLen"`
	Ms       float64   `json:"ms"`
	Note     string    `json:"note,omitempty"`
	Socket   bool      `json:"socket,omitempty"`
	Frames   []Frame   `json:"frames,omitempty"`
	FrameAll int       `json:"frameCount,omitempty"`
}

// Project is a project as read: what the page restores itself.
type Project struct {
	Entries int             `json:"entries"`
	UI      json.RawMessage `json:"ui"`
}

// buildProject writes the session as JSON.
func buildProject(p *Proxy, ui json.RawMessage, version string) ([]byte, error) {
	if len(ui) > MaxProjectUI {
		return nil, errors.New("too much page state to save")
	}
	if len(ui) > 0 && !json.Valid(ui) {
		return nil, errors.New("page state is not JSON")
	}
	f := projectFile{Format: ProjectFormat, Version: 1, Saved: time.Now().UTC(), App: version,
		Scope: p.Scope(), Rules: p.Rules(), Trust: p.Trusted(), Entries: []projectEntry{}, UI: ui}
	for _, s := range p.Hist.List() {
		e := p.Hist.Get(s.ID)
		if e == nil {
			continue
		}
		fr, n := e.Frames()
		f.Entries = append(f.Entries, projectEntry{ID: e.ID, Time: e.Time, Method: e.Method, Scheme: e.Scheme, Host: e.Host, Path: e.Path,
			Status: e.Status, Mime: e.Mime, Req: e.Req, Resp: e.Resp, ReqLen: e.ReqLen, RespLen: e.RespLen,
			Ms: float64(e.Duration.Microseconds()) / 1000, Note: e.Note, Socket: e.Socket, Frames: fr, FrameAll: n})
	}
	return json.Marshal(f)
}

// SaveProjectTo writes the session to path, sealed when password is set.
func SaveProjectTo(p *Proxy, path, password string, ui json.RawMessage, version string) error {
	data, err := buildProject(p, ui, version)
	if err != nil {
		return err
	}
	if password != "" {
		if data, err = store.SealAs(data, password, SealedProjectFormat,
			"Encrypted Webdex project: open it in Cmdex's Webdex (Project > Open) with its password."); err != nil {
			return err
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ErrProjectPassword asks for the project's password.
var ErrProjectPassword = errors.New("this project is protected by a password")

// readProject reads a project file (opening it with password if sealed).
func readProject(path, password string) (*projectFile, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.Size() > MaxProjectFile {
		return nil, fmt.Errorf("the file is larger than %d MB", MaxProjectFile>>20)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if store.IsSealedAs(data, SealedProjectFormat) {
		if password == "" {
			return nil, ErrProjectPassword
		}
		if data, err = store.OpenSealedAs(data, password, SealedProjectFormat); err != nil {
			return nil, err
		}
	}
	var f projectFile
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, store.BOM)))
	if err := dec.Decode(&f); err != nil || f.Format != ProjectFormat {
		return nil, errors.New("not a Webdex project")
	}
	if f.Version != 1 {
		return nil, errors.New("this project was saved by a newer Cmdex")
	}
	if _, err := checkRules(f.Rules); err != nil {
		return nil, fmt.Errorf("the project's rules: %v", err)
	}
	if len(f.UI) > MaxProjectUI {
		f.UI = nil
	}
	return &f, nil
}

// loadProject replaces the session with f.
func loadProject(p *Proxy, f *projectFile) {
	list := make([]*Entry, 0, len(f.Entries))
	for _, pe := range f.Entries {
		e := &Entry{ID: pe.ID, Time: pe.Time, Method: pe.Method, Scheme: pe.Scheme, Host: pe.Host, Path: pe.Path,
			Status: pe.Status, Mime: pe.Mime, Req: keep(pe.Req), Resp: keep(pe.Resp), ReqLen: pe.ReqLen, RespLen: pe.RespLen,
			Duration: time.Duration(pe.Ms * float64(time.Millisecond)), Note: pe.Note, Socket: pe.Socket}
		if len(pe.Frames) > MaxFrames {
			pe.Frames = pe.Frames[:MaxFrames]
		}
		for _, fr := range pe.Frames {
			if e.frameBytes+len(fr.Text) > MaxFrameText {
				break
			}
			e.frames = append(e.frames, fr)
			e.frameBytes += len(fr.Text)
		}
		e.frameCount = max(pe.FrameAll, len(e.frames))
		if e.ID > 0 {
			list = append(list, e)
		}
	}
	p.Hist.replace(list)
	p.SetScope(f.Scope)
	p.rules.set(f.Rules)
	p.SetTrusted(f.Trust)
}

// replace swaps the history for list (oldest first), within the limits.
func (h *History) replace(list []*Entry) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.list, h.bytes, h.next = nil, 0, 0
	for _, e := range list {
		if e.ID > h.next {
			h.next = e.ID
		}
		h.list = append(h.list, e)
		h.bytes += len(e.Req) + len(e.Resp)
	}
	for len(h.list) > 1 && (len(h.list) > h.MaxKeep || h.bytes > h.MaxSize) {
		h.bytes -= len(h.list[0].Req) + len(h.list[0].Resp)
		h.list = h.list[1:]
	}
}
