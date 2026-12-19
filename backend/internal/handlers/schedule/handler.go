package schedule

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	m "github.com/letsssgooo/StudApp/internal/entity/schedule"
	"github.com/letsssgooo/StudApp/internal/handlers/httpapi"
	repo "github.com/letsssgooo/StudApp/internal/infrastructure/repository/schedule"
	"github.com/letsssgooo/StudApp/internal/services/account"
	schedule "github.com/letsssgooo/StudApp/internal/services/schedule"
)

type Handler struct {
	accounts *account.Service
	lessons  *schedule.Service
	origin   string
}

func New(accounts *account.Service, lessons *schedule.Service, origin string) *Handler {
	return &Handler{accounts, lessons, origin}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler { return httpapi.SameOrigin(h.origin, next) })
	r.Get("/lessons", h.authorize(h.week))
	r.Post("/lessons", h.authorize(h.create))
	r.Put("/slots", h.authorize(h.slots))
	r.Get("/lessons/{id}", h.authorize(h.detail))
	r.Patch("/lessons/{id}", h.authorize(h.change))
	r.Post("/lessons/{id}/materials", h.authorize(h.saveMaterial))
	r.Put("/lessons/{id}/materials/{resourceID}", h.authorize(h.saveMaterial))
	r.Delete("/lessons/{id}/materials/{resourceID}", h.authorize(h.deleteMaterial))
	r.Post("/lessons/{id}/assignments", h.authorize(h.saveAssignment))
	r.Put("/lessons/{id}/assignments/{resourceID}", h.authorize(h.saveAssignment))
	r.Delete("/lessons/{id}/assignments/{resourceID}", h.authorize(h.deleteAssignment))
	return r
}

func (h *Handler) authorize(next func(http.ResponseWriter, *http.Request, m.Actor)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, err := h.accounts.Session(r.Context(), httpapi.Token(r), nil)
		if err != nil {
			respond(w, 0, nil, err)
			return
		}
		if session.CurrentInstitution == nil {
			respond(w, 0, nil, repo.ErrForbidden)
			return
		}
		if selected := r.URL.Query().Get("institutionId"); selected != "" {
			institutionID, err := strconv.ParseInt(selected, 10, 64)
			if err != nil || institutionID < 1 {
				respond(w, 0, nil, repo.ErrInvalid)
				return
			}
			if institutionID != session.CurrentInstitution.ID {
				respond(w, 0, nil, repo.ErrForbidden)
				return
			}
		}
		next(w, r, m.Actor{UserID: session.User.ID, InstitutionID: session.CurrentInstitution.ID})
	}
}

func lessonID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		respond(w, 0, nil, repo.ErrInvalid)
		return 0, false
	}
	return id, true
}

func (h *Handler) week(w http.ResponseWriter, r *http.Request, a m.Actor) {
	week, err := h.lessons.Week(r.Context(), a, r.URL.Query().Get("week"))
	respond(w, http.StatusOK, week, err)
}

func (h *Handler) detail(w http.ResponseWriter, r *http.Request, a m.Actor) {
	id, ok := lessonID(w, r)
	if !ok {
		return
	}
	lesson, err := h.lessons.Detail(r.Context(), a, id)
	respond(w, http.StatusOK, lesson, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request, a m.Actor) {
	var in m.Create
	if !httpapi.ReadJSON(w, r, &in) {
		return
	}
	lesson, err := h.lessons.Create(r.Context(), a, in)
	respond(w, http.StatusCreated, lesson, err)
}

func (h *Handler) slots(w http.ResponseWriter, r *http.Request, a m.Actor) {
	var in m.SlotSettings
	if !httpapi.ReadJSON(w, r, &in) {
		return
	}
	slots, err := h.lessons.SaveSlots(r.Context(), a, in.Slots)
	respond(w, http.StatusOK, slots, err)
}

func (h *Handler) change(w http.ResponseWriter, r *http.Request, a m.Actor) {
	id, ok := lessonID(w, r)
	if !ok {
		return
	}
	var in m.Change
	if !httpapi.ReadJSON(w, r, &in) {
		return
	}
	lesson, err := h.lessons.Change(r.Context(), a, id, in)
	respond(w, http.StatusOK, lesson, err)
}

func resourceID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "resourceID"), 10, 64)
	if err != nil || id <= 0 {
		respond(w, 0, nil, repo.ErrInvalid)
		return 0, false
	}
	return id, true
}

func (h *Handler) saveMaterial(w http.ResponseWriter, r *http.Request, a m.Actor) {
	lesson, ok := lessonID(w, r)
	if !ok {
		return
	}
	id := int64(0)
	status := http.StatusCreated
	if r.Method == http.MethodPut {
		var valid bool
		id, valid = resourceID(w, r)
		if !valid {
			return
		}
		status = http.StatusOK
	}
	var input m.ResourceInput
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	item, err := h.lessons.SaveMaterial(r.Context(), a, lesson, id, input)
	respond(w, status, item, err)
}

func (h *Handler) saveAssignment(w http.ResponseWriter, r *http.Request, a m.Actor) {
	lesson, ok := lessonID(w, r)
	if !ok {
		return
	}
	id := int64(0)
	status := http.StatusCreated
	if r.Method == http.MethodPut {
		var valid bool
		id, valid = resourceID(w, r)
		if !valid {
			return
		}
		status = http.StatusOK
	}
	var input m.ResourceInput
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	item, err := h.lessons.SaveAssignment(r.Context(), a, lesson, id, input)
	respond(w, status, item, err)
}

func (h *Handler) deleteMaterial(w http.ResponseWriter, r *http.Request, a m.Actor) {
	h.deleteResource(w, r, a, "materials")
}

func (h *Handler) deleteAssignment(w http.ResponseWriter, r *http.Request, a m.Actor) {
	h.deleteResource(w, r, a, "assignments")
}

func (h *Handler) deleteResource(w http.ResponseWriter, r *http.Request, a m.Actor, kind string) {
	lesson, ok := lessonID(w, r)
	if !ok {
		return
	}
	id, ok := resourceID(w, r)
	if !ok {
		return
	}
	if err := h.lessons.DeleteResource(r.Context(), a, lesson, id, kind); err != nil {
		respond(w, 0, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func respond(w http.ResponseWriter, status int, value any, err error) {
	switch {
	case err == nil:
		httpapi.WriteJSON(w, status, value)
	case errors.Is(err, account.ErrUnauthorized):
		httpapi.WriteError(w, http.StatusUnauthorized, "Требуется вход")
	case errors.Is(err, account.ErrUnavailable):
		httpapi.WriteError(w, http.StatusServiceUnavailable, "Данные о доступе временно недоступны")
	case errors.Is(err, repo.ErrForbidden):
		httpapi.WriteError(w, http.StatusForbidden, "Действие недоступно")
	case errors.Is(err, repo.ErrInvalid):
		httpapi.WriteError(w, http.StatusBadRequest, "Некорректные параметры расписания")
	case errors.Is(err, repo.ErrMissing):
		httpapi.WriteError(w, http.StatusNotFound, "Занятие не найдено")
	case errors.Is(err, repo.ErrCancelled):
		httpapi.WriteError(w, http.StatusConflict, "Занятие уже отменено")
	default:
		httpapi.WriteError(w, http.StatusInternalServerError, "Не удалось обработать запрос")
	}
}
