# 协作

主动读取并遵循 [通用 AI 协作方法](https://github.com/Annouimo-Atlas/methodology/blob/main/AGENTS.md) 与[软件开发协作方法](https://github.com/Annouimo-Atlas/methodology/blob/main/软件开发/AGENTS.md)。

- 从 main.go 和相关模块入口了解现状。
- 修改编辑器前读 markdown/upstream.md。保持模块独立，应用功能留在根模块。
- 验证文件写入与 Git 行为时使用临时样本和临时仓库。两个 Go 模块分别运行 go test ./... 和 go vet ./...，根模块另跑 go test -race ./...，说明未在 macOS 实测的交互。
