//go:build !js

package main

import "errors"

// pickedFile is a file chosen in the browser's file picker (web_js.go).
type pickedFile struct {
	Name string
	Data []byte
}

func browserDownload(string, string, []byte) error {
	return errors.New("browser download is only available on the web")
}

func browserPickFiles(string, bool, func([]pickedFile)) {}

func browserSetFavicon([]byte) {}

func browserOnHide(func()) {}
