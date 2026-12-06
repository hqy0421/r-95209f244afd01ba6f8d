package material

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
)

func safeText(value string) string {
	text := strings.TrimSpace(value)
	if strings.ContainsAny(text[:min(1, len(text))], "=+-@") ||
		strings.HasPrefix(value, "\t") || strings.HasPrefix(value, "\r") || strings.HasPrefix(value, "\n") {
		return "'" + value
	}
	return value
}

func formatted(number *float64) string {
	if number == nil {
		return ""
	}
	return fmt.Sprintf("%.3f", *number)
}

func Sheet(report Report) []byte {
	var buffer bytes.Buffer
	buffer.WriteString("\ufeff")
	out := csv.NewWriter(&buffer)
	out.UseCRLF = true
	_ = out.Write([]string{"织带数量", fmt.Sprint(report.Run), "手织宽 mm", fmt.Sprintf("%.3f", report.OnLoomWidthMM),
		"洗后宽 mm", fmt.Sprintf("%.3f", report.FinishedWidthMM), "洗后长 mm", fmt.Sprintf("%.3f", report.FinishedLengthMM)})
	_ = out.Write([]string{"纱色", "单条经数", "单条纬数", "各条经用量 m", "各条纬用量 m", "总用量 m", "克", "估价"})
	for _, row := range report.Materials {
		_ = out.Write([]string{safeText(row.Color), fmt.Sprint(row.Ends), fmt.Sprint(row.Picks),
			fmt.Sprintf("%.3f", row.WarpM), fmt.Sprintf("%.3f", row.WeftM), fmt.Sprintf("%.3f", row.TotalM),
			formatted(row.Grams), formatted(row.Price)})
	}
	out.Flush()
	return buffer.Bytes()
}
