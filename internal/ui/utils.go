package ui

import "fmt"

type UnitStyle int64

const (
	Binary  UnitStyle = 1024
	Decimal UnitStyle = 1000
)

const units = "KMGTPE"

func PrettyBytes(n int64, style UnitStyle) string {
	unit := int64(style)
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for n/div >= unit {
		div *= unit
		exp++
	}
	if style == Binary {
		return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), units[exp])
	} else {
		return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), units[exp])
	}
}
