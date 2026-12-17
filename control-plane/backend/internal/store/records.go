package store

import "context"

// StreamRecords reuses the sqlc list query without accumulating a slice. One
// statement keeps exports on a single PostgreSQL snapshot during ingestion.
func (q *Queries) StreamRecords(ctx context.Context, p ListRecordsParams, write func(ListRecordsRow) error) error {
	rows, err := q.db.Query(ctx, listRecords, p.DatasetID, p.TaskID, p.RunID, p.Since, p.Until, p.Search, p.PageOffset, p.PageSize)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r ListRecordsRow
		if err := rows.Scan(&r.Data, &r.SubmittedAt); err != nil {
			return err
		}
		if err := write(r); err != nil {
			return err
		}
	}
	return rows.Err()
}
