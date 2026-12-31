package web

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"path"
	"strings"
	"sync"

	webassets "github.com/Emmanue707/go-web-starter/web"
)

type AssetManifest struct {
	mu    sync.RWMutex
	byKey map[string]string
}

func NewAssetManifest() (*AssetManifest, error) {
	m := &AssetManifest{byKey: make(map[string]string)}
	err := fs.WalkDir(webassets.StaticFS, "static", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if !strings.HasSuffix(name, ".css") && !strings.HasSuffix(name, ".js") {
			return nil
		}
		data, err := webassets.StaticFS.ReadFile(name)
		if err != nil {
			return err
		}
		base := strings.TrimPrefix(name, "static/")
		ext := path.Ext(base)
		stem := strings.TrimSuffix(base, ext)
		sum := sha256.Sum256(data)
		hash := hex.EncodeToString(sum[:])[:12]
		hashed := stem + "." + hash + ext
		m.byKey[base] = "/static/" + hashed
		return nil
	})
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (m *AssetManifest) URL(logical string) string {
	logical = strings.TrimPrefix(logical, "/static/")
	m.mu.RLock()
	defer m.mu.RUnlock()
	if u, ok := m.byKey[logical]; ok {
		return u
	}
	return "/static/" + logical
}

func (m *AssetManifest) HashedFiles() map[string][]byte {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[string][]byte)
	err := fs.WalkDir(webassets.StaticFS, "static", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		base := strings.TrimPrefix(name, "static/")
		hashedPath, ok := m.byKey[base]
		if !ok {
			return nil
		}
		key := strings.TrimPrefix(hashedPath, "/static/")
		data, err := webassets.StaticFS.ReadFile(name)
		if err != nil {
			return err
		}
		out[key] = data
		return nil
	})
	if err != nil {
		return out
	}
	return out
}
