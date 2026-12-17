package mermaid

import (
	"image/color"
	"math"
	"strconv"
	"strings"

	"golang.org/x/image/colornames"
)

type Style struct {
	Fill, Stroke, Text *color.NRGBA
	Width              float32
	Dash               []float32
}

func (s Style) with(next Style) Style {
	if next.Fill != nil {
		s.Fill = next.Fill
	}
	if next.Stroke != nil {
		s.Stroke = next.Stroke
	}
	if next.Text != nil {
		s.Text = next.Text
	}
	if next.Width != 0 {
		s.Width = next.Width
	}
	if next.Dash != nil {
		s.Dash = next.Dash
	}
	return s
}

func parseStyle(source string) (Style, Issue, string, bool) {
	var style Style
	if source == "" {
		return style, Invalid, "", false
	}
	for _, item := range styleProperties(source) {
		key, value, ok := strings.Cut(strings.TrimSpace(item), ":")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || value == "" {
			return Style{}, Invalid, key, false
		}
		switch key {
		case "fill", "stroke", "color":
			c, ok := styleColor(value)
			if !ok {
				return Style{}, Invalid, key, false
			}
			switch key {
			case "fill":
				style.Fill = &c
			case "stroke":
				style.Stroke = &c
			case "color":
				style.Text = &c
			}
		case "stroke-width":
			width, ok := styleLength(value, 12)
			if !ok {
				return Style{}, Invalid, key, false
			}
			style.Width = width
		case "stroke-dasharray":
			if value == "none" {
				style.Dash = []float32{}
				continue
			}
			values := strings.Fields(strings.ReplaceAll(value, "\\,", " "))
			if len(values) == 0 || len(values) > 8 {
				return Style{}, Invalid, key, false
			}
			style.Dash = make([]float32, 0, len(values))
			for _, text := range values {
				length, ok := styleLength(text, 100)
				if !ok {
					return Style{}, Invalid, key, false
				}
				style.Dash = append(style.Dash, length)
			}
			if len(style.Dash)%2 != 0 {
				style.Dash = append(style.Dash, style.Dash...)
			}
		default:
			return Style{}, Unsupported, key, false
		}
	}
	return style, Invalid, "", true
}

// CSS color functions and escaped commas in dash arrays can contain
// commas. A new property starts only outside such a value.
func styleProperties(source string) []string {
	var out []string
	begin, depth := 0, 0
	escaped := false
	for i, ch := range source {
		if escaped {
			escaped = false
			continue
		}
		switch ch {
		case 92:
			escaped = true
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, source[begin:i])
				begin = i + 1
			}
		}
	}
	return append(out, source[begin:])
}

func styleLength(text string, limit float64) (float32, bool) {
	n, err := strconv.ParseFloat(strings.TrimSuffix(text, "px"), 32)
	return float32(n), err == nil && !math.IsNaN(n) && n >= 0.5 && n <= limit
}

func styleColor(text string) (color.NRGBA, bool) {
	text = strings.ToLower(text)
	if hex, ok := strings.CutPrefix(text, "#"); ok {
		if len(hex) == 3 || len(hex) == 4 {
			var expanded strings.Builder
			for _, ch := range hex {
				expanded.WriteRune(ch)
				expanded.WriteRune(ch)
			}
			hex = expanded.String()
		}
		if len(hex) == 6 {
			hex += "ff"
		}
		if len(hex) != 8 {
			return color.NRGBA{}, false
		}
		n, err := strconv.ParseUint(hex, 16, 32)
		return color.NRGBA{R: byte(n >> 24), G: byte(n >> 16), B: byte(n >> 8), A: byte(n)}, err == nil
	}
	if name, args, ok := strings.Cut(text, "("); ok && (name == "rgb" || name == "rgba") {
		args, ok = strings.CutSuffix(args, ")")
		fields := strings.Split(args, ",")
		if !ok || (name == "rgb" && len(fields) != 3) || (name == "rgba" && len(fields) != 4) {
			return color.NRGBA{}, false
		}
		var channels [3]uint8
		for i := range channels {
			n, err := strconv.ParseUint(strings.TrimSpace(fields[i]), 10, 8)
			if err != nil {
				return color.NRGBA{}, false
			}
			channels[i] = uint8(n)
		}
		alpha := float64(1)
		if len(fields) == 4 {
			var err error
			alpha, err = strconv.ParseFloat(strings.TrimSpace(fields[3]), 32)
			if err != nil || math.IsNaN(alpha) || alpha < 0 || alpha > 1 {
				return color.NRGBA{}, false
			}
		}
		return color.NRGBA{R: channels[0], G: channels[1], B: channels[2], A: uint8(math.Round(alpha * 255))}, true
	}
	if text == "transparent" {
		return color.NRGBA{}, true
	}
	c, ok := colornames.Map[text]
	return color.NRGBA{R: c.R, G: c.G, B: c.B, A: c.A}, ok
}
