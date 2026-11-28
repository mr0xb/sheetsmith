package document

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"sheetsmith/internal/fsutil"
)

// A bundle is a project saved together with copies of all its images, so it
// can be moved, archived or sent to someone else as a single file. It is a
// zip archive:
//
//	manifest.json        {"format": "sheetsmith-bundle", "version": 1, ...}
//	project.json         the Document, as in a plain project file
//	images/<hash>-<name> each image once, named by a hash of its content
//
// Stickers' RelSource names their image inside the archive; Source keeps
// the path the image had when it was bundled, for reference. Bundles use
// the same .sheetsmith extension as plain projects and are told apart by
// content (Open), so there is one kind of file to open and double-click.
//
// Opening a bundle extracts its images into a cache folder (shared by all
// bundles, so an image is extracted once) and points the stickers there.

const (
	// BundleFormat identifies a bundle's manifest.
	BundleFormat = "sheetsmith-bundle"
	// BundleVersion of the archive layout (the project inside has its own
	// Version). Bump it, and handle the old layout in LoadBundle, when the
	// layout changes incompatibly.
	BundleVersion = 1

	bundleManifest = "manifest.json"
	bundleProject  = "project.json"
	bundleImages   = "images/"
	// maxBundleImage limits a single extracted image (guards against zip bombs).
	maxBundleImage = 2 << 30
)

type bundleManifestJSON struct {
	Format  string `json:"format"`
	Version int    `json:"version"`
	Images  int    `json:"images"`
}

// MissingImagesError is returned when a bundle can't be written because
// some images can't be read.
type MissingImagesError struct {
	Paths []string
}

func (e *MissingImagesError) Error() string {
	names := make([]string, len(e.Paths))
	for i, p := range e.Paths {
		names[i] = filepath.Base(p)
	}
	return fmt.Sprintf("can't bundle the project: %d image(s) are missing (%s). Relink them first (File › Relink Missing Images)",
		len(e.Paths), strings.Join(names, ", "))
}

// IsBundle reports whether the file at path is a bundle rather than a plain
// JSON project (by content: zip archives start with "PK\x03\x04").
func IsBundle(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 4)
	_, err = io.ReadFull(f, head)
	return err == nil && bytes.Equal(head, []byte("PK\x03\x04"))
}

// Open reads a plain project or a bundle, whichever path holds. Images
// from a bundle are extracted into cacheDir.
func Open(path, cacheDir string) (d *Document, bundle bool, err error) {
	if IsBundle(path) {
		d, err = LoadBundle(path, cacheDir)
		return d, true, err
	}
	d, err = Load(path)
	return d, false, err
}

// SaveBundle writes the document and every image it uses into one file.
// Each image is stored once even if several stickers use it. Nothing is
// written if an image can't be read (see MissingImagesError).
func (d *Document) SaveBundle(path string) error {
	c := d.Clone()
	type image struct{ src, entry string }
	var images []image
	entries := map[string]string{} // source path -> archive entry
	var missing []string
	for _, s := range c.Stickers {
		if s.Source == "" {
			continue
		}
		if e, ok := entries[s.Source]; ok {
			s.RelSource = e
			continue
		}
		sum, err := hashFile(s.Source)
		if err != nil {
			missing = append(missing, s.Source)
			entries[s.Source] = ""
			continue
		}
		// Images extracted from a bundle already carry the hash prefix.
		e := bundleImages + sum + "-" + strings.TrimPrefix(safeName(filepath.Base(s.Source)), sum+"-")
		entries[s.Source] = e
		s.RelSource = e
		images = append(images, image{s.Source, e})
	}
	if len(missing) > 0 {
		return &MissingImagesError{Paths: missing}
	}
	project, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	manifest, _ := json.MarshalIndent(bundleManifestJSON{Format: BundleFormat, Version: BundleVersion, Images: len(images)}, "", "  ")

	return fsutil.WriteAtomic(path, func(w io.Writer) error {
		zw := zip.NewWriter(w)
		if err := writeEntry(zw, bundleManifest, zip.Deflate, bytes.NewReader(manifest)); err != nil {
			return err
		}
		if err := writeEntry(zw, bundleProject, zip.Deflate, bytes.NewReader(project)); err != nil {
			return err
		}
		written := map[string]bool{}
		for _, im := range images {
			if written[im.entry] { // same content under two paths
				continue
			}
			written[im.entry] = true
			f, err := os.Open(im.src)
			if err != nil {
				return err
			}
			err = writeEntry(zw, im.entry, compressionFor(im.src), f)
			f.Close()
			if err != nil {
				return fmt.Errorf("%s: %w", filepath.Base(im.src), err)
			}
		}
		return zw.Close()
	})
}

