package util

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/gen2brain/jpegxl"
)

func TestDetectImageFormatAndDimensions_StandardPNG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 10, 20))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	buf := new(bytes.Buffer)
	err := png.Encode(buf, img)
	if err != nil {
		t.Fatalf("failed to encode PNG: %v", err)
	}

	w, h, format, err := DetectImageFormatAndDimensions(buf.Bytes(), "http://example.com/test.png")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if w != 10 || h != 20 {
		t.Errorf("expected size 10x20, got %dx%d", w, h)
	}
	if format != "png" {
		t.Errorf("expected png, got '%s'", format)
	}
}

func TestDetectImageFormatAndDimensions_StandardJPEG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 15, 25))
	buf := new(bytes.Buffer)
	err := jpeg.Encode(buf, img, nil)
	if err != nil {
		t.Fatalf("failed to encode jpeg: %v", err)
	}

	w, h, format, err := DetectImageFormatAndDimensions(buf.Bytes(), "http://example.com/test.jpg")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if w != 15 || h != 25 {
		t.Errorf("expected size 15x25, got %dx%d", w, h)
	}
	if format != "jpeg" {
		t.Errorf("expected jpeg, got '%s'", format)
	}
}

func TestDetectImageFormatAndDimensions_FallbackJPEG(t *testing.T) {
	data := []byte{
		0xFF, 0xD8,
		0xFF, 0xE0, 0x00, 0x04, 0x00, 0x00,
		0xFF, 0xC0,
		0x00, 0x0B,
		0x08,
		0x01, 0x00,
		0x02, 0x00,
		0x03,
		0x01, 0x02, 0x11,
	}

	_, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil {
		t.Fatalf("expected image.DecodeConfig to fail")
	}

	w, h, format, err := DetectImageFormatAndDimensions(data, "http://example.com/mock.jpg")
	if err != nil {
		t.Fatalf("expected fallback to succeed, but got error: %v", err)
	}
	if w != 512 || h != 256 {
		t.Errorf("expected fallback parsed size 512x256, got %dx%d", w, h)
	}
	if format != "jpeg" {
		t.Errorf("expected jpeg, got '%s'", format)
	}
}

func TestDetectImageFormatAndDimensions_FallbackURLGuessing(t *testing.T) {
	data := []byte("not-an-image")

	w, h, format, err := DetectImageFormatAndDimensions(data, "http://example.com/chapter-1/page-2.webp")
	if err != nil {
		t.Fatalf("Expected fallback URL guessing to succeed, but got error: %v", err)
	}
	if w != 0 || h != 0 {
		t.Errorf("Expected dimensions 0x0 for guessed format, got %dx%d", w, h)
	}
	if format != "webp" {
		t.Errorf("Expected webp, got '%s'", format)
	}
}

func TestDetectImageFormatAndDimensions_AVIF(t *testing.T) {
	// ftyp box with major brand avif
	data := []byte{
		0x00, 0x00, 0x00, 0x1c, // size 28
		'f', 't', 'y', 'p', // ftyp
		'a', 'v', 'i', 'f', // major brand
		0x00, 0x00, 0x00, 0x00, // minor version
		'a', 'v', 'i', 'f', // compatible brand
		// custom ispe box
		0x00, 0x00, 0x00, 0x14, // box size 20
		'i', 's', 'p', 'e', // ispe
		0x00, 0x00, 0x00, 0x00, // version & flags
		0x00, 0x00, 0x04, 0x00, // width 1024
		0x00, 0x00, 0x03, 0x00, // height 768
	}

	w, h, format, err := DetectImageFormatAndDimensions(data, "http://example.com/test.avif")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if format != "avif" {
		t.Errorf("expected avif, got '%s'", format)
	}
	if w != 1024 || h != 768 {
		t.Errorf("expected 1024x768, got %dx%d", w, h)
	}
}

func TestIsJXLPath(t *testing.T) {
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"chapter.cbz/01.jxl", true},
		{"page.JXL", true},
		{"page.jpg", false},
		{"chapter.jxl.cbz", false},
	} {
		if got := IsJXLPath(tc.path); got != tc.want {
			t.Errorf("IsJXLPath(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestTranscodeJXL(t *testing.T) {
	opaque := image.NewRGBA(image.Rect(0, 0, 24, 32))
	draw.Draw(opaque, opaque.Bounds(), &image.Uniform{C: color.RGBA{R: 200, G: 10, B: 10, A: 255}}, image.Point{}, draw.Src)

	withAlpha := image.NewRGBA(image.Rect(0, 0, 24, 32))
	draw.Draw(withAlpha, withAlpha.Bounds(), &image.Uniform{C: color.RGBA{R: 10, G: 10, B: 200, A: 128}}, image.Point{}, draw.Src)

	for _, tc := range []struct {
		name     string
		img      image.Image
		wantType string
	}{
		{"opaque", opaque, "image/jpeg"},
		{"alpha", withAlpha, "image/png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var jxl bytes.Buffer
			if err := jpegxl.Encode(&jxl, tc.img, jpegxl.Options{Lossless: true}); err != nil {
				t.Fatalf("failed to encode JXL: %v", err)
			}

			data, contentType, err := TranscodeJXL(&jxl)
			if err != nil {
				t.Fatalf("TranscodeJXL failed: %v", err)
			}
			if contentType != tc.wantType {
				t.Errorf("content type = %q, want %q", contentType, tc.wantType)
			}
			cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("transcoded output is not decodable: %v", err)
			}
			if cfg.Width != 24 || cfg.Height != 32 {
				t.Errorf("dimensions = %dx%d, want 24x32", cfg.Width, cfg.Height)
			}
		})
	}
}

func TestDetectImageFormatAndDimensions_JXL(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 16, 24))
	var buf bytes.Buffer
	if err := jpegxl.Encode(&buf, img, jpegxl.Options{Lossless: true}); err != nil {
		t.Fatalf("failed to encode JXL: %v", err)
	}

	w, h, format, err := DetectImageFormatAndDimensions(buf.Bytes(), "http://example.com/test.jxl")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if w != 16 || h != 24 {
		t.Errorf("expected 16x24, got %dx%d", w, h)
	}
	if format != "jxl" {
		t.Errorf("expected jxl, got '%q'", format)
	}
}

func TestAcceptsJXL(t *testing.T) {
	for _, tc := range []struct {
		accept string
		want   bool
	}{
		{"image/avif,image/webp,image/jxl,image/*,*/*;q=0.8", true},
		{"image/*", false},
		{"image/jxl;q=0.9", true},
		{"image/avif,image/webp,*/*;q=0.8", false},
		{"", false},
	} {
		if got := AcceptsJXL(tc.accept); got != tc.want {
			t.Errorf("AcceptsJXL(%q) = %v, want %v", tc.accept, got, tc.want)
		}
	}
}
