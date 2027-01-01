//go:build js && wasm

package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"syscall/js"

	"github.com/hanxi/docconvert"
	"github.com/hanxi/docconvert/internal/officefont"
)

// The worker supplies fonts once and terminates after converting the document.
type fontSet map[string][]byte

var documentFonts, substituteFonts fontSet

func officeFontPlan(_ js.Value, args []js.Value) any {
	if len(args) < 2 || len(args) > 3 || !isByteArray(args[0]) || args[1].Type() != js.TypeString ||
		len(args) == 3 && args[2].Type() != js.TypeString {
		return map[string]any{"error": "expected Office input bytes, format and optional password"}
	}
	size := args[0].Length()
	if size < 1 || size > 64<<20 {
		return map[string]any{"error": "Office input exceeds size limit"}
	}
	opts := docconvert.OfficeOptions{Format: args[1].String()}
	if len(args) == 3 {
		opts.ODF.Password = []byte(args[2].String())
		defer clear(opts.ODF.Password)
	}
	source := make([]byte, size)
	js.CopyBytesToGo(source, args[0])
	names, err := docconvert.OfficeFontNames(context.Background(), source, opts)
	if errors.Is(err, docconvert.ErrODFPassword) {
		return map[string]any{"error": err.Error(), "code": "ODF_PASSWORD"}
	}
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	families := make([]any, 0, len(names))
	substitutes := make([]any, 0, 2)
	seen := make(map[string]bool)
	for _, name := range names {
		families = append(families, name)
		if substitute := docconvert.OfficeFontSubstitute(name); substitute != "" && !seen[substitute] {
			substitutes = append(substitutes, substitute)
			seen[substitute] = true
		}
	}
	return map[string]any{"families": families, "substitutes": substitutes}
}

// User-supplied fonts and bundled substitutes have separate lookup rules.
func registerOfficeFonts(_ js.Value, args []js.Value) any {
	if len(args) != 2 {
		return map[string]any{"error": "expected Office font files"}
	}
	sets := [2]fontSet{make(fontSet), make(fontSet)}
	remaining := docconvert.MaxOfficeFontBytes
	for index, fontList := range args {
		if !fontList.InstanceOf(js.Global().Get("Array")) {
			return map[string]any{"error": "expected an array of Office font files"}
		}
		for i := 0; i < fontList.Length(); i++ {
			input := fontList.Index(i)
			if !isByteArray(input) || input.Length() == 0 || input.Length() > remaining {
				return map[string]any{"error": "Office font files exceed the browser size limit"}
			}
			data := make([]byte, input.Length())
			remaining -= js.CopyBytesToGo(data, input)
			names, style, err := docconvert.OfficeFontMetadata(data)
			if err != nil {
				return map[string]any{"error": err.Error()}
			}
			for _, name := range names {
				key := name + "\x00" + style
				if _, exists := sets[index][key]; !exists {
					sets[index][key] = data
				}
			}
		}
	}
	documentFonts, substituteFonts = sets[0], sets[1]
	return nil
}

func (fonts fontSet) families() []string {
	names := make([]string, 0, len(fonts))
	for key := range fonts {
		name, _, _ := strings.Cut(key, "\x00")
		names = append(names, name)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func (fonts fontSet) resolve(name, style string) []byte {
	if face := fonts[name+"\x00"+style]; len(face) != 0 {
		return face
	}
	return fonts[name+"\x00Regular"]
}

// A worker with a font loader can suspend conversion while the font is
// fetched. Return to the JS event loop before waiting for the response.
// Standalone WASM users may omit the optional bold font loader.
func officeTask(run func(docconvert.OfficeFontResolver, []js.Value) any) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) any {
		load := js.Global().Get("cupsWebLoadCJKBold")
		if load.Type() != js.TypeFunction {
			return run(substituteFonts.resolve, args)
		}
		executor := js.FuncOf(func(_ js.Value, callbacks []js.Value) any {
			done := callbacks[0]
			go func() {
				missingBold := false
				bold := sync.OnceValue(func() []byte {
					data := fetchCJKBold(load)
					missingBold = len(data) == 0
					return data
				})
				resolve := func(name, style string) []byte {
					if name == "notosanssc" && style == "Bold" {
						return bold()
					}
					return substituteFonts.resolve(name, style)
				}
				result := run(resolve, args)
				if output, ok := result.(map[string]any); ok && missingBold && output["error"] == nil {
					output["layoutChanged"] = true
				}
				done.Invoke(result)
			}()
			return nil
		})
		defer executor.Release()
		return js.Global().Get("Promise").New(executor)
	})
}

func fetchCJKBold(load js.Value) []byte {
	result := make(chan js.Value, 1)
	callback := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) == 1 {
			result <- args[0]
		} else {
			result <- js.Null()
		}
		return nil
	})
	defer callback.Release()
	load.Invoke(callback)
	value := <-result
	if !isByteArray(value) || value.Length() > officefont.MaxSize {
		return nil
	}
	data := make([]byte, value.Length())
	js.CopyBytesToGo(data, value)
	return officefont.Unpack(data)
}

func officeConverter(font []byte, resolve docconvert.OfficeFontResolver) *docconvert.OfficeConverter {
	return docconvert.NewOfficeConverterWithFallbackFontPath(font, "/cups-web-office.ttf", "/cups-web-fallback.ttf").
		WithOfficeFonts(documentFonts.resolve).WithOfficeSubstitutes(resolve)
}
