package sqlx

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Query(ctx context.Context, db *pgxpool.Pool, sql string) func(func(any, error) bool) {
	rows, err := db.Query(ctx, sql)
	return func(yield func(any, error) bool) {
		if err != nil {
			yield(nil, err)
			return
		}
		defer rows.Close()
		for rows.Next() {
			var dest any
			if scanerr := rows.Scan(&dest); scanerr != nil {
				yield(nil, scanerr)
				return
			}
			y := yield(dest, nil)
			if !y {
				return
			}
		}
		if finalerr := rows.Err(); finalerr != nil {
			yield(nil, finalerr)
		}
	}
}
