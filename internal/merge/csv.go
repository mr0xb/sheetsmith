// Package merge is mail merge for labels: it reads a CSV/TSV table and
// fills a template text's {{placeholders}} from each row. The editor turns
// the filled rows into stickers.
package merge

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Limits keep a mistaken pick (a huge log file) from hanging the app.
const (
	MaxFileSize = 20 << 20
	MaxRows     = 10000
)

// Delimiter choices. DelimAuto detects it from the data.
const (
	DelimAuto                       = "auto"
	HeaderAuto, HeaderYes, HeaderNo = "auto", "yes", "no"
)

// Options control how a table is read.
type Options struct {
	Delimiter string `json:"delimiter"` // "auto", ",", ";", "\t" or "|"
	Header    string `json:"header"`    // "auto", "yes" or "no"
}

// Table is a parsed data file.
type Table struct {
	Columns   []string   `json:"columns"`
	Rows      [][]string `json:"rows"` // every row has len(Columns) cells
	Delimiter string     `json:"delimiter"`
	HasHeader bool       `json:"hasHeader"`
	Encoding  string     `json:"encoding"` // "UTF-8", "UTF-16" or "Windows-1252"
}

// ReadFile reads and parses a CSV/TSV file.
func ReadFile(path string, opt Options) (*Table, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s is a folder", filepath.Base(path))
	}
	if info.Size() > MaxFileSize {
		return nil, fmt.Errorf("%s is too large for a mail merge (over %d MB)", filepath.Base(path), MaxFileSize>>20)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if opt.Delimiter == "" || opt.Delimiter == DelimAuto {
		if ext := strings.ToLower(filepath.Ext(path)); ext == ".tsv" || ext == ".tab" {
			if d := detectDelimiter(decode(b)); d == "," { // nothing better found
				opt.Delimiter = "\t"
			}
		}
	}
	return Parse(b, opt)
}

// Parse reads CSV/TSV data: any of UTF-8 (with or without BOM), UTF-16
// with BOM, or Windows-1252 (old Excel exports). Quoted fields may contain
// delimiters, quotes ("") and line breaks. Blank rows are skipped, cells
// are trimmed, and short rows are padded.
func Parse(data []byte, opt Options) (*Table, error) {
	text, enc := decodeWithName(data)
	delim := opt.Delimiter
	// Excel's "sep=;" first line names the delimiter.
	if first, rest, ok := strings.Cut(text, "\n"); ok || len(first) > 0 {
		f := strings.TrimSpace(first)
		if len(f) == 5 && strings.HasPrefix(strings.ToLower(f), "sep=") {
			if delim == "" || delim == DelimAuto {
				delim = f[4:]
			}
			text = rest
		}
	}
	if delim == "" || delim == DelimAuto {
		delim = detectDelimiter(text)
	}
	r, _ := utf8.DecodeRuneInString(delim)
	if r == utf8.RuneError || r == '"' || r == '\n' || r == '\r' {
		return nil, fmt.Errorf("can't use %q as a delimiter", delim)
	}
	rows, err := readRecords(text, r, MaxRows+1)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errors.New("the file has no data")
	}
	width := 0
	for _, row := range rows {
		width = max(width, len(row))
	}
	for i, row := range rows {
		for len(row) < width {
			row = append(row, "")
		}
		rows[i] = row
	}
	t := &Table{Delimiter: delim, Encoding: enc}
	switch opt.Header {
	case HeaderYes:
		t.HasHeader = true
	case HeaderNo:
	default:
		t.HasHeader = looksLikeHeader(rows)
	}
	if t.HasHeader {
		t.Columns = columnNames(rows[0])
		rows = rows[1:]
	} else {
		t.Columns = make([]string, width)
		for i := range t.Columns {
			t.Columns[i] = "Column " + strconv.Itoa(i+1)
		}
	}
	if len(rows) > MaxRows {
		return nil, fmt.Errorf("the file has more than %d rows", MaxRows)
	}
	t.Rows = rows
	if t.Rows == nil {
		t.Rows = [][]string{}
	}
	return t, nil
}

func decode(b []byte) string {
	s, _ := decodeWithName(b)
	return s
}

