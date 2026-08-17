package postgres

import (
	"context"
	"github.com/jackc/pgx/v5"
)

type TxBeginner interface {
	Begin(context.Context) (pgx.Tx, error)
}
type Repository struct{ db TxBeginner }

func New(db TxBeginner) Repository { return Repository{db: db} }
func (r Repository) WithMigrationSegment(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
