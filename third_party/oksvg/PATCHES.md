# Vendored: github.com/fyne-io/oksvg v0.2.0 (BSD-3-Clause, see LICENSE)

Wired in with a `replace` directive in the root go.mod. Tests, docs and
testdata were left out.

## Patches

1. `svg_path.go`, `DrawTransformed`: gradients with
   `gradientUnits="userSpaceOnUse"` (Illustrator's default) were evaluated
   with an identity transform, so they didn't scale with the drawing and
   rendered as their last stop color. They now use
   `Gradient.GetColorFunctionUS(opacity, svgp.mAdder.M)` with the path's full
   transform. Covered by `internal/formats/svg_test.go` (TestSVGGradients).

If upstream fixes this, delete this directory and the `replace` line.
