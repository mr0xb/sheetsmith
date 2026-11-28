package main

import (
	"fmt"
	"os"
	"strings"

	"sheetsmith/internal/applog"
	"sheetsmith/internal/export"
	"sheetsmith/internal/layout"
	"sheetsmith/internal/params"
	"sheetsmith/internal/printing"
)

// Per-printer print options and the printer alignment test page. The
// Print dialog shows the selected printer's options; see printing.Settings.

// PrintSettings returns the print options saved for each printer
// (printers.json). Before anything is saved, the defaults are the print
// options older versions kept in settings.json.
func (a *App) PrintSettings() (printing.Settings, error) {
	return printing.LoadSettings()
}

// SavePrintSettings stores a printer's print options. printer "" stores
// the defaults (used for Open in PDF Viewer when there are no printers).
func (a *App) SavePrintSettings(printer string, v params.Values) error {
	_, err := printing.UpdateSettings(func(s *printing.Settings) error {
		s.Set(printer, v)
		return nil
	})
	if err == nil {
		applog.Debugf("print settings: saved options for %s", printerLabel(printer))
	}
	return err
}

// CorrectAlignment applies what the user measured on a test page printed
// with options v: the print landed right mm too far right and down mm too
// low (points; negative = left / high). The printer's offsets are changed
// to cancel that, saved, and the new options returned.
func (a *App) CorrectAlignment(printer string, v params.Values, right, down float64) (params.Values, error) {
	out, err := printing.Correct(v, right, down)
	if err != nil {
		return v, err
	}
	if _, err := printing.UpdateSettings(func(s *printing.Settings) error {
		s.Set(printer, out)
		return nil
	}); err != nil {
		return v, err
	}
	applog.Infof("print: %s measured %+.2f mm right, %+.2f mm down; alignment offsets now %+.2f, %+.2f mm",
		printerLabel(printer), right/ptPerMM, down/ptPerMM, out.Float(printing.OffsetX, 0)/ptPerMM, out.Float(printing.OffsetY, 0)/ptPerMM)
	return out, nil
}

// PrintTestPage sends the alignment test page, on the document's paper
// size and shifted by v's alignment offsets, straight to a printer.
func (a *App) PrintTestPage(printer string, v params.Values) (PrintResult, error) {
	path, err := a.writeTestPage(printer, v)
	if err != nil {
		return PrintResult{}, err
	}
	defer os.Remove(path) // lp has copied it into the spool by then
	job, err := printing.Print(a.runCtx(), path, printing.Options{
		Printer: printer,
		Copies:  1,
		Title:   "Sheetsmith - Alignment test page",
		Media:   printing.MediaFor(a.ed.State().Page.SizeID),
	})
	if err != nil {
		applog.Errorf("print: test page to %s: %v", printer, err)
		return PrintResult{}, err
	}
	applog.Infof("print: sent the alignment test page to %s as job %s", printer, job)
	return PrintResult{Job: job}, nil
}

// OpenTestPage opens the alignment test page in the system PDF viewer.
// printer only labels the page.
func (a *App) OpenTestPage(printer string, v params.Values) error {
	path, err := a.writeTestPage(printer, v)
	if err != nil {
		return err
	}
	if err := openWithSystem(path); err != nil {
		applog.Errorf("print: couldn't open the PDF viewer: %v", err)
		return err
	}
	applog.Infof("print: opened the alignment test page %s", path)
	return nil
}

func (a *App) writeTestPage(printer string, v params.Values) (string, error) {
	path, err := printTempPath()
	if err != nil {
		return "", err
	}
	st := a.ed.State()
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	err = export.WriteCalibrationPDF(f, st.PageW, st.PageH, export.CalibrationInfo{
		Printer: printer,
		Paper:   paperName(st.Page, st.PageW, st.PageH),
		OffsetX: v.Float(printing.OffsetX, 0),
		OffsetY: v.Float(printing.OffsetY, 0),
	})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}

const ptPerMM = 72 / 25.4

// paperName describes the page for the test page, e.g.
// "US Letter (8.5 × 11 in), portrait".
func paperName(p layout.Page, w, h float64) string {
	name := fmt.Sprintf("%.1f × %.1f mm", w/ptPerMM, h/ptPerMM)
	for _, ps := range layout.Pages() {
		if ps.ID == p.SizeID {
			name = ps.Name
		}
	}
	if w > h {
		return name + ", landscape"
	}
	return name + ", portrait"
}

func printerLabel(printer string) string {
	if printer == "" {
		return "the PDF viewer"
	}
	return strings.ReplaceAll(printer, "_", " ")
}
