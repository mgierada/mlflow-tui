package ui

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/png"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// pngBytes encodes a w×h picture as PNG.
func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// pngClaiming returns a PNG whose header claims w×h, with a valid header CRC.
func pngClaiming(t *testing.T, w, h int) []byte {
	t.Helper()
	data := pngBytes(t, 1, 1)
	// Signature (8) + length (4), then the IHDR chunk: type (4), width (4), height (4).
	const ihdrType, ihdrLen = 12, 13
	binary.BigEndian.PutUint32(data[16:], uint32(w))
	binary.BigEndian.PutUint32(data[20:], uint32(h))
	crc := crc32.ChecksumIEEE(data[ihdrType : ihdrType+4+ihdrLen])
	binary.BigEndian.PutUint32(data[ihdrType+4+ihdrLen:], crc)
	return data
}

func TestIsImagePath(t *testing.T) {
	cases := map[string]bool{
		"plots/confusion_matrix.png": true,
		"sample.JPG":                 true,
		"a.jpeg":                     true,
		"anim.gif":                   true,
		"photo.webp":                 false,
		"config.yaml":                false,
		"png":                        false,
	}
	for p, want := range cases {
		if got := isImagePath(p); got != want {
			t.Errorf("isImagePath(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestDecodePreviewImage(t *testing.T) {
	img, err := decodePreviewImage(pngBytes(t, 4, 2), false)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.img.Bounds(); b.Dx() != 4 || b.Dy() != 2 {
		t.Errorf("bounds = %v", b)
	}
	if !strings.HasPrefix(img.info, "png · 4×2 · ") {
		t.Errorf("info = %q", img.info)
	}
}

func TestDecodePreviewImageRefusals(t *testing.T) {
	if _, err := decodePreviewImage(pngBytes(t, 4, 2), true); !errors.Is(err, errImageTooLarge) {
		t.Errorf("truncated: err = %v", err)
	}
	if _, err := decodePreviewImage([]byte("not an image"), false); err == nil {
		t.Error("garbage decoded")
	}
	_, err := decodePreviewImage(pngClaiming(t, 10_000, 10_000), false)
	if err == nil || !strings.Contains(err.Error(), "megapixels") {
		t.Errorf("huge: err = %v", err)
	}
}

func TestImagePreviewDrawnWhenTerminalSupportsImages(t *testing.T) {
	app, fs := newTestApp(t, 3)
	fs.artifacts = map[string][]byte{"plot.png": pngBytes(t, 40, 20)}
	app.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty})

	press(app, "a")
	press(app, "enter")

	imgs := app.View().Images
	if len(imgs) != 1 {
		t.Fatalf("images = %d, want 1 (err %v)", len(imgs), app.arts.previewErr)
	}
	if im := imgs[0]; im.Y != imagePreviewRow || im.Width != app.width ||
		im.Height != app.height-imagePreviewRow-1 {
		t.Errorf("box = x%d y%d %d×%d", im.X, im.Y, im.Width, im.Height)
	}
	if !strings.Contains(app.render(), "png · 40×20") {
		t.Error("info line missing")
	}

	press(app, "?")
	if n := len(app.View().Images); n != 0 {
		t.Errorf("help open: images = %d, want 0", n)
	}
	press(app, "?")

	press(app, "esc")
	if n := len(app.View().Images); n != 0 {
		t.Errorf("after esc: images = %d, want 0", n)
	}
}

func TestImagePreviewHintWithoutGraphics(t *testing.T) {
	app, fs := newTestApp(t, 3)
	fs.artifacts = map[string][]byte{"plot.png": pngBytes(t, 40, 20)}
	app.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolHalfBlocks})

	press(app, "a")
	press(app, "enter")

	if n := len(app.View().Images); n != 0 {
		t.Errorf("images = %d, want 0", n)
	}
	if len(fs.downloaded) != 0 {
		t.Errorf("downloaded %v, want nothing", fs.downloaded)
	}
	if !strings.Contains(app.render(), "allow-passthrough") {
		t.Error("hint missing")
	}
}

func TestImagePreviewTooLargeShowsNote(t *testing.T) {
	app, fs := newTestApp(t, 3)
	fs.artifacts = map[string][]byte{"huge.png": pngClaiming(t, 10_000, 10_000)}
	app.Update(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty})

	press(app, "a")
	press(app, "enter")

	if n := len(app.View().Images); n != 0 {
		t.Errorf("images = %d, want 0", n)
	}
	if !strings.Contains(app.render(), "megapixels") {
		t.Error("note missing")
	}
}
