package styles

import (
	"strings"

	"charm.land/lipgloss/v2"
)

const (
	barWidth   = 16
	SparkWidth = 40
)

var sparks = []rune("▁▂▃▄▅▆▇█")

func level(share float64) lipgloss.Style {
	switch {
	case share >= 0.9:
		return Error
	case share >= 0.7:
		return Warning
	}

	return Success
}

func Bar(share float64) string {
	share = min(max(share, 0), 1)
	filled := int(share*barWidth + 0.5)

	return level(share).Render(strings.Repeat("■", filled)) + Border.Render(strings.Repeat("·", barWidth-filled))
}

func Spark(shares []float64) string {
	shares = shares[max(0, len(shares)-SparkWidth):]

	var graph strings.Builder
	for _, share := range shares {
		share = min(max(share, 0), 1)
		graph.WriteString(level(share).Render(string(sparks[int(share*float64(len(sparks)-1)+0.5)])))
	}

	return graph.String() + strings.Repeat(" ", SparkWidth-len(shares))
}

func Dot(style lipgloss.Style, text string) string {
	return style.Render("●") + " " + text
}
