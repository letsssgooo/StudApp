package administration

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	model "github.com/letsssgooo/StudApp/internal/entity/administration"
)

func testDatabase(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	url := os.Getenv("ACCOUNT_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("Для проверки PostgreSQL укажите ACCOUNT_TEST_DATABASE_URL")
	}
	ctx := t.Context()
	control, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(control.Close)
	schema := fmt.Sprintf("test_administration_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := control.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := control.Exec(context.Background(), "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	config.ConnConfig.RuntimeParams["application_name"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	for _, file := range []string{"V1__create_users.sql", "V2__account_sessions.sql", "V3__administration.sql"} {
		body, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "migrations", file))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(body)); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
	}
	return pool, schema
}

func TestScopeConstraintsAndConcurrentRevocation(t *testing.T) {
	pool, name := testDatabase(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		INSERT INTO users DEFAULT VALUES;
		INSERT INTO users DEFAULT VALUES;
		INSERT INTO institutions(name) VALUES ('А'),('Б');
		INSERT INTO institution_members VALUES (1,1),(1,2),(2,2);
		INSERT INTO disciplines(institution_id,name) VALUES (1,'X'),(2,'Y');
		INSERT INTO study_groups(institution_id,name) VALUES (1,'G');
		INSERT INTO role_assignments(institution_id,user_id,role) VALUES (1,1,'admin');
	`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ query, state string }{
		{"INSERT INTO group_members VALUES(2,1,2)", sqlStateForeignKeyViolation},
		{"INSERT INTO role_assignments(institution_id,user_id,role,discipline_id) VALUES(1,2,'teacher',2)", sqlStateForeignKeyViolation},
		{"INSERT INTO role_assignments(institution_id,user_id,role,group_id) VALUES(1,2,'student',1)", sqlStateForeignKeyViolation},
		{"INSERT INTO role_assignments(institution_id,user_id,role,discipline_id) VALUES(1,2,'admin',1)", sqlStateCheckViolation},
		{"INSERT INTO role_assignments(institution_id,user_id,role) VALUES(1,1,'admin')", sqlStateUniqueViolation},
	} {
		_, err := pool.Exec(ctx, tc.query)
		var pgerr *pgconn.PgError
		if !errors.As(err, &pgerr) || pgerr.Code != tc.state {
			t.Fatalf("%s: %v", tc.query, err)
		}
	}

	// Операция должна перепроверить полномочия после завершения параллельного отзыва.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT id FROM institutions WHERE id=1 FOR UPDATE;
		DELETE FROM role_assignments WHERE institution_id=1 AND user_id=1 AND role='admin'`); err != nil {
		t.Fatal(err)
	}
	waitCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := New(pool).CreateGroup(waitCtx, model.Actor{UserID: 1, InstitutionID: 1}, "Недоступная группа")
		done <- err
	}()
	for {
		var blocked bool
		// pg_blocking_pids отражает текущую блокировку даже внутри открытой транзакции.
		err := tx.QueryRow(waitCtx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity
			WHERE application_name=$1 AND pg_backend_pid()=ANY(pg_blocking_pids(pid)))`, name).Scan(&blocked)
		if err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("операция завершилась до отзыва: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
		if _, err := tx.Exec(waitCtx, "SELECT pg_stat_clear_snapshot()"); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, model.ErrForbidden) {
		t.Fatalf("ожидался отказ после отзыва: %v", err)
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM study_groups").Scan(&count); err != nil || count != 1 {
		t.Fatalf("число групп после отзыва: %d (%v)", count, err)
	}
}
