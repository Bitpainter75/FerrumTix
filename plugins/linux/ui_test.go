package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Das zusammengesetzte Modul muss gültiges JavaScript sein und alles enthalten, was plugin.js erwartet.
func TestUIModule(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "plugin.mjs"), uiModule(), 0o600)
	os.WriteFile(filepath.Join(dir, "run.mjs"), []byte(`
import fs from 'node:fs'
const src = fs.readFileSync(process.argv[2], 'utf8') + '\nexport { loadTerminal, loadFit, terminalCSS }\n'
globalThis.HTMLElement = class {}
globalThis.customElements = { define() {}, get() {} }
const m = await import('data:text/javascript;base64,' + Buffer.from(src).toString('base64'))
if (typeof m.loadFit() !== 'function' || !m.terminalCSS.includes('.xterm')) throw new Error('incomplete')
if (typeof m.loadTerminal() !== 'function') throw new Error('no terminal')
`), 0o600)
	if out, err := exec.Command(node, filepath.Join(dir, "run.mjs"), filepath.Join(dir, "plugin.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%.800s", err, out)
	}
}
