package ui

import (
	"bytes"
	"fmt"
	"image"
	"path"
	"strings"

	// Register the decoders image.Decode understands.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	tea "charm.land/bubbletea/v2"
	"github.com/dustin/go-humanize"
)

const (
	// maxImageBytes caps how many bytes of an image artifact are downloaded.
	maxImageBytes = 10 << 20
	// maxImagePixels refuses images that would take too much memory to decode.
	maxImagePixels = 40_000_000
)

// imageExts are the artifact extensions previewed as pictures.
var imageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true}

// noImageSupportHint explains why an image isn't previewed.
const noImageSupportHint = "image preview needs a terminal that draws pictures " +
	"(kitty, Ghostty, iTerm2, WezTerm or Sixel); in tmux, set allow-passthrough on"

var errImageTooLarge = fmt.Errorf("image larger than %s — no preview", humanize.Bytes(maxImageBytes))

// previewImage is a decoded image artifact ready to show.
type previewImage struct {
	img  image.Image
	info string // e.g. "png · 1280×960 · 412 kB"
}

// isImagePath reports whether an artifact is previewed as a picture.
func isImagePath(p string) bool {
	return imageExts[strings.ToLower(path.Ext(p))]
}

// sharpImages reports whether the terminal draws real pictures, not half-blocks.
func sharpImages(p tea.ImageProtocol) bool {
	return p != tea.ImageProtocolAuto && p != tea.ImageProtocolHalfBlocks
}

// decodePreviewImage decodes image bytes, refusing truncated or huge pictures.
func decodePreviewImage(data []byte, truncated bool) (previewImage, error) {
	if truncated {
		return previewImage{}, errImageTooLarge
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return previewImage{}, fmt.Errorf("decode image: %w", err)
	}
	if cfg.Width*cfg.Height > maxImagePixels {
		return previewImage{}, fmt.Errorf("image is %d×%d, over %d megapixels — no preview",
			cfg.Width, cfg.Height, maxImagePixels/1_000_000)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return previewImage{}, fmt.Errorf("decode image: %w", err)
	}
	info := fmt.Sprintf("%s · %d×%d · %s",
		format, cfg.Width, cfg.Height, humanize.Bytes(uint64(len(data))))
	return previewImage{img: img, info: info}, nil
}
