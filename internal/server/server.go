// Package server wires HTTP routes, templates and static assets for Cartera.
package server

import (
	"database/sql"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"regexp"
	"sync"
	"time"

	"cartera/internal/db"
	"cartera/internal/i18n"
	"cartera/web"
)

var pageTemplates = []string{
	"dashboard.html",
	"presupuesto.html",
	"gastos.html",
	"deudas.html",
	"ingresos.html",
	"analisis.html",
	"estabilidad.html",
	"config.html",
}

type Server struct {
	db        *sql.DB
	templates map[string]*template.Template

	langMu sync.RWMutex
	lang   string
}

type pageData struct {
	TitleKey string
	Active   string
	Lang     string
}

// New builds the root http.Handler for Cartera.
func New(database *sql.DB) (http.Handler, error) {
	lang, err := db.GetSetting(database, "language")
	if err != nil {
		return nil, err
	}
	if lang == "" {
		lang = i18n.DefaultLang
	}

	s := &Server{db: database, lang: lang}

	funcMap := template.FuncMap{
		"t": func(key string, args ...any) string {
			return i18n.T(s.currentLang(), key, args...)
		},
	}

	templates := make(map[string]*template.Template, len(pageTemplates))
	for _, name := range pageTemplates {
		tmpl, err := template.New(name).Funcs(funcMap).ParseFS(web.TemplatesFS, "templates/layout.html", "templates/"+name)
		if err != nil {
			return nil, err
		}
		templates[name] = tmpl
	}
	s.templates = templates

	staticSub, err := fs.Sub(web.StaticFS, "static")
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(staticSub)))

	mux.HandleFunc("GET /{$}", s.handleDashboard)

	mux.HandleFunc("GET /presupuesto", s.handlePresupuestoList)
	mux.HandleFunc("POST /presupuesto", s.handlePresupuestoSave)
	mux.HandleFunc("POST /presupuesto/copiar", s.handlePresupuestoCopiar)

	mux.HandleFunc("GET /gastos", s.handleGastosList)
	mux.HandleFunc("POST /gastos", s.handleGastosCreate)
	mux.HandleFunc("GET /gastos/{id}/editar", s.handleGastosEditForm)
	mux.HandleFunc("POST /gastos/{id}/editar", s.handleGastosUpdate)
	mux.HandleFunc("POST /gastos/{id}/eliminar", s.handleGastosDelete)
	mux.HandleFunc("POST /gastos/{id}/registrar", s.handleGastosRegistrar)

	mux.HandleFunc("POST /gastos/recurrentes", s.handleRecurrentesCreate)
	mux.HandleFunc("GET /gastos/recurrentes/{id}/editar", s.handleRecurrentesEditForm)
	mux.HandleFunc("POST /gastos/recurrentes/{id}/editar", s.handleRecurrentesUpdate)
	mux.HandleFunc("POST /gastos/recurrentes/{id}/eliminar", s.handleRecurrentesDelete)

	mux.HandleFunc("GET /deudas", s.handleDeudasList)
	mux.HandleFunc("POST /deudas", s.handleDeudasCreate)
	mux.HandleFunc("GET /deudas/{id}/editar", s.handleDeudasEditForm)
	mux.HandleFunc("POST /deudas/{id}/editar", s.handleDeudasUpdate)
	mux.HandleFunc("POST /deudas/{id}/eliminar", s.handleDeudasDelete)

	mux.HandleFunc("GET /ingresos", s.handleIngresosList)
	mux.HandleFunc("POST /ingresos", s.handleIngresosCreate)
	mux.HandleFunc("GET /ingresos/{id}/editar", s.handleIngresosEditForm)
	mux.HandleFunc("POST /ingresos/{id}/editar", s.handleIngresosUpdate)
	mux.HandleFunc("POST /ingresos/{id}/eliminar", s.handleIngresosDelete)

	mux.HandleFunc("GET /analisis", s.handleAnalisis)

	mux.HandleFunc("GET /estabilidad", s.handleEstabilidad)

	mux.HandleFunc("GET /config", s.handleConfigList)
	mux.HandleFunc("POST /config", s.handleConfigCreate)
	mux.HandleFunc("GET /config/{id}/editar", s.handleConfigEditForm)
	mux.HandleFunc("POST /config/{id}/editar", s.handleConfigUpdate)
	mux.HandleFunc("POST /config/idioma", s.handleConfigIdioma)

	return mux, nil
}

func (s *Server) currentLang() string {
	s.langMu.RLock()
	defer s.langMu.RUnlock()
	return s.lang
}

func (s *Server) setLang(lang string) {
	s.langMu.Lock()
	s.lang = lang
	s.langMu.Unlock()
}

var monthRE = regexp.MustCompile(`^\d{4}-\d{2}$`)

func isValidMonth(m string) bool {
	return monthRE.MatchString(m)
}

func currentMonth() string {
	return time.Now().Format("2006-01")
}

// monthParam resolves the "mes" query parameter to a validated "YYYY-MM"
// month, defaulting to the current month when absent or malformed.
func monthParam(r *http.Request) string {
	m := r.URL.Query().Get("mes")
	if isValidMonth(m) {
		return m
	}
	return currentMonth()
}

// formMonth resolves the "mes" form field posted by a mutating request,
// falling back to the current month.
func formMonth(r *http.Request) string {
	m := r.FormValue("mes")
	if isValidMonth(m) {
		return m
	}
	return currentMonth()
}

// shiftMonth adds delta months to "YYYY-MM" month m.
func shiftMonth(m string, delta int) string {
	t, err := time.Parse("2006-01", m)
	if err != nil {
		t = time.Now()
	}
	return t.AddDate(0, delta, 0).Format("2006-01")
}

// monthsBetween returns every "YYYY-MM" month from from to to, inclusive,
// ascending. Returns nil if from is after to.
func monthsBetween(from, to string) []string {
	var months []string
	for m := from; m <= to; m = shiftMonth(m, 1) {
		months = append(months, m)
	}
	return months
}

func (s *Server) basePageData(active, titleKey string) pageData {
	return pageData{TitleKey: titleKey, Active: active, Lang: s.currentLang()}
}

func (s *Server) handlePage(templateName, active, titleKey string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data := pageData{TitleKey: titleKey, Active: active, Lang: s.currentLang()}
		if err := s.templates[templateName].ExecuteTemplate(w, "layout", data); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	}
}

// handleConfigIdioma sets the UI language and redirects back to the page the
// toggle was submitted from (the header form appears on every page).
func (s *Server) handleConfigIdioma(w http.ResponseWriter, r *http.Request) {
	lang := r.FormValue("lang")
	if lang != "es" && lang != "en" {
		lang = i18n.DefaultLang
	}

	if err := db.SetSetting(s.db, "language", lang); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.setLang(lang)

	redirectTo := "/"
	if ref := r.Referer(); ref != "" {
		if u, err := url.Parse(ref); err == nil && u.Path != "" {
			redirectTo = u.Path
			if u.RawQuery != "" {
				redirectTo += "?" + u.RawQuery
			}
		}
	}
	http.Redirect(w, r, redirectTo, http.StatusSeeOther)
}
