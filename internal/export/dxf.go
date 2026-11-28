package export

import (
	"bufio"
	"context"
	"fmt"

	"sheetsmith/internal/params"
)

// dxfExporter writes cut lines as DXF (R12, the most widely supported
// flavour) for vinyl cutters, laser cutters and CAD tools. Curves are
// flattened to polylines.
type dxfExporter struct{}

func init() { Register(50, dxfExporter{}) }

func (dxfExporter) Info() Info {
	return Info{ID: "dxf", Name: "DXF cut file (cutters, lasers, CAD)", Extension: "dxf", Params: []params.Spec{
		params.Select("units", "Units", "mm", params.Opt("mm", "Millimeters"), params.Opt("in", "Inches")),
		params.Select("which", "Cut lines for", "used",
			params.Opt("used", "Stickers only"),
			params.Opt("all", "Every cell")),
	}}
}

func (dxfExporter) Export(ctx context.Context, job Job, v params.Values, out Output) error {
	scale, insunits := 25.4/72, 4 // mm
	if v.String("units", "mm") == "in" {
		scale, insunits = 1.0/72, 1
	}
	ox, oy := v.Float("offsetX", 0), v.Float("offsetY", 0)
	for pi, pg := range job.Pages {
		custom, err := resolveCuts(ctx, pg)
		if err != nil {
			return err
		}
		w, err := out(pi)
		if err != nil {
			return err
		}
		bw := bufio.NewWriter(w)
		pair := func(code int, val string) { fmt.Fprintf(bw, "%d\n%s\n", code, val) }
		num := func(code int, f float64) { pair(code, trimNum(fmt.Sprintf("%.4f", f))) }

		pair(0, "SECTION")
		pair(2, "HEADER")
		pair(9, "$ACADVER")
		pair(1, "AC1009")
		pair(9, "$INSUNITS")
		pair(70, fmt.Sprint(insunits))
		pair(9, "$EXTMIN")
		num(10, 0)
		num(20, 0)
		pair(9, "$EXTMAX")
		num(10, job.PageW*scale)
		num(20, job.PageH*scale)
		pair(0, "ENDSEC")
		pair(0, "SECTION")
		pair(2, "ENTITIES")
		for _, p := range cutPaths(pg, v.String("which", "used") == "all", custom) {
			for _, poly := range p.Translate(ox, oy).Flatten(0.05) {
				pair(0, "POLYLINE")
				pair(8, "CUT")
				pair(66, "1")
				pair(70, "1") // closed
				for _, q := range poly {
					pair(0, "VERTEX")
					pair(8, "CUT")
					num(10, q[0]*scale)
					num(20, (job.PageH-q[1])*scale) // DXF's Y axis points up
				}
				pair(0, "SEQEND")
				pair(8, "CUT")
			}
		}
		pair(0, "ENDSEC")
		pair(0, "EOF")
		if err := bw.Flush(); err != nil {
			w.Close()
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
	}
	return nil
}
