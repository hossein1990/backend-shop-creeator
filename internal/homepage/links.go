package homepage

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"

	"github.com/lib/pq"
)

func resolveLinks(ctx context.Context, db *sql.DB, raw []byte) ([]section, error) {
	var sections []section
	if err := json.Unmarshal(raw, &sections); err != nil {
		return nil, err
	}
	heroes := make(map[int]heroSettings)
	var products, categories []int64
	for index, current := range sections {
		if current.Type != "hero_slider" || current.Version != 1 {
			continue
		}
		var hero heroSettings
		if err := json.Unmarshal(current.Settings, &hero); err != nil {
			return nil, err
		}
		heroes[index] = hero
		for _, slide := range hero.Slides {
			if slide.Link == nil {
				continue
			}
			switch slide.Link.Type {
			case "product":
				products = append(products, slide.Link.TargetID)
			case "category":
				categories = append(categories, slide.Link.TargetID)
			}
		}
	}
	productPaths, err := destinationPaths(ctx, db, `SELECT id,slug FROM products WHERE id=ANY($1) AND deleted_at IS NULL AND status='published'`, products, "/product/")
	if err != nil {
		return nil, err
	}
	categoryPaths, err := destinationPaths(ctx, db, `SELECT id,slug FROM product_categories WHERE id=ANY($1)`, categories, "/category/")
	if err != nil {
		return nil, err
	}
	for index, hero := range heroes {
		for slideIndex := range hero.Slides {
			slide := &hero.Slides[slideIndex]
			if slide.Link == nil {
				continue
			}
			switch slide.Link.Type {
			case "product":
				slide.Href = productPaths[slide.Link.TargetID]
			case "category":
				slide.Href = categoryPaths[slide.Link.TargetID]
			case "url":
				slide.Href = slide.Link.URL
			}
		}
		data, err := json.Marshal(hero)
		if err != nil {
			return nil, err
		}
		sections[index].Settings = data
	}
	return sections, nil
}

func destinationPaths(ctx context.Context, db *sql.DB, query string, ids []int64, prefix string) (map[int64]string, error) {
	paths := map[int64]string{}
	if len(ids) == 0 {
		return paths, nil
	}
	rows, err := db.QueryContext(ctx, query, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var slug string
		if err = rows.Scan(&id, &slug); err != nil {
			return nil, err
		}
		paths[id] = prefix + url.PathEscape(slug)
	}
	return paths, rows.Err()
}
