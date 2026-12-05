package api

import (
	"strings"
	"testing"
)

func TestSanitizeContentRemovesActiveContent(t *testing.T) {
	input := `<p onclick="alert(1)" style="position:fixed">正文<script>alert(1)</script><img src="javascript:alert(1)" onerror="alert(2)"></p><a href="javascript:alert(1)">bad</a>`
	output, err := SanitizeContent(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"onclick", "style=", "<script", "javascript:", "onerror"} {
		if strings.Contains(strings.ToLower(output), forbidden) {
			t.Fatalf("output still contains %q: %s", forbidden, output)
		}
	}
	if !strings.Contains(output, "正文") {
		t.Fatalf("safe text was removed: %s", output)
	}
}

func TestSanitizeContentAllowsSafeFormatting(t *testing.T) {
	input := `<h2>标题</h2><p><strong>重点</strong><span class="text-lg font-bold evil">字号</span></p><a href="https://example.com">链接</a><img src="/media/images/2026/11/0123456789abcdef0123456789abcdef-960.jpg" alt="图">`
	output, err := SanitizeContent(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"<h2>", "<strong>", "text-lg", "font-bold", `href="https://example.com"`, "noopener noreferrer nofollow", `<img src="/media/images/`, `loading="lazy"`} {
		if !strings.Contains(output, expected) {
			t.Fatalf("expected %q in %s", expected, output)
		}
	}
	if strings.Contains(output, "evil") {
		t.Fatalf("unknown class survived: %s", output)
	}
}

func TestSanitizeContentConvertsFontSize(t *testing.T) {
	output, err := SanitizeContent(`<font size="5">大号字</font>`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, `<span class="text-lg">大号字</span>`) {
		t.Fatalf("font size was not normalized: %s", output)
	}
}

func TestSanitizeContentRejectsMalformedHrefSchemes(t *testing.T) {
	payloads := []string{
		`<a href="jav&#x09;ascript:alert(1)">x</a>`,
		`<a href="  javascript:alert(1)">x</a>`,
		`<a href="data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==">x</a>`,
	}
	for _, payload := range payloads {
		output, err := SanitizeContent(payload)
		if err != nil {
			t.Fatal(err)
		}
		low := strings.ToLower(output)
		if strings.Contains(low, "javascript") || strings.Contains(low, "data:") {
			t.Fatalf("unsafe href survived: %s", output)
		}
	}
}

func TestSanitizeContentRejectsHrefWithUserInfo(t *testing.T) {
	// http://evil.com:80@good.com/ 实际会跳到 good.com，但 userinfo 是钓鱼写法；
	// 之前用 parsed.Host 检查 "@" 永远为假，防护形同虚设。
	output, err := SanitizeContent(`<a href="http://evil.com:80@good.com/">x</a><a href="https://ok.example/path">ok</a>`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output, "evil.com") {
		t.Fatalf("userinfo link should be dropped: %s", output)
	}
	if !strings.Contains(output, `https://ok.example/path`) {
		t.Fatalf("normal link should survive: %s", output)
	}
}

func TestSanitizeContentRejectsRemoteAndTraversalImages(t *testing.T) {
	output, err := SanitizeContent(`<img src="https://evil.example/a.png"><img src="/media/images/../../secret.png"><img src="/panel-guide.svg">`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output, "evil.example") || strings.Contains(output, "../") {
		t.Fatalf("unsafe image survived: %s", output)
	}
	if !strings.Contains(output, `/panel-guide.svg`) {
		t.Fatalf("trusted local illustration should remain: %s", output)
	}
}

func TestSanitizeContentUnwrapsUnknownTags(t *testing.T) {
	output, err := SanitizeContent(`<custom><p>保留文字</p></custom>`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output, "custom") || !strings.Contains(output, "保留文字") {
		t.Fatalf("unknown tag handling failed: %s", output)
	}
}

func TestSanitizeContentRejectsOversizedInput(t *testing.T) {
	_, err := SanitizeContent(strings.Repeat("a", maxContentBytes+1))
	if err == nil {
		t.Fatal("expected oversized content error")
	}
}

func TestVisibleText(t *testing.T) {
	got := visibleText(`<h2>标题</h2><p>正文 <strong>重点</strong></p>`)
	if got != "标题正文重点" {
		t.Fatalf("unexpected visible text: %q", got)
	}
}

func TestSanitizeContentReportsTruncation(t *testing.T) {
	var builder strings.Builder
	for i := 0; i <= maxContentDepth+5; i++ {
		builder.WriteString("<div>")
	}
	builder.WriteString("深层内容")
	for i := 0; i <= maxContentDepth+5; i++ {
		builder.WriteString("</div>")
	}
	if _, err := SanitizeContent(builder.String()); err == nil {
		t.Fatal("content truncated by the depth limit must return an error instead of being silently dropped")
	}
}
