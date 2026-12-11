package store

import "context"

type CatalogCollection struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Provider       string `json:"provider"`
	SearchQuery    string `json:"search_query"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
	ListingCount   int    `json:"listing_count"`
	ActiveListings int    `json:"active_listings"`
}

const catalogActive = `(verification_status <> 'closed' AND (close_date >= date('now') OR
	(close_date IS NULL AND imported_at >= strftime('%Y-%m-%dT%H:%M:%SZ', 'now', '-45 days'))))`

const collectionSelect = `SELECT c.id, c.name, c.provider, c.search_query, c.created_at, c.updated_at,
	COUNT(l.id), COUNT(CASE WHEN ` + catalogActive + ` THEN 1 END)
	FROM catalog_collections c
	LEFT JOIN catalog_collection_listings m ON m.collection_id = c.id
	LEFT JOIN catalog_listings l ON l.id = m.listing_id`

func scanCollection(row scanner) (CatalogCollection, error) {
	var c CatalogCollection
	err := row.Scan(&c.ID, &c.Name, &c.Provider, &c.SearchQuery, &c.CreatedAt, &c.UpdatedAt, &c.ListingCount, &c.ActiveListings)
	return c, mapErr(err)
}

func (s *Store) CatalogCollections(ctx context.Context) ([]CatalogCollection, error) {
	rows, err := s.db.QueryContext(ctx, collectionSelect+` GROUP BY c.id ORDER BY c.name, c.id`)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := []CatalogCollection{}
	for rows.Next() {
		c, err := scanCollection(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, mapErr(rows.Err())
}

func (s *Store) CatalogCollection(ctx context.Context, id int64) (CatalogCollection, error) {
	return scanCollection(s.db.QueryRowContext(ctx, collectionSelect+` WHERE c.id = ? GROUP BY c.id`, id))
}

func (s *Store) CreateCatalogCollection(ctx context.Context, c CatalogCollection) (CatalogCollection, error) {
	var out CatalogCollection
	err := s.WithTx(ctx, func(tx *Store) error {
		stamp := now()
		if _, err := tx.db.ExecContext(ctx, `INSERT INTO catalog_collections
			(name, provider, search_query, created_at, updated_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(name) DO NOTHING`, c.Name, c.Provider, c.SearchQuery, stamp, stamp); err != nil {
			return mapErr(err)
		}
		current, err := scanCollection(tx.db.QueryRowContext(ctx, collectionSelect+` WHERE c.name = ? GROUP BY c.id`, c.Name))
		if err != nil {
			return err
		}
		if current.Provider != c.Provider || current.SearchQuery != c.SearchQuery {
			return ErrConflict
		}
		out = current
		return nil
	})
	return out, err
}

func (s *Store) UpdateCatalogCollection(ctx context.Context, c CatalogCollection) (CatalogCollection, error) {
	var out CatalogCollection
	err := s.WithTx(ctx, func(tx *Store) error {
		var id int64
		if err := tx.db.QueryRowContext(ctx, `UPDATE catalog_collections
			SET name = ?, provider = ?, search_query = ?, updated_at = ? WHERE id = ? RETURNING id`,
			c.Name, c.Provider, c.SearchQuery, now(), c.ID).Scan(&id); err != nil {
			return mapErr(err)
		}
		var err error
		out, err = tx.CatalogCollection(ctx, id)
		return err
	})
	return out, err
}

func (s *Store) DeleteCatalogCollection(ctx context.Context, id int64) error {
	return s.deleteByID(ctx, `DELETE FROM catalog_collections WHERE id = ?`, id)
}

// ImportIntoCollection keeps the catalog write and membership change atomic. Other collections
// may contain the same listing, and removing a collection leaves its listings intact.
func (s *Store) ImportIntoCollection(ctx context.Context, listing CatalogListing) (CatalogListing, error) {
	if listing.CollectionID == 0 {
		return s.ImportCatalogListing(ctx, listing)
	}
	var out CatalogListing
	err := s.WithTx(ctx, func(tx *Store) error {
		// Import first to acquire the write lock before reading the collection.
		imported, err := tx.ImportCatalogListing(ctx, listing)
		if err != nil {
			return err
		}
		collection, err := tx.CatalogCollection(ctx, listing.CollectionID)
		if err != nil {
			return err
		}
		if listing.CollectionName != "" && listing.CollectionName != collection.Name {
			return ErrConflict
		}
		if _, err := tx.db.ExecContext(ctx, `INSERT INTO catalog_collection_listings (collection_id, listing_id)
			VALUES (?, ?) ON CONFLICT DO NOTHING`, collection.ID, imported.ID); err != nil {
			return mapErr(err)
		}
		imported.CollectionID, imported.CollectionName = collection.ID, collection.Name
		out = imported
		return nil
	})
	return out, err
}

// ChangeCollectionMembers adds or removes existing catalog records as one transaction.
func (s *Store) ChangeCollectionMembers(ctx context.Context, id int64, ids []int64, add bool) (CatalogCollection, error) {
	var out CatalogCollection
	err := s.WithTx(ctx, func(tx *Store) error {
		// Acquire the write lock before checking whether the collection and listings still exist.
		if _, err := tx.db.ExecContext(ctx, `UPDATE catalog_collections SET id = id WHERE 0`); err != nil {
			return mapErr(err)
		}
		if _, err := tx.CatalogCollection(ctx, id); err != nil {
			return err
		}
		for _, listingID := range ids {
			if add {
				if _, err := tx.CatalogListing(ctx, listingID); err != nil {
					return err
				}
				if _, err := tx.db.ExecContext(ctx, `INSERT INTO catalog_collection_listings
					(collection_id, listing_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, id, listingID); err != nil {
					return mapErr(err)
				}
			} else if _, err := tx.db.ExecContext(ctx, `DELETE FROM catalog_collection_listings
				WHERE collection_id = ? AND listing_id = ?`, id, listingID); err != nil {
				return mapErr(err)
			}
		}
		var err error
		out, err = tx.CatalogCollection(ctx, id)
		return err
	})
	return out, err
}
