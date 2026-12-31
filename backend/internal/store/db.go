package store

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

// Both *sql.Row and *sql.Rows scan the same column lists.
type rowScanner interface {
	Scan(...any) error
}

// Shared by *sql.DB and *sql.Tx.
type querier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (s *Store) execContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	return s.db.ExecContext(ctx, rebind(query), args...)
}

func (s *Store) queryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return queryRows(ctx, s.db, query, args...)
}

func queryRows(ctx context.Context, q querier, query string, args ...any) (*sql.Rows, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	return q.QueryContext(ctx, rebind(query), args...)
}

// collectRows owns rows and keeps empty API lists as [] instead of null.
func collectRows[T any](rows *sql.Rows, capacity int, scan func(rowScanner) (T, error)) ([]T, error) {
	defer rows.Close()
	items := make([]T, 0, capacity)
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func queryRow(ctx context.Context, q querier, query string, args ...any) *sql.Row {
	if ctx == nil {
		ctx = context.Background()
	}
	return q.QueryRowContext(ctx, rebind(query), args...)
}

func (s *Store) queryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return queryRow(ctx, s.db, query, args...)
}

func (s *Store) withTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	return s.withTxOptions(ctx, nil, fn)
}

func (s *Store) withReadOnlyTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	return s.withTxOptions(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	}, fn)
}

func (s *Store) withTxOptions(ctx context.Context, opts *sql.TxOptions, fn func(*sql.Tx) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	tx, err := s.db.BeginTx(ctx, opts)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// readSnapshot keeps the rows and totals in a multi-query report consistent
// even when another client posts or edits an entry between queries.
func readSnapshot[T any](ctx context.Context, s *Store, read func(querier) (T, error)) (T, error) {
	var result T
	err := s.withReadOnlyTx(ctx, func(tx *sql.Tx) error {
		var err error
		result, err = read(tx)
		return err
	})
	return result, err
}

func execDDLScript(ctx context.Context, tx *sql.Tx, script string) error {
	for statement := range strings.SplitSeq(script, ";") {
		statement = strings.TrimSpace(statement)
		if statement == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

// escapeLikePattern escapes \, %, and _ for use with ILIKE ... ESCAPE '\'.
func escapeLikePattern(q string) string {
	r := strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	)
	return r.Replace(q)
}

// rebind rewrites ? placeholders to Postgres $1, $2, ... form while skipping
// single-quoted strings, double-quoted identifiers, line/block comments, and
// dollar-quoted literals. Escaped ?? sequences emit a literal ?.
func rebind(query string) string {
	if !strings.Contains(query, "?") {
		return query
	}
	n := len(query)
	var b strings.Builder
	b.Grow(n + 8)
	index := 1

	for i := 0; i < n; {
		ch := query[i]

		// Line comment: -- ... \n
		if ch == '-' && i+1 < n && query[i+1] == '-' {
			start := i
			i += 2
			for i < n && query[i] != '\n' {
				i++
			}
			if i < n {
				i++
			}
			b.WriteString(query[start:i])
			continue
		}

		// Block comment: /* ... */ (handles nesting)
		if ch == '/' && i+1 < n && query[i+1] == '*' {
			start := i
			i += 2
			depth := 1
			for i < n && depth > 0 {
				if query[i] == '/' && i+1 < n && query[i+1] == '*' {
					depth++
					i += 2
					continue
				}
				if query[i] == '*' && i+1 < n && query[i+1] == '/' {
					depth--
					i += 2
					continue
				}
				i++
			}
			b.WriteString(query[start:i])
			continue
		}

		// Single-quoted string literal ('...' with '' escape)
		if ch == '\'' {
			start := i
			i++
			for i < n {
				if query[i] == '\'' {
					i++
					if i < n && query[i] == '\'' {
						i++
						continue
					}
					break
				}
				i++
			}
			b.WriteString(query[start:i])
			continue
		}

		// Double-quoted identifier ("..." with "" escape)
		if ch == '"' {
			start := i
			i++
			for i < n {
				if query[i] == '"' {
					i++
					if i < n && query[i] == '"' {
						i++
						continue
					}
					break
				}
				i++
			}
			b.WriteString(query[start:i])
			continue
		}

		// Dollar-quoted literal: $tag$...$tag$
		if ch == '$' {
			if tag, ok := matchDollarTag(query[i:]); ok {
				start := i
				i += len(tag)
				endIdx := strings.Index(query[i:], tag)
				if endIdx >= 0 {
					i += endIdx + len(tag)
				} else {
					i = n
				}
				b.WriteString(query[start:i])
				continue
			}
		}

		if ch == '?' {
			if i+1 < n && query[i+1] == '?' {
				b.WriteByte('?')
				i += 2
				continue
			}
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(index))
			index++
			i++
			continue
		}

		b.WriteByte(ch)
		i++
	}

	return b.String()
}

func matchDollarTag(s string) (string, bool) {
	if len(s) < 2 || s[0] != '$' {
		return "", false
	}
	if s[1] == '$' {
		return "$$", true
	}
	if !isDollarTagStart(s[1]) {
		return "", false
	}
	for j := 2; j < len(s); j++ {
		if s[j] == '$' {
			return s[:j+1], true
		}
		if !isDollarTagChar(s[j]) {
			return "", false
		}
	}
	return "", false
}

func isDollarTagStart(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}

func isDollarTagChar(c byte) bool {
	return isDollarTagStart(c) || (c >= '0' && c <= '9')
}

// pageBounds preserves the requested page for empty and out-of-range results.
// Bound the offset before multiplying so even very large page numbers are safe.
func pageBounds(page, size, maxSize, total int) (int, int, int) {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 50
	}
	size = min(size, maxSize)
	if page-1 > total/size {
		return page, size, total
	}
	return page, size, (page - 1) * size
}
