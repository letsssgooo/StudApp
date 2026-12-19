package administration

import (
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	model "github.com/letsssgooo/StudApp/internal/entity/administration"
	"github.com/letsssgooo/StudApp/internal/handlers/httpapi"
)

const maxCatalogQuery = 100

// Для подключения достаточно действующей учетной записи. Учебные полномочия здесь не выдаются.
func (h *Handler) withUser(next func(http.ResponseWriter, *http.Request, int64)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, err := h.sessions.Session(r.Context(), httpapi.Token(r), nil)
		if err != nil {
			writeError(w, err)
			return
		}
		next(w, r, session.User.ID)
	}
}

func catalogQuery(w http.ResponseWriter, r *http.Request) (string, bool) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(query) > maxCatalogQuery || strings.ContainsRune(query, 0) {
		writeError(w, model.ErrInvalid)
		return "", false
	}
	return query, true
}

func catalogInstitution(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "institutionId"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, model.ErrInvalid)
		return 0, false
	}
	return id, true
}

func (h *Handler) catalogInstitutions(w http.ResponseWriter, r *http.Request, _ int64) {
	query, ok := catalogQuery(w, r)
	if !ok {
		return
	}
	items, err := h.store.CatalogInstitutions(r.Context(), query)
	respond(w, http.StatusOK, items, err)
}

func (h *Handler) catalogGroups(w http.ResponseWriter, r *http.Request, _ int64) {
	id, ok := catalogInstitution(w, r)
	if !ok {
		return
	}
	query, ok := catalogQuery(w, r)
	if !ok {
		return
	}
	items, err := h.store.CatalogGroups(r.Context(), id, query)
	respond(w, http.StatusOK, items, err)
}

func (h *Handler) catalogDisciplines(w http.ResponseWriter, r *http.Request, _ int64) {
	id, ok := catalogInstitution(w, r)
	if !ok {
		return
	}
	query, ok := catalogQuery(w, r)
	if !ok {
		return
	}
	items, err := h.store.CatalogDisciplines(r.Context(), id, query)
	respond(w, http.StatusOK, items, err)
}

func (h *Handler) applications(w http.ResponseWriter, r *http.Request, userID int64) {
	items, err := h.store.Applications(r.Context(), userID)
	respond(w, http.StatusOK, items, err)
}

func (h *Handler) createApplication(w http.ResponseWriter, r *http.Request, userID int64) {
	var input model.ApplicationInput
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	if err := h.store.CreateApplication(r.Context(), userID, input); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func applicationID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "applicationId"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, model.ErrInvalid)
		return 0, false
	}
	return id, true
}

func (h *Handler) updateApplication(w http.ResponseWriter, r *http.Request, user int64) {
	id, ok := applicationID(w, r)
	if !ok {
		return
	}
	var input model.ApplicationInput
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	respond(w, http.StatusNoContent, nil, h.store.UpdateApplication(r.Context(), user, id, input))
}
func (h *Handler) withdrawApplication(w http.ResponseWriter, r *http.Request, user int64) {
	id, ok := applicationID(w, r)
	if !ok {
		return
	}
	var input struct {
		Version int64 `json:"version"`
	}
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	respond(w, http.StatusNoContent, nil, h.store.WithdrawApplication(r.Context(), user, id, input.Version))
}
func (h *Handler) reviewApplications(w http.ResponseWriter, r *http.Request, p parameters) {
	q, ok := catalogQuery(w, r)
	if !ok {
		return
	}
	values := r.URL.Query()
	f := model.ApplicationFilter{Query: q, Status: values.Get("status"), Role: values.Get("role")}
	for key, target := range map[string]*int64{"groupId": &f.GroupID, "reviewerId": &f.ReviewerID, "after": &f.After} {
		if raw := values.Get(key); raw != "" {
			v, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || v <= 0 {
				writeError(w, model.ErrInvalid)
				return
			}
			*target = v
		}
	}
	page, err := h.store.ReviewApplications(r.Context(), p.actor, f)
	respond(w, http.StatusOK, page, err)
}
func (h *Handler) reviewApplication(w http.ResponseWriter, r *http.Request, p parameters) {
	item, err := h.store.ReviewApplication(r.Context(), p.actor, p.applicationID)
	respond(w, http.StatusOK, item, err)
}
func (h *Handler) decideApplication(w http.ResponseWriter, r *http.Request, p parameters) {
	var input model.ApplicationDecision
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	respond(w, http.StatusNoContent, nil, h.store.DecideApplication(r.Context(), p.actor, p.applicationID, input))
}
func (h *Handler) applicationReviewers(w http.ResponseWriter, r *http.Request, p parameters) {
	q, ok := catalogQuery(w, r)
	if !ok {
		return
	}
	items, err := h.store.ApplicationReviewers(r.Context(), p.actor, p.applicationID, q)
	respond(w, http.StatusOK, items, err)
}
func (h *Handler) assignApplication(w http.ResponseWriter, r *http.Request, p parameters) {
	var input struct {
		Version    int64  `json:"version"`
		ReviewerID *int64 `json:"reviewerId"`
	}
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	respond(w, http.StatusNoContent, nil, h.store.AssignApplication(r.Context(), p.actor, p.applicationID, input.Version, input.ReviewerID))
}
func (h *Handler) groupReviewers(w http.ResponseWriter, r *http.Request, p parameters) {
	q, ok := catalogQuery(w, r)
	if !ok {
		return
	}
	items, err := h.store.GroupReviewers(r.Context(), p.actor, p.groupID, q)
	respond(w, http.StatusOK, items, err)
}
func (h *Handler) setGroupReviewers(w http.ResponseWriter, r *http.Request, p parameters) {
	var input model.ReviewerSelection
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	respond(w, http.StatusNoContent, nil, h.store.SetGroupReviewers(r.Context(), p.actor, p.groupID, input.UserIDs))
}

func (h *Handler) reviewerCandidates(w http.ResponseWriter, r *http.Request, p parameters) {
	q, ok := catalogQuery(w, r)
	if !ok {
		return
	}
	items, err := h.store.ReviewerCandidates(r.Context(), p.actor, q)
	respond(w, http.StatusOK, items, err)
}
