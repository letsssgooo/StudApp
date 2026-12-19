package account

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	model "github.com/letsssgooo/StudApp/internal/entity/account"
	"github.com/letsssgooo/StudApp/internal/handlers/httpapi"
	service "github.com/letsssgooo/StudApp/internal/services/account"
)

type accounts interface {
	Register(context.Context, string, string, model.Name) error
	CompleteName(context.Context, string, model.Name) error
	UpdateName(context.Context, string, model.Name) error
	Login(context.Context, string, string, string) (string, error)
	Logout(context.Context, string) error
	Session(context.Context, string, *int64) (model.Session, error)
}

type Handler struct {
	accounts accounts
	ttl      time.Duration
	secure   bool
	origin   string
}

func New(accounts accounts, ttl time.Duration, secure bool, origin string) *Handler {
	return &Handler{accounts: accounts, ttl: ttl, secure: secure, origin: origin}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler { return httpapi.SameOrigin(h.origin, next) })
	r.Post("/register", h.register)
	r.Put("/registration/name", h.completeName)
	r.Put("/profile", h.updateName)
	r.Post("/login", h.login)
	r.Get("/session", h.session)
	r.Put("/session/institution", h.selectInstitution)
	r.Post("/logout", h.logout)
	return r
}

func (h *Handler) updateName(w http.ResponseWriter, r *http.Request) {
	var name model.Name
	if !httpapi.ReadJSON(w, r, &name) {
		return
	}
	err := h.accounts.UpdateName(r.Context(), httpapi.Token(r), name)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, service.ErrInvalidName):
		httpapi.WriteError(w, http.StatusBadRequest, "Укажите корректные имя и фамилию.")
	default:
		serviceError(w, err)
	}
}

func (h *Handler) completeName(w http.ResponseWriter, r *http.Request) {
	var name model.Name
	if !httpapi.ReadJSON(w, r, &name) {
		return
	}
	err := h.accounts.CompleteName(r.Context(), httpapi.Token(r), name)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, service.ErrInvalidName):
		httpapi.WriteError(w, http.StatusBadRequest, "Укажите корректные имя и фамилию.")
	case errors.Is(err, service.ErrNameAlreadySet):
		httpapi.WriteError(w, http.StatusConflict, "ФИО уже сохранено. Обновите страницу.")
	default:
		serviceError(w, err)
	}
}

func (h *Handler) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: httpapi.SessionCookie, Value: value, Path: "/", MaxAge: maxAge, HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteLaxMode}
}

func serviceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrUnauthorized):
		httpapi.WriteError(w, http.StatusUnauthorized, "Требуется вход")
	case errors.Is(err, service.ErrForbidden):
		httpapi.WriteError(w, http.StatusForbidden, "Заведение недоступно")
	case errors.Is(err, service.ErrUnavailable):
		httpapi.WriteError(w, http.StatusServiceUnavailable, "Данные о доступе временно недоступны")
	case errors.Is(err, service.ErrBusy):
		httpapi.WriteError(w, http.StatusTooManyRequests, "Слишком много попыток. Попробуйте чуть позже.")
	default:
		httpapi.WriteError(w, http.StatusInternalServerError, "Внутренняя ошибка сервера")
	}
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var input struct {
		credentials
		FirstName  *string `json:"firstName"`
		LastName   *string `json:"lastName"`
		MiddleName *string `json:"middleName"`
	}
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	var name model.Name
	if input.FirstName != nil || input.LastName != nil || input.MiddleName != nil {
		if input.FirstName == nil || input.LastName == nil || strings.TrimSpace(*input.FirstName) == "" || strings.TrimSpace(*input.LastName) == "" {
			httpapi.WriteError(w, http.StatusBadRequest, "Укажите имя и фамилию.")
			return
		}
		name.FirstName, name.LastName = *input.FirstName, *input.LastName
		if input.MiddleName != nil {
			name.MiddleName = *input.MiddleName
		}
	}
	err := h.accounts.Register(r.Context(), input.Email, input.Password, name)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusCreated)
	case errors.Is(err, service.ErrInvalidEmail):
		httpapi.WriteError(w, http.StatusBadRequest, "Проверьте формат email.")
	case errors.Is(err, service.ErrInvalidPassword):
		httpapi.WriteError(w, http.StatusBadRequest, "Пароль должен содержать от 8 до 128 символов и не может состоять только из пробелов.")
	case errors.Is(err, service.ErrInvalidName):
		httpapi.WriteError(w, http.StatusBadRequest, "Укажите корректные имя и фамилию (до 100 символов в каждом поле).")
	case errors.Is(err, service.ErrEmailTaken):
		httpapi.WriteError(w, http.StatusConflict, "Этот email уже зарегистрирован. Войдите в учетную запись.")
	default:
		serviceError(w, err)
	}
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var input credentials
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	if strings.TrimSpace(input.Email) == "" || input.Password == "" {
		httpapi.WriteError(w, http.StatusBadRequest, "Введите email и пароль")
		return
	}
	sessionToken, err := h.accounts.Login(r.Context(), input.Email, input.Password, httpapi.Token(r))
	if errors.Is(err, service.ErrUnauthorized) {
		httpapi.WriteError(w, http.StatusUnauthorized, "Неверный email или пароль")
		return
	}
	if err != nil {
		serviceError(w, err)
		return
	}
	http.SetCookie(w, h.cookie(sessionToken, int(h.ttl.Seconds())))
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) session(w http.ResponseWriter, r *http.Request) {
	h.writeSession(w, r, nil)
}

func (h *Handler) selectInstitution(w http.ResponseWriter, r *http.Request) {
	var input struct {
		InstitutionID int64 `json:"institutionId"`
	}
	if !httpapi.ReadJSON(w, r, &input) {
		return
	}
	if input.InstitutionID <= 0 {
		httpapi.WriteError(w, http.StatusBadRequest, "Укажите заведение")
		return
	}
	h.writeSession(w, r, &input.InstitutionID)
}

func (h *Handler) writeSession(w http.ResponseWriter, r *http.Request, id *int64) {
	snapshot, err := h.accounts.Session(r.Context(), httpapi.Token(r), id)
	if err != nil {
		serviceError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, snapshot)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if err := h.accounts.Logout(r.Context(), httpapi.Token(r)); err != nil {
		serviceError(w, err)
		return
	}
	http.SetCookie(w, h.cookie("", -1))
	w.WriteHeader(http.StatusNoContent)
}
