package administration

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"
	accountModel "github.com/letsssgooo/StudApp/internal/entity/account"
	model "github.com/letsssgooo/StudApp/internal/entity/administration"
	"github.com/letsssgooo/StudApp/internal/handlers/httpapi"
	"github.com/letsssgooo/StudApp/internal/services/account"
)

type sessions interface {
	Session(context.Context, string, *int64) (accountModel.Session, error)
}

type administration interface {
	Groups(context.Context, model.Actor) ([]model.Group, error)
	CreateGroup(context.Context, model.Actor, string) (model.Group, error)
	GroupMembers(context.Context, model.Actor, int64) ([]model.Member, error)
	AddGroupMember(context.Context, model.Actor, int64, string) (model.Member, error)
	RemoveGroupMember(context.Context, model.Actor, int64, int64) error
	FindMember(context.Context, model.Actor, string) (model.Member, error)
	Members(context.Context, model.Actor, int64) (model.MemberPage, error)
	AddMember(context.Context, model.Actor, string) (model.Member, error)
	RemoveMember(context.Context, model.Actor, int64) error
	ListRoles(context.Context, model.Actor, int64) ([]model.Role, error)
	SetRole(context.Context, model.Actor, int64, model.Role, bool) error
	Disciplines(context.Context, model.Actor) ([]model.Discipline, error)
}

type Handler struct {
	sessions sessions
	store    administration
	origin   string
}

func New(sessions sessions, store administration, origin string) *Handler {
	return &Handler{sessions: sessions, store: store, origin: origin}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler { return httpapi.SameOrigin(h.origin, next) })
	r.Route("/institutions/{institutionId}", func(r chi.Router) {
		r.Get("/groups", h.authorize(h.groups))
		r.Post("/groups", h.authorize(h.createGroup))
		r.Get("/groups/{groupId}/members", h.authorize(h.groupMembers))
		r.Post("/groups/{groupId}/members", h.authorize(h.addGroupMember))
		r.Delete("/groups/{groupId}/members/{userId}", h.authorize(h.removeGroupMember))
		r.Get("/members", h.authorize(h.members))
		r.Post("/members", h.authorize(h.addMember))
		r.Post("/members/lookup", h.authorize(h.findMember))
		r.Delete("/members/{userId}", h.authorize(h.removeMember))
		r.Get("/disciplines", h.authorize(h.disciplines))
		r.Get("/members/{userId}/roles", h.authorize(h.roles))
		r.Put("/members/{userId}/roles", h.authorize(h.assignRole))
		r.Delete("/members/{userId}/roles", h.authorize(h.revokeRole))
	})
	return r
}

type parameters struct {
	actor   model.Actor
	groupID int64
	userID  int64
}

func (h *Handler) authorize(next func(http.ResponseWriter, *http.Request, parameters)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, err := h.sessions.Session(r.Context(), httpapi.Token(r), nil)
		if err != nil {
			writeError(w, err)
			return
		}
		var p parameters
		for _, param := range []struct {
			key string
			id  *int64
		}{
			{"institutionId", &p.actor.InstitutionID}, {"groupId", &p.groupID}, {"userId", &p.userID},
		} {
			if raw := chi.URLParam(r, param.key); raw != "" {
				id, err := strconv.ParseInt(raw, 10, 64)
				if err != nil || id <= 0 {
					writeError(w, model.ErrInvalid)
					return
				}
				*param.id = id
			}
		}
		if session.CurrentInstitution == nil || session.CurrentInstitution.ID != p.actor.InstitutionID {
			writeError(w, model.ErrForbidden)
			return
		}
		p.actor.UserID = session.User.ID
		next(w, r, p)
	}
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, account.ErrUnauthorized):
		httpapi.WriteError(w, http.StatusUnauthorized, "Требуется вход")
	case errors.Is(err, model.ErrForbidden), errors.Is(err, account.ErrForbidden):
		httpapi.WriteError(w, http.StatusForbidden, "Недостаточно прав в выбранном заведении")
	case errors.Is(err, model.ErrNotFound):
		httpapi.WriteError(w, http.StatusNotFound, "Запись не найдена")
	case errors.Is(err, model.ErrInvalid):
		httpapi.WriteError(w, http.StatusBadRequest, "Некорректные данные запроса")
	case errors.Is(err, model.ErrConflict):
		httpapi.WriteError(w, http.StatusConflict, "Запись уже существует или конфликтует с текущими данными")
	case errors.Is(err, account.ErrUnavailable):
		httpapi.WriteError(w, http.StatusServiceUnavailable, "Данные о доступе временно недоступны")
	default:
		httpapi.WriteError(w, http.StatusInternalServerError, "Внутренняя ошибка сервера")
	}
}

