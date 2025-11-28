package renderer

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"sort"
	"strings"

	"github.com/user/gorenderer-benchmark/internal/config"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// faceKey ключ для кэша font.Face
type faceKey struct {
	path string
	size float64
}

// LayerRenderer отвечает за рендеринг слоёв
type LayerRenderer struct {
	fontCache  map[string]*opentype.Font
	faceCache  map[faceKey]font.Face
	imageCache map[string]image.Image
}

// NewLayerRenderer создаёт новый LayerRenderer
func NewLayerRenderer() *LayerRenderer {
	return &LayerRenderer{
		fontCache:  make(map[string]*opentype.Font),
		faceCache:  make(map[faceKey]font.Face),
		imageCache: make(map[string]image.Image),
	}
}

// RenderLayers рендерит все слои шаблона на изображение
func (lr *LayerRenderer) RenderLayers(img *image.RGBA, template *config.Template, frameNum int) error {
	// Сортируем слои по z-index
	layers := make([]config.Layer, len(template.Layers))
	copy(layers, template.Layers)
	sort.Slice(layers, func(i, j int) bool {
		return layers[i].ZIndex < layers[j].ZIndex
	})

	// Рендерим каждый слой
	for _, layer := range layers {
		if err := lr.renderLayer(img, &layer, template, frameNum); err != nil {
			return fmt.Errorf("failed to render layer '%s': %w", layer.ID, err)
		}
	}

	return nil
}

// renderLayer рендерит один слой
func (lr *LayerRenderer) renderLayer(img *image.RGBA, layer *config.Layer, template *config.Template, frameNum int) error {
	// Вычисляем состояние анимации
	animState := CalculateAnimationState(layer, frameNum, template.Video.FPS)

	switch layer.Type {
	case "color":
		return lr.renderColorLayer(img, layer, animState)
	case "image":
		return lr.renderImageLayer(img, layer, template, animState)
	case "text":
		return lr.renderTextLayer(img, layer, template, animState)
	default:
		return fmt.Errorf("unknown layer type: %s", layer.Type)
	}
}

// renderColorLayer рендерит слой с заливкой цветом (оптимизированная версия)
func (lr *LayerRenderer) renderColorLayer(img *image.RGBA, layer *config.Layer, animState AnimationState) error {
	c, err := parseColor(layer.Color)
	if err != nil {
		return err
	}

	// Применяем прозрачность из анимации
	c = applyOpacity(c, animState.Opacity)

	// Прямой доступ к пикселям - в 50-100x быстрее чем Set()
	pix := img.Pix
	stride := img.Stride
	bounds := img.Bounds()

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		rowStart := y * stride
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			i := rowStart + x*4
			pix[i+0] = c.R
			pix[i+1] = c.G
			pix[i+2] = c.B
			pix[i+3] = c.A
		}
	}

	return nil
}

// renderImageLayer рендерит слой с изображением
func (lr *LayerRenderer) renderImageLayer(img *image.RGBA, layer *config.Layer, template *config.Template, animState AnimationState) error {
	// Получаем путь к изображению
	sourcePath := template.GetAbsolutePath(layer.Source)

	// Загружаем изображение (с кэшированием)
	srcImg, err := lr.loadImage(sourcePath)
	if err != nil {
		return fmt.Errorf("failed to load image '%s': %w", sourcePath, err)
	}

	// Определяем размеры
	srcBounds := srcImg.Bounds()
	width := srcBounds.Dx()
	height := srcBounds.Dy()

	if layer.Size != nil {
		width = int(layer.Size.Width * animState.Scale)
		height = int(layer.Size.Height * animState.Scale)
	} else {
		width = int(float64(width) * animState.Scale)
		height = int(float64(height) * animState.Scale)
	}

	// Вычисляем позицию с учётом anchor
	x, y := calculatePosition(animState.X, animState.Y, width, height, layer.Anchor)

	// Создаём целевой прямоугольник
	dstRect := image.Rect(int(x), int(y), int(x)+width, int(y)+height)

	// Рисуем изображение с учётом прозрачности
	if animState.Opacity >= 1.0 {
		draw.Draw(img, dstRect, srcImg, srcBounds.Min, draw.Over)
	} else {
		// Рисуем с прозрачностью
		drawWithOpacity(img, dstRect, srcImg, srcBounds.Min, animState.Opacity)
	}

	return nil
}

