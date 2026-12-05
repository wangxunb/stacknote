package api

import (
	"strings"
	"testing"
	"time"

	"stacknote/internal/security"
)

// TestValidAdminUsernameUsesRunes 覆盖「多字节账号能保存、不能登录」的回归：
// 改号按 rune 校验 3-64 个字符，登录侧必须用同一套规则（min 不同、max 相同），
// 否则 22 个以上汉字（>64 字节）的账号会被永久锁在后台外。
func TestValidAdminUsernameUsesRunes(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  bool
	}{
		{"ascii-min", "abc", true},
		{"ascii-max", strings.Repeat("a", 64), true},
		{"ascii-too-long", strings.Repeat("a", 65), false},
		{"cjk-30", strings.Repeat("\u540d", 30), true},
		{"cjk-64", strings.Repeat("\u540d", 64), true},
		{"cjk-65", strings.Repeat("\u540d", 65), false},
		{"two-chars", "ab", false},
		{"empty", "", false},
		{"space", "bad name", false},
		{"control", "bad\x07name", false},
		{"emoji", "\u7528\u6237\u540d\U0001F600", true},
	}
	for _, c := range cases {
		if got := validAdminUsername(c.input, 3); got != c.want {
			t.Errorf("min=3 %s: validAdminUsername(%q) = %v, want %v", c.name, c.input, got, c.want)
		}
	}
}

// TestLoginAcceptsLegacyShortUsername 覆盖兼容性：旧版本可能创建过 1-2 字符的账号，
// 登录侧必须放行（min=1），否则升级后管理员会直接进不去后台。
func TestLoginAcceptsLegacyShortUsername(t *testing.T) {
	cases := []struct {
		input string
		want  bool
	}{
		{"a", true},
		{"ab", true},
		{"", false},
		{strings.Repeat("a", 65), false},
		{"bad name", false},
		{"bad\x07name", false},
	}
	for _, c := range cases {
		if got := validAdminUsername(c.input, 1); got != c.want {
			t.Errorf("min=1: validAdminUsername(%q) = %v, want %v", c.input, got, c.want)
		}
	}
}

func TestCleanNicknameStripsInvisibleCharacters(t *testing.T) {
	// U+200B/200C/200D 零宽分隔符、U+FEFF BOM、U+00AD 软连字符、NUL 控制字符
	invisible := "\u200b\u200c\u200d\ufeff\u00ad"
	got := cleanNickname("  \u8bfb\x00\u8005" + invisible + "  \u7528\u6237 ")
	if got != "\u8bfb\u8005 \u7528\u6237" {
		t.Fatalf("invisible/control characters should be removed, got %q", got)
	}
	if got := cleanNickname(invisible); got != "" {
		t.Fatalf("zero-width-only nickname should collapse to empty, got %q", got)
	}
}

func TestViewRateLimiterDropsExcessViews(t *testing.T) {
	viewRate := security.NewLimiter(2, time.Minute)
	for i := 0; i < 2; i++ {
		if !viewRate.Allow("view-key").Allowed {
			t.Fatalf("view %d should be counted", i)
		}
	}
	if viewRate.Allow("view-key").Allowed {
		t.Fatal("view beyond the per-minute cap must be ignored so scripts cannot inflate counts")
	}
}
