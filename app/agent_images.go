package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"regexp"

	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"
	"grove/core"
)

const (
	imageProperty = "grove-image"
	imageFolder   = "assets/grove-images"
)

var imageName = regexp.MustCompile(`^[a-f0-9]{64}\.(png|jpg)$`)

func imageData(data []byte) ([]byte, string, error) {
	if len(data) == 0 || len(data) > maxAttachmentBytes {
		return nil, "", errors.New("Each image must be readable and no larger than 16 MB.")
	}
	format, err := attachmentImageFormat(data)
	if err != nil {
		return nil, "", err
	}
	ext := ".png"
	switch format {
	case "jpeg":
		ext = ".jpg"
	case "webp", "gif":
		// The graph and agent bridge use PNG and JPEG assets. Decode one
		// frame of a GIF, just as the attachment preview shows one image.
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, "", errors.New("Could not decode the selected image.")
		}
		var converted bytes.Buffer
		if err := png.Encode(&converted, img); err != nil {
			return nil, "", errors.New("Could not convert the selected image to PNG.")
		}
		if converted.Len() > maxAttachmentBytes {
			return nil, "", errors.New("Each image must be no larger than 16 MB after conversion to PNG.")
		}
		data = converted.Bytes()
	}
	return data, imageAssetName(data, ext), nil
}

func attachmentImageFormat(data []byte) (string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil && cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= 8192 && cfg.Height <= 8192 &&
		int64(cfg.Width)*int64(cfg.Height) <= 16_000_000 {
		switch format {
		case "png", "jpeg", "webp", "gif":
			return format, nil
		}
	}
	return "", errors.New("Choose a PNG, JPEG, WebP or GIF under 16 megapixels.")
}

func imageAssetName(data []byte, ext string) string {
	return fmt.Sprintf("%x%s", sha256.Sum256(data), ext)
}

func readImageAsset(root *os.Root, name string) ([]byte, error) {
	if !imageName.MatchString(name) {
		return nil, errors.New("An image reference has an invalid filename.")
	}
	path := filepath.Join(imageFolder, name)
	data, err := readRegularFile(root, path, maxAttachmentBytes)
	if errors.Is(err, errRegularFile) {
		return nil, errors.New("An attached image is missing from this graph.")
	}
	ext := filepath.Ext(name)
	if err != nil || imageAssetName(data, ext) != name {
		return nil, errors.New("An attached image changed. Attach it again before sending.")
	}
	format, err := attachmentImageFormat(data)
	if err != nil || format != pick(ext == ".png", "png", "jpeg") {
		return nil, errors.New("An attached image changed. Attach it again before sending.")
	}
	return data, nil
}

func (a *app) cacheImage(name string, thumb *ui.Bitmap) {
	if a.images == nil || len(a.images) >= 32 {
		a.images = make(map[string]*ui.Bitmap)
	}
	a.images[name] = thumb
}

func (a *app) imagePreview(c *ui.Context, b *core.Block) {
	name := property(b, imageProperty)
	if name == "" {
		return
	}
	thumb, seen := a.images[name]
	if !seen {
		if root, err := os.OpenRoot(a.dir); err == nil {
			if data, err := readImageAsset(root, name); err == nil {
				thumb, _ = ui.DecodeBitmapScaled(data, 480)
			}
			_ = root.Close()
		}
		a.cacheImage(name, thumb)
	}
	if thumb == nil {
		tsCaption.on(ui.Text(c, "Image unavailable")).TextColor(a.th.text2)
		return
	}
	w, h := ui.ImageSize(thumb)
	scale := min(float32(1), min(256/w, 144/h))
	ui.Image(c, thumb).Size(w*scale, h*scale).MaxWidthPercent(100).Fit(ui.Contain).Radius(6).Role(ui.RoleImage).Label(b.Content)
}

func (b *codexBridge) imageInputs(names []string) ([]map[string]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	if len(names) > maxAttachments {
		return nil, errors.New("Use up to four images per request.")
	}
	root, err := os.OpenRoot(b.imageRoot)
	if err != nil {
		return nil, errors.New("The graph’s image attachments are unavailable.")
	}
	defer root.Close()
	items := make([]map[string]string, 0, len(names))
	for i, name := range names {
		data, err := readImageAsset(root, name)
		if err != nil {
			return nil, err
		}
		path := filepath.Join(b.work, fmt.Sprintf("image-%d%s", i+1, filepath.Ext(name)))
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return nil, errors.New("Could not stage the attached image.")
		}
		items = append(items, map[string]string{"type": "localImage", "path": path})
	}
	return items, nil
}