// renderTextLayer рендерит слой с текстом
func (lr *LayerRenderer) renderTextLayer(img *image.RGBA, layer *config.Layer, template *config.Template, animState AnimationState) error {
	if layer.Content == "" {
		return nil
	}

	// Загружаем шрифт
	fontPath := template.GetAbsolutePath(layer.Font)
	fnt, err := lr.loadFont(fontPath)
	if err != nil {
		// Используем fallback - просто рисуем прямоугольник вместо текста
		return lr.renderTextFallback(img, layer, animState)
	}

	// Получаем face из кэша или создаём новый
	fontSize := layer.FontSize * animState.Scale
	face, err := lr.getFace(fontPath, fontSize, fnt)
	if err != nil {
		return fmt.Errorf("failed to get font face: %w", err)
	}
	// НЕ закрываем face - он кэшируется!

	// Парсим цвет текста
	textColor, err := parseColor(layer.Color)
	if err != nil {
		textColor = color.RGBA{0, 0, 0, 255}
	}
	textColor = applyOpacity(textColor, animState.Opacity)

	// Вычисляем позицию текста
	textWidth := measureTextWidth(face, layer.Content)
	textHeight := int(fontSize)
	x, y := calculatePosition(animState.X, animState.Y, textWidth, textHeight, layer.Anchor)

	// Рисуем текст
	drawer := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(textColor),
		Face: face,
		Dot:  fixed.Point26_6{X: fixed.I(int(x)), Y: fixed.I(int(y) + textHeight)},
	}
	drawer.DrawString(layer.Content)

	return nil
}

// renderTextFallback рисует заглушку вместо текста, если шрифт не найден
func (lr *LayerRenderer) renderTextFallback(img *image.RGBA, layer *config.Layer, animState AnimationState) error {
	textColor, _ := parseColor(layer.Color)
	textColor = applyOpacity(textColor, animState.Opacity)

	// Примерные размеры текста
	width := len(layer.Content) * int(layer.FontSize/2)
	height := int(layer.FontSize)

	x, y := calculatePosition(animState.X, animState.Y, width, height, layer.Anchor)

	// Рисуем прямоугольник как заглушку
	for dy := 0; dy < height; dy++ {
		for dx := 0; dx < width; dx++ {
			px := int(x) + dx
			py := int(y) + dy
			if px >= 0 && px < img.Bounds().Dx() && py >= 0 && py < img.Bounds().Dy() {
				img.Set(px, py, textColor)
			}
		}
	}

	return nil
}