// LoadBundle reads a bundle, extracting its images into cacheDir.
// Stickers whose image isn't in the bundle keep their original path (and
// show as missing if it doesn't exist).
func LoadBundle(file, cacheDir string) (*Document, error) {
	name := filepath.Base(file)
	zr, err := zip.OpenReader(file)
	if err != nil {
		return nil, fmt.Errorf("%s is not a valid bundle: %w", name, err)
	}
	defer zr.Close()
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	var m bundleManifestJSON
	if err := readJSON(files[bundleManifest], &m); err != nil || m.Format != BundleFormat {
		return nil, fmt.Errorf("%s is not a Sheetsmith bundle", name)
	}
	if m.Version > BundleVersion {
		return nil, fmt.Errorf("%s was made by a newer version of Sheetsmith", name)
	}
	pf := files[bundleProject]
	if pf == nil {
		return nil, fmt.Errorf("%s is damaged: it has no project inside", name)
	}
	b, err := readAll(pf)
	if err != nil {
		return nil, fmt.Errorf("%s is damaged: %w", name, err)
	}
	d, err := decode(b, file)
	if err != nil {
		return nil, err
	}
	extracted := map[string]string{}
	for _, s := range d.Stickers {
		entry := s.RelSource
		s.RelSource = ""
		if entry == "" {
			continue
		}
		if p, ok := extracted[entry]; ok {
			s.Source = p
			continue
		}
		f := files[entry]
		if f == nil {
			continue
		}
		p, err := extract(f, cacheDir)
		if err != nil {
			return nil, fmt.Errorf("%s: couldn't extract %s: %w", name, path.Base(entry), err)
		}
		extracted[entry] = p
		s.Source = p
	}
	return d, nil
}

// extract copies an image entry into cacheDir, unless an identical copy
// (same content-hash name and size) is already there.
func extract(f *zip.File, cacheDir string) (string, error) {
	base := path.Base(f.Name)
	if !strings.HasPrefix(f.Name, bundleImages) || strings.Contains(strings.TrimPrefix(f.Name, bundleImages), "/") ||
		base == "." || base == ".." || strings.HasPrefix(base, ".") || strings.ContainsAny(base, `\:`) {
		return "", errors.New("unexpected file name in bundle")
	}
	if f.UncompressedSize64 > maxBundleImage {
		return "", errors.New("image is too large")
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(cacheDir, base)
	if fi, err := os.Stat(dst); err == nil && uint64(fi.Size()) == f.UncompressedSize64 {
		return dst, nil
	}
	r, err := f.Open()
	if err != nil {
		return "", err
	}
	defer r.Close()
	err = fsutil.WriteAtomic(dst, func(w io.Writer) error {
		_, err := io.Copy(w, io.LimitReader(r, maxBundleImage))
		return err
	})
	return dst, err
}

func writeEntry(zw *zip.Writer, name string, method uint16, r io.Reader) error {
	w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method})
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	return err
}

// compressionFor stores already-compressed formats as they are and
// deflates the rest (SVG, PSD, TIFF, BMP...).
func compressionFor(path string) uint16 {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".heic", ".heif", ".avif", ".svgz":
		return zip.Store
	}
	return zip.Deflate
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || fi.IsDir() {
		return "", fmt.Errorf("%s is not a file", path)
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

// safeName keeps a file name usable inside the archive and on every OS.
func safeName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimLeft(name, ".")
	if name == "" {
		name = "image"
	}
	return name
}

func readJSON(f *zip.File, v any) error {
	if f == nil {
		return errors.New("missing")
	}
	b, err := readAll(f)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func readAll(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > 64<<20 {
		return nil, errors.New("project data is too large")
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, 64<<20))
}
