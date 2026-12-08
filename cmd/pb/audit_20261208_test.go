package main

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSharePasswordEnvAndWarning server#160 ③：
// pb put / pb url 支持 -p - 配合 PB_SHARE_PASSWORD 读取取件密码，避免进 argv；
// 明文 -p <pw> 保留兼容并向 stderr 输出安全提示。
func TestSharePasswordEnvAndWarning(t *testing.T) {
	origStderr := stderr
	t.Cleanup(func() { stderr = origStderr })

	t.Run("put_dash_reads_env_without_warning", func(t *testing.T) {
		var errBuf bytes.Buffer
		stderr = &errBuf
		t.Setenv("PB_SHARE_PASSWORD", "env-secret-pw")

		f, _, err := parsePutFlags([]string{"-t", "hello", "-p", "-"})
		if err != nil {
			t.Fatalf("parsePutFlags: %v", err)
		}
		if f.password != "env-secret-pw" {
			t.Fatalf("password = %q, want env-secret-pw", f.password)
		}
		if errBuf.Len() != 0 {
			t.Fatalf("使用 -p - + env 时不应输出 argv 警告，实际: %q", errBuf.String())
		}
	})

	t.Run("put_dash_without_env_fails", func(t *testing.T) {
		var errBuf bytes.Buffer
		stderr = &errBuf
		t.Setenv("PB_SHARE_PASSWORD", "")

		if _, _, err := parsePutFlags([]string{"-t", "hello", "-p", "-"}); err == nil {
			t.Fatal("未设置 PB_SHARE_PASSWORD 时 -p - 必须报用法错")
		}
	})

	t.Run("put_plaintext_emits_warning", func(t *testing.T) {
		var errBuf bytes.Buffer
		stderr = &errBuf
		f, _, err := parsePutFlags([]string{"-t", "hello", "-p", "plain-pw"})
		if err != nil {
			t.Fatalf("parsePutFlags: %v", err)
		}
		if f.password != "plain-pw" {
			t.Fatalf("password = %q, want plain-pw", f.password)
		}
		if !strings.Contains(errBuf.String(), "PB_SHARE_PASSWORD") {
			t.Fatalf("明文 -p 应向 stderr 提示改用 PB_SHARE_PASSWORD，实际: %q", errBuf.String())
		}
	})

	t.Run("url_dash_and_plaintext", func(t *testing.T) {
		var errBuf bytes.Buffer
		stderr = &errBuf
		t.Setenv("PB_SHARE_PASSWORD", "url-secret")

		pw, code, err := parseURLArgs([]string{"-p", "-", "ABC123"})
		if err != nil || pw != "url-secret" || code != "ABC123" {
			t.Fatalf("parseURLArgs(-p -) = (%q, %q, %v)", pw, code, err)
		}
		if errBuf.Len() != 0 {
			t.Fatalf("url -p - 不应打警告: %q", errBuf.String())
		}

		pw, code, err = parseURLArgs([]string{"-p", "visible", "ABC123"})
		if err != nil || pw != "visible" || code != "ABC123" {
			t.Fatalf("parseURLArgs(-p visible) = (%q, %q, %v)", pw, code, err)
		}
		if !strings.Contains(errBuf.String(), "PB_SHARE_PASSWORD") {
			t.Fatalf("url 明文 -p 应输出提示: %q", errBuf.String())
		}
	})
}

// parseYAMLSectionValue 轻量解析顶层 section 下某个标量键（零第三方依赖，不改 go.mod）。
func parseYAMLSectionValue(raw []byte, section, key string) string {
	sc := bufio.NewScanner(bytes.NewReader(raw))
	inSec := false
	for sc.Scan() {
		line := sc.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			inSec = strings.HasPrefix(trimmed, section+":")
			continue
		}
		if !inSec {
			continue
		}
		if strings.HasPrefix(trimmed, key+":") {
			val := strings.TrimSpace(strings.TrimPrefix(trimmed, key+":"))
			if idx := strings.Index(val, "#"); idx >= 0 {
				val = strings.TrimSpace(val[:idx])
			}
			return strings.Trim(val, `"'`)
		}
	}
	return ""
}

// TestConfigTemplatesNoPlaceholderJWTSecretAndEmptyRedisHost server#160 ① & core#260：
//   - 出厂 configs/config.yaml 的 redis.host 必须为空（单机内存模式无启动 ERROR）；
//   - 仓内全部 configs/*.yaml 不得携带非空的硬编码 jwt_secret 占位值。
func TestConfigTemplatesNoPlaceholderJWTSecretAndEmptyRedisHost(t *testing.T) {
	cfgDir := filepath.Join("..", "..", "configs")
	entries, err := filepath.Glob(filepath.Join(cfgDir, "*.yaml"))
	if err != nil || len(entries) == 0 {
		t.Fatalf("未找到 configs/*.yaml: err=%v", err)
	}
	for _, p := range entries {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("读取 %s: %v", p, err)
		}
		jwtSecret := parseYAMLSectionValue(raw, "user", "jwt_secret")
		redisHost := parseYAMLSectionValue(raw, "redis", "host")
		if strings.TrimSpace(jwtSecret) != "" {
			t.Errorf("%s 不得硬编码非空 user.jwt_secret（实为 %q），须留空由 PB_JWT_SECRET 注入（core#260 / server#160）",
				filepath.Base(p), jwtSecret)
		}
		if filepath.Base(p) == "config.yaml" && redisHost != "" {
			t.Errorf("出厂 config.yaml 的 redis.host 应为空串以默认进入单机内存模式，实际为 %q（server#160）", redisHost)
		}
	}
}
