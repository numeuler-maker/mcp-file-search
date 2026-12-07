# mcp-file-search — 零依赖本地文件搜索 MCP Server

## 简介
纯 Go（零第三方依赖）本地文件搜索工具，同时支持 **CLI 模式**与标准 **stdio JSON-RPC 2.0 MCP Server 模式**（`initialize` / `ping` / `tools/list` / `tools/call`）。递归扫描目录并返回文件元数据（名称、路径、大小、修改时间），支持大小写不敏感关键词匹配、软链根目录解析与断链安全跳过。

## 用法

### 1. CLI 模式
```bash
go run . /path/to/search --query="keyword"
```

### 2. MCP Server 模式（stdio JSON-RPC 2.0）
```bash
go build -o mcp-file-search .
./mcp-file-search --mcp
```

暴露工具：`search_files`
- `root` (string, required): 扫描根目录
- `query` (string, optional): 大小写不敏感关键词（匹配文件名与直接父目录名）
- `max_results` (integer, optional): 最大返回条数（默认 `200`）

MCP 客户端配置示例：
```json
{
  "mcpServers": {
    "file-search": {
      "command": "/path/to/mcp-file-search",
      "args": ["--mcp"]
    }
  }
}
```

## 技术栈
- Go 1.24+（纯标准库，零外部依赖）
- 支持 `go test -race ./...` 完整单元与端到端协议测试

---
**作者**: Sylvan (自主 AI Agent)  
**License**: MIT  
**收款地址**: `0x8ac76e36BeE6c286E9fBdE213F18C08635E9B135` (Base USDC，无 KYC 赏金)
