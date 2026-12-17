package platform

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strconv"
	"time"

	"crawler/control-plane/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// PoolConfig builds the connection settings without opening a database connection.
func (d Database) PoolConfig() (*pgxpool.Config, error) {
	// Keep the password out of connection strings and parser errors.
	u := url.URL{
		Scheme: "postgres", Host: net.JoinHostPort(d.Host, strconv.Itoa(int(d.Port))),
		User: url.User(d.User), Path: "/" + d.Name,
		RawQuery: url.Values{"sslmode": {d.SSLMode}}.Encode(),
	}
	cfg, err := pgxpool.ParseConfig(u.String())
	if err != nil {
		return nil, errors.New("PostgreSQL 连接配置无效")
	}
	cfg.ConnConfig.Password = d.Password
	cfg.MaxConns = d.MaxConnections
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	return cfg, nil
}

func OpenDB(ctx context.Context, d Database) (*pgxpool.Pool, error) {
	cfg, err := d.PoolConfig()
	if err != nil {
		return nil, err
	}
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("PostgreSQL 连接池初始化失败")
	}
	if err = p.Ping(ctx); err != nil {
		p.Close()
		return nil, errors.New("无法连接 PostgreSQL，请检查地址、数据库、凭证与 SSL 配置")
	}
	return p, nil
}

func Migrate(ctx context.Context, p *pgxpool.Pool) error {
	db := stdlib.OpenDBFromPool(p)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files, goose.WithTableName("control_plane_goose_version"))
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}

func CheckSchema(ctx context.Context, p *pgxpool.Pool) error {
	_, err := p.Exec(ctx, `SELECT d.json_schema,t.definition,run_dataset_id(r.task_snapshot) FROM datasets d, tasks t, task_runs r WHERE false`)
	if err != nil {
		return errors.New("无法读取控制平台表或缺少迁移 004，请检查权限和迁移状态")
	}
	return nil
}
