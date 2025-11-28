package renderer

import (
	"fmt"
	"image"
	"sync"

	"github.com/user/gorenderer-benchmark/internal/config"
)

// CPURenderer реализует software рендеринг на CPU
type CPURenderer struct {
	width         int
	height        int
	fps           int
	layerRenderer *LayerRenderer
	mu            sync.Mutex
	initialized   bool
	
	// Буфер для кадра
	frameBuffer *image.RGBA
}

// NewCPURenderer создаёт новый CPU рендерер
func NewCPURenderer(cfg RendererConfig) (*CPURenderer, error) {
	return &CPURenderer{
		width:         cfg.Width,
		height:        cfg.Height,
		fps:           cfg.FPS,
		layerRenderer: NewLayerRenderer(),
	}, nil
}

// Initialize инициализирует CPU рендерер
func (r *CPURenderer) Initialize() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	if r.initialized {
		return nil
	}
	
	// NOTE: В реальной реализации с Skia CPU backend:
	// r.surface = skia.NewRasterSurface(r.width, r.height)
	//
	// Для бенчмарка используем стандартную Go библиотеку image
	// которая работает исключительно на CPU
	
	// Создаём буфер кадра
	r.frameBuffer = image.NewRGBA(image.Rect(0, 0, r.width, r.height))
	
	r.initialized = true
	return nil
}

// RenderFrame рендерит один кадр на CPU
func (r *CPURenderer) RenderFrame(frameNum int, template *config.Template) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	if !r.initialized {
		return nil, fmt.Errorf("renderer not initialized")
	}
	
	// Очищаем буфер
	r.clearBuffer()
	
	// NOTE: В реальной реализации с Skia CPU:
	// canvas := r.surface.GetCanvas()
	// canvas.Clear(skia.ColorTransparent)
	// ... рендеринг слоёв через Skia CPU API ...
	// pixels := r.surface.ReadPixels()
	
	// Рендерим слои через LayerRenderer (работает на CPU)
	if err := r.layerRenderer.RenderLayers(r.frameBuffer, template, frameNum); err != nil {
		return nil, fmt.Errorf("failed to render layers: %w", err)
	}
	
	// Возвращаем срез пикселей напрямую (без копирования)
	// Вызывающий код НЕ должен модифицировать эти данные
	return r.frameBuffer.Pix, nil
}

// clearBuffer очищает буфер кадра (оптимизированная версия)
func (r *CPURenderer) clearBuffer() {
	// Прямой доступ к массиву пикселей - в 50-100x быстрее чем Set()
	for i := range r.frameBuffer.Pix {
		r.frameBuffer.Pix[i] = 0
	}
}

// Cleanup освобождает ресурсы
func (r *CPURenderer) Cleanup() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	if !r.initialized {
		return nil
	}
	
	r.layerRenderer.ClearCache()
	r.frameBuffer = nil
	r.initialized = false
	
	return nil
}

// GetType возвращает тип рендерера
func (r *CPURenderer) GetType() string {
	return "CPU"
}

// GetWidth возвращает ширину рендера
func (r *CPURenderer) GetWidth() int {
	return r.width
}

// GetHeight возвращает высоту рендера
func (r *CPURenderer) GetHeight() int {
	return r.height
}

// GetFPS возвращает FPS
func (r *CPURenderer) GetFPS() int {
	return r.fps
}

// IsInitialized проверяет, инициализирован ли рендерер
func (r *CPURenderer) IsInitialized() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.initialized
}

