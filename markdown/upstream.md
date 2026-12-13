# 编辑器移植基线

## 版本与组织

以 [Ciao1019/ArcMD b0e9c68ca813b9f83b2bf56abd3547574906a76a](https://github.com/Ciao1019/ArcMD/tree/b0e9c68ca813b9f83b2bf56abd3547574906a76a) 为准，保持 [MyGo v1.0.0-beta.9](https://github.com/egoist/mygo/tree/a2ee2441a52726bc53281b41c80d349265b121e2) 和 Go 1.27.3。先在原仓库通过 MyGo 测试窗口运行 TestAutoSpaceBetweenChineseAndLatin，再提取编辑器和测试的包闭包。Linux 离屏渲染可验证逻辑，尚未在 Mac 对照手感。

- internal 下同名目录源自 ArcMD/internal，含原测试及测试素材。统一把 Go import 前缀改为本模块。editor、document、textlayout、canvasinput、tex、mermaid、pdf、imagecodec、i18n、uimenu、uistate 负责核心工作。uitest 用于上游测试。
- bookdoc、database、dbview、fsutil、mindmap、pdfdoc、pinyin、vault、whiteboard、wiki 仍保留在包或测试依赖中。数据库使用独立的存储、视图与嵌入引用，不属于普通日记文件。宿主不接入数据库、白板、思维导图服务，不主动删除已有文档中的扩展语法。暂未把所有扩展的解析和编译依赖剥离。未移植 internal/app、智能助手、同步、索引、更新器。
- editor.go 与 options.go 是公开入口。宿主长期持有 New(source) 返回值，在 MyGo 视图中调用 View，设置 Width 和 Theme。Changed 包含选区通知，比较 Revision 后再判断是否有已提交编辑。Composing 时不存。界面线程调用 Snapshot 取得独立的导出函数，后台执行该函数，成功后只确认取样时的版本。PDF 在绘图线程分页。
- 本地差异在 editor/view.go、tools.go、menus.go、autospace.go。使用主题强调色绘光标，精简选择工具条与白板入口，保护正在编辑的公式与链接目标。禁用宿主标签回调，沿用普通命中与着色。Linux 在 textlayout/layout.go 把 Pango 不识别宽度的前导制表占位符映射为四列，文档仍为一个 UTF-16 单元。tex/layout.go 在 Linux 给分数线预留额外像素。两项排版修正不改变 CoreText 路径。
- Folio 在 header.go 隐藏页首添加入口，保留导入数据。clipboard.go 仅写 transfer.Text。macOS 的 ime_darwin.go 读取 NSPasteboard.changeCount，普通复制只在当前进程保留小于 16 MiB 的片段。代次或文本不同则按外部粘贴处理。纯文本复制清除内部片段。
- Folio 在 view.go 和 scrollposition.go 挂接正文滚动条淡出，ime_darwin.go 查询系统 NSScroller 样式。正文排版和输入路径沿用上游。
- 升级时从固定 SHA 比较同名目录，重施以上变更，先对照原版测试，再在本模块运行 go test ./...。真机重点核实候选窗、软换行、应答链、滚动、公式和撤销。应用侧另跑跨工作区自动保存与磁盘冲突测试。

## 来源及再分发

[ArcMD](licenses/ArcMD)、[MyGo](licenses/MyGo)、[Textus](licenses/third_party/textus/LICENSE) 保留 MIT 全文。ArcMD 的[第三方记录](licenses/third_party/README.md)及其声明目录按原样保留，部分项目只用于上游应用。Lucide SVG 含 Feather 的 MIT 部分，保留[完整授权](licenses/Lucide)。图标嵌入 editor/icons.go，未将应用层图标库整体移入。

[六款公式字体](internal/editor/fonts)均逐字节匹配 [KaTeX 0.16.22](https://registry.npmjs.org/katex/-/katex-0.16.22.tgz) 的 package/dist/fonts 同名文件。包含 Main Regular/Bold、Math Italic/BoldItalic、AMS Regular 与 Size1 Regular。字体未修改，保留 [SIL OFL 1.1](licenses/third_party/katex/OFL.txt) 的版权、保留名和 [KaTeX MIT](licenses/third_party/katex/LICENSE)。不依赖网络或 JS。purego、typesetting 及 golang.org/x 各模块许可见 [licenses](licenses)，构建包的 Contents/Resources/Licenses 随附这些文件。
