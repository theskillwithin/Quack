package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/math/fixed"
)

func TestSystemFontOrder(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("QUACK_FONT", firaCodePath)
	t.Setenv("QC_FONT", dejavuMonoPath)
	for _, pair := range [][2]string{{dejavuMonoPath, dejavuMonoPath}, {"", firaCodePath}} {
		f, err := editorFonts(pair[0])
		must(t, err)
		if f.path != pair[1] || !f.sans.ok() || !f.strong.ok() {
			t.Fatal("font preference", pair, f.path)
		}
	}
	bad := fixture(t, "broken.ttf", "invalid")
	t.Setenv("QUACK_FONT", bad)
	f, err := editorFonts(filepath.Join(dir, "missing.ttf"))
	must(t, err)
	if f, _ := fontInstance("sans-serif"); f.ok() {
		t.Fatal("found an interface font without fc-match")
	}
	if f.path != dejavuMonoPath {
		t.Fatal("legacy QC_FONT ignored", f.path)
	}
	if _, err := loadFonts(bad, dejavuSansPath); err == nil || !strings.Contains(err.Error(), "QUACK_FONT") {
		t.Fatal("missing mono guidance", err)
	}
	for _, f := range installedFonts("") {
		if f.path == builtInMono {
			t.Fatal("uninstalled font in picker")
		}
	}
}

func TestLegacyFont(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	p := defaults()
	p.FontFile = builtInMono
	must(t, p.save())
	for _, family := range []string{"", "DejaVu Sans Mono", "Go Mono"} {
		want := ""
		if family != "" {
			script := "#!/bin/sh\nprintf '%s\\t%s' '" + family + "' '" + dejavuMonoPath + "'\n"
			must(t, os.WriteFile(filepath.Join(dir, "fc-match"), []byte(script), 0700))
			f, err := loadFonts("")
			must(t, err)
			if f.path != dejavuMonoPath {
				t.Fatal("monospace fallback", f.path)
			}
		}
		if family == "Go Mono" {
			want = dejavuMonoPath
		}
		got, err := loadPreferences()
		must(t, err)
		if got.FontFile != want {
			t.Fatal("legacy font", family, got.FontFile)
		}
	}
}

func TestInvalidLiveFont(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := scrollApp()
	a.settings = &settingsPage{}
	a.win = &window{pixelScale: 1.5}
	a.fonts()
	before := a.code.Face
	p := a.prefs
	p.FontFile = fixture(t, "bad.ttf", "no font")
	a.applyPreferences(p, false)
	if a.code.Face != before || a.settings.problem == "" || a.prefs.FontFile != "" {
		t.Fatal("lost valid font")
	}
	path, err := settingsPath()
	must(t, err)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("persisted invalid choice")
	}
}

func TestDesktopInterfaceFont(t *testing.T) {
	if nativeFontDirs() != nil {
		t.Skip("uses the native interface font")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	script := func(name, body string) {
		must(t, os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0700))
	}
	// Fontconfig answers every query, so only the family says whether it matched.
	script("fc-match", `case "$3" in
"DejaVu Sans") printf 'DejaVu Sans\t0\t`+dejavuSansPath+`' ;;
"DejaVu Sans:weight=semibold") printf 'DejaVu Sans\t0\t`+dejavuBoldPath+`' ;;
*) printf 'DejaVu Sans Mono\t0\t`+dejavuMonoPath+`' ;;
esac
`)
	for _, setting := range []string{"DejaVu Sans 11", "DejaVu Sans Medium 10.5", "DejaVu Sans, 12"} {
		script("gsettings", "echo \"'"+setting+"'\"\n")
		sans, strong := interfaceFonts()
		if sans.native != openLabelFont(dejavuSansPath, 0) || strong.native != openLabelFont(dejavuBoldPath, 0) {
			t.Fatalf("%s: %+v %+v", setting, sans, strong)
		}
	}
	for _, setting := range []string{"'Missing Family 11'", "''", "No such schema"} {
		script("gsettings", "echo \""+setting+"\"\n")
		if sans, strong := interfaceFonts(); sans.native != nil || sans.outline == nil || strong.outline == nil {
			t.Fatalf("substituted font for %s: %+v %+v", setting, sans, strong)
		}
	}
}

func TestLabelFace(t *testing.T) {
	f := openLabelFont(dejavuSansPath, 0)
	if f == nil || f.adjust >= 1 || f.adjust < 0.9 {
		t.Fatalf("interface font %+v", f)
	}
	f = &labelFont{f.face, 1}
	native, large := f.sized(16), f.sized(48)
	defer native.Close()
	defer large.Close()
	outline := newFace(readFont(dejavuSansPath), 16)
	defer outline.Close()
	if n, o := native.Metrics(), outline.Metrics(); n.Ascent.Round() != o.Ascent.Round() || n.Descent.Round() != o.Descent.Round() {
		t.Fatal("line metrics", n, o)
	}
	for _, r := range "Quack g_é" {
		// Sizes share one face, so each call must select its own.
		large.GlyphAdvance(r)
		n, ok := native.GlyphAdvance(r)
		o, _ := outline.GlyphAdvance(r)
		if d := (n - o).Round(); !ok || d < -1 || d > 1 {
			t.Fatalf("%q advance %v, want about %v", r, n, o)
		}
		at, mask, _, advance, ok := native.Glyph(fixed.P(3, 20), r)
		if !ok || advance != n || at.Size() != mask.Bounds().Size() || r == 'Q' && at.Max.Y > 25 {
			t.Fatalf("%q glyph %v %v", r, at, advance)
		}
	}
	if _, _, _, _, ok := native.Glyph(fixed.Point26_6{}, '\U0010fffd'); ok {
		t.Fatal("drew a glyph the font lacks")
	}
	if openLabelFont(filepath.Join(t.TempDir(), "missing.ttf"), 0) != nil {
		t.Fatal("opened a missing font")
	}
}

func TestFontLookupsRunTogether(t *testing.T) {
	// A missing code font must still wait for the interface lookup, which
	// shares its opened faces with later calls.
	t.Setenv("PATH", t.TempDir())
	if _, err := loadFonts(filepath.Join(t.TempDir(), "missing.ttf")); err == nil {
		t.Fatal("loaded a missing code font")
	}
	f, err := loadFonts(dejavuMonoPath)
	must(t, err)
	if f.sans.outline == nil || f.strong.outline == nil {
		t.Fatal("no interface font", f)
	}
}
