package tracker

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/storage"
)

// Identity controls only local attribution. It never supplies a Discord label.
type Identity struct {
	ids        map[string]string
	patterns   []string
	PrivateKey []byte
}

var localID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func NewIdentity(ids map[string]string, patterns []string) (Identity, error) {
	p := Identity{ids: make(map[string]string)}
	for display, id := range ids {
		name := strings.ToLower(strings.TrimSpace(display))
		if !document.ValidLabel(name) || !localID.MatchString(id) || p.ids[name] != "" {
			return Identity{}, fmt.Errorf("project_ids needs unique canvas names and IDs of 1-64 letters, digits, underscores or hyphens")
		}
		p.ids[name] = strings.ToLower(id)
	}
	for _, pattern := range patterns {
		pattern = strings.ToLower(strings.TrimSpace(pattern))
		if _, err := path.Match(pattern, ""); err != nil || pattern == "" || strings.ContainsAny(pattern, `/\`) {
			return Identity{}, fmt.Errorf("invalid canvas name pattern in default_name_patterns")
		}
		p.patterns = append(p.patterns, pattern)
	}
	return p, nil
}

func (p *Identity) Override(binding string) error {
	i := strings.LastIndexByte(binding, '=')
	if i < 1 {
		return fmt.Errorf("use -local-project 'Canvas Name=local-id'")
	}
	name, id := strings.ToLower(strings.TrimSpace(binding[:i])), binding[i+1:]
	if !document.ValidLabel(name) || !localID.MatchString(id) {
		return fmt.Errorf("use -local-project 'Canvas Name=local-id' with a 1-64 character ID made of letters, digits, underscores or hyphens")
	}
	if p.ids == nil {
		p.ids = make(map[string]string)
	}
	p.ids[name] = strings.ToLower(id)
	return nil
}

func (p Identity) Local(id string) (storage.Project, error) {
	if !localID.MatchString(id) {
		return storage.Project{}, fmt.Errorf("invalid local project ID")
	}
	id = strings.ToLower(id)
	return p.protect(storage.Project{Key: "local:" + id, Name: id}), nil
}

func (p Identity) protect(project storage.Project) storage.Project {
	if len(p.PrivateKey) == 0 {
		return project
	}
	mac := hmac.New(sha256.New, p.PrivateKey)
	mac.Write([]byte(project.Key))
	digest := hex.EncodeToString(mac.Sum(nil))
	return storage.Project{Key: "private:" + digest, Name: "Private " + digest[:12]}
}

// Paint does not expose save status. Patterns extend the built-in exclusions.
var defaultName = regexp.MustCompile(`(?i)^(illustration|untitled|canvas)([ _-]?[0-9]+)?$`)

func (p Identity) isDefault(name string) bool {
	if defaultName.MatchString(name) {
		return true
	}
	for _, pattern := range p.patterns {
		if match, _ := path.Match(pattern, name); match {
			return true
		}
	}
	return false
}

// A temporary ID lasts only for one observed visit to a default-named
// canvas, including idle time on that same canvas.
func (t *Tracker) project(doc document.Result) storage.Project {
	name := strings.TrimSpace(doc.Name)
	if !document.ValidLabel(name) {
		return storage.Project{}
	}
	normalized := strings.ToLower(name)
	project := storage.Project{Key: "name:" + normalized, Name: name}
	if id := t.Identity.ids[normalized]; id != "" {
		project.Key, project.Name = "local:"+id, id
	} else if t.Identity.isDefault(normalized) {
		if !t.TrackUnsaved {
			return storage.Project{}
		}
		if t.temporary == "" {
			t.temporary = "temp:" + rand.Text()
		}
		project.Key = t.temporary
	}
	if doc.Source == "caption" && doc.Width > 0 && doc.Height > 0 {
		project.Width, project.Height = doc.Width, doc.Height
	}
	return t.Identity.protect(project)
}

func (t *Tracker) ResetVisit() { t.temporary = "" }
