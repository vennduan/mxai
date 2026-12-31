//go:build ignore

// docker-context-size 统计「docker 构建上下文」的成员与体积（只读，不写任何文件）。
//
// 用途：
//   - item 1153：证明 .dockerignore 改成白名单后，本地并行 worker 的临时目录
//     不再进构建上下文（改动前 / 改动后的体积对比）；
//   - 排查「本地构建特别慢 / 镜像层莫名变大」时，先看上下文里混进了什么。
//
// 用法（在仓库根目录）：
//
//	go run ./scripts/docker-context-size.go                      # 统计当前仓库
//	go run ./scripts/docker-context-size.go -root M:/.orca/mxai # 统计另一个目录树
//	go run ./scripts/docker-context-size.go -ignore <另一个 .dockerignore>  # 对比用
//
// 输出：进上下文的文件数、字节数、每个顶层条目的字节数、被排掉的顶层条目。
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/dujiao-next/internal/buildctx"
)

func main() {
	root := flag.String("root", ".", "要统计的目录树（通常是仓库根）")
	ignore := flag.String("ignore", "", ".dockerignore 路径（默认 <root>/.dockerignore）")
	list := flag.String("list", "", "把进上下文的文件清单写到这个文件（可喂给 tar 复核体积）")
	flag.Parse()

	absoluteRoot, err := filepath.Abs(*root)
	if err != nil {
		fail(err)
	}
	ignorePath := *ignore
	if ignorePath == "" {
		ignorePath = filepath.Join(absoluteRoot, ".dockerignore")
	}
	absoluteIgnore, err := filepath.Abs(ignorePath)
	if err != nil {
		fail(err)
	}

	rules, err := buildctx.LoadDockerignore(absoluteIgnore)
	if err != nil {
		fail(err)
	}
	context, err := buildctx.Measure(absoluteRoot, rules)
	if err != nil {
		fail(err)
	}

	fmt.Printf("root            = %s\n", absoluteRoot)
	fmt.Printf("dockerignore    = %s\n", absoluteIgnore)
	fmt.Printf("files_in_context= %d\n", context.Files)
	fmt.Printf("bytes_in_context= %d (%.2f MiB)\n", context.Bytes, float64(context.Bytes)/1024/1024)

	names := make([]string, 0, len(context.TopLevelBytes))
	for name := range context.TopLevelBytes {
		names = append(names, name)
	}
	sort.Strings(names)
	fmt.Println("included_top_level:")
	for _, name := range names {
		fmt.Printf("  %-28s %10d files %12d bytes\n",
			name, context.TopLevelFiles[name], context.TopLevelBytes[name])
	}

	excluded := append([]string(nil), context.ExcludedTopLevel...)
	sort.Strings(excluded)
	fmt.Printf("excluded_top_level= %d\n", len(excluded))
	for _, name := range excluded {
		fmt.Printf("  - %s\n", name)
	}

	if *list != "" {
		handle, err := os.Create(*list)
		if err != nil {
			fail(err)
		}
		writer := bufio.NewWriter(handle)
		for _, path := range context.IncludedPaths {
			fmt.Fprintln(writer, path)
		}
		if err := writer.Flush(); err != nil {
			fail(err)
		}
		if err := handle.Close(); err != nil {
			fail(err)
		}
		fmt.Printf("list_written      = %s\n", *list)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "docker-context-size:", err)
	os.Exit(1)
}