func respond(w http.ResponseWriter, status int, value any, err error) {
	if err != nil {
		writeError(w, err)
		return
	}
	if status == http.StatusNoContent {
		w.WriteHeader(status)
		return
	}
	httpapi.WriteJSON(w, status, value)
}

func (h *Handler) groups(w http.ResponseWriter, r *http.Request, p parameters) {
	groups, err := h.store.Groups(r.Context(), p.actor)
	respond(w, http.StatusOK, groups, err)
}

func (h *Handler) createGroup(w http.ResponseWriter, r *http.Request, p parameters) {
	var input struct {
		Name string `json:"name"`
	}
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	group, err := h.store.CreateGroup(r.Context(), p.actor, input.Name)
	respond(w, http.StatusCreated, group, err)
}

func (h *Handler) groupMembers(w http.ResponseWriter, r *http.Request, p parameters) {
	members, err := h.store.GroupMembers(r.Context(), p.actor, p.groupID)
	respond(w, http.StatusOK, members, err)
}

func (h *Handler) addGroupMember(w http.ResponseWriter, r *http.Request, p parameters) {
	var input struct {
		Email string `json:"email"`
	}
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	member, err := h.store.AddGroupMember(r.Context(), p.actor, p.groupID, input.Email)
	respond(w, http.StatusOK, member, err)
}

func (h *Handler) removeGroupMember(w http.ResponseWriter, r *http.Request, p parameters) {
	respond(w, http.StatusNoContent, nil, h.store.RemoveGroupMember(r.Context(), p.actor, p.groupID, p.userID))
}

func (h *Handler) members(w http.ResponseWriter, r *http.Request, p parameters) {
	var after int64
	if token := r.URL.Query().Get("after"); token != "" {
		value, err := strconv.ParseInt(token, 10, 64)
		if err != nil || value < 1 {
			writeError(w, model.ErrInvalid)
			return
		}
		after = value
	}
	page, err := h.store.Members(r.Context(), p.actor, after)
	respond(w, http.StatusOK, page, err)
}

func (h *Handler) addMember(w http.ResponseWriter, r *http.Request, p parameters) {
	var input struct {
		Email string `json:"email"`
	}
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	member, err := h.store.AddMember(r.Context(), p.actor, input.Email)
	respond(w, http.StatusOK, member, err)
}

func (h *Handler) findMember(w http.ResponseWriter, r *http.Request, p parameters) {
	var input struct {
		Email string `json:"email"`
	}
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	member, err := h.store.FindMember(r.Context(), p.actor, input.Email)
	respond(w, http.StatusOK, member, err)
}

func (h *Handler) removeMember(w http.ResponseWriter, r *http.Request, p parameters) {
	respond(w, http.StatusNoContent, nil, h.store.RemoveMember(r.Context(), p.actor, p.userID))
}

func (h *Handler) roles(w http.ResponseWriter, r *http.Request, p parameters) {
	roles, err := h.store.ListRoles(r.Context(), p.actor, p.userID)
	respond(w, http.StatusOK, roles, err)
}

func (h *Handler) assignRole(w http.ResponseWriter, r *http.Request, p parameters) {
	var role model.Role
	if !httpapi.ReadJSON(w, r, &role) {
		return
	}
	respond(w, http.StatusNoContent, nil, h.store.SetRole(r.Context(), p.actor, p.userID, role, true))
}

func (h *Handler) revokeRole(w http.ResponseWriter, r *http.Request, p parameters) {
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		writeError(w, model.ErrInvalid)
		return
	}
	var role model.Role
	for key, values := range params {
		if len(values) != 1 {
			writeError(w, model.ErrInvalid)
			return
		}
		switch key {
		case "name":
			role.Name = values[0]
		case "groupId", "disciplineId":
			id, err := strconv.ParseInt(values[0], 10, 64)
			if err != nil || id <= 0 {
				writeError(w, model.ErrInvalid)
				return
			}
			if key == "groupId" {
				role.GroupID = &id
			} else {
				role.DisciplineID = &id
			}
		default:
			writeError(w, model.ErrInvalid)
			return
		}
	}
	if !role.Valid() {
		writeError(w, model.ErrInvalid)
		return
	}
	respond(w, http.StatusNoContent, nil, h.store.SetRole(r.Context(), p.actor, p.userID, role, false))
}

func (h *Handler) disciplines(w http.ResponseWriter, r *http.Request, p parameters) {
	disciplines, err := h.store.Disciplines(r.Context(), p.actor)
	respond(w, http.StatusOK, disciplines, err)
}
