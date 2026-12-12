# Folio

Folio 是一款以日记为核心的本地 Markdown 写作应用。正文直接存为 UTF-8 Markdown，可用外部工具查看。采用 Go、MyGo 和独立的 [Markdown 编辑器](markdown/upstream.md)。

## 使用

首次启动选择目录。一个 Journal 用连续月历导航，其他工作区显示普通 Markdown 文件树。在侧栏双指横滑切换，或按 ⌘, 打开设置，滚动到工作区列表选择、添加、排序或解除关联。解除关联保留本地文件。

- 顶栏「•••」提供大纲、专注、查找替换、插图、另存副本、PDF 导出和设置。日记工作区还可编辑模板。
- 文件菜单提供保存和重新载入。在侧栏右键刷新，右键文件可移动、重命名或归档。
- 普通复制向系统提供文本，保留 Markdown 表达。macOS 上同一 Folio 进程可复用最近一次复制的格式。⇧⌘C 或设置里的默认复制纯文本会剥离格式。

- ⌘J 唤起今天的日记。若系统注册冲突，仍可在窗口内使用。全局快捷键可改键或关闭。
- 日记路径形如 2026/12/2026-12-12.md。根目录可放 template.md，支持 {{date}}、{{year}}、{{month}}、{{day}}、{{weekday}}、{{time}}、{{cursor}}。浏览缺记日期不落盘。
- 默认本地自动保存，可关闭并使用 ⌘S。⌘F 查找，⇧⌘H 替换，⌘N 在普通工作区新建。⌘W 隐藏窗口，⌘Q 处理未保存内容并退出。
- 发现外部改动时先用「另存 Markdown 副本」保存到新路径，再对照磁盘版本。归档文件位于 .folio-archive。应用不提供独立备份，建议初次使用时先用副本试写。
- Git 仅由「提交并推送」触发。使用已有远端跟踪分支和本机 Git 凭证。确认推送会包含该分支此前尚未推送的提交。Journal 默认选中今天之前新增或修改的日记。

## 从源码运行

需要 Go 1.27.3。应用优先支持 macOS，Linux 离屏测试需要系统字体和 Pango。根模块用本地 replace 引入编辑器，编辑器不依赖根模块。

~~~sh
go run .
go test ./...
(cd markdown && go test ./...)
python3 packaging/macos.py
~~~

构建输出 dist/Folio-macOS-universal.zip，内含 arm64 与 x86_64。图标已预生成。交叉构建不包含 Apple Developer ID 签名和公证。请在受信任的环境从源码构建或核验下载包来源。

参见[设计决策](design.md)、[语义文件树](semantic.toml)和[上游许可](markdown/licenses)。
