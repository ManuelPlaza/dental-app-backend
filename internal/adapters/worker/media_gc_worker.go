package worker

import (
	"context"
	"dental-app/internal/adapters/storage"
	"dental-app/internal/core/ports"
	"log"
	"time"
)

// MediaGCWorker borra del almacenamiento las imágenes que ningún banner usa
// (reemplazadas, banners eliminados o subidas y luego canceladas), para que el
// espacio del VPS no crezca sin control.
type MediaGCWorker struct {
	media   *storage.Media
	banners ports.BannerService
}

func NewMediaGCWorker(media *storage.Media, banners ports.BannerService) *MediaGCWorker {
	return &MediaGCWorker{media: media, banners: banners}
}

const mediaGraceAge = 24 * time.Hour // margen: nunca se borra algo recién subido

func (w *MediaGCWorker) Start() {
	if w.media == nil {
		return
	}
	log.Println("🧹 Worker de limpieza de imágenes iniciado — cada 6 horas")
	go func() {
		time.Sleep(2 * time.Minute)
		w.run()
		for range time.Tick(6 * time.Hour) {
			w.run()
		}
	}()
}

func (w *MediaGCWorker) run() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	all, err := w.banners.GetAll()
	if err != nil {
		log.Printf("❌ [MediaGC] no se pudo leer banners: %v", err)
		return // ante la duda, no se borra nada
	}
	used := map[string]bool{}
	for _, b := range all {
		for _, u := range []string{b.ImageURLDesktop, b.ImageURLMobile} {
			if k, ok := storage.KeyFromURL(u); ok {
				used[k] = true
			}
		}
	}

	objs, err := w.media.List(ctx)
	if err != nil {
		log.Printf("❌ [MediaGC] no se pudo listar imágenes: %v", err)
		return
	}
	removed := 0
	for _, o := range objs {
		if used[o.Key] || time.Since(o.LastModified) < mediaGraceAge {
			continue
		}
		if err := w.media.Remove(ctx, o.Key); err != nil {
			log.Printf("❌ [MediaGC] no se pudo borrar %s: %v", o.Key, err)
			continue
		}
		removed++
	}
	if removed > 0 {
		log.Printf("🧹 [MediaGC] %d imagen(es) sin uso eliminadas", removed)
	}
}
