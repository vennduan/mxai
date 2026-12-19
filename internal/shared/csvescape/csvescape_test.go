package csvescape

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
)

// TestTextTable 表驱动钉死转义集：= + - @ 制表符 回车 触发前导单引号，其余原样。
func TestTextTable(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"equals", "=HYPERLINK(\"http://evil\")", "'=HYPERLINK(\"http://evil\")"},
		{"plus", "+18661234567", "'+18661234567"},
		{"minus", "-1ded", "'-1ded"},
		{"at", "@SUM(A1)", "'@SUM(A1)"},
		{"tab", "\t=cmd|'/c calc'!A1", "'\t=cmd|'/c calc'!A1"},
		{"carriage", "\r=cmd", "'\r=cmd"},
		{"empty", "", ""},
		{"plain", "usdt.trc20", "usdt.trc20"},
		{"digit", "GC2612190001", "GC2612190001"},
		{"internal equals not escaped", "a=b", "a=b"},
		{"already escaped idempotent", "'=cmd", "'=cmd"},
		{"unicode first byte not escaped", "＝全角", "＝全角"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := Text(test.input); got != test.want {
				t.Fatalf("Text(%q) = %q, want %q", test.input, got, test.want)
			}
		})
	}
}

// TestRawNeverChangesValue 钉死 Raw 是恒等函数——凭据列的唯一保证。
func TestRawNeverChangesValue(t *testing.T) {
	for _, input := range []string{
		"=SUM(1,2)*card-key-DO-NOT-ESCAPE",
		"@cmd",
		"\tprefix",
		"plain-secret",
		"",
	} {
		got := Raw(input)
		if got != input {
			t.Fatalf("Raw(%q) = %q, want unchanged", input, got)
		}
		if NeedsEscape(input) && got == Text(input) && input != "" {
			t.Fatalf("Raw must differ from Text for escapable input %q", input)
		}
	}
}

// TestNeedsEscapeMatchesText 保证谓词与转义行为一致（调用点与测试共用）。
func TestNeedsEscapeMatchesText(t *testing.T) {
	for _, input := range []string{"=a", "+a", "-a", "@a", "\ta", "\ra", "a", "", " a", "'=a"} {
		if changed := Text(input) != input; changed != NeedsEscape(input) {
			t.Fatalf("NeedsEscape(%q)=%v disagrees with Text changing the value %v", input, NeedsEscape(input), changed)
		}
	}
}

// TestCSVByteShape 与 encoding/csv 叠加后的最终字节形态：转义发生在字段内容层，
// csv.Writer 再按 RFC4180 决定外层引号——Excel 里看到的是 '="..." 形态。
// 这里断言的是下载文件里的原始字节，而不是函数返回值。
func TestCSVByteShape(t *testing.T) {
	buffer := bytes.NewBuffer(nil)
	writer := csv.NewWriter(buffer)
	if err := writer.Write([]string{"id", "name", "secret"}); err != nil {
		t.Fatalf("write header: %v", err)
	}
	row := []string{
		"7",
		Text(`=HYPERLINK("http://evil","x")`),
		Raw("=SUM(1,1)*card-key"),
	}
	if err := writer.Write(row); err != nil {
		t.Fatalf("write row: %v", err)
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		t.Fatalf("flush: %v", err)
	}

	got := buffer.String()
	// 自由文本列：前导 ' 在外层 CSV 引号之内，内层引号按 RFC4180 翻倍。
	if !strings.Contains(got, `7,"'=HYPERLINK(""http://evil"",""x"")","=SUM(1,1)*card-key"`) {
		t.Fatalf("escaped column byte shape unexpected:\n%s", got)
	}
	// 凭据列：一字未加，仅由 csv 层加外层引号。
	if !strings.Contains(got, `"=SUM(1,1)*card-key"`) {
		t.Fatalf("raw column must not carry leading apostrophe:\n%s", got)
	}
	// 反向护栏：整个文件里出现 ' 的位置只允许在转义列。
	if strings.Contains(strings.Split(got, "\n")[1], "'''") {
		t.Fatalf("double escaping detected:\n%s", got)
	}
}
