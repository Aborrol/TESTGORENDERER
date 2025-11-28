package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// VideoConfig описывает параметры видео
type VideoConfig struct {
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	FPS      int     `json:"fps"`
	Duration float64 `json:"duration"`
}

// Position описывает позицию элемента
type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Size описывает размер элемента
type Size struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Animation описывает анимацию слоя
type Animation struct {
	Type     string  `json:"type"`     // fade, slide, rotate, scale
	From     any     `json:"from"`     // начальное значение (float64 или Position)
	To       any     `json:"to"`       // конечное значение (float64 или Position)
	Easing   string  `json:"easing"`   // linear, easeInQuad, easeOutQuad, easeInOutQuad, easeOutCubic
	Duration float64 `json:"duration"` // длительность в секундах
	Delay    float64 `json:"delay"`    // задержка перед началом (в секундах от начала видео)
}

// IsActive проверяет, активна ли анимация в указанное время
func (a *Animation) IsActive(currentTime float64) bool {
	if a == nil {
		return false
	}
	return currentTime >= a.Delay && currentTime < a.Delay+a.Duration
}

// GetProgress возвращает прогресс анимации (0.0 - 1.0) для указанного времени
func (a *Animation) GetProgress(currentTime float64) float64 {
	if a == nil || currentTime < a.Delay {
		return 0
	}
	if currentTime >= a.Delay+a.Duration {
		return 1
	}
	return (currentTime - a.Delay) / a.Duration
}

// IsCompleted проверяет, завершена ли анимация
func (a *Animation) IsCompleted(currentTime float64) bool {
	if a == nil {
		return true
	}
	return currentTime >= a.Delay+a.Duration
}

// IsNotStarted проверяет, не началась ли ещё анимация
func (a *Animation) IsNotStarted(currentTime float64) bool {
	if a == nil {
		return true
	}
	return currentTime < a.Delay
}

// Layer описывает слой в шаблоне
type Layer struct {
	ID         string      `json:"id"`
	Type       string      `json:"type"` // image, color, text
	ZIndex     int         `json:"zIndex"`
	Source     string      `json:"source"`  // путь к изображению или URL
	Color      string      `json:"color"`   // цвет фона или текста
	Content    string      `json:"content"` // текст для text слоя
	Font       string      `json:"font"`    // путь к шрифту
	FontSize   float64     `json:"fontSize"`
	Position   *Position   `json:"position"`
	Size       *Size       `json:"size"`
	Anchor     string      `json:"anchor"` // center, top-left, top-right, bottom-left, bottom-right
	MaxWidth   float64     `json:"maxWidth"`
	Animation  *Animation  `json:"animation"`  // одиночная анимация (для обратной совместимости)
	Animations []Animation `json:"animations"` // множественные анимации
}

// GetAnimations возвращает все анимации слоя (объединяет animation и animations)
func (l *Layer) GetAnimations() []Animation {
	var result []Animation

	// Добавляем одиночную анимацию, если она есть
	if l.Animation != nil {
		result = append(result, *l.Animation)
	}

	// Добавляем множественные анимации
	result = append(result, l.Animations...)

	return result
}

// GetActiveAnimations возвращает активные анимации для указанного времени
func (l *Layer) GetActiveAnimations(currentTime float64) []Animation {
	var active []Animation

	for _, anim := range l.GetAnimations() {
		if anim.IsActive(currentTime) {
			active = append(active, anim)
		}
	}

	return active
}

// Template описывает полную конфигурацию шаблона
type Template struct {
	Version  string      `json:"version"`
	Video    VideoConfig `json:"video"`
	Layers   []Layer     `json:"layers"`
	BasePath string      `json:"-"` // путь к директории шаблона
}

// ProductData содержит данные о товаре для подстановки
type ProductData struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	USP      string `json:"usp"`
	ImageURL string `json:"image_url"`
	Image    string `json:"image"` // альтернативное поле для image
}

// GetImagePath возвращает путь к изображению товара
func (p *ProductData) GetImagePath() string {
	if p.ImageURL != "" {
		return p.ImageURL
	}
	return p.Image
}

// ProductList содержит список товаров для пакетного рендеринга
type ProductList struct {
	Products []ProductData `json:"products"`
}

