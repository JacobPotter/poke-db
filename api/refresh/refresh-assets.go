package refresh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"path"
	"sync/atomic"

	"github.com/JacobPotter/poke-db/api/models"
	"github.com/JacobPotter/poke-db/api/storage"
	"golang.org/x/sync/errgroup"
)

// assetConcurrency bounds concurrent downloads/uploads while mirroring assets.
const assetConcurrency = 8

// officialArtworkURL is the upstream official artwork for a Pokémon. pokeapi-go
// does not expose sprites.other, but the URL is deterministic by ID.
func officialArtworkURL(id uint) string {
	return fmt.Sprintf("https://raw.githubusercontent.com/PokeAPI/sprites/master/sprites/pokemon/other/official-artwork/%d.png", id)
}

// assetContentTypes overrides upstream Content-Type by extension; GitHub serves
// .ogg as application/octet-stream.
var assetContentTypes = map[string]string{
	".png": "image/png",
	".ogg": "audio/ogg",
}

// assetJob mirrors one upstream URL into the store and rewrites one DB column.
type assetJob struct {
	model    any
	id       uint
	column   string
	upstream string
	key      string
}

// assetRow is a scanned (id, url) pair.
type assetRow struct {
	ID  uint
	URL string
}

// assetSource describes one URL column whose upstream values are mirrored.
type assetSource struct {
	model  any
	column string
	key    func(id uint) string
}

var assetSources = []assetSource{
	{model: &models.Pokemon{}, column: "sprite_url", key: storage.PokemonSpriteKey},
	{model: &models.Pokemon{}, column: "artwork_url", key: storage.PokemonArtworkKey},
	{model: &models.Pokemon{}, column: "cry", key: storage.PokemonCryKey},
	{model: &models.MoveType{}, column: "img_url", key: storage.TypeIconKey},
	{model: &models.Item{}, column: "sprite_url", key: storage.ItemSpriteKey},
}

// MirrorAssets copies every upstream asset URL still stored in the database
// (sprites, official artwork, cries, type icons, item sprites) into object
// storage and rewrites the column to the API asset path.
//
// Objects already in the store are not downloaded again, so re-running after a
// nightly refresh only rewrites URLs. A missing upstream asset clears the
// column; any other failure leaves the upstream URL in place for the next run.
func (r RefreshDB) MirrorAssets(ctx context.Context) error {
	if r.DB == nil {
		return errors.New("refresh: DB is nil")
	}
	if r.Store == nil {
		return errors.New("refresh: asset store is nil")
	}
	fetcher := r.Fetcher
	if fetcher == nil {
		fetcher = NewHTTPAssetFetcher()
	}

	jobs, err := r.collectAssetJobs()
	if err != nil {
		return err
	}
	log.Printf("Mirroring %d assets", len(jobs))

	var mirrored, reused, missing, failed atomic.Int64
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(assetConcurrency)

	for _, job := range jobs {
		g.Go(func() error {
			reusedObj, err := r.mirrorAsset(gctx, fetcher, job)
			switch {
			case errors.Is(err, ErrAssetNotFound):
				missing.Add(1)
				if err := r.updateAssetColumn(job, ""); err != nil {
					log.Printf("Error clearing %s for %d: %v", job.column, job.id, err)
				}
			case err != nil:
				failed.Add(1)
				log.Printf("Error mirroring %s: %v", job.upstream, err)
			case reusedObj:
				reused.Add(1)
			default:
				mirrored.Add(1)
			}
			// Per-asset failures never abort the run; only cancellation does.
			return gctx.Err()
		})
	}
	if err := g.Wait(); err != nil {
		return fmt.Errorf("mirroring assets: %w", err)
	}

	log.Printf("Assets: %d uploaded, %d already stored, %d missing upstream, %d failed",
		mirrored.Load(), reused.Load(), missing.Load(), failed.Load())
	return nil
}

func (r RefreshDB) collectAssetJobs() ([]assetJob, error) {
	var jobs []assetJob
	for _, src := range assetSources {
		var rows []assetRow
		q := r.DB.Model(src.model).Select("id", "COALESCE("+src.column+", '') AS url")
		if src.column == "artwork_url" {
			// NULL means never set (rows from before the column existed): derive it.
			// '' means known missing upstream and is not retried.
			q = q.Where("artwork_url IS NULL OR artwork_url LIKE 'http%'")
		} else {
			q = q.Where(src.column + " LIKE 'http%'")
		}
		if err := q.Scan(&rows).Error; err != nil {
			return nil, fmt.Errorf("listing %s assets: %w", src.column, err)
		}
		for _, row := range rows {
			upstream := row.URL
			if upstream == "" {
				upstream = officialArtworkURL(row.ID)
			}
			jobs = append(jobs, assetJob{
				model:    src.model,
				id:       row.ID,
				column:   src.column,
				upstream: upstream,
				key:      src.key(row.ID),
			})
		}
	}
	return jobs, nil
}

// mirrorAsset uploads job.upstream unless it is already stored, then rewrites the
// column. It reports whether an existing object was reused.
func (r RefreshDB) mirrorAsset(ctx context.Context, fetcher AssetFetcher, job assetJob) (bool, error) {
	exists, err := r.Store.Exists(ctx, job.key)
	if err != nil {
		return false, err
	}
	if !exists {
		body, contentType, err := fetcher.Fetch(ctx, job.upstream)
		if err != nil {
			return false, err
		}
		if ct, ok := assetContentTypes[path.Ext(job.key)]; ok {
			contentType = ct
		}
		if err := r.Store.Put(ctx, job.key, bytes.NewReader(body), int64(len(body)), contentType); err != nil {
			return false, err
		}
	}
	return exists, r.updateAssetColumn(job, storage.PublicURL(job.key))
}

func (r RefreshDB) updateAssetColumn(job assetJob, value string) error {
	return r.DB.Model(job.model).Where("id = ?", job.id).Update(job.column, value).Error
}
