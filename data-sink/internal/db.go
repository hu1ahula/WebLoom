package sink

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strconv"
	"time"

	"crawler/data-sink/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PoolConfig keeps the password out of the URL and configuration errors.
func (d Database) PoolConfig() (*pgxpool.Config, error) {
	u := url.URL{
		Scheme: "postgres", Host: net.JoinHostPort(d.Host, strconv.Itoa(int(d.Port))),
		User: url.User(d.User), Path: "/" + d.Name,
		RawQuery: url.Values{"sslmode": {d.SSLMode}, "application_name": {"crawler-data-sink"}}.Encode(),
	}
	cfg, err := pgxpool.ParseConfig(u.String())
	if err != nil {
		return nil, errors.New("PostgreSQL 连接配置无效")
	}
	cfg.ConnConfig.Password = d.Password
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	cfg.MaxConns = d.MaxConnections
	return cfg, nil
}

type Pool interface {
	store.DBTX
	Ping(context.Context) error
	Close()
}

func checkDatabase(ctx context.Context, db Pool) error {
	if err := db.Ping(ctx); err != nil {
		return errors.New("无法连接 PostgreSQL，请检查地址、账号、密码及 SSL 设置")
	}
	allowed, err := store.New(db).CheckAccess(ctx)
	if err != nil {
		return errors.New("无法读取 dataset_records，请核对 Control Plane 迁移 002 和 SELECT 权限")
	}
	if !allowed.Compatible {
		return errors.New("dataset_records 含有额外的必填列，请核对迁移 002 的三字段表结构")
	}
	if !allowed.CanInsert.Valid || !allowed.CanInsert.Bool {
		return errors.New("缺少 dataset_records 表的 INSERT 权限")
	}
	return nil
}
