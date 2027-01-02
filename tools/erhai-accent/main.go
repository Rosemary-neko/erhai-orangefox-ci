// erhai-accent: apply a custom accent colour to the OrangeFox theme.
//
// Usage: erhai-accent -hex RRGGBB
//        erhai-accent -apply-saved
//        erhai-accent -clear
//
// It writes /sdcard/Fox/.theme/accent.xml (which is loaded after style.xml and
// therefore can override any theme variable) with the accent itself, its
// light/dark pair, and a few surface colours derived from it so the cards,
// settings background and keyboard follow the chosen colour.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	themeDir = "/sdcard/Fox/.theme"
	// template keeps the resource tints in sync with the stock accent file
	tplPath = "/twres/themes/sed/accent.xml"
)

type rgb struct{ r, g, b int }

func (c rgb) hex() string { return fmt.Sprintf("#%02X%02X%02X", c.r, c.g, c.b) }

func parseHex(s string) (rgb, bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "#"))
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return rgb{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return rgb{}, false
	}
	return rgb{int(v >> 16 & 255), int(v >> 8 & 255), int(v & 255)}, true
}

// mix blends a and b: t=0 -> a, t=1 -> b.
func mix(a, b rgb, t float64) rgb {
	f := func(x, y int) int {
		v := int(float64(x)*(1-t) + float64(y)*t + 0.5)
		if v < 0 {
			v = 0
		}
		if v > 255 {
			v = 255
		}
		return v
	}
	return rgb{f(a.r, b.r), f(a.g, b.g), f(a.b, b.b)}
}

var white = rgb{255, 255, 255}
var black = rgb{0, 0, 0}

func styleIsLight(extra string) bool {
	re := regexp.MustCompile(`<variable name="theme_style" value="([^"]*)"`)
	for _, p := range []string{extra, themeDir + "/style.xml", "/twres/themes/style.xml"} {
		if p == "" {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if m := re.FindSubmatch(b); m != nil {
			s := string(m[1])
			return s == "Light" || s == "Cream"
		}
	}
	return false
}

func main() {
	hexIn := flag.String("hex", "", "accent colour, RRGGBB or #RRGGBB")
	applySaved := flag.Bool("apply-saved", false, "re-apply the colour stored in <out>/custom_hex (no-op when absent)")
	clearSaved := flag.Bool("clear", false, "forget the stored custom hex so a preset accent is not overridden")
	tplPathFlag := flag.String("template", tplPath, "accent.xml template")
	outDir := flag.String("out", themeDir, "theme directory to write accent.xml into")
	styleFile := flag.String("style", "", "style.xml used to detect light/dark (default: theme dir)")
	flag.Parse()
	if *clearSaved {
		// A stock preset was picked: drop the stored custom hex so neither the
		// next apply nor a reboot brings the old colour back. Missing file is
		// fine - there is simply nothing to forget.
		path := filepath.Join(*outDir, "custom_hex")
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			fmt.Fprintln(os.Stderr, "erhai-accent: remove custom_hex:", err)
			os.Exit(1)
		}
		fmt.Println("erhai-accent: cleared custom_hex")
		return
	}
	savedHex := ""
	if *applySaved {
		b, err := os.ReadFile(filepath.Join(*outDir, "custom_hex"))
		if err != nil {
			// nothing stored: a stock theme colour is active, nothing to do
			return
		}
		savedHex = strings.TrimSpace(string(b))
		*hexIn = savedHex
		if savedHex == "" {
			return
		}
	}
	accent, ok := parseHex(*hexIn)
	if !ok {
		fmt.Fprintln(os.Stderr, "erhai-accent: invalid colour", *hexIn)
		os.Exit(2)
	}
	if !*applySaved {
		_ = os.MkdirAll(*outDir, 0755)
		_ = os.WriteFile(filepath.Join(*outDir, "custom_hex"), []byte(accent.hex()+"\n"), 0644)
	}

	light := accent
	dark := mix(accent, white, 0.35)
	isLight := styleIsLight(*styleFile)

	// Surfaces derived from the accent: subtle tint over white (light themes)
	// or over black (dark themes) so the settings background, cards and the
	// on-screen keyboard all shift with the custom colour.
	var background, cards, kb, kbHl, kbKey rgb
	if isLight {
		background = mix(accent, white, 0.90)
		cards = mix(accent, white, 0.95)
		kb = mix(accent, white, 0.90)
		kbHl = mix(accent, white, 0.72)
		kbKey = mix(accent, white, 0.98)
	} else {
		background = mix(accent, black, 0.90)
		cards = mix(accent, black, 0.86)
		kb = mix(accent, black, 0.84)
		kbHl = mix(accent, black, 0.66)
		kbKey = mix(accent, black, 0.78)
	}

	tpl, err := os.ReadFile(*tplPathFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, "erhai-accent: read template:", err)
		os.Exit(1)
	}
	acc := string(tpl)
	acc = strings.ReplaceAll(acc, "#ACCENT_NAME#", "Custom")
	acc = strings.ReplaceAll(acc, "#COLOR_LIGHT#", light.hex())
	acc = strings.ReplaceAll(acc, "#COLOR_DARK#", dark.hex())
	acc = strings.ReplaceAll(acc, "#COLOR#", dark.hex())

	extra := fmt.Sprintf(`		<variable name="accent" value="%s"/>
		<variable name="theme_accent" value="Custom"/>
		<variable name="theme_accent_light" value="%s"/>
		<variable name="theme_accent_dark" value="%s"/>
		<variable name="background" value="%s"/>
		<variable name="cards_bg" value="%sE0"/>
		<variable name="keyboard_bg" value="%s"/>
		<variable name="keyboard_hl" value="%s66"/>
		<variable name="keyboard_key" value="%s"/>
`,
		accent.hex(), light.hex(), dark.hex(),
		background.hex(), cards.hex(), kb.hex(), kbHl.hex(), kbKey.hex())
	// Drop the template's accent/theme_accent block; the extended block below
	// carries those variables plus the derived surface colours.
	acc = regexp.MustCompile(`\s*<variable name="accent" value="[^"]*"/>`).ReplaceAllString(acc, "")
	acc = regexp.MustCompile(`\s*<variable name="theme_accent_light" value="[^"]*"/>`).ReplaceAllString(acc, "")
	acc = regexp.MustCompile(`\s*<variable name="theme_accent_dark" value="[^"]*"/>`).ReplaceAllString(acc, "")
	acc = regexp.MustCompile(`\s*<variable name="theme_accent" value="[^"]*"/>`).ReplaceAllString(acc, "")
	acc = strings.Replace(acc, "</variables>", extra+"\t</variables>", 1)

	if err := os.MkdirAll(*outDir, 0755); err != nil {
		fmt.Fprintln(os.Stderr, "erhai-accent: mkdir:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(filepath.Join(*outDir, "accent.xml"), []byte(acc), 0644); err != nil {
		fmt.Fprintln(os.Stderr, "erhai-accent: write:", err)
		os.Exit(1)
	}
	fmt.Printf("erhai-accent: %s light %s dark %s style-light=%v\n",
		accent.hex(), light.hex(), dark.hex(), isLight)
}
