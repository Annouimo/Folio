# 编辑器来源与许可

最初提取自 [Ciao1019/ArcMD b0e9c68ca813b9f83b2bf56abd3547574906a76a](https://github.com/Ciao1019/ArcMD/tree/b0e9c68ca813b9f83b2bf56abd3547574906a76a)，当时使用 [MyGo v1.0.0-beta.9](https://github.com/egoist/mygo/tree/a2ee2441a52726bc53281b41c80d349265b121e2) 和 Go 1.27.3。后续由 Folio 独立维护。功能取舍见 [doc.go](doc.go)。

## 来源及再分发

[ArcMD](licenses/ArcMD)、[MyGo](licenses/MyGo)、[Textus](licenses/third_party/textus/LICENSE) 保留 MIT 全文。ArcMD 的[第三方记录](licenses/third_party/README.md)及其声明目录按原样保留，部分项目只用于上游应用。Lucide SVG 含 Feather 的 MIT 部分，保留[完整授权](licenses/Lucide)。图标嵌入 editor/icons.go，未将应用层图标库整体移入。

[六款公式字体](internal/editor/fonts)均逐字节匹配 [KaTeX 0.16.22](https://registry.npmjs.org/katex/-/katex-0.16.22.tgz) 的 package/dist/fonts 同名文件。包含 Main Regular/Bold、Math Italic/BoldItalic、AMS Regular 与 Size1 Regular。字体未修改，保留 [SIL OFL 1.1](licenses/third_party/katex/OFL.txt) 的版权、保留名和 [KaTeX MIT](licenses/third_party/katex/LICENSE)。不依赖网络或 JS。purego、typesetting 及 golang.org/x 各模块许可见 [licenses](licenses)，构建包的 Contents/Resources/Licenses 随附这些文件。
