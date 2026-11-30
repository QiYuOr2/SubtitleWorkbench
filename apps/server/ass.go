package main

import (
	"cmp"
	"fmt"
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
	sourceColor := hexToASSColor(item.Style.SourceColor)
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
	boxPad := max(8, item.Style.TargetSize/5)
	fmt.Fprintf(&ass, "Style: Box,%s,%d,&HFF000000,&HFF000000,%s,&HFF000000,%d,0,0,0,100,100,0,0,3,%d,0,2,%d,%d,0,1\n",
		targetFont, item.Style.TargetSize, backColor, targetBoldFlag, boxPad, marginX, marginX)
	fmt.Fprintf(&ass, "Style: Target,%s,%d,%s,&H00FFFFFF,&H00000000,&H00000000,%d,0,0,0,100,100,0,0,1,%d,0,2,%d,%d,0,1\n",
		targetFont, item.Style.TargetSize, targetColor, targetBoldFlag, item.Style.OutlineWidth, marginX, marginX)
	ass.WriteString("\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")
	speakerByKey := make(map[string]speakerProfile, len(item.Speakers))
	for _, sp := range item.Speakers {
		speakerByKey[sp.ID] = sp
	}
	anchor := height * item.Style.BottomAnchor / 100
	for _, cue := range ordered {
		start, end := quantizeCentiseconds(cue.DisplayStart), quantizeCentiseconds(cue.DisplayEnd)
		if start >= end {
			continue
		}
		source := assText(cue.Source, item.Style.StripTrailingPeriod)
		target := assText(cue.Target, item.Style.StripTrailingPeriod)
		if source == "" && target == "" {
			continue
		}
		sp, hasProfile := speakerByKey[cue.Speaker]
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
		if item.Style.ShowSpeakerPrefix {
			if target != "" && zhSpeaker != "" {
				target = assText(zhSpeaker, false) + "：" + target
			}
			if source != "" && jaSpeaker != "" {
				source = assText(jaSpeaker, false) + "：" + source
			}
		}
		cueTargetColor := targetColor
		if item.Style.UseSpeakerColor && hasProfile && isHexColor(sp.Color) {
			cueTargetColor = hexToASSColor(sp.Color)
		}
		sourcePart := ""
		if source != "" {
			sourcePart = fmt.Sprintf(`{\fn%s\fs%d\b%d\c%s}%s`, sourceFont, item.Style.SourceSize, item.Style.SourceWeight, sourceColor, source)
		}
		targetPart := target
		if targetPart != "" && (item.Style.Order == "ja-top" || cueTargetColor != targetColor) {
			targetPart = fmt.Sprintf(`{\fn%s\fs%d\b%d\c%s}%s`, targetFont, item.Style.TargetSize, item.Style.TargetWeight, cueTargetColor, target)
		}
		var text string
		switch {
		case targetPart != "" && sourcePart != "":
			if item.Style.Order == "ja-top" {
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
		if item.Style.ShowBox && item.Style.BoxOpacity > 0 {
			boxSourcePart := ""
			if source != "" {
				boxSourcePart = fmt.Sprintf(`{\fn%s\fs%d\b%d\1a&HFF&}%s`, sourceFont, item.Style.SourceSize, item.Style.SourceWeight, source)
			}
			boxTargetPart := ""
			if target != "" {
				boxTargetPart = fmt.Sprintf(`{\fn%s\fs%d\b%d\1a&HFF&}%s`, targetFont, item.Style.TargetSize, item.Style.TargetWeight, target)
			}
			var boxText string
			switch {
			case boxTargetPart != "" && boxSourcePart != "":
				if item.Style.Order == "ja-top" {
					boxText = boxSourcePart + `\N` + boxTargetPart
				} else {
					boxText = boxTargetPart + `\N` + boxSourcePart
				}
			case boxTargetPart != "":
				boxText = boxTargetPart
			default:
				boxText = boxSourcePart
			}
			fmt.Fprintf(&ass, "Dialogue: 0,%s,%s,Box,%s,0,0,0,,{\\pos(%d,%d)}%s\n",
				assTime(start), assTime(end), name, width/2, anchor, boxText)
		}
		fmt.Fprintf(&ass, "Dialogue: 1,%s,%s,Target,%s,0,0,0,,{\\pos(%d,%d)}%s\n",
			assTime(start), assTime(end), name, width/2, anchor, text)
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
