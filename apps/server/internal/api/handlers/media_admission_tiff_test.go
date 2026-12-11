package handlers

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"golang.org/x/image/tiff"
)

func TestValidateMediaImageContentRejectsTIFF(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.Gray{Y: 200})
	var buf bytes.Buffer
	if err := tiff.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	for _, mime := range []string{"image/tiff", "image/png"} {
		if err := validateMediaImageContent(mime, buf.Bytes()); err == nil {
			t.Fatalf("TIFF declarado como %s foi aceito", mime)
		}
	}
	h := &MediaHandler{}
	if _, _, _, err := h.processImage(t.Context(), buf.Bytes(), "id", "image/png"); err == nil {
		t.Fatal("processImage aceitou TIFF")
	}
}
