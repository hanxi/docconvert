//go:build js && wasm && !minimal_fonts

package main

import (
	"syscall/js"

	"github.com/go-fonts/dejavu/dejavusansbold"
	"github.com/go-fonts/dejavu/dejavusansoblique"
)

func registerStyleFonts() { js.Global().Set("cupsWebDOCXStyleFonts", js.FuncOf(docxStyleFonts)) }

func docxStyleFonts(_ js.Value, _ []js.Value) any {
	bold := js.Global().Get("Uint8Array").New(len(dejavusansbold.TTF))
	js.CopyBytesToJS(bold, dejavusansbold.TTF)
	italic := js.Global().Get("Uint8Array").New(len(dejavusansoblique.TTF))
	js.CopyBytesToJS(italic, dejavusansoblique.TTF)
	return map[string]any{"bold": bold, "italic": italic}
}