// LoadProductList загружает список товаров из JSON файла
func LoadProductList(filePath string) (*ProductList, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read products file: %w", err)
	}

	var list ProductList
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("failed to parse products JSON: %w", err)
	}

	if len(list.Products) == 0 {
		return nil, fmt.Errorf("products list is empty")
	}

	return &list, nil
}

// LoadTemplate загружает конфигурацию шаблона из JSON файла
func LoadTemplate(templatePath string) (*Template, error) {
	configPath := filepath.Join(templatePath, "config.json")

	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var template Template
	if err := json.Unmarshal(data, &template); err != nil {
		return nil, fmt.Errorf("failed to parse config JSON: %w", err)
	}

	template.BasePath = templatePath

	// Валидация
	if err := template.Validate(); err != nil {
		return nil, fmt.Errorf("invalid template config: %w", err)
	}

	return &template, nil
}

// Validate проверяет корректность конфигурации
func (t *Template) Validate() error {
	if t.Video.Width <= 0 || t.Video.Height <= 0 {
		return fmt.Errorf("video dimensions must be positive")
	}
	if t.Video.FPS <= 0 {
		return fmt.Errorf("FPS must be positive")
	}
	if t.Video.Duration <= 0 {
		return fmt.Errorf("duration must be positive")
	}
	if len(t.Layers) == 0 {
		return fmt.Errorf("at least one layer is required")
	}

	for i, layer := range t.Layers {
		if layer.ID == "" {
			return fmt.Errorf("layer %d: id is required", i)
		}
		if layer.Type == "" {
			return fmt.Errorf("layer %d: type is required", i)
		}
		if layer.Type != "image" && layer.Type != "color" && layer.Type != "text" {
			return fmt.Errorf("layer %d: invalid type '%s'", i, layer.Type)
		}
	}

	return nil
}

// TotalFrames возвращает общее количество кадров
func (t *Template) TotalFrames() int {
	return int(t.Video.Duration * float64(t.Video.FPS))
}

// ApplyProductData подставляет данные товара в шаблон
func (t *Template) ApplyProductData(product *ProductData) *Template {
	// Создаём копию шаблона
	result := *t
	result.Layers = make([]Layer, len(t.Layers))

	for i, layer := range t.Layers {
		newLayer := layer

		// Подстановка переменных в текст
		if layer.Type == "text" && layer.Content != "" {
			newLayer.Content = replaceVariables(layer.Content, product)
		}

		// Подстановка переменных в путь к изображению
		if layer.Type == "image" && layer.Source != "" {
			newLayer.Source = replaceVariables(layer.Source, product)
		}

		result.Layers[i] = newLayer
	}

	return &result
}

// replaceVariables заменяет переменные в строке
func replaceVariables(s string, product *ProductData) string {
	if product == nil {
		return s
	}

	s = strings.ReplaceAll(s, "{{product_title}}", product.Title)
	s = strings.ReplaceAll(s, "{{product_usp}}", product.USP)
	s = strings.ReplaceAll(s, "{{product_image_url}}", product.ImageURL)

	return s
}

// GetAbsolutePath возвращает абсолютный путь к ресурсу относительно шаблона
func (t *Template) GetAbsolutePath(relativePath string) string {
	if filepath.IsAbs(relativePath) {
		return relativePath
	}
	return filepath.Join(t.BasePath, relativePath)
}

// ParseAnimation парсит значения анимации в правильные типы
func (a *Animation) ParseAnimation() (fromPos, toPos *Position, fromVal, toVal float64, isPositional bool) {
	if a == nil {
		return nil, nil, 0, 0, false
	}

	switch a.Type {
	case "slide":
		isPositional = true
		if fromMap, ok := a.From.(map[string]interface{}); ok {
			fromPos = &Position{
				X: getFloat(fromMap, "x"),
				Y: getFloat(fromMap, "y"),
			}
		}
		if toMap, ok := a.To.(map[string]interface{}); ok {
			toPos = &Position{
				X: getFloat(toMap, "x"),
				Y: getFloat(toMap, "y"),
			}
		}
	case "fade", "scale", "rotate":
		isPositional = false
		fromVal = toFloat(a.From)
		toVal = toFloat(a.To)
	}

	return
}

func getFloat(m map[string]interface{}, key string) float64 {
	if v, ok := m[key]; ok {
		return toFloat(v)
	}
	return 0
}

func toFloat(v interface{}) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case int:
		return float64(val)
	case int64:
		return float64(val)
	default:
		return 0
	}
}
