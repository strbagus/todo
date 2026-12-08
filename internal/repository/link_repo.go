package repository

import (
	"context"
	"database/sql"
	"time"
	"todo/internal/models"
)

// LinkRepo handles persistence for catalog links.
type LinkRepo struct {
	db *sql.DB
}

func NewLinkRepo(db *sql.DB) *LinkRepo {
	return &LinkRepo{db: db}
}

func (r *LinkRepo) List(ctx context.Context) ([]models.LinkItem, []string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, name, url, category, created_at, updated_at FROM links ORDER BY LOWER(category) ASC, LOWER(name) ASC`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	links := []models.LinkItem{}
	catSet := map[string]bool{}
	categories := []string{}
	for rows.Next() {
		var item models.LinkItem
		if err := rows.Scan(&item.ID, &item.Name, &item.Link, &item.Category, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, nil, err
		}
		links = append(links, item)
		if !catSet[item.Category] {
			catSet[item.Category] = true
			categories = append(categories, item.Category)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return links, categories, nil
}

func (r *LinkRepo) Create(ctx context.Context, name, link, category string) (*models.LinkItem, error) {
	now := time.Now().Unix()
	res, err := r.db.ExecContext(ctx, `INSERT INTO links (name, url, category, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, name, link, category, now, now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &models.LinkItem{
		ID:        id,
		Name:      name,
		Link:      link,
		Category:  category,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

func (r *LinkRepo) Update(ctx context.Context, id int64, name, link, category string) (*models.LinkItem, bool, error) {
	now := time.Now().Unix()
	res, err := r.db.ExecContext(ctx, `UPDATE links SET name=?, url=?, category=?, updated_at=? WHERE id=?`, name, link, category, now, id)
	if err != nil {
		return nil, false, err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return nil, false, nil
	}
	return &models.LinkItem{
		ID:        id,
		Name:      name,
		Link:      link,
		Category:  category,
		UpdatedAt: now,
	}, true, nil
}

func (r *LinkRepo) Delete(ctx context.Context, id int64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM links WHERE id=?`, id)
	if err != nil {
		return false, err
	}
	aff, _ := res.RowsAffected()
	return aff > 0, nil
}
