package account

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	model "github.com/letsssgooo/StudApp/internal/entity/account"
	"github.com/letsssgooo/StudApp/internal/handlers/httpapi"
	service "github.com/letsssgooo/StudApp/internal/services/account"
)

type testAccounts struct{}

func (testAccounts) Register(_ context.Context, email, password string, _ model.Name) error {
	switch email {
	case "invalid":
		return service.ErrInvalidEmail
	case "student@example.test":
		return service.ErrEmailTaken
	case "busy@example.test":
		return service.ErrBusy
	}
	return service.ValidateNewPassword(password)
}

func (testAccounts) Login(_ context.Context, email, password, token string) (string, error) {
	if email == "student@example.test" && password == "example" {
		return "session-cookie", nil
	}
	return "", service.ErrUnauthorized
}
func (testAccounts) CompleteName(_ context.Context, token string, name model.Name) error {
	if token != "session-cookie" {
		return service.ErrUnauthorized
	}
	if strings.TrimSpace(name.FirstName) == "" || strings.TrimSpace(name.LastName) == "" {
		return service.ErrInvalidName
	}
	return nil
}
func (a testAccounts) UpdateName(ctx context.Context, token string, name model.Name) error {
	return a.CompleteName(ctx, token, name)
}
func (testAccounts) Logout(context.Context, string) error { return nil }
func (testAccounts) Session(_ context.Context, token string, selected *int64) (model.Session, error) {
	if token != "session-cookie" {
		return model.Session{}, service.ErrUnauthorized
	}
	if selected != nil && *selected != 1 {
		return model.Session{}, service.ErrForbidden
	}
	return model.Session{User: model.User{ID: 1, Email: "student@example.test"}, Roles: []string{}, Institutions: []model.Institution{}}, nil
}

func TestAccountRoutes(t *testing.T) {
	const origin = "https://app.test"
	handler := (&Handler{accounts: testAccounts{}, ttl: time.Hour, secure: true, origin: origin}).Routes()
	for _, tc := range []struct {
		name, method, path, origin, body, token string
		status                                  int
	}{
		{"register with 8 characters", "POST", "/register", origin, `{"email":"new@example.test","password":"New-123!"}`, "", 201},
		{"registration with name", "POST", "/register", origin, `{"email":"new@example.test","password":"New-123!","firstName":"Иван","lastName":"Иванов"}`, "", 201},
		{"missing registration name", "POST", "/register", origin, `{"email":"new@example.test","password":"New-123!","firstName":"Иван","lastName":""}`, "", 400},
		{"invalid registration", "POST", "/register", origin, `{"email":"invalid","password":"registration-password"}`, "", 400},
		{"reject password with 7 characters", "POST", "/register", origin, `{"email":"new@example.test","password":"New-12!"}`, "", 400},
		{"occupied email", "POST", "/register", origin, `{"email":"student@example.test","password":"registration-password"}`, "", 409},
		{"registration limit", "POST", "/register", origin, `{"email":"busy@example.test","password":"registration-password"}`, "", 429},
		{"foreign registration origin", "POST", "/register", "https://another.test", "{}", "", 403},
		{"login", "POST", "/login", origin, `{"email":"student@example.test","password":"example"}`, "", 204},
		{"wrong password", "POST", "/login", origin, `{"email":"student@example.test","password":"wrong"}`, "", 401},
		{"unknown email", "POST", "/login", origin, `{"email":"other@example.test","password":"example"}`, "", 401},
		{"bad body", "POST", "/login", origin, `{"email":42}`, "", 400},
		{"foreign login origin", "POST", "/login", "https://another.test", "", "", 403},
		{"missing session", "GET", "/session", "", "", "", 401},
		{"current session", "GET", "/session", "", "", "session-cookie", 200},
		{"select", "PUT", "/session/institution", origin, `{"institutionId":1}`, "session-cookie", 200},
		{"invalid id", "PUT", "/session/institution", origin, `{"institutionId":0}`, "session-cookie", 400},
		{"foreign id", "PUT", "/session/institution", origin, `{"institutionId":99}`, "session-cookie", 403},
		{"foreign selection origin", "PUT", "/session/institution", "https://another.test", `{"institutionId":1}`, "session-cookie", 403},
		{"missing logout origin", "POST", "/logout", "", "", "session-cookie", 403},
		{"logout", "POST", "/logout", origin, "", "session-cookie", 204},
		{"repeated logout", "POST", "/logout", origin, "", "", 204},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.token != "" {
				req.AddCookie(&http.Cookie{Name: httpapi.SessionCookie, Value: tc.token})
			}
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != tc.status || res.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status=%d headers=%v", res.Code, res.Header())
			}
			if tc.status == 204 {
				cookies := res.Result().Cookies()
				if len(cookies) != 1 {
					t.Fatal("ожидалась одна cookie")
				}
				c := cookies[0]
				if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
					t.Fatal("некорректные атрибуты cookie")
				}
				if tc.path == "/logout" && c.MaxAge != -1 {
					t.Fatal("cookie не удалена")
				}
				if tc.path == "/login" && c.MaxAge != 3600 {
					t.Fatal("неверный срок действия cookie")
				}
			}
			if tc.path == "/login" && tc.status == 401 && res.Body.String() != "{\"error\":\"Неверный email или пароль\"}\n" {
				t.Fatal("ошибка раскрывает сведения об учетной записи")
			}
		})
	}
}
