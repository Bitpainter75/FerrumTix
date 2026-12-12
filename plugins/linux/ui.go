package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"regexp"
)

// Die Oberfläche ist ein einziges ES-Modul (nur dessen SHA-256 stimmt der Administrator zu). Das
// Terminal (xterm.js, MIT, unverändert unter ui/vendor) kommt deshalb mit hinein, als Funktionen, die
// erst laufen, wenn jemand ein Terminal öffnet.

//go:embed ui/plugin.js
var uiSource []byte

//go:embed ui/vendor/xterm.mjs
var xtermSource []byte

//go:embed ui/vendor/addon-fit.mjs
var fitSource []byte

//go:embed ui/vendor/xterm.css
var xtermCSS []byte

// Die Dateien enden mit genau einem export.
var lastExport = regexp.MustCompile(`export\{(\w+) as (\w+)\};?\s*$`)

// asFunction macht aus einem Modul mit einem export eine Funktion, die ihn zurückgibt.
func asFunction(name string, src []byte) []byte {
	m := lastExport.FindSubmatchIndex(src)
	if m == nil {
		panic("ui: no export in " + name)
	}
	return bytes.Join([][]byte{[]byte("\nfunction " + name + "() {\n"), src[:m[0]], []byte("\nreturn "), src[m[2]:m[3]], []byte("\n}\n")}, nil)
}

func uiModule() []byte {
	css, _ := json.Marshal(string(xtermCSS))
	return bytes.Join([][]byte{uiSource, asFunction("loadTerminal", xtermSource), asFunction("loadFit", fitSource),
		[]byte("const terminalCSS = "), css, []byte("\n")}, nil)
}
