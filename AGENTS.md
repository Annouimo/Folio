# 协作

- 从 main.go 和相关模块入口了解现状。行为变化时就地更新关键注释，临时交接完成后清理。
- 修改编辑器前读 markdown/upstream.md。保持模块独立，应用功能留在根模块。
- 验证文件写入与 Git 行为时使用临时样本和临时仓库。两个 Go 模块分别运行 go test ./... 和 go vet ./...，根模块另跑 go test -race ./...，说明未在 macOS 实测的交互。
- semantic.toml 只标阅读重点。普通提交不动 commits.toml，阶段回顾时再挑选值得重读的成果。
