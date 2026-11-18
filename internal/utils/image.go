package utils

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	stddraw "image/draw"
	"image/jpeg"
	_ "image/png"
	"io"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	// Entrada: tope de megapíxeles para no reventar la memoria del contenedor al decodificar.
	maxInputPixels = 36_000_000
	minBannerWidth = 600
	jpegQuality    = 82
)

type ProcessedImage struct {
	Data   []byte
	Key    string // nombre inmutable basado en el contenido
	Width  int
	Height int
}

// ProcessBannerImage valida, redimensiona (nunca agranda) y recomprime a JPEG.
// Así una imagen de IA de varios MB termina ocupando unos pocos cientos de KB.
func ProcessBannerImage(r io.Reader, maxWidth int) (*ProcessedImage, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("el archivo no es una imagen válida (usa JPG, PNG o WebP)")
	}
	if cfg.Width*cfg.Height > maxInputPixels {
		return nil, errors.New("la imagen es demasiado grande en píxeles; redúcela e inténtalo de nuevo")
	}
	if cfg.Width < minBannerWidth {
		return nil, fmt.Errorf("la imagen es muy pequeña (%d px de ancho); usa al menos %d px", cfg.Width, minBannerWidth)
	}

	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("no se pudo leer la imagen")
	}

	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > maxWidth {
		h = h * maxWidth / w
		w = maxWidth
	}

	// Lienzo blanco: aplana transparencias (PNG) porque JPEG no las soporta.
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	stddraw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, stddraw.Src)
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, xdraw.Over, nil)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(buf.Bytes())
	return &ProcessedImage{
		Data:   buf.Bytes(),
		Key:    hex.EncodeToString(sum[:10]) + ".jpg",
		Width:  w,
		Height: h,
	}, nil
}
