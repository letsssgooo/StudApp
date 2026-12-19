package administration

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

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
	SearchMembers(context.Context, model.Actor, string, string, int64) ([]model.MemberSummary, error)
	Members(context.Context, model.Actor, int64) (model.MemberPage, error)
	AddMember(context.Context, model.Actor, string) (model.Member, error)
	RemoveMember(context.Context, model.Actor, int64) error
	ListRoles(context.Context, model.Actor, int64) ([]model.Role, error)
	SetRole(context.Context, model.Actor, int64, model.Role, bool) error
	Disciplines(context.Context, model.Actor) ([]model.Discipline, error)
	DisciplineAssistants(context.Context, model.Actor, int64) ([]model.MemberSummary, error)
	CatalogInstitutions(context.Context, string) ([]accountModel.Institution, error)
	CatalogGroups(context.Context, int64, string) ([]model.Group, error)
	CatalogDisciplines(context.Context, int64, string) ([]model.Discipline, error)
	Applications(context.Context, int64) ([]model.Application, error)
	CreateApplication(context.Context, int64, model.ApplicationInput) error
	UpdateApplication(context.Context, int64, int64, model.ApplicationInput) error
	WithdrawApplication(context.Context, int64, int64, int64) error
	GroupReviewers(context.Context, model.Actor, int64, string) (model.ReviewerPage, error)
	SetGroupReviewers(context.Context, model.Actor, int64, []int64) error
	ReviewerCandidates(context.Context, model.Actor, string) ([]model.ApplicationReviewer, error)
	ApplicationReviewers(context.Context, model.Actor, int64, string) ([]model.ApplicationReviewer, error)
	AssignApplication(context.Context, model.Actor, int64, int64, *int64) error
	ReviewApplications(context.Context, model.Actor, model.ApplicationFilter) (model.ApplicationPage, error)
	ReviewApplication(context.Context, model.Actor, int64) (model.Application, error)
	DecideApplication(context.Context, model.Actor, int64, model.ApplicationDecision) error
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
	r.Get("/catalog/institutions", h.withUser(h.catalogInstitutions))
	r.Get("/catalog/institutions/{institutionId}/groups", h.withUser(h.catalogGroups))
	r.Get("/catalog/institutions/{institutionId}/disciplines", h.withUser(h.catalogDisciplines))
	r.Get("/applications", h.withUser(h.applications))
	r.Post("/applications", h.withUser(h.createApplication))
	r.Put("/applications/{applicationId}", h.withUser(h.updateApplication))
	r.Post("/applications/{applicationId}/withdraw", h.withUser(h.withdrawApplication))
	r.Route("/institutions/{institutionId}", func(r chi.Router) {
		r.Get("/application-reviewers", h.authorize(h.reviewerCandidates))
		r.Get("/applications", h.authorize(h.reviewApplications))
		r.Get("/applications/{applicationId}", h.authorize(h.reviewApplication))
		r.Post("/applications/{applicationId}/decision", h.authorize(h.decideApplication))
		r.Get("/applications/{applicationId}/reviewers", h.authorize(h.applicationReviewers))
		r.Put("/applications/{applicationId}/reviewer", h.authorize(h.assignApplication))
		r.Get("/groups/{groupId}/application-reviewers", h.authorize(h.groupReviewers))
		r.Put("/groups/{groupId}/application-reviewers", h.authorize(h.setGroupReviewers))
		r.Get("/groups", h.authorize(h.groups))
		r.Post("/groups", h.authorize(h.createGroup))
		r.Get("/groups/{groupId}/members", h.authorize(h.groupMembers))
		r.Post("/groups/{groupId}/members", h.authorize(h.addGroupMember))
		r.Delete("/groups/{groupId}/members/{userId}", h.authorize(h.removeGroupMember))
		r.Get("/members", h.authorize(h.members))
		r.Post("/members", h.authorize(h.addMember))
		r.Post("/members/lookup", h.authorize(h.findMember))
		r.Get("/members/search", h.authorize(h.searchMembers))
		r.Delete("/members/{userId}", h.authorize(h.removeMember))
		r.Get("/disciplines", h.authorize(h.disciplines))
		r.Get("/disciplines/{disciplineId}/assistants", h.authorize(h.disciplineAssistants))
		r.Get("/members/{userId}/roles", h.authorize(h.roles))
		r.Put("/members/{userId}/roles", h.authorize(h.assignRole))
		r.Delete("/members/{userId}/roles", h.authorize(h.revokeRole))
	})
	return r
}

type parameters struct {
	actor         model.Actor
	groupID       int64
	userID        int64
	disciplineID  int64
	applicationID int64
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
			{"disciplineId", &p.disciplineID}, {"applicationId", &p.applicationID},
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
	case errors.Is(err, model.ErrLastAdministrator):
		httpapi.WriteError(w, http.StatusConflict, "В прежнем заведении необходимо сначала назначить другого администратора.")
	case errors.Is(err, model.ErrActiveApplication):
		httpapi.WriteError(w, http.StatusConflict, "У пользователя есть активная заявка. Сначала рассмотрите ее в разделе «Заявки».")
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

const maxMemberQueryLength = 600

func (h *Handler) searchMembers(w http.ResponseWriter, r *http.Request, p parameters) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) > maxMemberQueryLength || strings.ContainsRune(q, 0) {
		writeError(w, model.ErrInvalid)
		return
	}
	scope := r.URL.Query().Get("scope")
	if scope == "" {
		scope = "members"
	}
	var disciplineID int64
	if raw := r.URL.Query().Get("disciplineId"); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value <= 0 {
			writeError(w, model.ErrInvalid)
			return
		}
		disciplineID = value
	}
	items, err := h.store.SearchMembers(r.Context(), p.actor, q, scope, disciplineID)
	respond(w, http.StatusOK, items, err)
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

func (h *Handler) disciplineAssistants(w http.ResponseWriter, r *http.Request, p parameters) {
	assistants, err := h.store.DisciplineAssistants(r.Context(), p.actor, p.disciplineID)
	respond(w, http.StatusOK, assistants, err)
}
