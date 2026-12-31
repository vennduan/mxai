// Package buildctx 计算 docker 构建上下文（build context）的成员与体积。
//
// 为什么需要它：Dockerfile 的 builder 阶段是 `COPY . .`，构建上下文里有什么就会
// 进构建层。本仓库的开发机上长期挂着并行 worker 的临时目录（Orca worktree 等），
// 它们全是 untracked，很容易混进上下文。.dockerignore 改成白名单之后，
// 「哪些文件进上下文」必须有一个可复核的口径，否则规则写错只能等构建变慢才发现。
//
// 语义对齐 docker 官方实现（moby/patternmatcher）的常用子集：
//   - 空行与 `#` 开头的行忽略；
//   - `!` 前缀表示放行（negation），**最后一条匹配的规则决定结果**；
//   - 不含 `/` 的 pattern 匹配任意层级的同名条目（编译成 `^(.*/)?name$`）；
//   - 含 `/` 的 pattern 逐段匹配，`*` 不跨 `/`，`**` 跨 `/`；
//   - 一条 pattern 命中路径本身或它的任一祖先目录都算命中；
//   - 被排掉的目录不递归下去。
package buildctx

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Rule 是一条 .dockerignore 规则。
type Rule struct {
	Negate bool
	Source string
	rx     *regexp.Regexp
}

// Rules 是按文件顺序排列的规则集合。
type Rules struct {
	rules []Rule
}

// LoadDockerignore 读取并编译一个 .dockerignore 文件。
func LoadDockerignore(path string) (*Rules, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开 %s: %w", path, err)
	}
	defer file.Close()

	rules := &Rules{}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		negate := strings.HasPrefix(line, "!")
		if negate {
			line = strings.TrimPrefix(line, "!")
		}
		line = strings.Trim(line, "/")
		if line == "" {
			continue
		}
		rx, err := compilePattern(line)
		if err != nil {
			return nil, fmt.Errorf("编译 .dockerignore 规则 %q: %w", line, err)
		}
		rules.rules = append(rules.rules, Rule{Negate: negate, Source: line, rx: rx})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取 %s: %w", path, err)
	}
	return rules, nil
}

func compilePattern(pattern string) (*regexp.Regexp, error) {
	segments := strings.Split(pattern, "/")
	parts := make([]string, 0, len(segments))
	for _, segment := range segments {
		switch segment {
		case "**":
			parts = append(parts, ".*")
		case "*":
			parts = append(parts, `[^/]*`)
		default:
			parts = append(parts, regexp.QuoteMeta(segment))
		}
	}
	expr := strings.Join(parts, "/")
	if len(segments) == 1 {
		// 不含 "/" 的 pattern 匹配任意层级的同名条目
		expr = `^(.*/)?` + expr + `$`
	} else {
		expr = "^" + expr + "$"
	}
	return regexp.Compile(expr)
}

// Included 判断相对路径是否进入构建上下文。path 使用 "/" 分隔。
//
// 判定是**自顶向下**的，与 docker 打包上下文的方式一致：docker 逐层走目录树，
// 某个目录被排掉就不再往下走，所以「父目录被排掉」时子路径一律不进上下文。
// 这也是为什么一条不含 "/" 的 negation（如 `!internal/`）不会把
// `mxai-worker-123/internal/...` 这种垃圾目录放回来：它的父目录 `mxai-worker-123`
// 先被排掉了，根本走不到。
func (r *Rules) Included(path string) bool {
	segments := strings.Split(path, "/")
	for i := 1; i < len(segments); i++ {
		dir := strings.Join(segments[:i], "/")
		if r.excludedDir(dir, parentOf(segments, i)) {
			return false
		}
	}
	return !r.excludedDir(path, parentOf(segments, len(segments)-1))
}

// excludedDir 按 docker 的规则求一个目录（或文件）自身是否被排掉。
// parent 是它的父目录路径；docker 的规则会连带父目录一起匹配
// （父目录被 negation 放行时，子项仍按父目录重新判定）。
func (r *Rules) excludedDir(path, parent string) bool {
	matched := false
	for _, rule := range r.rules {
		if rule.rx.MatchString(path) || (parent != "" && rule.rx.MatchString(parent)) {
			matched = !rule.Negate
		}
	}
	return matched
}

// parentOf 返回 segments 前 n 段拼成的父目录路径（n <= 0 时为空）。
func parentOf(segments []string, n int) string {
	if n <= 0 || n >= len(segments) {
		return ""
	}
	return strings.Join(segments[:n], "/")
}

// Context 是一次上下文统计的结果。
type Context struct {
	// Files 进上下文的文件数
	Files int
	// Bytes 进上下文的文件内容总字节数
	Bytes int64
	// TopLevelBytes 每个顶层条目进上下文的字节数
	TopLevelBytes map[string]int64
	// TopLevelFiles 每个顶层条目进上下文的文件数
	TopLevelFiles map[string]int
	// ExcludedTopLevel 被整个排掉的顶层条目
	ExcludedTopLevel []string
	// IncludedPaths 进上下文的文件（相对路径，"/" 分隔），按遍历顺序
	IncludedPaths []string
}

// Measure 统计 root 目录下、按 rules 过滤后进入构建上下文的文件。
//
// 符号链接与 Windows 的目录联接（junction）不跟随：docker 的上下文打包同样不跟随，
// 跟随会把 pnpm 的 node_modules 联接内容重复计入（实测同一份内容被数了 3~4 遍）。
func Measure(root string, rules *Rules) (Context, error) {
	result := Context{
		TopLevelBytes: map[string]int64{},
		TopLevelFiles: map[string]int{},
	}
	visited := map[string]bool{}
	excludedTop := map[string]bool{}

	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		top := rel
		if index := strings.Index(rel, "/"); index >= 0 {
			top = rel[:index]
		}
		if entry.IsDir() {
			if !rules.Included(rel) {
				if !strings.Contains(rel, "/") {
					excludedTop[top] = true
				}
				return filepath.SkipDir
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return filepath.SkipDir
			}
			resolved, err := filepath.EvalSymlinks(path)
			if err == nil {
				if visited[resolved] {
					return filepath.SkipDir
				}
				visited[resolved] = true
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if !rules.Included(rel) {
			if !strings.Contains(rel, "/") {
				excludedTop[top] = true
			}
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return nil
		}
		result.Files++
		result.IncludedPaths = append(result.IncludedPaths, rel)
		result.Bytes += info.Size()
		result.TopLevelBytes[top] += info.Size()
		result.TopLevelFiles[top]++
		return nil
	})
	if err != nil {
		return result, err
	}
	for name := range excludedTop {
		result.ExcludedTopLevel = append(result.ExcludedTopLevel, name)
	}
	return result, nil
}
