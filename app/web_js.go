//go:build js

package main

import (
	"encoding/base64"
	"syscall/js"
)

// pickedFile is a file chosen by the user in the browser's file picker.
type pickedFile struct {
	Name string
	Data []byte
}

// browserDownload hands data to the browser to download as filename.
func browserDownload(filename, mime string, data []byte) error {
	arr := js.Global().Get("Uint8Array").New(len(data))
	if len(data) > 0 {
		js.CopyBytesToJS(arr, data)
	}
	blob := js.Global().Get("Blob").New([]any{arr}, map[string]any{"type": mime})
	urlObj := js.Global().Get("URL")
	href := urlObj.Call("createObjectURL", blob)
	doc := js.Global().Get("document")
	a := doc.Call("createElement", "a")
	a.Set("href", href)
	a.Set("download", filename)
	a.Get("style").Set("display", "none")
	body := doc.Get("body")
	body.Call("appendChild", a)
	a.Call("click")
	body.Call("removeChild", a)
	var revoke js.Func
	revoke = js.FuncOf(func(js.Value, []js.Value) any {
		urlObj.Call("revokeObjectURL", href)
		revoke.Release()
		return nil
	})
	js.Global().Call("setTimeout", revoke, 3000)
	return nil
}

// browserPickFiles opens the browser's file picker and calls done with the files chosen.
func browserPickFiles(accept string, multiple bool, done func([]pickedFile)) {
	doc := js.Global().Get("document")
	input := doc.Call("createElement", "input")
	input.Set("type", "file")
	if accept != "" {
		input.Set("accept", accept)
	}
	if multiple {
		input.Set("multiple", true)
	}
	input.Get("style").Set("display", "none")
	var onChange js.Func
	onChange = js.FuncOf(func(js.Value, []js.Value) any {
		onChange.Release()
		input.Call("remove")
		list := input.Get("files")
		n := list.Length()
		if n == 0 {
			return nil
		}
		names := make([]string, n)
		reads := make([]any, n)
		for i := range n {
			f := list.Index(i)
			names[i] = f.Get("name").String()
			reads[i] = f.Call("arrayBuffer")
		}
		var settled js.Func
		settled = js.FuncOf(func(_ js.Value, args []js.Value) any {
			settled.Release()
			results := args[0]
			var out []pickedFile
			for i, name := range names {
				r := results.Index(i)
				if r.Get("status").String() != "fulfilled" {
					continue
				}
				buf := js.Global().Get("Uint8Array").New(r.Get("value"))
				b := make([]byte, buf.Length())
				if len(b) > 0 {
					js.CopyBytesToGo(b, buf)
				}
				out = append(out, pickedFile{Name: name, Data: b})
			}
			if len(out) > 0 {
				go done(out)
			}
			return nil
		})
		js.Global().Get("Promise").Call("allSettled", reads).Call("then", settled)
		return nil
	})
	input.Call("addEventListener", "change", onChange)
	doc.Get("body").Call("appendChild", input)
	input.Call("click")
}

// browserSetFavicon updates the page's tab icon with the PNG bytes of the chosen app icon look.
func browserSetFavicon(png []byte) {
	if len(png) == 0 {
		return
	}
	doc := js.Global().Get("document")
	link := doc.Call("querySelector", `link[rel="icon"]`)
	if link.IsNull() || link.IsUndefined() {
		link = doc.Call("createElement", "link")
		link.Set("rel", "icon")
		doc.Get("head").Call("appendChild", link)
	}
	link.Set("href", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(png))
}

// browserOnHide runs fn whenever the browser tab is hidden or unloaded, so pending edits reach IndexedDB immediately.
func browserOnHide(fn func()) {
	cb := js.FuncOf(func(js.Value, []js.Value) any {
		if js.Global().Get("document").Get("hidden").Bool() {
			fn()
		}
		return nil
	})
	hide := js.FuncOf(func(js.Value, []js.Value) any {
		fn()
		return nil
	})
	js.Global().Get("document").Call("addEventListener", "visibilitychange", cb)
	js.Global().Call("addEventListener", "pagehide", hide)
}
