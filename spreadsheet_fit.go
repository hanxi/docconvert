package docconvert

import (
	"slices"

	"github.com/xuri/excelize/v2"
)

// A zero limit means that the axis may use as many pages as necessary.
type sheetFitPages struct {
	width, height, total int
}

func (fit sheetFitPages) accepts(panes int, pages []sheetPage) bool {
	if fit.total > 0 && len(pages) > fit.total {
		return false
	}
	if fit.width > 0 && panes > fit.width {
		return false
	}
	if fit.height > 0 {
		counts := make([]int, panes)
		for _, page := range pages {
			counts[page.pane]++
			if counts[page.pane] > fit.height {
				return false
			}
		}
	}
	return true
}

// A positive scale overrides the pane scale during layout. Keep modern cell
// wrapping and legacy BIFF row heights while trying the shared page planner.
func (sheet *sheetPagination) preparePages(area cellRange, titleRows, titleCols sheetBand, centered bool, percent int, budget *int) ([]sheetPage, error) {
	paneOptions := sheet.metadata
	if percent > 0 {
		paneOptions.printScale = percent
	}
	panes, scale, err := sheet.l.sheetPanes(sheet.book, sheet.name, paneOptions, area, titleCols, centered, budget)
	if err != nil || len(panes) == 0 {
		return nil, err
	}
	sheet.panes, sheet.scale = panes, scale
	sheet.fixedRowGeometry = paneOptions.printScale > 0 && !sheet.metadata.modern
	sheet.clipDrawingColumns = paneOptions.printScale > 0 && titleCols.first == 0
	if err := sheet.reserveFurniture(); err != nil {
		return nil, err
	}
	sheet.size = 10 * scale
	sheet.lineHeight = sheet.size * 1.35
	pages, err := sheet.plan(area, titleRows, budget)
	omitEmpty := sheet.metadata.earlyBIFF && !sheet.metadata.printGridlines && !sheet.metadata.printHeadings && sheet.furniture == nil
	if err != nil || !omitEmpty && sheet.spillAfter == 0 {
		return pages, err
	}
	// A horizontal pane may extend past its last printable cell because
	// another pane shares the same row range. Omit wholly empty pages.
	return slices.DeleteFunc(pages, func(page sheetPage) bool {
		if sheet.spillAfter > 0 && sheet.panes[page.pane].firstColumn <= sheet.spillAfter {
			return false
		}
		for _, block := range page.blocks {
			pane := block.panes[page.pane]
			if len(pane.drawings) > 0 {
				return false
			}
			for _, cell := range pane.cells {
				// In the spill pane only a span that crosses the pane
				// boundary has content. Empty cells may have a blank line.
				if sheet.spillAfter > 0 && cell.leftOutside == 0 {
					continue
				}
				index := cell.r.left + excelize.MaxColumns*(cell.r.top-1)
				if len(cell.lines)+len(cell.richLines) > 0 || sheet.metadata.cellStyles[index] != 0 {
					return false
				}
			}
		}
		return true
	}), nil
}

func (sheet *sheetPagination) fitPages(area cellRange, titleRows, titleCols sheetBand, centered bool, fit sheetFitPages, budget *int) ([]sheetPage, error) {
	if fit.width < 0 || fit.height < 0 {
		return nil, ErrInvalidOfficeDocument
	}
	// Fit-to-page uses automatic breaks even when the worksheet also contains
	// manually placed ones. Keep them in the metadata for fixed-scale prints.
	sheet.metadata.columnBreaks, sheet.metadata.rowBreaks = nil, nil
	top, bottom := sheet.l.top, sheet.l.bottom
	trial := func(percent int) ([]sheetPage, int, error) {
		sheet.l.top, sheet.l.bottom = top, bottom
		remaining := *budget
		pages, err := sheet.preparePages(area, titleRows, titleCols, centered, percent, &remaining)
		return pages, remaining, err
	}
	pages, remaining, err := trial(100)
	if err == nil && fit.accepts(len(sheet.panes), pages) {
		*budget = remaining
		return pages, nil
	}
	// Find the largest whole-percent scale that satisfies both axes. A
	// candidate may also fail if its page break splits a drawing or merge.
	const minimum = 10
	var best *sheetFitResult
	for low, high := minimum, 99; low <= high; {
		if err := sheet.l.ctx.Err(); err != nil {
			return nil, err
		}
		percent := low + (high-low)/2
		pages, remaining, err = trial(percent)
		if err == nil && fit.accepts(len(sheet.panes), pages) {
			best = &sheetFitResult{sheet: *sheet, pages: pages, remaining: remaining, top: sheet.l.top, bottom: sheet.l.bottom}
			low = percent + 1
		} else {
			high = percent - 1
		}
	}
	if best != nil {
		*sheet = best.sheet
		sheet.l.top, sheet.l.bottom = best.top, best.bottom
		*budget = best.remaining
		return best.pages, nil
	}
	// At the lower end of Excel's scale range, keep any additional pages
	// needed to print the content rather than dropping rows or columns.
	pages, remaining, err = trial(minimum)
	if err == nil {
		*budget = remaining
	}
	return pages, err
}

type sheetFitResult struct {
	sheet       sheetPagination
	pages       []sheetPage
	remaining   int
	top, bottom float64
}
