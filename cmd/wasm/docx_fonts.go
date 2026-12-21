//go:build js && wasm

package main

import (
	"bytes"
	"syscall/js"

	"github.com/hanxi/docconvert"
)

// The worker supplies fonts once and terminates after converting the document.
var documentFonts map[string][]byte

func docxFontPlan(_ js.Value, args []js.Value) any {
	if len(args) != 1 || !isByteArray(args[0]) {
		return map[string]any{"error": "expected DOCX input bytes"}
	}
	size := args[0].Length()
	if size < 1 || size > 64<<20 {
		return map[string]any{"error": "DOCX input exceeds size limit"}
	}
	source := make([]byte, size)
	js.CopyBytesToGo(source, args[0])
	names, err := docconvert.DOCXFontNames(bytes.NewReader(source), int64(size))
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	families := make([]any, 0, len(names))
	substitutes := make([]any, 0, 2)
	seen := make(map[string]bool)
	for _, name := range names {
		families = append(families, name)
		if substitute := docconvert.DOCXSubstitute(name); substitute != "" && !seen[substitute] {
			substitutes = append(substitutes, substitute)
			seen[substitute] = true
		}
	}
	return map[string]any{"families": families, "substitutes": substitutes}
}

func registerDOCXFonts(_ js.Value, args []js.Value) any {
	if len(args) != 1 || !args[0].InstanceOf(js.Global().Get("Array")) {
		return map[string]any{"error": "expected DOCX font files"}
	}
	fontList := args[0]
	documentFonts = make(map[string][]byte)
	remaining := docconvert.MaxDOCXFontBytes
	for i := 0; i < fontList.Length(); i++ {
		input := fontList.Index(i)
		if !isByteArray(input) || input.Length() == 0 || input.Length() > remaining {
			return map[string]any{"error": "DOCX font files exceed the browser size limit"}
		}
		data := make([]byte, input.Length())
		remaining -= js.CopyBytesToGo(data, input)
		names, style, err := docconvert.DOCXFontMetadata(data)
		if err != nil {
			return map[string]any{"error": err.Error()}
		}
		for _, name := range names {
			key := name + "\x00" + style
			if _, exists := documentFonts[key]; !exists {
				documentFonts[key] = data
			}
		}
	}
	return nil
}

func resolveDOCXFont(name, style string) []byte {
	if face := documentFonts[name+"\x00"+style]; len(face) != 0 {
		return face
	}
	return documentFonts[name+"\x00Regular"]
}
