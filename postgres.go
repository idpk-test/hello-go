package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres stores items in the App's database.
type Postgres struct {
	pool *pgxpool.Pool
}

// The schema, applied at startup. Fine for one table; once the platform runs
// migrations before a rollout (App's migrate), move to a migration tool.
const schema = `
create table if not exists items (
  id         bigint generated always as identity primary key,
  name       text not null,
  created_at timestamptz not null default now()
)`

// OpenPostgres connects and applies the schema.
func OpenPostgres(ctx context.Context, url string) (*Postgres, error) {
	if url == "" {
		return nil, errors.New("DATABASE_URL is empty: it comes from ${services.db.url} in app.yaml")
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("cannot configure the database: %w", err)
	}
	if _, err := pool.Exec(ctx, schema); err != nil {
		pool.Close()
		return nil, fmt.Errorf("cannot apply the schema: %w", err)
	}
	return &Postgres{pool: pool}, nil
}

// Close the connections.
func (p *Postgres) Close() { p.pool.Close() }

// Ping checks the database answers.
func (p *Postgres) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

// ListItems returns the last 100 items, newest first.
func (p *Postgres) ListItems(ctx context.Context) ([]Item, error) {
	rows, err := p.pool.Query(ctx, `select id, name, created_at from items order by id desc limit 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Item{}
	for rows.Next() {
		var i Item
		if err := rows.Scan(&i.ID, &i.Name, &i.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, i)
	}
	return items, rows.Err()
}

// AddItem stores an item.
func (p *Postgres) AddItem(ctx context.Context, name string) (Item, error) {
	i := Item{Name: name}
	err := p.pool.QueryRow(ctx, `insert into items (name) values ($1) returning id, created_at`, name).Scan(&i.ID, &i.CreatedAt)
	return i, err
}
