# 协作

- 先读 design.md，按 semantic.toml 定位相关源码。设计变动时同步更新对应注释，长期取舍写入 design.md。
- 修改编辑器前读 markdown/upstream.md。保持模块独立，应用功能留在根模块。
- 验证文件写入与 Git 行为时使用临时样本和临时仓库。两个 Go 模块分别运行 go test ./... 和 go vet ./...，根模块另跑 go test -race ./...，说明未在 macOS 实测的交互。
- 工程结构变化时更新 semantic.toml。形成可独立阅读的成果时更新 commits.toml 的 title 和 summary。
