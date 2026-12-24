package app

import (
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"pulse/internal/model"
	"pulse/internal/store"
)

var statusSlug = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
var statusColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
var statusTag = regexp.MustCompile(`^[\pL\pN][\pL\pN\pM _\x{200c}-]{0,11}$`)

func validStatusLabel(s string) bool {
	return strings.TrimSpace(s) != "" && len([]rune(s)) <= 120
}

func validStatusClassification(group string, tags []string, color string) bool {
	if (group != "" && !validStatusLabel(group)) || len(tags) > 3 || (color != "" && !statusColor.MatchString(color)) {
		return false
	}
	for _, tag := range tags {
		if tag != strings.TrimSpace(tag) || !statusTag.MatchString(tag) {
			return false
		}
	}
	return true
}

func (a *App) handleStatusPages(w http.ResponseWriter, r *http.Request) {
	var id int64
	var err error
	if r.PathValue("id") != "" {
		id, err = pathID(r)
		if err != nil {
			writeErr(w, 400, err.Error())
			return
		}
	}
	var data any
	switch r.Method {
	case "GET", "HEAD":
		if id == 0 {
			data, err = a.db.ListStatusPages()
		} else {
			data, err = a.db.StatusPage(id)
		}
	case "DELETE":
		err = a.db.DeleteStatusPage(id, int64(queryInt(r, "revision", 0)))
	default:
		var p model.StatusPage
		if err := decodeJSON(r, &p); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		p.ID = id
		if id != 0 && r.URL.Query().Get("unpublish") == "1" {
			old, e := a.db.StatusPage(id)
			if e != nil {
				err = e
				break
			}
			old.Published = false
			old.Revision = p.Revision
			err = a.db.SaveStatusPage(old)
			data = old
			break
		}
		p.Title = strings.TrimSpace(p.Title)
		if !validStatusLabel(p.Title) || len(p.Slug) > 64 || !statusSlug.MatchString(p.Slug) || (p.Language != "fa" && p.Language != "en") {
			writeErr(w, 400, "عنوان، نشانی یا زبان صفحه معتبر نیست")
			return
		}
		if id == 0 {
			p.Published = false
		}
		if p.Published && (r.URL.Query().Get("confirm") != "1" || len(p.Layout.Items)+len(p.Layout.History)+len(p.Layout.TrafficAgentIDs) == 0) {
			writeErr(w, 400, "برای انتشار، موارد صفحه را انتخاب و تأیید کنید")
			return
		}
		if err := a.validateStatusLayout(&p); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		err = a.db.SaveStatusPage(&p)
		data = p
	}
	switch {
	case errors.Is(err, store.ErrStatusConflict):
		writeErr(w, 409, "نشانی تکراری است یا صفحه تغییر کرده است")
	case errors.Is(err, sql.ErrNoRows):
		writeErr(w, 404, "صفحه پیدا نشد")
	case err != nil:
		writeErr(w, 500, "خطای داخلی سرور")
	default:
		writeData(w, data)
	}
}
