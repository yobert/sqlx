package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestMain(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping full test in short mode")
		return
	}

	dir, err := os.MkdirTemp("", "sqlx_test_")
	if err != nil {
		t.Fatal(err)
		return
	}

	// To troubleshoot this test, comment this out
	defer os.RemoveAll(dir)

	// TODO
	// createdb sqlxtest
	// create table people (person_id serial not null primary key, name text not null, account_id int not null, created_at timestamptz not null default now(), updated_at timestamptz not null default now(), deleted_at timestamptz);

	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(`DATABASE_URL=postgres://postgres@localhost:5432/sqlxtest
`), 0644); err != nil {
		t.Fatal(err)
		return
	}

	_, testfilepath, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal(fmt.Errorf("Could not resolve local file path"))
		return
	}

	//ourpath := filepath.Base(testfilepath)
	ourpath := filepath.Dir(
		filepath.Dir(
			filepath.Dir(testfilepath)))

	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(`module sqlxmaintest
replace github.com/yobert/sqlx => `+ourpath+`

require (
	github.com/jackc/pgx/v5 v5.8.0
	github.com/joho/godotenv v1.5.1
	github.com/yobert/sqlx v0.0.0-00010101000000-000000000000
)

require (
			github.com/jackc/pgpassfile v1.0.0 // indirect
			github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
			github.com/jackc/puddle/v2 v2.2.2 // indirect
			golang.org/x/sync v0.17.0 // indirect
			golang.org/x/text v0.29.0 // indirect
)
`), 0644); err != nil {
		t.Fatal(err)
		return
	}

	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(`package main

import (
		"context"
		"fmt"
		"os"

		"github.com/jackc/pgx/v5/pgxpool"
		"github.com/joho/godotenv"
)

func main() {
		if err := run(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
}

func run() error {
		ctx := context.Background()
		if err := godotenv.Load(); err != nil {
			return fmt.Errorf("load .env: %w", err)
		}
		db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
		if err != nil {
			return fmt.Errorf("pgxpool: %w", err)
		}
		defer db.Close()

		if err := q(ctx, db); err != nil {
			return err
		}

		return nil
}

func q(ctx context.Context, db *pgxpool.Pool) error {
		for row, err := range sqlx.Query(ctx, db, "select person_id, name, account_id, created_at, updated_at, deleted_at from people;") {
			if err != nil {
				return fmt.Errorf("row error: %w", err)
			}

			fmt.Println(
				"person_id", *row.person_id,
				"name", *row.name,
				"account_id", *row.account_id,
				"created_at", *row.created_at,
				"updated_at", *row.updated_at,
				"deleted_at", row.deleted_at)
		}
		return nil
}
`), 0644); err != nil {
		t.Fatal(err)
		return
	}

	oldwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
		return
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
		return
	}
	// not sure if needed, but put us back after
	defer func() {
		if err := os.Chdir(oldwd); err != nil {
			t.Fatal(err)
		}
	}()

	cmd := exec.Command("go", "mod", "tidy")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
		return
	}

	// sqlx the test code
	if err := run(); err != nil {
		t.Fatal(err)
		return
	}

	// now go build should work
	cmd = exec.Command("go", "build", "-o", "out")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
		return
	}

	// and now the output binary should work
	cmd = exec.Command("./out")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
		return
	}

	// SUCCESS? we should check output of stdout
}
