package store

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// WithDatasetLock serializes schema edits and task binding. Check references in
// a separate statement after acquiring the lock so committed tasks are visible.
func (q *Queries) WithDatasetLock(ctx context.Context, id uuid.UUID, fn func(*Queries) error) error {
	beginner, ok := q.db.(interface {
		Begin(context.Context) (pgx.Tx, error)
	})
	if !ok {
		return errors.New("dataset writes require transaction support")
	}
	return pgx.BeginFunc(ctx, beginner, func(tx pgx.Tx) error {
		locked := q.WithTx(tx)
		if _, err := locked.LockDataset(ctx, id); err != nil {
			return err
		}
		return fn(locked)
	})
}
