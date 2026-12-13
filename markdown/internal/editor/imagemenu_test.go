package editor

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestInlineImageContextMenuAndTextSelectionIsolation(t *testing.T) {
	bmp := testSolidBitmap(32, 32, color.RGBA{R: 20, G: 160, B: 90, A: 255})
	md := `Prefix <a href="https://example.com"><img src="assets/badge.png" alt="Badge" width="24"></a> suffix` + "\n"
	e := New(md)

	var (
		copiedImg   []string
		savedImg    []string
		replacedAt  int = -1
		uploadedAt  int = -1
		trashedPath string
		openedLink  string
		inTrans     []ImageTransform
	)
	tt := ui.NewTester(func() {
		c := ui.Current()

		w := c.Size().Get().Width
		View(e, Options{
			Width: w,
			Theme: c.Theme(),
			LoadImage: func(u string) ImageResource {
				return ImageResource{Bitmap: bmp, Width: 32, Height: 32, Local: true}
			},
			ResolveImagePath:   func(u string) string { return "/space/" + u },
			CopyImage:          func(u string) { copiedImg = append(copiedImg, u) },
			SaveImageAs:        func(u string) { savedImg = append(savedImg, u) },
			ReplaceInlineImage: func(at int, u string) { replacedAt = at },
			TransformImage:     func(id string, at int, u string, op ImageTransform) { inTrans = append(inTrans, op) },
			UploadImageToHost:  func(id string, at int, u string) { uploadedAt = at },
			CanTrashImage:      func(u string) bool { return true },
			TrashImageFile:     func(u string) bool { trashedPath = u; return true },
			OpenLink:           func(u string) { openedLink = u },
		})
	}, 900, 500)
	focus(e, tt)

	docB, _ := tt.Find("文档")
	obj := e.rows[0].layout.objects[0]
	ix := docB.X + e.rows[0].x + obj.rect.X + obj.rect.W/2
	iy := docB.Y + e.rows[0].y + obj.rect.Y + obj.rect.H/2
	tt.MoveTo(ui.Point{X: ix, Y: iy})
	tt.Frame()

	// Multi-char text selection keeps the standard text context menu.
	e.SetSelection(0, 6)
	tt.Frame()
	tt.RightClickAt(ui.Point{X: ix, Y: iy})
	textTexts := tt.Texts()
	if !slices.Contains(textTexts, "复制") || slices.Contains(textTexts, "调整大小") {
		t.Fatalf("multi-char selection should show text context menu, got %v", textTexts)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Collapsed caret right-click on inline image opens inline image menu.
	e.SetSelection(0, 0)
	tt.MoveTo(ui.Point{X: ix, Y: iy})
	tt.Frame()
	tt.RightClickAt(ui.Point{X: ix, Y: iy})
	imenu := tt.Texts()
	for _, want := range []string{"放大查看", "复制图片", "复制更多", "另存为…", "编辑链接与说明…", "旋转与翻转", "重新选择图片…", "上传到图床", "打开目标链接", "删除", "删除并移至废纸篓"} {
		if !slices.Contains(imenu, want) {
			t.Fatalf("inline image menu missing %q; got %v", want, imenu)
		}
	}
	if err := tt.Click("复制图片"); err != nil {
		t.Fatalf("inline 复制图片: %v", err)
	}
	tt.Frame()
	tt.RightClickAt(ui.Point{X: ix, Y: iy})
	if err := tt.Click("另存为…"); err != nil {
		t.Fatalf("inline 另存为…: %v", err)
	}
	tt.Frame()
	tt.RightClickAt(ui.Point{X: ix, Y: iy})
	if err := tt.Click("重新选择图片…"); err != nil {
		t.Fatalf("inline 重新选择图片…: %v", err)
	}
	tt.Frame()
	tt.RightClickAt(ui.Point{X: ix, Y: iy})
	if err := tt.Click("上传到图床"); err != nil {
		t.Fatalf("inline 上传到图床: %v", err)
	}
	tt.Frame()
	tt.RightClickAt(ui.Point{X: ix, Y: iy})
	if err := tt.Click("打开目标链接"); err != nil {
		t.Fatalf("inline 打开目标链接: %v", err)
	}
	tt.Frame()
	tt.RightClickAt(ui.Point{X: ix, Y: iy})
	if err := tt.Click("旋转与翻转"); err != nil {
		t.Fatalf("inline open 旋转与翻转: %v", err)
	}
	tt.Frame()
	if err := tt.Click("水平翻转"); err != nil {
		t.Fatalf("inline choose 水平翻转: %v", err)
	}
	tt.Frame()
	if len(inTrans) != 1 || inTrans[0] != ImageFlipH {
		t.Fatalf("inline transforms = %v", inTrans)
	}
	if len(copiedImg) != 1 || len(savedImg) != 1 || replacedAt < 0 || uploadedAt < 0 || openedLink != "https://example.com" {
		t.Fatalf("inline callbacks mismatch: copy=%v save=%v rep=%d up=%d link=%q", copiedImg, savedImg, replacedAt, uploadedAt, openedLink)
	}

	tt.RightClickAt(ui.Point{X: ix, Y: iy})
	if err := tt.Click("删除并移至废纸篓"); err != nil {
		t.Fatalf("inline 删除并移至废纸篓: %v", err)
	}
	tt.Frame()
	if trashedPath != "assets/badge.png" || strings.Contains(e.Doc.Blocks[0].Text(), "\ufffc") {
		t.Fatalf("inline delete+trash failed: trashed=%q text=%q", trashedPath, e.Doc.Blocks[0].Text())
	}
}

// Drawn menus are native UI elements and expose their labels through the tester's tree.
func choosePopoverItem(tt *ui.Tester, labels ...string) error {
	for _, label := range labels {
		if err := tt.Click(label); err != nil {
			return err
		}
	}
	return nil
}
