package formats

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"sync"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
)

// pdfDecoder renders the first page of PDF and Adobe Illustrator files.
//
// Modern .ai files (Illustrator CS and later, saved with the default
// "Create PDF Compatible File" option) embed a full PDF, so PDFium renders
// them directly. It runs as WebAssembly (no cgo, no system library), which
// keeps the app a single portable binary.
type pdfDecoder struct{}

func init() { Register(100, pdfDecoder{}) }

func (pdfDecoder) Info() Info {
	return Info{ID: "pdf", Name: "PDF / Illustrator", Extensions: []string{"pdf", "ai"}, Vector: true}
}

var (
	pdfOnce sync.Once
	pdfPool pdfium.Pool
	pdfErr  error
	pdfMu   sync.Mutex // one PDFium instance; serialize access
)

func pdfInstance() (pdfium.Pdfium, error) {
	pdfOnce.Do(func() {
		pdfPool, pdfErr = webassembly.Init(webassembly.Config{MinIdle: 0, MaxIdle: 1, MaxTotal: 1})
	})
	if pdfErr != nil {
		return nil, fmt.Errorf("starting PDF renderer: %w", pdfErr)
	}
	return pdfPool.GetInstance(30 * time.Second)
}

func (pdfDecoder) Decode(_ context.Context, path string, opt Options) (image.Image, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !bytes.Contains(data[:min(len(data), 1024)], []byte("%PDF")) {
		if bytes.HasPrefix(data, []byte("%!PS")) {
			return nil, errors.New("this Illustrator file has no PDF data; re-save it in Illustrator with \"Create PDF Compatible File\" checked")
		}
		return nil, errors.New("not a PDF-compatible file")
	}

	pdfMu.Lock()
	defer pdfMu.Unlock()
	inst, err := pdfInstance()
	if err != nil {
		return nil, err
	}
	defer inst.Close()

	doc, err := inst.OpenDocument(&requests.OpenDocument{File: &data})
	if err != nil {
		return nil, fmt.Errorf("opening document: %w", err)
	}
	defer inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})

	pg, err := inst.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: doc.Document, Index: 0})
	if err != nil {
		return nil, fmt.Errorf("loading page: %w", err)
	}
	defer inst.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: pg.Page})
	page := requests.Page{ByReference: &pg.Page}

	pw, err := inst.FPDF_GetPageWidthF(&requests.FPDF_GetPageWidthF{Page: page})
	if err != nil {
		return nil, err
	}
	ph, err := inst.FPDF_GetPageHeightF(&requests.FPDF_GetPageHeightF{Page: page})
	if err != nil {
		return nil, err
	}
	wPt, hPt := float64(pw.PageWidth), float64(ph.PageHeight)

	dpi := opt.DPI
	if dpi <= 0 {
		dpi = DefaultOptions.DPI
	}
	if long := math.Max(wPt, hPt) / 72 * dpi; opt.MaxPixels > 0 && long > float64(opt.MaxPixels) {
		dpi *= float64(opt.MaxPixels) / long
	}
	w := max(1, int(math.Round(wPt/72*dpi)))
	h := max(1, int(math.Round(hPt/72*dpi)))

	// Render onto a transparent bitmap ourselves: PDFium's high-level render
	// fills opaque pages with white, but artwork should keep a clear
	// background so it can be cut out as a sticker.
	bm, err := inst.FPDFBitmap_Create(&requests.FPDFBitmap_Create{Width: w, Height: h, Alpha: 1})
	if err != nil {
		return nil, fmt.Errorf("allocating bitmap: %w", err)
	}
	defer inst.FPDFBitmap_Destroy(&requests.FPDFBitmap_Destroy{Bitmap: bm.Bitmap})
	if _, err := inst.FPDFBitmap_FillRect(&requests.FPDFBitmap_FillRect{Bitmap: bm.Bitmap, Width: w, Height: h, Color: 0x00000000}); err != nil {
		return nil, err
	}
	if _, err := inst.FPDF_RenderPageBitmap(&requests.FPDF_RenderPageBitmap{
		Bitmap: bm.Bitmap, Page: page, SizeX: w, SizeY: h,
		Flags: enums.FPDF_RENDER_FLAG_ANNOT | enums.FPDF_RENDER_FLAG_REVERSE_BYTE_ORDER,
	}); err != nil {
		return nil, fmt.Errorf("rendering: %w", err)
	}
	stride, err := inst.FPDFBitmap_GetStride(&requests.FPDFBitmap_GetStride{Bitmap: bm.Bitmap})
	if err != nil {
		return nil, err
	}
	buf, err := inst.FPDFBitmap_GetBuffer(&requests.FPDFBitmap_GetBuffer{Bitmap: bm.Bitmap})
	if err != nil {
		return nil, err
	}
	// PDFium's alpha bitmaps are not premultiplied, which is exactly NRGBA.
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		copy(out.Pix[y*out.Stride:y*out.Stride+w*4], buf.Buffer[y*stride.Stride:])
	}
	if n, err := inst.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document}); err == nil && n.PageCount > 1 {
		return out, &Warning{Message: fmt.Sprintf("This file has %d pages; only the first is used.", n.PageCount)}
	}
	return out, nil
}