// decodeWithName converts the file's bytes to a string and names the encoding.
func decodeWithName(b []byte) (string, string) {
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		return string(b[3:]), "UTF-8"
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}), bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		le := b[0] == 0xFF
		b = b[2:]
		u := make([]uint16, len(b)/2)
		for i := range u {
			if le {
				u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
			} else {
				u[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
			}
		}
		return string(utf16.Decode(u)), "UTF-16"
	case utf8.Valid(b):
		return string(b), "UTF-8"
	}
	// Not UTF-8: assume Windows-1252, what Excel writes for "CSV" on Windows.
	var sb strings.Builder
	for _, c := range b {
		if c >= 0x80 && c < 0xA0 {
			sb.WriteRune(cp1252[c-0x80])
		} else {
			sb.WriteRune(rune(c)) // Latin-1 range
		}
	}
	return sb.String(), "Windows-1252"
}

// cp1252 maps bytes 0x80..0x9F (the rest of Windows-1252 matches Latin-1).
var cp1252 = [32]rune{
	'€', '\u0081', '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', '\u008d', 'Ž', '\u008f',
	'\u0090', '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', '\u009d', 'ž', 'Ÿ',
}

// readRecords parses up to limit non-blank records, cells trimmed.
func readRecords(text string, delim rune, limit int) ([][]string, error) {
	if !strings.Contains(text, "\n") && strings.Contains(text, "\r") {
		text = strings.ReplaceAll(text, "\r", "\n") // classic Mac line endings
	}
	cr := csv.NewReader(strings.NewReader(text))
	cr.Comma = delim
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	var rows [][]string
	for len(rows) < limit {
		rec, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("couldn't read the file: %w", err)
		}
		blank := true
		for i := range rec {
			rec[i] = strings.TrimSpace(rec[i])
			blank = blank && rec[i] == ""
		}
		if !blank {
			rows = append(rows, rec)
		}
	}
	return rows, nil
}

// detectDelimiter picks the candidate that splits the first lines into the
// same number (>1) of fields most consistently.
func detectDelimiter(text string) string {
	sample := text
	if lines := strings.SplitN(text, "\n", 41); len(lines) > 40 {
		sample = strings.Join(lines[:40], "\n")
	}
	best, bestScore := ",", 0.0
	for _, d := range []string{",", ";", "\t", "|"} {
		rows, err := readRecords(sample, rune(d[0]), 30)
		if err != nil || len(rows) == 0 {
			continue
		}
		counts := map[int]int{}
		for _, r := range rows {
			counts[len(r)]++
		}
		mode, n := 0, 0
		for c, k := range counts {
			if k > n || (k == n && c > mode) {
				mode, n = c, k
			}
		}
		if mode < 2 {
			continue
		}
		// Consistency first, more columns as a tie-breaker.
		score := float64(n)/float64(len(rows))*100 + float64(min(mode, 50))/100
		if score > bestScore {
			best, bestScore = d, score
		}
	}
	return best
}

// looksLikeHeader guesses whether the first row names the columns: its
// cells are all filled in, distinct, short and not numbers or e-mail
// addresses, and none of them repeats further down its column.
func looksLikeHeader(rows [][]string) bool {
	if len(rows) < 2 {
		return false
	}
	seen := map[string]bool{}
	for i, c := range rows[0] {
		k := strings.ToLower(c)
		if c == "" || seen[k] || len([]rune(c)) > 40 || isNumber(c) || strings.Contains(c, "@") {
			return false
		}
		seen[k] = true
		for _, r := range rows[1:] {
			if i < len(r) && strings.EqualFold(r[i], c) {
				return false
			}
		}
	}
	return true
}

func isNumber(s string) bool {
	s = strings.NewReplacer("$", "", "€", "", "£", "", "%", "", ",", "", " ", "").Replace(s)
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

// columnNames makes header cells usable as placeholder names: blank ones
// become "Column N" and repeats get a number.
func columnNames(header []string) []string {
	out := make([]string, len(header))
	used := map[string]int{}
	for i, h := range header {
		h = strings.Join(strings.FieldsFunc(h, func(r rune) bool { return unicode.IsSpace(r) || r == '{' || r == '}' }), " ")
		if h == "" {
			h = "Column " + strconv.Itoa(i+1)
		}
		key := strings.ToLower(h)
		if n := used[key]; n > 0 {
			used[key] = n + 1
			h = h + " " + strconv.Itoa(n+1)
		} else {
			used[key] = 1
		}
		out[i] = h
	}
	return out
}
