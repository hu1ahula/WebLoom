package store

import "context"

// ClaimNext keeps the queue contract independent of the legacy snapshot projection.
func (q *Queries) ClaimNext(ctx context.Context) (TaskRun, error) {
	r, err := q.ClaimNextForDispatch(ctx)
	return TaskRun(r), err
}
