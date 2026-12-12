package markdown

// 默认采用实际使用的 ArcMD 写作偏好，保留用户调整能力。
// 新文档从正文开始。换行符自动沿用原文件，新文件使用 LF。
// 开启打字机滚动。进入专注模式时淡化其他段落。
// 开启括号与引号自动配对、中英文间自动加空格。默认复制保留 Markdown 格式。
// 开启代码块自动换行和粘贴代码自动格式化，Shift 粘贴保留原文。
//
// AutoSpace 在输入确认时处理左侧边界，不扫描旧文。分别验证中文组合输入、
// 整段粘贴、已有空格、代码、行内公式及链接目标，避免误改源码。
//
// 默认字体、字号、行距、段间距和正文最大宽度沿用 ArcMD。
// 初版开放字体与字号调整，所有工作区共享；其余排版参数沿用上游默认值。

type Preferences struct {
	Font                                                                string
	Size                                                                float32
	NoSpacing, NoPair, NoTypewriter, NoWrap, NoFormat, PlainCopy, Focus bool
}
