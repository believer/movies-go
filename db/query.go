package db

import (
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"
)

func selectRows[T any](q sqlx.Queryer, query string, args ...any) (T, error) {
	var result T
	err := sqlx.Select(q, &result, query, args...)
	return result, err
}

func getRow[T any](q sqlx.Queryer, query string, args ...any) (T, error) {
	var result T
	err := sqlx.Get(q, &result, query, args...)
	return result, err
}

func getRowOrZero[T any](q sqlx.Queryer, query string, args ...any) (T, error) {
	var result T
	err := sqlx.Get(q, &result, query, args...)

	if errors.Is(err, sql.ErrNoRows) {
		var zero T
		return zero, nil
	}

	return result, err
}

func execRequireRow(e sqlx.Execer, query string, args ...any) error {
	res, err := e.Exec(query, args...)
	if err != nil {
		return err
	}

	n, err := res.RowsAffected()
	if err != nil {
		return err
	}

	if n == 0 {
		return sql.ErrNoRows
	}

	return nil
}

func inTx(db *sqlx.DB, fn func(tx *sqlx.Tx) error) error {
	tx, err := db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := fn(tx); err != nil {
		return err
	}

	return tx.Commit()
}
