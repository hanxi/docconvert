//go:build js && wasm && minimal_fonts

package main

import "syscall/js"

func registerStyleFonts() { js.Global().Set("cupsWebMinimalFonts", true) }
