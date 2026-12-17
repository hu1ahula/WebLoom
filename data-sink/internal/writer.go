package sink

import (
	"context"
	"errors"
	"strings"

	"crawler/data-sink/internal/store"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	errData      = errors.New("PostgreSQL 拒绝记录内容")
	errReference = errors.New("记录引用的 Run 不存在")
)

// Append submits a single parameterized INSERT via the pool. PostgreSQL
// commits the statement atomically or rolls it back, including on a bad cast.
func Append(ctx context.Context, db store.DBTX, rows []Record) (int64, error) {
	if len(rows) == 0 || len(rows) > maxBatchRecords {
		return 0, errors.New("写入批次大小无效")
	}
	params := store.AppendRecordsParams{
		RunID: rows[0].RunID, SubmittedAt: rows[0].SubmittedAt,
		Objects: make([]string, len(rows)),
	}
	for i, row := range rows {
		if row.RunID != params.RunID || !row.SubmittedAt.Equal(params.SubmittedAt) {
			return 0, errors.New("写入批次包含不同的 Run 或提交时间")
		}
		params.Objects[i] = string(row.Data)
	}
	n, err := store.New(db).AppendRecords(ctx, params)
	if err != nil {
		// Only data errors and a missing FK are attributable to the batch.
		// Never expose pg errors: they can include original JSON and credentials.
		var pg *pgconn.PgError
		if errors.As(err, &pg) {
			switch {
			case pg.Code == "23503":
				return 0, errReference
			case strings.HasPrefix(pg.Code, "22"):
				return 0, errData
			}
		}
		return 0, errors.New("PostgreSQL 批量写入未确认")
	}
	if n != int64(len(rows)) {
		return 0, errors.New("PostgreSQL 写入行数与批次不一致")
	}
	return n, nil
}
