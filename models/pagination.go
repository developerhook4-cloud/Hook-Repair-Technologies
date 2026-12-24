package models

import (
	"database/sql"
	"errors"
	"strings"

	"hook-repair/db"
)

const (
	DefaultPageSize = 50
	MaxPageSize     = 200
)

type ListOptions struct {
	Page     int
	PageSize int
	Query    string
	Sort     string // Campo ascendente, con prefijo '-' para descendente.
	Active   *bool
}

type Page[T any] struct {
	Items []T   `json:"items"`
	Total int64 `json:"total"`
}

// Los nombres de columnas y las expresiones SQL se definen en cada modelo.
// Los valores de la petición se pasan como parámetros, incluido el texto LIKE.
type listSource struct {
	columns     string
	from        string
	countFrom   string // Tabla base cuando los filtros sin q no dependen de joins.
	where       string
	search      []string
	sorts       map[string]string
	defaultSort string
	id          string
	active      string
}

func likePattern(query string) string {
	return "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(query) + "%"
}

func listLike(column string) string {
	// LIKE compara carácter por carácter. Quitar las marcas separadas también
	// permite encontrar texto descompuesto, como una u seguida de diéresis.
	withoutDiacritics := func(expr string) string {
		return `REGEXP_REPLACE(CONVERT(` + expr + ` USING utf8mb4), '[[:Diacritic:]]', '')`
	}
	return withoutDiacritics(column) + " LIKE " + withoutDiacritics("?") + ` COLLATE utf8mb4_0900_ai_ci ESCAPE '!'`
}

func likeColumns(columns ...string) []string {
	for i, column := range columns {
		columns[i] = listLike(column)
	}
	return columns
}

type rowScanner = interface{ Scan(...any) error }

func (opts ListOptions) window() (offset, size int, err error) {
	size = min(MaxPageSize, opts.PageSize)
	if size <= 0 {
		size = DefaultPageSize
	}
	page := max(1, opts.Page)
	if page-1 > int(^uint(0)>>1)/size {
		return 0, 0, Invalid("page fuera de rango.")
	}
	return (page - 1) * size, size, nil
}

func readPage[T any](opts ListOptions, src listSource, scan func(rowScanner) (*T, error), args ...any) (Page[T], error) {
	result := Page[T]{Items: []T{}}
	offset, size, err := opts.window()
	if err != nil {
		return result, err
	}
	key := opts.Sort
	if key == "" {
		key = src.defaultSort
	}
	field := strings.TrimPrefix(key, "-")
	order, ok := src.sorts[field]
	if !ok {
		return result, Invalid("sort no es válido.")
	}
	direction := " ASC"
	if key != field {
		direction = " DESC"
	}
	order += direction
	if src.sorts[field] != src.id {
		order += ", " + src.id + direction
	}

	conditions := src.where
	if conditions == "" {
		conditions = "1=1"
	}
	if opts.Active != nil && src.active != "" {
		conditions += " AND " + src.active + " = ?"
		args = append(args, *opts.Active)
	}
	if opts.Query != "" {
		pattern := likePattern(opts.Query)
		for range src.search {
			args = append(args, pattern)
		}
		conditions += " AND (" + strings.Join(src.search, " OR ") + ")"
	}
	countFrom := src.from
	if opts.Query == "" && src.countFrom != "" {
		countFrom = src.countFrom
	}
	if err := db.DB.QueryRow("SELECT COUNT(*) FROM "+countFrom+" WHERE "+conditions, args...).Scan(&result.Total); err != nil {
		return result, err
	}
	if int64(offset) >= result.Total {
		return result, nil
	}
	items, err := listRows(db.DB, "SELECT "+src.columns+" FROM "+src.from+" WHERE "+conditions+
		" ORDER BY "+order+" LIMIT ? OFFSET ?", scan, append(args, size, offset)...)
	result.Items = items
	return result, err
}

func listRows[T any](q queryer, query string, scan func(rowScanner) (*T, error), args ...any) ([]T, error) {
	items := []T{}
	rows, err := q.Query(query, args...)
	if err != nil {
		return items, err
	}
	defer rows.Close()
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return items, err
		}
		items = append(items, *item)
	}
	return items, rows.Err()
}

func getRow[T any](query string, scan func(rowScanner) (*T, error), args ...any) (*T, error) {
	item, err := scan(db.DB.QueryRow(query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return item, err
}

func getCatalogRow[T any](src listSource, scan func(rowScanner) (*T, error), orgID, id string) (*T, error) {
	return getRow("SELECT "+src.columns+" FROM "+src.from+" WHERE "+src.where+" AND "+src.id+" = ?", scan, orgID, id)
}

func itemPointers[T any](items []T) []*T {
	pointers := make([]*T, len(items))
	for i := range items {
		pointers[i] = &items[i]
	}
	return pointers
}
