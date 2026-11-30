package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
)

func quantizeCentiseconds(ms int64) int64 {
	return (ms + 5) / 10
}

func hexToASSColor(hex string) string {
	if !isHexColor(hex) {
		return "&H00FFFFFF"
	}
	r, g, b := strings.ToUpper(hex[1:3]), strings.ToUpper(hex[3:5]), strings.ToUpper(hex[5:7])
	return fmt.Sprintf("&H00%s%s%s", b, g, r)
}

func opacityToASSAlpha(opacityPct int) string {
	clamped := min(100, max(0, opacityPct))
	alpha := (100 - clamped) * 255 / 100
	return fmt.Sprintf("%02X", alpha)
}

func cleanASSFont(name, fallback string) string {
	cleaned := strings.NewReplacer(",", " ", "\r", "", "\n", "", "{", "", "}", "", `\`, "").Replace(strings.TrimSpace(name))
	if cleaned == "" {
		return fallback
	}
	return cleaned
}

func estimateSegmentWidthPx(segment string, fontSize int) float64 {
	if fontSize <= 0 {
		fontSize = 36
	}
	var width float64
	for _, r := range segment {
		switch {
		case r == ' ':
			width += float64(fontSize) * 0.28
		case r <= 0x007F:
			width += float64(fontSize) * 0.46
		default:
			width += float64(fontSize) * 0.82
		}
	}
	return width
}

func estimateMaxLineWidthPx(assEscaped string, fontSize int) int {
	maxW := 0.0
	for _, seg := range strings.Split(assEscaped, `\N`) {
		if w := estimateSegmentWidthPx(seg, fontSize); w > maxW {
			maxW = w
		}
	}
	return int(math.Ceil(maxW))
}

func estimateLineCount(assEscaped string, usableWidthPx int, fontSize int) int {
	if usableWidthPx <= 0 {
		usableWidthPx = 1
	}
	lines := 0
	for _, seg := range strings.Split(assEscaped, `\N`) {
		w := estimateSegmentWidthPx(seg, fontSize)
		wrapped := int(math.Ceil(w / float64(usableWidthPx)))
		lines += max(1, wrapped)
	}
	return max(1, lines)
}

func compileASS(item project) string {
	normalizeProject(&item)
	width, height := item.Media.Width, item.Media.Height
	if width == 0 || height == 0 {
		width, height = 1920, 1080
	}
	marginX := width * item.Style.SafeMarginPct / 100
	targetFont := cleanASSFont(item.Style.TargetFont, "Microsoft YaHei")
	sourceFont := cleanASSFont(item.Style.SourceFont, "Yu Gothic")
	targetColor := hexToASSColor(item.Style.TargetColor)
	backColor := fmt.Sprintf("&H%s000000", opacityToASSAlpha(item.Style.BoxOpacity))

	ordered := slices.Clone(item.Cues)
	slices.SortFunc(ordered, func(a, b cue) int {
		if c := cmp.Compare(a.DisplayStart, b.DisplayStart); c != 0 {
			return c
		}
		if c := cmp.Compare(a.DisplayEnd, b.DisplayEnd); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})

	var ass strings.Builder
	fmt.Fprintf(&ass, "[Script Info]\nScriptType: v4.00+\nPlayResX: %d\nPlayResY: %d\nWrapStyle: 0\nScaledBorderAndShadow: yes\n\n", width, height)
	ass.WriteString("[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")
	targetBoldFlag := 0
	if item.Style.TargetWeight >= 600 {
		targetBoldFlag = -1
	}
	fmt.Fprintf(&ass, "Style: Box,%s,%d,%s,&H00FFFFFF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,0,0,2,0,0,0,1\n",
		targetFont, item.Style.TargetSize, backColor)
	fmt.Fprintf(&ass, "Style: Target,%s,%d,%s,&H00FFFFFF,&H00000000,&H00000000,%d,0,0,0,100,100,0,0,1,%d,0,2,%d,%d,0,1\n",
		targetFont, item.Style.TargetSize, targetColor, targetBoldFlag, item.Style.OutlineWidth, marginX, marginX)
	ass.WriteString("\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")
	speakerByKey := make(map[string]speakerProfile, len(item.Speakers))
	for _, sp := range item.Speakers {
		speakerByKey[sp.ID] = sp
	}
	for _, cue := range ordered {
		start, end := quantizeCentiseconds(cue.DisplayStart), quantizeCentiseconds(cue.DisplayEnd)
		if start >= end {
			continue
		}
		sp, hasProfile := speakerByKey[cue.Speaker]
		var spOverride *styleOverride
		if hasProfile {
			spOverride = sp.StyleOverride
		}
		eff := mergeStyle(item.Style, spOverride, cue.StyleOverride)
		anchor := height * eff.BottomAnchor / 100
		cueMarginX := width * eff.SafeMarginPct / 100
		cueTargetFont := cleanASSFont(eff.TargetFont, targetFont)
		cueSourceFont := cleanASSFont(eff.SourceFont, sourceFont)
		cueTargetColor := hexToASSColor(eff.TargetColor)
		cueSourceColor := hexToASSColor(eff.SourceColor)

		source := assText(cue.Source, eff.StripTrailingPeriod)
		target := assText(cue.Target, eff.StripTrailingPeriod)
		if source == "" && target == "" {
			continue
		}
		zhSpeaker := strings.TrimSpace(cue.Speaker)
		jaSpeaker := zhSpeaker
		if hasProfile {
			if strings.TrimSpace(sp.ZhName) != "" {
				zhSpeaker = strings.TrimSpace(sp.ZhName)
			}
			if strings.TrimSpace(sp.JaName) != "" {
				jaSpeaker = strings.TrimSpace(sp.JaName)
			} else {
				jaSpeaker = zhSpeaker
			}
		}
		if eff.ShowSpeakerPrefix {
			if target != "" && zhSpeaker != "" {
				target = assText(zhSpeaker, false) + "：" + target
			}
			if source != "" && jaSpeaker != "" {
				source = assText(jaSpeaker, false) + "：" + source
			}
		}
		if eff.UseSpeakerColor && hasProfile && isHexColor(sp.Color) && (cue.StyleOverride == nil || cue.StyleOverride.TargetColor == nil) {
			cueTargetColor = hexToASSColor(sp.Color)
		}
		sourcePart := ""
		if source != "" {
			sourcePart = fmt.Sprintf(`{\fn%s\fs%d\b%d\c%s\bord%d}%s`, cueSourceFont, eff.SourceSize, eff.SourceWeight, cueSourceColor, eff.OutlineWidth, source)
		}
		targetPart := target
		if targetPart != "" && (eff.Order == "ja-top" || cueTargetColor != targetColor || cueTargetFont != targetFont || eff.TargetSize != item.Style.TargetSize || eff.TargetWeight != item.Style.TargetWeight || eff.OutlineWidth != item.Style.OutlineWidth) {
			targetPart = fmt.Sprintf(`{\fn%s\fs%d\b%d\c%s\bord%d}%s`, cueTargetFont, eff.TargetSize, eff.TargetWeight, cueTargetColor, eff.OutlineWidth, target)
		}
		var text string
		switch {
		case targetPart != "" && sourcePart != "":
			if eff.Order == "ja-top" {
				text = sourcePart + `\N` + targetPart
			} else {
				text = targetPart + `\N` + sourcePart
			}
		case targetPart != "":
			text = targetPart
		default:
			text = sourcePart
		}
		name := strings.NewReplacer(",", "，", "\n", " ", "\r", " ").Replace(zhSpeaker)
		textAnchor := anchor
		if eff.ShowBox && eff.BoxOpacity > 0 {
			cueBoxAlpha := opacityToASSAlpha(eff.BoxOpacity)
			maxBoxW := max(120, width-2*cueMarginX)
			boxW := maxBoxW
			if eff.BoxMode == "fit" {
				padX := max(22, max(eff.TargetSize, eff.SourceSize)*45/100)
				maxLinePx := 0
				if target != "" {
					maxLinePx = max(maxLinePx, estimateMaxLineWidthPx(target, eff.TargetSize))
				}
				if source != "" {
					maxLinePx = max(maxLinePx, estimateMaxLineWidthPx(source, eff.SourceSize))
				}
				boxW = min(maxBoxW, max(100, maxLinePx+2*padX))
			}
			padY := max(10, max(eff.TargetSize, eff.SourceSize)/5)
			textH := 0
			if target != "" {
				textH += estimateLineCount(target, boxW-32, eff.TargetSize) * int(float64(eff.TargetSize)*0.96)
			}
			if source != "" {
				textH += estimateLineCount(source, boxW-32, eff.SourceSize) * int(float64(eff.SourceSize)*0.96)
			}
			boxH := max(36, textH+2*padY)
			textAnchor = max(boxH/2, anchor-padY)
			fmt.Fprintf(&ass, "Dialogue: 0,%s,%s,Box,%s,0,0,0,,{\\an2\\pos(%d,%d)\\bord0\\shad0\\1c&H000000&\\1a&H%s&\\p1}m 0 0 l %d 0 %d %d 0 %d{\\p0}\n",
				assTime(start), assTime(end), name, width/2, anchor, cueBoxAlpha, boxW, boxW, boxH, boxH)
		}
		fmt.Fprintf(&ass, "Dialogue: 1,%s,%s,Target,%s,%d,%d,0,,{\\an2\\pos(%d,%d)}%s\n",
			assTime(start), assTime(end), name, cueMarginX, cueMarginX, width/2, textAnchor, text)
	}
	return ass.String()
}

func assText(text string, stripTrailingPeriod bool) string {
	trimmed := strings.TrimSpace(text)
	if stripTrailingPeriod {
		trimmed = strings.TrimSuffix(trimmed, "。")
	}
	replacer := strings.NewReplacer(`\`, "＼", "{", "｛", "}", "｝", "\r\n", `\N`, "\r", `\N`, "\n", `\N`)
	return replacer.Replace(trimmed)
}

func assTime(centiseconds int64) string {
	return fmt.Sprintf("%d:%02d:%02d.%02d", centiseconds/360000, centiseconds/6000%60, centiseconds/100%60, centiseconds%100)
}
