package markdown

import "testing"

func TestNumericCellKeepsUnitsAndRejectsProse(t *testing.T) {
	for _, text := range []string{"111.00", "888.00", "1.2", "1.23", "14,000", "-3", "$1.5k", "6,000 元", "1.89 秒", "9.6%", "28.4%", "12 ms", "3 kg"} {
		if filled, numeric := NumericCell(text); !filled || !numeric {
			t.Errorf("%q should stay numeric, filled=%v numeric=%v", text, filled, numeric)
		}
	}
	for _, text := range []string{"2 + 4", "3 + 3", "1、3、5 格", "2026-12-24", "1.2.3", "192.168.1.1", "404 Not Found", "1. 确认范围", "30.68 秒降到 21.96 秒", "100% 不可接受", "3-5 天", "88,000 元（不计入）", "9,000 元 + 调试费用", "符合", "Alpha"} {
		if _, numeric := NumericCell(text); numeric {
			t.Errorf("%q should not count as a numeric cell", text)
		}
	}
}

func TestNumericCellAndColumnRejectLineBreaks(t *testing.T) {
	for _, text := range []string{"10\n20", "100\n备注", "100\nnote", "100\r\n20", "100  \n元", "100\t\n\t元"} {
		if filled, numeric := NumericCell(text); !filled || numeric {
			t.Errorf("NumericCell(%q) = (%v, %v), want (true, false)", text, filled, numeric)
		}
		if NumericColumn([]string{"100", text}) {
			t.Errorf("NumericColumn with %q should be false", text)
		}
	}
}

func TestNumericCellTreatsPlaceholdersAsMissing(t *testing.T) {
	for _, text := range []string{"", "  ", "—", "–", "-", "N/A", "n/a", "待核", "待定", "未列", "未列金额"} {
		if filled, numeric := NumericCell(text); filled || !numeric {
			t.Errorf("%q should be a missing value, filled=%v numeric=%v", text, filled, numeric)
		}
	}
}

func TestNumericColumnNeedsOneNumberAndNoProse(t *testing.T) {
	cases := []struct {
		cells []string
		want  bool
	}{
		{[]string{"111.00", "888.00"}, true},
		{[]string{"1.2", "1.23", "待核", "—"}, true},
		{[]string{"待核", "—", ""}, false},
		{nil, false},
		{[]string{"111", "备注"}, false},
		{[]string{"第 111 号", "第 888 号"}, false},
	}
	for _, c := range cases {
		if got := NumericColumn(c.cells); got != c.want {
			t.Errorf("NumericColumn(%q) = %v, want %v", c.cells, got, c.want)
		}
	}
}
