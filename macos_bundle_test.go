package spellcast

import (
	"bytes"
	"encoding/xml"
	"errors"
	"image/png"
	"io"
	"os"
	"strings"
	"testing"
)

// readPlist returns the top-level entries of a property list. The value of
// <true/> is "true".
func readPlist(t *testing.T, path string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	entries := map[string]string{}
	depth, key := 0, ""
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return entries
		}
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		switch e := tok.(type) {
		case xml.EndElement:
			depth--
		case xml.StartElement:
			depth++
			if depth != 3 { // plist > dict > entry
				continue
			}
			if e.Name.Local == "dict" {
				key = ""
				continue
			}
			var text string
			if err := dec.DecodeElement(&text, &e); err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			depth--
			switch e.Name.Local {
			case "key":
				key = text
			case "true", "false":
				entries[key] = e.Name.Local
			default:
				entries[key] = text
			}
		}
	}
}

// The bundle ID must never change: the permissions of the users depend on it.
func TestMacBundleInfo(t *testing.T) {
	for path, id := range map[string]string{
		"build/darwin/Info.plist":     "com.haraig.spellcast",
		"build/darwin/Info.dev.plist": "com.haraig.spellcast.dev",
	} {
		got := readPlist(t, path)
		for key, want := range map[string]string{
			"CFBundleIdentifier":       id,
			"CFBundleName":             "Spellcast",
			"CFBundleExecutable":       "spellcast",
			"CFBundleIconFile":         "icons",
			"LSMinimumSystemVersion":   "13.0",
			"LSUIElement":              "true", // no Dock icon
			"NSHumanReadableCopyright": "© 2026 Harald Aigner",
		} {
			if got[key] != want {
				t.Errorf("%s: %s = %q, want %q", path, key, got[key], want)
			}
		}
		for _, key := range []string{"CFBundleIconName", "CFBundleGetInfoString"} {
			if v, ok := got[key]; ok {
				t.Errorf("%s: %s = %q, want no such key", path, key, v)
			}
		}
	}
}

// The Go and C code must be built for the same minimum version as in Info.plist.
func TestMacMinimumVersionMatches(t *testing.T) {
	data, err := os.ReadFile("build/darwin/Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	min := readPlist(t, "build/darwin/Info.plist")["LSMinimumSystemVersion"]
	for _, want := range []string{
		`CGO_CFLAGS: "-mmacosx-version-min=` + min + `"`,
		`CGO_LDFLAGS: "-mmacosx-version-min=` + min + `"`,
		`MACOSX_DEPLOYMENT_TARGET: "` + min + `"`,
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("build/darwin/Taskfile.yml has no %s", want)
		}
	}
}

// macOS uses only the alpha channel of a template image and colors it itself.
func TestMacTrayIconIsATemplateImage(t *testing.T) {
	data, err := os.ReadFile("build/trayicon-mac.png")
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 44 || b.Dy() != 44 {
		t.Errorf("size = %v, want 44x44 (22 points on a Retina display)", b.Size())
	}
	visible := 0
	for y := range 44 {
		for x := range 44 {
			r, g, b, a := img.At(x, y).RGBA()
			if r|g|b != 0 {
				t.Fatalf("pixel %d,%d is not black", x, y)
			}
			if a > 0 {
				visible++
			}
		}
	}
	if visible == 0 || visible == 44*44 {
		t.Errorf("%d visible pixels, want a shape on a transparent background", visible)
	}
}
