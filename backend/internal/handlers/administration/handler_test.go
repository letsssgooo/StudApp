package administration

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	accountModel "github.com/letsssgooo/StudApp/internal/entity/account"
	model "github.com/letsssgooo/StudApp/internal/entity/administration"
	"github.com/letsssgooo/StudApp/internal/handlers/httpapi"
	"github.com/letsssgooo/StudApp/internal/services/account"
)

type fixedSessions struct{}

func (fixedSessions) Session(_ context.Context, token string, requested *int64) (accountModel.Session, error) {
	if requested != nil {
		return accountModel.Session{}, errors.New("чтение изменило выбранное заведение")
	}
	switch token {
	case "selected":
		return accountModel.Session{User: accountModel.User{ID: 42}, CurrentInstitution: &accountModel.Institution{ID: 2}}, nil
	case "no-selection":
		return accountModel.Session{User: accountModel.User{ID: 42}}, nil
	default:
		return accountModel.Session{}, account.ErrUnauthorized
	}
}

type roleChanges struct {
	administration
	called bool
	role   model.Role
	grant  bool
	actor  model.Actor
	userID int64
}

func (s *roleChanges) SetRole(_ context.Context, actor model.Actor, userID int64, role model.Role, grant bool) error {
	s.called = true
	s.role, s.grant, s.actor, s.userID = role, grant, actor, userID
	return nil
}

func TestRequestContextAndRoleChanges(t *testing.T) {
	const path = "/institutions/2/members/17/roles"
	const origin = "https://studapp.test"
	const body = `{"name":"assistant","disciplineId":5}`
	for _, tc := range []struct {
		name, method, path, origin, token, body string
		status                                  int
	}{
		{"assign", "PUT", path, origin, "selected", body, 204},
		{"revoke", "DELETE", path + "?name=assistant&disciplineId=5", origin, "selected", "", 204},
		{"expired", "PUT", path, origin, "", body, 401},
		{"selection required", "PUT", path, origin, "no-selection", body, 403},
		{"stale tab", "PUT", "/institutions/1/members/17/roles", origin, "selected", body, 403},
		{"missing origin", "DELETE", path, "", "selected", "", 403},
		{"foreign origin", "PUT", path, "https://other.test", "selected", body, 403},
		{"bad ID", "PUT", "/institutions/2/members/0/roles", origin, "selected", body, 400},
		{"unknown field", "PUT", path, origin, "selected", `{"name":"student","typo":5}`, 400},
		{"ambiguous scope", "DELETE", path + "?name=student&groupId=2&groupId=5", origin, "selected", "", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &roleChanges{}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.token != "" {
				req.AddCookie(&http.Cookie{Name: httpapi.SessionCookie, Value: tc.token})
			}
			New(fixedSessions{}, store, origin).Routes().ServeHTTP(rec, req)
			if rec.Code != tc.status || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if store.called != (tc.status == 204) {
				t.Fatalf("repository called=%v", store.called)
			}
			if store.called && (store.actor != (model.Actor{UserID: 42, InstitutionID: 2}) || store.userID != 17 || store.role.Name != "assistant" || store.role.DisciplineID == nil || *store.role.DisciplineID != 5 || store.grant != (tc.method == "PUT")) {
				t.Fatalf("неверное назначение: %+v", store)
			}
		})
	}
}
