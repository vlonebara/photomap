package handlers

import (
	"github.com/vlonebara/photomap/service"
	"net/http"
	"strconv"
)

type AccountHandler struct{ accounts *service.AccountService }

func accountPage(w http.ResponseWriter, r *http.Request) (service.Page, bool) {
	page := service.Page{Limit: 500}
	for key, target := range map[string]*int64{"limit": &page.Limit, "offset": &page.Offset} {
		if value, exists := r.URL.Query()[key]; exists {
			n, err := strconv.ParseInt(value[0], 10, 64)
			if err != nil {
				writeError(w, &service.ValidationError{Message: "Некорректная пагинация", Fields: map[string]string{key: "Ожидается целое число"}})
				return page, false
			}
			*target = n
		}
	}
	if err := page.Validate(); err != nil {
		writeError(w, err)
		return page, false
	}
	return page, true
}
func (h *AccountHandler) List(w http.ResponseWriter, r *http.Request) {
	page, ok := accountPage(w, r)
	if !ok {
		return
	}
	rows, err := h.accounts.List(r.Context(), viewer(r), r.URL.Query().Get("q"), page)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, 200, rows)
}
func (h *AccountHandler) Audit(w http.ResponseWriter, r *http.Request) {
	page, ok := accountPage(w, r)
	if !ok {
		return
	}
	rows, err := h.accounts.Audit(r.Context(), viewer(r), page)
	if err != nil {
		writeError(w, err)
		return
	}
	result := make([]map[string]any, 0, len(rows))
	for _, a := range rows {
		result = append(result, map[string]any{"id": strconv.FormatInt(a.ID, 10), "actorId": strconv.FormatInt(a.ActorID, 10), "targetId": strconv.FormatInt(a.TargetID, 10), "action": a.Action, "createdAt": a.CreatedAt})
	}
	writeJSON(w, 200, result)
}
func (h *AccountHandler) Change(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := requestID(w, r)
		if !ok {
			return
		}
		var patch service.AccountPatch
		if action == "update" && !readJSON(w, r, &patch) {
			return
		}
		a, err := h.accounts.Change(r.Context(), viewer(r), id, action, patch)
		if err != nil {
			writeError(w, err)
			return
		}
		if action == "update" {
			writeJSON(w, 200, a)
		} else {
			w.WriteHeader(204)
		}
	}
}
