# Folio

Folio 是一款以日记为核心的本地 Markdown 写作应用。正文直接存为 UTF-8 Markdown，可用外部工具查看。采用 Go、MyGo 和独立的 [Markdown 编辑器](markdown/upstream.md)。

正式发布暂停。dev 用于验证[编辑器精简重构](docs/editor-refactor.md)，已有候选版记录保留。

## 安装和升级

当前开发验证包为 1.0.0-dev.4，上一候选版为 1.0.0-rc.1。支持 Apple Silicon 和 Intel 的 Universal 包最低系统声明为 macOS 13，尚未完成全机型和系统版本验证。下载同一批次 DMG 和 SHA256SUMS，在下载目录执行 `shasum -a 256 -c SHA256SUMS`。打开 DMG，把 Folio 拖到 Applications，再推出镜像，从应用程序启动。

升级前保存全部文档、退出旧版并备份工作区和旧版应用。替换 Folio.app 即可，保留原目录和 `~/Library/Application Support/Folio/session.json`。回退前同样先保存并退出，再换回旧应用。配置只保存现场和偏好，不能替代正文备份。

验证包使用本地临时签名，未使用 Developer ID 和 Apple 公证。若系统拒绝启动，请先检查来源、校验值和 `codesign --verify --strict --verbose=2 /Applications/Folio.app` 的输出。校验异常时停止安装，保留旧版。不要全局关闭系统安全检查。

## 使用

首次启动选择目录。一个 Journal 用连续月历导航，其他工作区显示普通 Markdown 文件树。在侧栏双指横滑切换，或按 ⌘, 打开设置，滚动到工作区列表选择、添加、排序或解除关联。解除关联保留本地文件。

- 顶栏「•••」提供大纲、专注、查找替换、插图、另存副本、PDF 导出和设置。日记工作区还可编辑模板。
- 文件菜单提供保存和重新载入。在侧栏右键刷新，右键文件可移动或重命名。
- 普通复制向系统提供文本，保留 Markdown 表达。macOS 上同一 Folio 进程可复用最近一次复制的格式。⇧⌘C 或设置里的默认复制纯文本会剥离格式。

- ⌘J 唤起今天的日记。若系统注册冲突，仍可在窗口内使用。全局快捷键可改键或关闭。
- 日记路径形如 2026/12/2026-12-12.md。根目录可放 template.md，支持 {{date}}、{{year}}、{{month}}、{{day}}、{{weekday}}、{{time}}、{{cursor}}。浏览缺记日期不落盘。
- 默认本地自动保存，可关闭并使用 ⌘S。⌘F 查找，⇧⌘H 替换，⌘N 在普通工作区新建。⌘W 隐藏窗口，⌘Q 处理未保存内容并退出。
- 发现外部改动时先用「另存 Markdown 副本」保存到新路径，再对照磁盘版本。旧 .folio-archive 目录仍隐藏，原有内容留在原处。应用不提供独立备份，建议初次使用时先用副本试写。
- Git 仅由「提交并推送」触发。使用已有远端跟踪分支和本机 Git 凭证。确认推送会包含该分支此前尚未推送的提交。Journal 默认选中今天之前新增或修改的日记。

## 编辑兼容性

编辑器由 Folio 独立维护。正文保留列表层级、表格列对齐、图片、公式、Mermaid、标签着色和 PDF 导出。粘贴网页时丢弃装饰样式，跨应用复制只提供文本。

旧扩展不再提供专用编辑界面。未修改块优先复用源文。保存时若检测到文档头、受保护的 HTML 或扩展行发生变化，或表格无法用管道语法表示，写入会停止。此时先复制未保存的正文到安全位置，再撤销相关编辑。保护检查按行比较，同一行的普通文字变化也可能触发提示。

## 从源码运行

需要 Go 1.27.3。应用优先支持 macOS，Linux 离屏测试需要系统字体和 Pango。根模块用本地 replace 引入编辑器，编辑器不依赖根模块。

~~~sh
go run .
go test ./...
(cd markdown && go test ./...)
bash packaging/dmg.sh   # macOS，需 Python 3 和 Xcode 命令行工具
~~~

版本与构建号读取 packaging/version.json。在 macOS 上构建会临时签名、创建镜像、验证挂载及双架构、复制到临时 Applications、卸载镜像，再用隔离配置启动当前架构进程 5 秒。输出在 dist，分发 DMG 和 SHA256SUMS。单独运行 `python3 packaging/macos.py` 仅生成跨平台打包中间件 ZIP，不能替代签名和镜像检查。

参见[变更记录](CHANGELOG.md)、[设计决策](design.md)、[语义文件树](semantic.toml)和[第三方声明](THIRD_PARTY.md)。

GitHub Actions 的 macOS candidate 仅在 dev 构建。工作流、构建脚本或版本清单推送到 dev 时生成限期 Artifact。工作流进入默认分支后也可手动选择 dev 运行。任务不创建标签或 Release。
