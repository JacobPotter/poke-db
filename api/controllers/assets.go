package controllers

import (
	"errors"
	"log"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/JacobPotter/poke-db/api/storage"
	"github.com/gin-gonic/gin"
)

// AssetCacheControl is the Cache-Control header sent with every served asset.
const AssetCacheControl = "public, max-age=604800"

// --- Wiring: handler and its object store ---

// AssetHandler streams static assets (sprites, artwork, cries) from object storage.
type AssetHandler struct {
	store storage.ObjectStore
}

// NewAssetHandler creates an AssetHandler. store may be nil when object storage
// is unavailable; requests then fail with 503 Service Unavailable.
func NewAssetHandler(store storage.ObjectStore) *AssetHandler {
	return &AssetHandler{store: store}
}

// --- Logic: serve an asset ---

// GetAsset streams a stored asset.
//
// @Summary Get static asset
// @Description Streams a Pokémon sprite, official artwork, cry, type icon or item sprite from object storage
// @Tags assets
// @Produce image/png
// @Produce audio/ogg
// @Param key path string true "Asset key, e.g. pokemon/1/front_default.png"
// @Success 200 {file} binary
// @Success 304 "Not modified"
// @Failure 400 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Failure 503 {object} map[string]string
// @Router /assets/{key} [get]
func (h *AssetHandler) GetAsset(c *gin.Context) {
	raw := strings.TrimPrefix(c.Param("key"), "/")
	if raw == "" || slices.Contains(strings.Split(raw, "/"), "..") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid asset key"})
		return
	}
	key := path.Clean(raw)

	if h.store == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "asset storage unavailable"})
		return
	}

	body, info, err := h.store.Get(c.Request.Context(), key)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "asset not found"})
			return
		}
		log.Printf("assets: get %q: %v", key, err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "asset storage unavailable"})
		return
	}
	defer body.Close()

	etag := ""
	if info.ETag != "" {
		etag = strconv.Quote(strings.Trim(info.ETag, `"`))
	}
	c.Header("Cache-Control", AssetCacheControl)
	if etag != "" {
		c.Header("ETag", etag)
		if c.GetHeader("If-None-Match") == etag {
			c.Status(http.StatusNotModified)
			return
		}
	}

	contentType := info.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.DataFromReader(http.StatusOK, info.Size, contentType, body, nil)
}
