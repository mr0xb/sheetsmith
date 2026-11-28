package merge

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"
)

func mustParse(t *testing.T, data string, opt Options) *Table {
	t.Helper()
	tb, err := Parse([]byte(data), opt)
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

func TestParseQuotingAndHeader(t *testing.T) {
	data := "\xEF\xBB\xBFName,Street,City,ZIP\r\n" +
		"\"Doe, Jane\",\"1 \"\"Main\"\" St\",Springfield,62701\r\n" +
		"\r\n" + // blank row skipped
		"Bob,\"Line one\nLine two\",Shelbyville\r\n" // short row padded
	tb := mustParse(t, data, Options{})
	if !tb.HasHeader || tb.Delimiter != "," || tb.Encoding != "UTF-8" {
		t.Fatalf("table %+v", tb)
	}
	if !reflect.DeepEqual(tb.Columns, []string{"Name", "Street", "City", "ZIP"}) {
		t.Errorf("columns %q (BOM must be stripped)", tb.Columns)
	}
	want := [][]string{
		{"Doe, Jane", `1 "Main" St`, "Springfield", "62701"},
		{"Bob", "Line one\nLine two", "Shelbyville", ""},
	}
	if !reflect.DeepEqual(tb.Rows, want) {
		t.Errorf("rows %q", tb.Rows)
	}
}

func TestDelimiterDetection(t *testing.T) {
	for _, c := range []struct{ data, want string }{
		{"a;b;c\n1;2;3\n4;5;6\n", ";"},
		{"a\tb\n1,5\t2,5\n3,1\t4,2\n", "\t"}, // decimal commas inside TSV cells
		{"a|b|c\nx|y|z\n", "|"},
		{"name,price\nPen,\"1,50\"\n", ","},
		{"sep=;\nName;Price\nPen;1,50\n", ";"}, // Excel's hint line
		{"just one column\nsecond\n", ","},
	} {
		tb := mustParse(t, c.data, Options{})
		if tb.Delimiter != c.want {
			t.Errorf("%q: delimiter %q, want %q", c.data, tb.Delimiter, c.want)
		}
	}
	tb := mustParse(t, "sep=;\nName;Price\nPen;1,50\n", Options{})
	if tb.Columns[0] != "Name" || tb.Rows[0][1] != "1,50" {
		t.Errorf("sep= line not removed: %+v", tb)
	}
	// An explicit delimiter wins.
	if tb := mustParse(t, "a;b,c\n", Options{Delimiter: ",", Header: HeaderNo}); len(tb.Columns) != 2 {
		t.Errorf("forced comma: %+v", tb)
	}
}

func TestHeaderDetection(t *testing.T) {
	for _, c := range []struct {
		data string
		want bool
	}{
		{"Name,Title\nJane,Engineer\nBob,Chef\n", true},
		{"Jane,jane@example.com\nBob,bob@example.com\n", false}, // e-mail in first row
		{"1,2\n3,4\n", false},
		{"Name,Name\nJane,Bob\n", false},            // duplicate names
		{"Pen,Red\nPencil,Green\nCup,Blue\n", true}, // can't tell: assume a header
		{"Color,Red\nBlue,Red\n", false},            // "Red" repeats in its column
		{"Only one row,x\n", false},
	} {
		if got := mustParse(t, c.data, Options{}).HasHeader; got != c.want {
			t.Errorf("%q: header %v, want %v", c.data, got, c.want)
		}
	}
	tb := mustParse(t, "Jane,Engineer\nBob,Chef\n", Options{Header: HeaderNo})
	if tb.HasHeader || tb.Columns[1] != "Column 2" || len(tb.Rows) != 2 {
		t.Errorf("forced no header: %+v", tb)
	}
	tb = mustParse(t, "Name,,Name,{{x}}\na,b,c,d\n", Options{Header: HeaderYes})
	if !reflect.DeepEqual(tb.Columns, []string{"Name", "Column 2", "Name 2", "x"}) {
		t.Errorf("column names %q", tb.Columns)
	}
}

func TestEncodings(t *testing.T) {
	// UTF-16 LE with BOM, tab-separated (Excel's "Unicode text").
	u := utf16.Encode([]rune("Name\tCity\nZoë\tKöln\n"))
	b := []byte{0xFF, 0xFE}
	for _, r := range u {
		b = append(b, byte(r), byte(r>>8))
	}
	tb, err := Parse(b, Options{})
	if err != nil || tb.Encoding != "UTF-16" || tb.Rows[0][0] != "Zoë" || tb.Rows[0][1] != "Köln" {
		t.Fatalf("utf-16: %+v %v", tb, err)
	}
	// Windows-1252: é = 0xE9, € = 0x80, ’ = 0x92.
	tb = mustParse(t, "Name,Price\nCaf\xe9 d\x92Or,\x805\n", Options{})
	if tb.Encoding != "Windows-1252" || tb.Rows[0][0] != "Café d’Or" || tb.Rows[0][1] != "€5" {
		t.Errorf("cp1252: %+v", tb)
	}
}

func TestParseErrorsAndLimits(t *testing.T) {
	if _, err := Parse([]byte("\n\n  \n"), Options{}); err == nil {
		t.Error("empty file should fail")
	}
	var sb strings.Builder
	for i := 0; i <= MaxRows+1; i++ {
		sb.WriteString("x\n")
	}
	if _, err := Parse([]byte(sb.String()), Options{Header: HeaderNo}); err == nil {
		t.Error("too many rows should fail")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "data.tsv")
	os.WriteFile(p, []byte("a\tb\n1\t2\n"), 0o644)
	if tb, err := ReadFile(p, Options{}); err != nil || tb.Delimiter != "\t" {
		t.Errorf("ReadFile tsv: %+v %v", tb, err)
	}
	if _, err := ReadFile(dir, Options{}); err == nil {
		t.Error("a folder should fail")
	}
}

func TestPlaceholdersAndFill(t *testing.T) {
	tb := mustParse(t, "First Name,last_name,Address 2,City,State\nJane,Doe,,Springfield,IL\n", Options{})
	tpl := "{{First Name}} {{ LAST NAME }}\n{{Address2}}\n{{City}}, {{State}}\n{{Country}}\nThank you!"
	if got := Placeholders(tpl); !reflect.DeepEqual(got, []string{"First Name", "LAST NAME", "Address2", "City", "State", "Country"}) {
		t.Errorf("placeholders %q", got)
	}
	if m := tb.Missing(tpl); !reflect.DeepEqual(m, []string{"Country"}) {
		t.Errorf("missing %q", m)
	}
	got := tb.Fill(tpl, tb.Rows[0], false)
	if want := "Jane Doe\nSpringfield, IL\nThank you!"; got != want {
		t.Errorf("fill = %q, want %q", got, want)
	}
	if got := tb.Fill(tpl, tb.Rows[0], true); got != "Jane Doe\n\nSpringfield, IL\n\nThank you!" {
		t.Errorf("fill keeping empty lines = %q", got)
	}
	// A line made of punctuation only once empty values are removed goes too.
	if got := tb.Fill("{{Address 2}}, {{Address 2}}\nok", []string{"", "", "", "", ""}, false); got != "ok" {
		t.Errorf("punctuation-only line kept: %q", got)
	}
	if got := tb.DefaultTemplate("City"); got != "{{First Name}}\n{{last_name}}\n{{Address 2}}\n{{State}}" {
		t.Errorf("default template %q", got)
	}
}
