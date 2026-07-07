package server

import (
	"database/sql"
	"net/http"
	"strings"

	"cartera/internal/db"
	"cartera/internal/model"
)

type categoryView struct {
	model.Category
}

type configPageData struct {
	pageData
	Categories []categoryView
	Editing    *categoryView
	Errors     []string
}

func (s *Server) handleConfigList(w http.ResponseWriter, r *http.Request) {
	s.renderConfig(w, nil, nil)
}

func (s *Server) renderConfig(w http.ResponseWriter, editing *categoryView, errs []string) {
	categories, err := db.ListCategories(s.db)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	views := make([]categoryView, len(categories))
	for i, c := range categories {
		views[i] = categoryView{Category: c}
	}

	data := configPageData{
		pageData:   s.basePageData("config", "nav.config"),
		Categories: views,
		Editing:    editing,
		Errors:     errs,
	}
	if err := s.templates["config.html"].ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleConfigCreate(w http.ResponseWriter, r *http.Request) {
	c, errs := parseCategoryForm(r)
	if len(errs) > 0 {
		s.renderConfig(w, &categoryView{Category: c}, errs)
		return
	}
	if _, err := db.CreateCategory(s.db, c); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/config", http.StatusSeeOther)
}

func (s *Server) handleConfigEditForm(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDPathValue(w, r)
	if !ok {
		return
	}
	c, err := db.GetCategory(s.db, id)
	if err == sql.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.renderConfig(w, &categoryView{Category: c}, nil)
}

func (s *Server) handleConfigUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDPathValue(w, r)
	if !ok {
		return
	}
	c, errs := parseCategoryForm(r)
	c.ID = id
	if len(errs) > 0 {
		s.renderConfig(w, &categoryView{Category: c}, errs)
		return
	}
	if err := db.UpdateCategory(s.db, c); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/config", http.StatusSeeOther)
}

var validBuckets = map[string]bool{
	model.BucketEsencial:     true,
	model.BucketDiscrecional: true,
	model.BucketAhorro:       true,
	model.BucketDeuda:        true,
}

func parseCategoryForm(r *http.Request) (model.Category, []string) {
	var errs []string

	nameES := strings.TrimSpace(r.FormValue("name_es"))
	if nameES == "" {
		errs = append(errs, "errors.name_es_required")
	}
	nameEN := strings.TrimSpace(r.FormValue("name_en"))
	if nameEN == "" {
		errs = append(errs, "errors.name_en_required")
	}

	bucket := r.FormValue("bucket")
	if !validBuckets[bucket] {
		errs = append(errs, "errors.bucket_invalid")
	}

	archived := r.FormValue("archived") == "1"

	c := model.Category{
		NameES:   nameES,
		NameEN:   nameEN,
		Bucket:   bucket,
		Archived: archived,
	}
	return c, errs
}
