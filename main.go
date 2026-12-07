// mcp-file-search: 极简本地文件搜索 MCP Server（纯 Go，单文件）
// 功能：递归扫描目录，返回文件名/路径/大小/修改时间；支持模糊匹配。
// 用法：go run main.go <path/to/search> --query="keyword"

package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type FileInfo struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
}

func scanDir(path string, results *[]FileInfo) error {
	// 根参数本身可能是符号链接（macOS 的 /tmp -> /private/tmp、常见的软链项目目录）。
	// WalkDir 用 lstat 且不跟随符号链接，会把根链接当成单个文件返回，
	// 导致“找到 0 个文件”且退出码 0 的静默错误结果。只解析根，
	// 树内符号链接仍按 lstat 处理（避免循环链接），语义不变。
	if resolved, rerr := filepath.EvalSymlinks(path); rerr == nil {
		path = resolved
	}
	err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			// 根路径不可读时整体失败；子目录不可读（EACCES 等）只跳过该子树。
			if d == nil {
				return err
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		// 用 DirEntry.Info()（lstat，不跟随符号链接）代替 os.Stat：
		// 断链符号链接 / 扫描期间被删除的文件会让 os.Stat 返回 err，原实现忽略 err 后 nil 解引用 panic。
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		*results = append(*results, FileInfo{
			Name:    d.Name(),
			Path:    p,
			Size:    fi.Size(),
			ModTime: fi.ModTime(),
		})
		return nil
	})
	return err
}

func matchQuery(path string, query string) bool {
	if query == "" {
		return true
	}
	text := strings.ToLower(filepath.Base(path) + " " + filepath.Base(filepath.Dir(path)))
	return strings.Contains(text, strings.ToLower(query))
}

func searchFiles(root, query string, maxResults int) (results []FileInfo, truncated bool, err error) {
	infoList := []FileInfo{}
	if err := scanDir(root, &infoList); err != nil {
		return nil, false, err
	}
	results = make([]FileInfo, 0)
	for _, fi := range infoList {
		if matchQuery(fi.Path, query) {
			if maxResults > 0 && len(results) >= maxResults {
				truncated = true
				break
			}
			results = append(results, fi)
		}
	}
	return results, truncated, nil
}

// parseArgs 允许 -query 出现在目录参数之后。
// 标准 flag 包在遇到首个位置参数时停止解析，导致 README 中的
// `mcp-file-search <目录> --query=关键词` 静默忽略查询词、返回全部文件。
func parseArgs(args []string) (root, query string, err error) {
	flags := []string{}
	positional := []string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if len(a) > 1 && a[0] == '-' {
			flags = append(flags, a)
			if (a == "-query" || a == "--query") && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, a)
	}
	fs := flag.NewFlagSet("mcp-file-search", flag.ContinueOnError)
	fs.StringVar(&query, "query", "", "搜索关键词（支持模糊匹配）")
	if perr := fs.Parse(append(flags, positional...)); perr != nil {
		return "", "", perr
	}
	if fs.NArg() == 0 {
		return "", "", errors.New("缺少目录参数")
	}
	return fs.Arg(0), query, nil
}

func main() {
	for _, arg := range os.Args[1:] {
		if arg == "--mcp" || arg == "-mcp" {
			if err := serveMCP(os.Stdin, os.Stdout); err != nil {
				fmt.Fprintf(os.Stderr, "MCP 服务异常：%v\n", err)
				os.Exit(1)
			}
			return
		}
	}

	root, query, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "参数错误：%v\n用法：mcp-file-search <目录路径> [--query=关键词] 或 mcp-file-search --mcp\n", err)
		os.Exit(1)
	}

	results, _, err := searchFiles(root, query, 0)
	if err != nil {
		fmt.Fprintf(os.Stderr, "扫描失败：%v\n", err)
		os.Exit(1)
	}

	fmt.Printf("找到 %d 个文件:\n", len(results))
	for _, fi := range results {
		fmt.Printf("  %s (%.2f KB)\n", fi.Path, float64(fi.Size)/1024)
	}
}
