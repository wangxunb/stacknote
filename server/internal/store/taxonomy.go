package store

import (
	"context"
	"database/sql"
	"errors"

	"stacknote/internal/model"
)

func (s *Store) ListCategories(ctx context.Context, publicOnly bool) ([]model.Category, error) {
	query := `SELECT c.id, c.name, c.description, c.sort_order, COUNT(t.id)
		FROM categories c
		LEFT JOIN tutorials t ON t.category_id = c.id`
	args := []any{}
	if publicOnly {
		query += ` AND t.status = 1`
	}
	query += ` GROUP BY c.id, c.name, c.description, c.sort_order ORDER BY c.sort_order ASC, c.id ASC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]model.Category, 0)
	for rows.Next() {
		var item model.Category
		if err := rows.Scan(&item.ID, &item.Name, &item.Description, &item.SortOrder, &item.Count); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Store) CreateCategory(ctx context.Context, name, description string, sortOrder int) (model.Category, error) {
	result, err := s.db.ExecContext(ctx, `INSERT INTO categories (name, description, sort_order) VALUES (?, ?, ?)`, name, description, sortOrder)
	if isDuplicate(err) {
		return model.Category{}, ErrConflict
	}
	if err != nil {
		return model.Category{}, err
	}
	id, _ := result.LastInsertId()
	return model.Category{ID: uint64(id), Name: name, Description: description, SortOrder: sortOrder}, nil
}

func (s *Store) UpdateCategory(ctx context.Context, id uint64, name, description string, sortOrder int) error {
	result, err := s.db.ExecContext(ctx, `UPDATE categories SET name = ?, description = ?, sort_order = ? WHERE id = ?`, name, description, sortOrder, id)
	if isDuplicate(err) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		var exists int
		if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM categories WHERE id = ?`, id).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) DeleteCategory(ctx context.Context, id uint64) error {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tutorials WHERE category_id = ?`, id).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return ErrConflict
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM categories WHERE id = ?`, id)
	if isForeignKeyViolation(err) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ListTags(ctx context.Context, publicOnly bool) ([]model.Tag, error) {
	query := `SELECT g.id, g.name, COUNT(DISTINCT t.id)
		FROM tags g
		LEFT JOIN tutorial_tags tt ON tt.tag_id = g.id
		LEFT JOIN tutorials t ON t.id = tt.tutorial_id`
	args := []any{}
	if publicOnly {
		query += ` AND t.status = 1`
	}
	query += ` GROUP BY g.id, g.name ORDER BY g.name ASC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]model.Tag, 0)
	for rows.Next() {
		var item model.Tag
		if err := rows.Scan(&item.ID, &item.Name, &item.Count); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Store) CreateTag(ctx context.Context, name string) (model.Tag, error) {
	result, err := s.db.ExecContext(ctx, `INSERT INTO tags (name) VALUES (?)`, name)
	if isDuplicate(err) {
		return model.Tag{}, ErrConflict
	}
	if err != nil {
		return model.Tag{}, err
	}
	id, _ := result.LastInsertId()
	return model.Tag{ID: uint64(id), Name: name}, nil
}

func (s *Store) UpdateTag(ctx context.Context, id uint64, name string) error {
	result, err := s.db.ExecContext(ctx, `UPDATE tags SET name = ? WHERE id = ?`, name, id)
	if isDuplicate(err) {
		return ErrConflict
	}
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		var exists int
		if err := s.db.QueryRowContext(ctx, `SELECT 1 FROM tags WHERE id = ?`, id).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) DeleteTag(ctx context.Context, id uint64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM tags WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) validateTagIDs(ctx context.Context, ids []uint64) error {
	if len(ids) == 0 {
		return nil
	}
	var count int
	query := `SELECT COUNT(*) FROM tags WHERE id IN (` + placeholders(len(ids)) + `)`
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	if err := s.db.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return err
	}
	if count != len(ids) {
		return ErrNotFound
	}
	return nil
}

func (s *Store) categoryExists(ctx context.Context, id uint64) error {
	var exists int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM categories WHERE id = ?`, id).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
