// Package postrges connects services using the pgx connection pool
package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Newpool creates a database pool for the database at dsn and checks that the
// db is reachable before returning it
func NewPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("postgres: parse dsn: %w", err)
	}

	// Pool sizing: a few warm connections and a hard cap below that
	cfg.MinConns = 2
	cfg.MaxConns = 10

	// Recycle connections now and then, so load rebalances after a failover.
	// The jitter stops every connection from reconnecting at the same moment.
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnLifetimeJitter = 5 * time.Minute // this is so that all connectiosn started at the same time dont all die out at the same time
	cfg.MaxConnIdleTime = 15 * time.Minute
	cfg.HealthCheckPeriod = 30 * time.Second
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("postgres: create pool: %w", err)
	}

	// before starting we check if the pool works sorta so that it shows fail on the first http req yk
	// basically identifying down on startup instead of the first http req

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: ping %w", err)
	}

	return pool, nil
}
