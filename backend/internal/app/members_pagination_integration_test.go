package app

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/letsssgooo/StudApp/internal/config"
	model "github.com/letsssgooo/StudApp/internal/entity/administration"
	accountHTTP "github.com/letsssgooo/StudApp/internal/handlers/account"
	adminHTTP "github.com/letsssgooo/StudApp/internal/handlers/administration"
	accountRepo "github.com/letsssgooo/StudApp/internal/infrastructure/repository/account"
	adminRepo "github.com/letsssgooo/StudApp/internal/infrastructure/repository/administration"
	"github.com/letsssgooo/StudApp/internal/services/account"
)

func TestInstitutionMembersPagination(t *testing.T) {
	db := administrationDatabase(t)
	repo := adminRepo.New(db)
	accounts := account.New(accountRepo.New(db), repo, time.Hour)
	api := New(config.Config{}, db, accountHTTP.New(accounts, time.Hour, true, testOrigin).Routes(),
		adminHTTP.New(accounts, repo, testOrigin).Routes(), http.NotFoundHandler(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	guest := adminClient{t: t, handler: api.server.Handler}
	admin := guest.login("admin@example.test")
	teacher := guest.login("teacher@example.test")
	adminB := guest.login("admin-b@example.test")
	a := admin.selectInstitution("Заведение А")
	b := adminB.selectInstitution("Заведение Б")
	teacher.selectInstitution("Заведение А")

	ctx := t.Context()
	_, err := db.Exec(ctx, `WITH new_users AS (
		INSERT INTO users (email, password_hash)
		SELECT 'participant-' || n || '@example.test', 'pagination-fixture' FROM generate_series(1, 27) AS n
		RETURNING id
	)
	INSERT INTO institution_members (institution_id, user_id) SELECT $1, id FROM new_users`, a)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(ctx, "SELECT user_id FROM institution_members WHERE institution_id = $1 ORDER BY user_id", a)
	if err != nil {
		t.Fatal(err)
	}
	wantIDs, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		t.Fatal(err)
	}
	if len(wantIDs) != 31 {
		t.Fatalf("ожидался 31 участник, получено %d", len(wantIDs))
	}

	path := fmt.Sprintf("/api/administration/institutions/%d/members", a)
	foreign := fmt.Sprintf("/api/administration/institutions/%d/members", b)
	guest.request("GET", path, "", 401, nil)
	teacher.request("GET", path, "", 403, nil)
	admin.request("GET", foreign, "", 403, nil)
	admin.request("GET", path+"?after=-1", "", 400, nil)
	var page model.MemberPage
	adminB.request("GET", foreign, "", 200, &page)
	if len(page.Items) != 2 || page.NextAfter != "" {
		t.Fatal("в Б должны быть только два участника")
	}

	var ids []int64
	next := path
	for _, size := range []int{15, 15, 1} {
		page = model.MemberPage{}
		admin.request("GET", next, "", 200, &page)
		if len(page.Items) != size {
			t.Fatalf("размер страницы = %d, ожидается %d", len(page.Items), size)
		}
		for _, member := range page.Items {
			ids = append(ids, member.ID)
		}
		if size == 15 && page.NextAfter != fmt.Sprint(ids[len(ids)-1]) {
			t.Fatalf("неверный курсор: %q", page.NextAfter)
		}
		next = path + "?after=" + page.NextAfter
	}
	if page.NextAfter != "" || !slices.Equal(ids, wantIDs) {
		t.Fatal("последняя страница или порядок участников неверны")
	}

	page = model.MemberPage{}
	admin.request("GET", path+"?after="+fmt.Sprint(ids[len(ids)-1]), "", 200, &page)
	if page.Items == nil || len(page.Items) != 0 || page.NextAfter != "" {
		t.Fatalf("пустая порция имеет неожиданную форму: %+v", page)
	}
}
