package web

import (
	"bytes"
	"html/template"
	"io/fs"
	"net/http"

	webassets "github.com/Emmanue707/go-web-starter/web"
)

type TemplateSet struct {
	base *template.Template
}

func NewTemplates(manifest *AssetManifest) (*TemplateSet, error) {
	ts := &TemplateSet{}
	funcs := template.FuncMap{
		"asset": manifest.URL,
		"include": func(name string, data any) (template.HTML, error) {
			var buf bytes.Buffer
			if err := ts.base.ExecuteTemplate(&buf, name, data); err != nil {
				return "", err
			}
			return template.HTML(buf.String()), nil
		},
	}
	root := template.New("root").Funcs(funcs)
	parsed, err := root.ParseFS(webassets.TemplatesFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	ts.base = parsed
	return ts, nil
}

func (ts *TemplateSet) Render(w http.ResponseWriter, name string, data any) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	return ts.base.ExecuteTemplate(w, name, data)
}

func (ts *TemplateSet) Lookup(name string) *template.Template {
	return ts.base.Lookup(name)
}

func (ts *TemplateSet) FS() fs.FS {
	return webassets.TemplatesFS
}