// loadImage загружает изображение с кэшированием
func (lr *LayerRenderer) loadImage(path string) (image.Image, error) {
	if cached, ok := lr.imageCache[path]; ok {
		return cached, nil
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	img, _, err := image.Decode(file)
	if err != nil {
		return nil, err
	}

	lr.imageCache[path] = img
	return img, nil
}

// loadFont загружает шрифт с кэшированием
func (lr *LayerRenderer) loadFont(path string) (*opentype.Font, error) {
	if cached, ok := lr.fontCache[path]; ok {
		return cached, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	fnt, err := opentype.Parse(data)
	if err != nil {
		return nil, err
	}

	lr.fontCache[path] = fnt
	return fnt, nil
}

// getFace возвращает font.Face из кэша или создаёт новый
func (lr *LayerRenderer) getFace(path string, size float64, fnt *opentype.Font) (font.Face, error) {
	// Округляем размер до 0.5 для уменьшения количества кэшированных face
	roundedSize := float64(int(size*2+0.5)) / 2

	key := faceKey{path: path, size: roundedSize}

	if cached, ok := lr.faceCache[key]; ok {
		return cached, nil
	}

	face, err := opentype.NewFace(fnt, &opentype.FaceOptions{
		Size:    roundedSize,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil, err
	}

	lr.faceCache[key] = face
	return face, nil
}

// parseColor парсит цвет из строки формата #RRGGBB или #RRGGBBAA
func parseColor(s string) (color.RGBA, error) {
	s = strings.TrimPrefix(s, "#")

	var r, g, b, a uint8 = 0, 0, 0, 255

	switch len(s) {
	case 6:
		_, err := fmt.Sscanf(s, "%02x%02x%02x", &r, &g, &b)
		if err != nil {
			return color.RGBA{}, err
		}
	case 8:
		_, err := fmt.Sscanf(s, "%02x%02x%02x%02x", &r, &g, &b, &a)
		if err != nil {
			return color.RGBA{}, err
		}
	default:
		return color.RGBA{}, fmt.Errorf("invalid color format: %s", s)
	}

	return color.RGBA{R: r, G: g, B: b, A: a}, nil
}

// applyOpacity применяет прозрачность к цвету
func applyOpacity(c color.RGBA, opacity float64) color.RGBA {
	return color.RGBA{
		R: c.R,
		G: c.G,
		B: c.B,
		A: uint8(float64(c.A) * opacity),
	}
}

// calculatePosition вычисляет позицию с учётом anchor
func calculatePosition(x, y float64, width, height int, anchor string) (float64, float64) {
	switch anchor {
	case "center":
		return x - float64(width)/2, y - float64(height)/2
	case "top-left":
		return x, y
	case "top-right":
		return x - float64(width), y
	case "bottom-left":
		return x, y - float64(height)
	case "bottom-right":
		return x - float64(width), y - float64(height)
	case "top-center":
		return x - float64(width)/2, y
	case "bottom-center":
		return x - float64(width)/2, y - float64(height)
	default:
		return x, y
	}
}

// drawWithOpacity рисует изображение с заданной прозрачностью (оптимизированная версия)
func drawWithOpacity(dst *image.RGBA, r image.Rectangle, src image.Image, sp image.Point, opacity float64) {
	// Пытаемся получить прямой доступ к пикселям источника
	srcRGBA, isSrcRGBA := src.(*image.RGBA)

	dstPix := dst.Pix
	dstStride := dst.Stride

	opacityU32 := uint32(opacity * 255)

	for y := r.Min.Y; y < r.Max.Y; y++ {
		srcY := sp.Y + (y - r.Min.Y)
		dstRowStart := y * dstStride

		for x := r.Min.X; x < r.Max.X; x++ {
			srcX := sp.X + (x - r.Min.X)

			var sr, sg, sb, sa uint32

			if isSrcRGBA {
				// Быстрый путь - прямой доступ к пикселям
				srcI := srcY*srcRGBA.Stride + srcX*4
				sr = uint32(srcRGBA.Pix[srcI+0])
				sg = uint32(srcRGBA.Pix[srcI+1])
				sb = uint32(srcRGBA.Pix[srcI+2])
				sa = uint32(srcRGBA.Pix[srcI+3])
			} else {
				// Медленный путь для других форматов
				r, g, b, a := src.At(srcX, srcY).RGBA()
				sr, sg, sb, sa = r>>8, g>>8, b>>8, a>>8
			}

			// Применяем прозрачность
			sa = (sa * opacityU32) / 255

			if sa == 0 {
				continue
			}

			dstI := dstRowStart + x*4
			dr := uint32(dstPix[dstI+0])
			dg := uint32(dstPix[dstI+1])
			db := uint32(dstPix[dstI+2])
			da := uint32(dstPix[dstI+3])

			// Alpha compositing (упрощённая версия для 8-bit)
			invSa := 255 - sa
			outA := sa + (da*invSa)/255

			if outA > 0 {
				outR := (sr*sa + dr*invSa) / outA
				outG := (sg*sa + dg*invSa) / outA
				outB := (sb*sa + db*invSa) / outA

				dstPix[dstI+0] = uint8(outR)
				dstPix[dstI+1] = uint8(outG)
				dstPix[dstI+2] = uint8(outB)
				dstPix[dstI+3] = uint8(outA)
			}
		}
	}
}

// measureTextWidth измеряет ширину текста
func measureTextWidth(face font.Face, text string) int {
	var width fixed.Int26_6
	for _, r := range text {
		advance, ok := face.GlyphAdvance(r)
		if ok {
			width += advance
		}
	}
	return width.Ceil()
}

// ClearCache очищает кэш изображений и шрифтов
func (lr *LayerRenderer) ClearCache() {
	// Закрываем все кэшированные face
	for _, face := range lr.faceCache {
		face.Close()
	}

	lr.fontCache = make(map[string]*opentype.Font)
	lr.faceCache = make(map[faceKey]font.Face)
	lr.imageCache = make(map[string]image.Image)
}
