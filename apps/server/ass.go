package main

import (
	"fmt"
	"strings"
)

func compileASS(item project) string {
	width, height := item.Media.Width, item.Media.Height
	if width == 0 || height == 0 {
		width, height = 1920, 1080
	}
	var ass strings.Builder
	fmt.Fprintf(&ass, "[Script Info]\nScriptType: v4.00+\nPlayResX: %d\nPlayResY: %d\nWrapStyle: 0\nScaledBorderAndShadow: yes\n\n", width, height)
	ass.WriteString("[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")
	fmt.Fprintf(&ass, "Style: Target,Microsoft YaHei,%d,&H00FFFFFF,&H00FFFFFF,&H00000000,&H80000000,0,0,0,0,100,100,0,0,1,2,0,2,%d,%d,0,1\n", item.Style.TargetSize, width/20, width/20)
	ass.WriteString("\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")
	anchor := height * item.Style.BottomAnchor / 100
	for _, cue := range item.Cues {
		start, end := (cue.DisplayStart+5)/10, (cue.DisplayEnd+5)/10
		if start >= end {
			continue
		}
		source, target := assText(cue.Source), assText(cue.Target)
		if source == "" && target == "" {
			continue
		}
		if target != "" && source != "" {
			target += `\N`
		}
		if source != "" {
			target += fmt.Sprintf(`{\fnYu Gothic\fs%d}%s`, item.Style.SourceSize, source)
		}
		name := strings.NewReplacer(",", "，", "\n", " ", "\r", " ").Replace(cue.Speaker)
		fmt.Fprintf(&ass, "Dialogue: 0,%s,%s,Target,%s,0,0,0,,{\\pos(%d,%d)}%s\n",
			assTime(start), assTime(end), name, width/2, anchor, target)
	}
	return ass.String()
}

func assText(text string) string {
	replacer := strings.NewReplacer(`\`, "＼", "{", "｛", "}", "｝", "\r\n", `\N`, "\r", `\N`, "\n", `\N`)
	return replacer.Replace(strings.TrimSpace(text))
}

func assTime(centiseconds int64) string {
	return fmt.Sprintf("%d:%02d:%02d.%02d", centiseconds/360000, centiseconds/6000%60, centiseconds/100%60, centiseconds%100)
}
