package architecture

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// 用户可见的错误消息 key 必须已在 internal/i18n/messages.go 的三个语言包里登记。
//
// 漏登记时 i18n.T 会把 key 原样当消息返回，界面直接显示
// "error.member_level_not_found" 这种裸键（2026-12 走查发现 36 个）。
// 这里按 key 前缀扫描全部 internal 代码，而不是只匹配 RespondError 调用：
// 部分 handler 用表驱动（rule.key / fallbackKey）传键，只扫字面量调用会漏。
var userVisibleErrorKeyRE = regexp.MustCompile(`"((?:error|compliance\.error)\.[a-z0-9_]+)"`)

func TestUserVisibleErrorKeysAreRegisteredInAllLocales(t *testing.T) {
	repositoryRoot := findRepositoryRoot(t)
	messagesPath := filepath.Join(repositoryRoot, "internal", "i18n", "messages.go")
	source, err := os.ReadFile(messagesPath)
	if err != nil {
		t.Fatalf("read i18n messages: %v", err)
	}

	localeBlocks := splitI18nLocaleBlocks(t, string(source))
	for _, locale := range []string{"zh-CN", "zh-TW", "en-US"} {
		if _, ok := localeBlocks[locale]; !ok {
			t.Fatalf("i18n messages.go missing locale block %q", locale)
		}
	}

	internalRoot := filepath.Join(repositoryRoot, "internal")
	keys := map[string][]string{}
	err = filepath.WalkDir(internalRoot, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			// i18n 是登记表本身；architecture 测试里出现的示例键不参与校验。
			if entry.Name() == "i18n" || entry.Name() == "architecture" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		rel, relErr := filepath.Rel(repositoryRoot, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		for _, match := range userVisibleErrorKeyRE.FindAllStringSubmatch(string(content), -1) {
			key := match[1]
			keys[key] = append(keys[key], rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal: %v", err)
	}
	if len(keys) == 0 {
		t.Fatal("no user-visible error keys found — the regexp no longer matches the call sites")
	}

	names := make([]string, 0, len(keys))
	for key := range keys {
		names = append(names, key)
	}
	sort.Strings(names)

	var problems []string
	for _, key := range names {
		var absent []string
		for locale, block := range localeBlocks {
			if !strings.Contains(block, `"`+key+`":`) {
				absent = append(absent, locale)
			}
		}
		if len(absent) == 0 {
			continue
		}
		sort.Strings(absent)
		sites := append([]string(nil), keys[key]...)
		sort.Strings(sites)
		if len(sites) > 3 {
			sites = append(sites[:3], "...")
		}
		problems = append(problems, "  "+key+" missing in "+strings.Join(absent, ", ")+" — used by "+strings.Join(sites, ", "))
	}
	if len(problems) > 0 {
		t.Fatalf("error message keys not registered in internal/i18n/messages.go:\n%s", strings.Join(problems, "\n"))
	}
}

// splitI18nLocaleBlocks 按 `LocaleXX: {` 切出每个语言包的正文。
func splitI18nLocaleBlocks(t *testing.T, source string) map[string]string {
	t.Helper()
	blocks := map[string]string{}
	startRE := regexp.MustCompile(`(?m)^\t(Locale\w+): \{`)
	matches := startRE.FindAllStringSubmatchIndex(source, -1)
	if len(matches) == 0 {
		t.Fatal("cannot locate locale blocks in messages.go")
	}
	nameRE := regexp.MustCompile(`Locale(ZH|TW|EN)`)
	localeNames := map[string]string{"ZH": "zh-CN", "TW": "zh-TW", "EN": "en-US"}
	for i, m := range matches {
		nameMatch := nameRE.FindStringSubmatch(source[m[0]:m[1]])
		if nameMatch == nil {
			t.Fatalf("unrecognized locale declaration: %s", source[m[0]:m[1]])
		}
		locale := localeNames[nameMatch[1]]
		end := len(source)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		blocks[locale] = source[m[1]:end]
	}
	return blocks
}
