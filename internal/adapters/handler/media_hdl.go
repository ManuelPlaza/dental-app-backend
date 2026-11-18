package handler

import (
	"dental-app/internal/adapters/storage"
	"dental-app/internal/utils"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

const maxUploadBytes = 8 << 20 // 8 MB de entrada; lo guardado queda mucho más liviano

type MediaHandler struct {
	media *storage.Media // nil si el almacenamiento no está configurado
}

func NewMediaHandler(media *storage.Media) *MediaHandler {
	return &MediaHandler{media: media}
}

// UploadBannerImage maneja POST /api/v1/banners/upload (admin)
// Form: file (imagen) y kind = "desktop" | "mobile".
func (h *MediaHandler) UploadBannerImage(c *gin.Context) {
	if h.media == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "La subida de imágenes no está disponible. Usa una URL por ahora."})
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadBytes+(1<<20))
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No se recibió la imagen o supera los 8 MB"})
		return
	}
	defer file.Close()
	if header.Size > maxUploadBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "La imagen pesa más de 8 MB"})
		return
	}

	maxW := 1920
	if c.PostForm("kind") == "mobile" {
		maxW = 1080
	}
	img, err := utils.ProcessBannerImage(file, maxW)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if !h.media.Exists(c.Request.Context(), img.Key) {
		if err := h.media.Put(c.Request.Context(), img.Key, img.Data, "image/jpeg"); err != nil {
			log.Printf("❌ [media] error subiendo %s: %v", img.Key, err)
			if storage.IsQuotaError(err) {
				c.JSON(http.StatusInsufficientStorage, gin.H{"error": "El almacenamiento de imágenes está lleno. Elimina banners que ya no uses e inténtalo de nuevo."})
				return
			}
			c.JSON(http.StatusBadGateway, gin.H{"error": "No se pudo guardar la imagen. Inténtalo de nuevo."})
			return
		}
	}

	c.JSON(http.StatusCreated, gin.H{
		"url":    storage.PublicPrefix + img.Key,
		"width":  img.Width,
		"height": img.Height,
		"bytes":  len(img.Data),
	})
}
