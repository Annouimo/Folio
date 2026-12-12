# 编辑器移植基线

调研参考 [ArcMD b0e9c68](https://github.com/Ciao1019/ArcMD/tree/b0e9c68ca813b9f83b2bf56abd3547574906a76a) 与 [MyGo v1.0.0-beta.9](https://github.com/egoist/mygo/tree/a2ee2441a52726bc53281b41c80d349265b121e2)，模块声明沿用 Go 1.27.3。尚未引入上游代码。调研只有源码分析和空格规则模拟，独立编译及 macOS 手感待验证。

1. 在上游模块边界内以 MyGo 窗口挂载长期存活的 editor.Editor 和逐帧 editor.View。先验证中文输入、光标、公式与 Markdown 往返，再提取公开接口。仅复制 Buffer 会丢失视图交互。
2. 核对 internal 包、字体、菜单、剪贴板和平台输入服务。保留必要依赖，逐项解除外围耦合。数学字体代码引用 PDF，裁剪前先检查编译关系。
3. 在同一台 Mac 对照原应用，使用相同字体、窗口宽度和写作设置。验证软换行、候选窗、撤销、工作区切换及自动保存。比较原文、修改后的差异和再次保存的字节。
4. 移植时记录实际提交、文件来源及本地修改。核查 ArcMD、MyGo、Textus 的 MIT 声明，逐项核对 KaTeX 字体来源、OFL、图标与传递依赖，随实际引入的文件保留许可及署名。
