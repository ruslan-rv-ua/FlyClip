package main

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
)

// page is a page of FlyClip: the settings, the activity log, the exit, or one of those on the phone.
// Its template takes the texts by their keys in locales/*.json: {{t "ui.save"}}, or
// {{t "ui.other_ips_summary" 3}} if the text has places for values. {{lang}} is the language code.
type page struct {
	localizer *Localizer
	templates map[string]*template.Template // by language, because t belongs to one
}

// newPage makes a page of its template and of the other templates that it uses.
func newPage(localizer *Localizer, sources ...string) (*page, error) {
	p := &page{localizer: localizer, templates: map[string]*template.Template{}}
	for _, language := range localizer.Languages() {
		tmpl := template.New("page").Funcs(template.FuncMap{
			"lang": func() string { return language.Code },
			"t": func(key string, values ...any) string {
				if len(values) == 0 {
					return localizer.T(language.Code, key)
				}
				return localizer.Tf(language.Code, key, values...)
			},
		})
		for _, source := range sources {
			if _, err := tmpl.Parse(source); err != nil {
				return nil, err
			}
		}
		p.templates[language.Code] = tmpl
	}
	return p, nil
}

// newEmbeddedPage makes a page of files in the folder web.
func newEmbeddedPage(localizer *Localizer, files ...string) (*page, error) {
	sources := make([]string, len(files))
	for i, name := range files {
		source, err := embeddedWebFS.ReadFile("web/" + name)
		if err != nil {
			return nil, fmt.Errorf("read the page template: %w", err)
		}
		sources[i] = string(source)
	}
	p, err := newPage(localizer, sources...)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", files[0], err)
	}
	return p, nil
}

// write sends the page in the language of langPref. The page is put together first, so an error in the
// template gets into the activity log, and the browser does not get half a page.
func (p *page) write(w http.ResponseWriter, logger *ActivityLogger, langPref string, status int, data any) {
	var body bytes.Buffer
	if err := p.templates[p.localizer.Resolve(langPref)].Execute(&body, data); err != nil {
		logger.Errorf("page: %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body.Bytes())
}
