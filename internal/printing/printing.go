// Package printing sends PDFs straight to a printer through the CUPS
// command-line tools (lpstat, lp), which Linux and macOS both ship. Where
// they are missing (Windows), Available reports false and the app falls
// back to opening the PDF in the system viewer.
package printing

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"sheetsmith/internal/applog"
)

// Printer is a CUPS destination.
type Printer struct {
	Name    string `json:"name"`
	Default bool   `json:"default"`
}

// Options control one print job.
type Options struct {
	Printer string
	Copies  int
	Title   string // job name shown in the print queue
	Media   string // PWG media name (see MediaFor); "" = the printer's default
}

// Available reports whether direct printing is possible on this system.
func Available() bool {
	_, errLp := exec.LookPath("lp")
	_, errStat := exec.LookPath("lpstat")
	return errLp == nil && errStat == nil
}

// List returns the configured printers, with the default one marked.
func List(ctx context.Context) ([]Printer, error) {
	names, err := run(ctx, "lpstat", "-e")
	if err != nil {
		return nil, err
	}
	def, _ := run(ctx, "lpstat", "-d") // fails or says "no system default" when unset
	return parsePrinters(names, def), nil
}

// Print queues a PDF and returns the CUPS job ID (e.g. "Office-42").
// lp copies the file into the spool, so it may be deleted afterwards.
func Print(ctx context.Context, path string, o Options) (job string, err error) {
	if o.Printer == "" {
		return "", fmt.Errorf("no printer selected")
	}
	out, err := run(ctx, "lp", Args(path, o)...)
	if err != nil {
		return "", err
	}
	return parseJob(out), nil
}

// Args builds the lp command line for a job.
func Args(path string, o Options) []string {
	args := []string{"-d", o.Printer}
	if o.Copies > 1 {
		args = append(args, "-n", strconv.Itoa(o.Copies))
	}
	if o.Title != "" {
		args = append(args, "-t", o.Title)
	}
	// Always print at 100%. The PDF is already the right page size, and any
	// scaling would break label templates and cut-machine registration.
	// print-scaling is the IPP attribute; fit-to-page covers older filters.
	args = append(args, "-o", "print-scaling=none", "-o", "fit-to-page=false")
	if o.Media != "" {
		args = append(args, "-o", "media="+o.Media)
	}
	return append(args, path)
}

// pwgMedia maps the app's paper size IDs (internal/layout) to PWG 5101.1
// media names, which CUPS matches to the printer's own sizes. Orientation is
// left to CUPS, which rotates landscape pages to fit portrait media.
var pwgMedia = map[string]string{
	"letter":      "na_letter_8.5x11in",
	"legal":       "na_legal_8.5x14in",
	"tabloid":     "na_ledger_11x17in",
	"half-letter": "na_invoice_5.5x8.5in",
	"executive":   "na_executive_7.25x10.5in",
	"a3":          "iso_a3_297x420mm",
	"a4":          "iso_a4_210x297mm",
	"a5":          "iso_a5_148x210mm",
	"a6":          "iso_a6_105x148mm",
	"b5":          "iso_b5_176x250mm",
	"photo-4x6":   "na_index-4x6_4x6in",
	"photo-5x7":   "na_5x7_5x7in",
	"photo-8x10":  "na_govt-letter_8x10in",
	"super-b":     "na_super-b_13x19in",
}

// MediaFor returns the PWG media name for a paper size ID, or "" for custom
// and unknown sizes (the printer's default media is used).
func MediaFor(sizeID string) string { return pwgMedia[sizeID] }

func parsePrinters(names, def string) []Printer {
	defName := ""
	if _, after, ok := strings.Cut(strings.TrimSpace(def), "system default destination:"); ok {
		defName = strings.TrimSpace(after)
	}
	printers := []Printer{}
	for _, line := range strings.Split(names, "\n") {
		if n := strings.TrimSpace(line); n != "" {
			printers = append(printers, Printer{Name: n, Default: n == defName})
		}
	}
	return printers
}

var jobRE = regexp.MustCompile(`request id is (\S+)`)

func parseJob(out string) string {
	if m := jobRE.FindStringSubmatch(out); m != nil {
		return m[1]
	}
	return ""
}

func run(ctx context.Context, name string, args ...string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	applog.Debugf("print: run %s %s", name, strings.Join(args, " "))
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C") // parse untranslated output
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return "", fmt.Errorf("%s", msg) // e.g. "lpstat: Scheduler is not running."
		}
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return stdout.String(), nil
}
