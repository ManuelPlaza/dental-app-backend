// Package storage envuelve el cliente S3 (Garage) usado para las imágenes de banners.
package storage

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// PublicPrefix es la ruta pública (servida por Caddy) bajo la que viven las imágenes.
// En la base de datos se guarda solo esta ruta relativa, así sobrevive a un cambio de dominio.
const PublicPrefix = "/media/"

type Media struct {
	cli    *minio.Client
	bucket string
}

// NewMediaFromEnv devuelve nil (sin error) si S3_ENDPOINT no está configurado;
// en ese caso la subida de imágenes queda deshabilitada y el resto del sistema sigue igual.
func NewMediaFromEnv() (*Media, error) {
	endpoint := os.Getenv("S3_ENDPOINT")
	if endpoint == "" {
		return nil, nil
	}
	cli, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(os.Getenv("S3_ACCESS_KEY"), os.Getenv("S3_SECRET_KEY"), ""),
		Secure: false,
		Region: envOr("S3_REGION", "garage"),
	})
	if err != nil {
		return nil, err
	}
	return &Media{cli: cli, bucket: envOr("S3_BUCKET", "banners")}, nil
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

// Put guarda la imagen. Los nombres son el hash del contenido, así que son inmutables:
// se pueden cachear "para siempre" y subir dos veces la misma imagen no ocupa espacio extra.
func (m *Media) Put(ctx context.Context, key string, data []byte, contentType string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	_, err := m.cli.PutObject(ctx, m.bucket, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{
		ContentType:  contentType,
		CacheControl: "public, max-age=31536000, immutable",
	})
	return err
}

func (m *Media) Exists(ctx context.Context, key string) bool {
	_, err := m.cli.StatObject(ctx, m.bucket, key, minio.StatObjectOptions{})
	return err == nil
}

type Object struct {
	Key          string
	Size         int64
	LastModified time.Time
}

func (m *Media) List(ctx context.Context) ([]Object, error) {
	var out []Object
	for o := range m.cli.ListObjects(ctx, m.bucket, minio.ListObjectsOptions{Recursive: true}) {
		if o.Err != nil {
			return nil, o.Err
		}
		out = append(out, Object{Key: o.Key, Size: o.Size, LastModified: o.LastModified})
	}
	return out, nil
}

func (m *Media) Remove(ctx context.Context, key string) error {
	return m.cli.RemoveObject(ctx, m.bucket, key, minio.RemoveObjectOptions{})
}

// KeyFromURL extrae la clave de una URL guardada ("/media/abc.jpg" o absoluta .../media/abc.jpg).
func KeyFromURL(u string) (string, bool) {
	i := strings.Index(u, PublicPrefix)
	if i < 0 {
		return "", false
	}
	key := u[i+len(PublicPrefix):]
	if key == "" || strings.ContainsAny(key, "/?#") {
		return "", false
	}
	return key, true
}

// IsQuotaError detecta el error que Garage devuelve cuando se alcanza la cuota del bucket.
func IsQuotaError(err error) bool {
	if err == nil {
		return false
	}
	r := minio.ToErrorResponse(err)
	if r.Code == "QuotaExceeded" || r.StatusCode == 507 {
		return true
	}
	s := strings.ToLower(fmt.Sprint(err))
	return strings.Contains(s, "quota")
}
