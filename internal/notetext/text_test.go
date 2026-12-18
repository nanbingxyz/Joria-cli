package notetext

import (
	"strings"
	"testing"

	"github.com/rivo/uniseg"
)

func TestMarkdownPreview(t *testing.T) {
	content := "# **项目复盘**\n\n- [x] 看[笔记](https://example.org) &amp; 收尾\n\n" +
		"| Sprint | Count |\n| --- | --- |\n| QA | 42 |\n\n" +
		"<div>补充 <b>内容</b><script>hidden()</script></div>"
	want := "项目复盘 看笔记 & 收尾 Sprint Count QA 42 补充 内容"
	if got := Preview(content, 100); got != want {
		t.Fatalf("preview = %q, want %q", got, want)
	}
}

func TestPreviewTruncatesAfterMarkdownAndAtGraphemeBoundaries(t *testing.T) {
	const emoji = "👩🏽‍💻"
	text := "# " + strings.Repeat("笔", 99) + emoji + "tail"
	got := Preview(text, 100)
	if uniseg.GraphemeClusterCount(got) != 100 || !strings.HasSuffix(got, emoji) {
		t.Fatalf("got %q", got)
	}

	text = strings.Repeat("a", 99) + "e\u0301" + "last"
	if got = Preview(text, 100); !strings.HasSuffix(got, "e\u0301") {
		t.Fatalf("combining character was split: %q", got)
	}
}

func TestWordCount(t *testing.T) {
	content := "## 中文 test 42!\n\n- [x] [两字](https://example.org) &amp; emoji 😊"
	if got := WordCount(content); got != 7 {
		t.Fatalf("words = %d, want 7", got)
	}
}
