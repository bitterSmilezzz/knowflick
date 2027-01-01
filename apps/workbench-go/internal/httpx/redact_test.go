package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// **必须测真正会进界面的那条路径**，不能只测工具函数（2026-12-11）。
//
// 这一条的灵感来自前端 store.redact.test.ts 的同类用例：它连 completeChat 抛出的
// Error 消息都断言了一遍。只测 RedactSecrets 本身，等于假设「所有调用点都记得调它」——
// 而那正是最容易漏的地方。这里用 httptest 起一个回显凭据的 401 端点，
// 走真实的 CompleteChat，断言错误消息里没有凭据。
func TestCompleteChatDoesNotLeakKeyInErrorMessage(t *testing.T) {
	const leaked = "abcdefghijklmnopqrstuvwxyz012345"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		// 模拟部分服务商在 401 里回显凭据（自建网关常常不截断）。
		_, _ = w.Write([]byte(`{"error":{"message":"Incorrect API key provided: Bearer ` + leaked + `"}}`))
	}))
	defer server.Close()

	// ValidateURL 只允许 https 或回环 HTTP，httptest 给的正是 127.0.0.1，合规。
	_, err := ChatComplete(t.Context(), server.URL, "sk-test", `{"model":"m","messages":[]}`)
	if err == nil {
		t.Fatalf("401 应当返回错误")
	}
	msg := err.Error()
	if !strings.Contains(msg, "401") {
		t.Fatalf("错误里应带状态码，实际：%s", msg)
	}
	if strings.Contains(msg, leaked) {
		t.Fatalf("错误消息里回显了凭据：%s", msg)
	}
	if !strings.Contains(msg, "[已隐藏") {
		t.Fatalf("应当看到脱敏标记，实际：%s", msg)
	}
}

// RedactSecrets 是「错误文本里的凭据不会漏给用户」的最后一道。
// 它此前**没有任何测试**（2026-12-11 核实：httpx 包里搜不到 looksSecret 的用例），
// 而它一旦失效，密钥会直接出现在错误提示或日志里——那道防线就是摆设。
func TestRedactSecretsHidesKnownPrefixes(t *testing.T) {
	cases := map[string]string{
		"sk-style":  "调用失败：Authorization sk-abcdefghijklmnop 无效",
		"ghp-token": "远端返回 401，token ghp_abcdefghijklmnopqrst 已过期",
		"bearer":    "请求头 Bearer abcdefghijklmnop 被拒绝",
		"xoxb":      "Slack xoxb-123456789012-abcdef 无效",
		"AKIA":      "AWS AKIAIOSFODNN7EXAMPLE 鉴权失败",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			out := RedactSecrets(text)
			// 断言只看「抹掉了没有」，不锁死具体文案。
			// 为什么放宽（2026-12-11）：我先试过把 Go 侧文案统一成前端那两档，
			// 结果连带打红了既有用例 TestRedactSecrets（它断言 `[已隐藏]`，是已确立的契约）。
			// 结论是**不改契约**——措辞好看不值当动两处测试。所以这条用例只验行为，
			// 文案的差异则如实写在 RedactSecrets 的注释里。
			if !strings.Contains(out, "[已隐藏") {
				t.Fatalf("凭据没有被抹掉，输出仍是：%s", out)
			}
			// 原样保留的那一段一旦还在，就等于没抹。
			for _, word := range strings.Fields(text) {
				if looksSecret(word) && strings.Contains(out, word) {
					t.Fatalf("疑似凭据 %q 仍出现在输出里：%s", word, out)
				}
			}
		})
	}
}

// 反过来：**不能把普通文本当成密钥抹掉**，否则错误信息会失去诊断价值。
func TestRedactSecretsKeepsOrdinaryText(t *testing.T) {
	for _, text := range []string{
		"连接超时：dial tcp 127.0.0.1:8080",
		"响应不是 JSON：<html>404 Not Found</html>",
		"字段 apiKey 未配置",
		"HTTP 401 Unauthorized",
		`{"code":30014,"data":null,"message":"Token is invalid."}`,
	} {
		if out := RedactSecrets(text); out != text {
			t.Fatalf("普通文本被误抹：%q -> %q", text, out)
		}
	}
	jsonSecret := `{"error":{"message":"bad key","token":"sk-abcdefghijklmnop"}}`
	got := RedactSecrets(jsonSecret)
	if strings.Contains(got, "sk-abcdefghijklmnop") || !strings.Contains(got, "[已隐藏]") {
		t.Fatalf("JSON 内的密钥未被抹掉：%s", got)
	}
}

// 边界：短串不该被当成密钥（长度阈值是防误伤的关键）。
func TestLooksSecretRequiresLength(t *testing.T) {
	if looksSecret("sk-short") {
		t.Fatalf("过短的串不该判成密钥——那会把普通单词抹掉")
	}
	if looksSecret("Bearer") {
		t.Fatalf("裸前缀不该判成密钥")
	}
	// 高熵但太短：不判。
	if looksSecret("abc12345") {
		t.Fatalf("短的高熵串不该判成密钥")
	}
	// 长且确实像密钥：要判。
	if !looksSecret("sk-abcdefghijklmnopqrstuvwx") {
		t.Fatalf("长密钥串应当被判成密钥")
	}
	long := strings.Repeat("Aa1", 12) // 36 字符，含数字与大小写
	if !looksSecret(long) {
		t.Fatalf("长高熵串应当被判成密钥：%s", long)
	}
}
