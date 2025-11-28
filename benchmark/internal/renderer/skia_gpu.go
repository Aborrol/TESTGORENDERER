package renderer

import (
	"fmt"
	"image"
	"image/color"
	"sync"

	"github.com/user/gorenderer-benchmark/internal/config"
)

// GPURenderer реализует рендеринг с использованием GPU через Skia
type GPURenderer struct {
	width        int
	height       int
	fps          int
	layerRenderer *LayerRenderer
	mu           sync.Mutex
	initialized  bool
	
	// Буфер для кадра
	frameBuffer *image.RGBA
}

// NewGPURenderer создаёт новый GPU рендерер
func NewGPURenderer(cfg RendererConfig) (*GPURenderer, error) {
	return &GPURenderer{
		width:        cfg.Width,
		height:       cfg.Height,
		fps:          cfg.FPS,
		layerRenderer: NewLayerRenderer(),
	}, nil
}

// Initialize инициализирует GPU контекст
func (r *GPURenderer) Initialize() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	if r.initialized {
		return nil
	}
	
	// NOTE: В реальной реализации здесь будет инициализация Skia GPU контекста
	// через github.com/ddkwork/golibrary/skia
	//
	// Пример:
	// r.grContext = skia.NewGrContext()
	// r.surface = skia.NewGPUSurface(r.grContext, r.width, r.height)
	//
	// Для бенчмарка используем software рендеринг с симуляцией GPU
	// Это позволяет протестировать архитектуру без зависимости от GPU
	
	// Создаём буфер кадра
	r.frameBuffer = image.NewRGBA(image.Rect(0, 0, r.width, r.height))
	
	r.initialized = true
	return nil
}

// RenderFrame рендерит один кадр
func (r *GPURenderer) RenderFrame(frameNum int, template *config.Template) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	if !r.initialized {
		return nil, fmt.Errorf("renderer not initialized")
	}
	
	// Очищаем буфер
	r.clearBuffer()
	
	// NOTE: В реальной реализации с Skia GPU:
	// canvas := r.surface.GetCanvas()
	// canvas.Clear(skia.ColorTransparent)
	// ... рендеринг слоёв через Skia API ...
	// r.surface.Flush()
	// pixels := r.surface.ReadPixels()
	
	// Рендерим слои через LayerRenderer
	if err := r.layerRenderer.RenderLayers(r.frameBuffer, template, frameNum); err != nil {
		return nil, fmt.Errorf("failed to render layers: %w", err)
	}
	
	// Возвращаем копию пикселей
	pixels := make([]byte, len(r.frameBuffer.Pix))
	copy(pixels, r.frameBuffer.Pix)
	
	return pixels, nil
}

// clearBuffer очищает буфер кадра
func (r *GPURenderer) clearBuffer() {
	transparent := color.RGBA{0, 0, 0, 0}
	bounds := r.frameBuffer.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r.frameBuffer.Set(x, y, transparent)
		}
	}
}

// Cleanup освобождает ресурсы GPU
func (r *GPURenderer) Cleanup() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	if !r.initialized {
		return nil
	}
	
	// NOTE: В реальной реализации:
	// r.surface.Release()
	// r.grContext.Release()
	
	r.layerRenderer.ClearCache()
	r.frameBuffer = nil
	r.initialized = false
	
	return nil
}

// GetType возвращает тип рендерера
func (r *GPURenderer) GetType() string {
	return "GPU"
}

// GetWidth возвращает ширину рендера
func (r *GPURenderer) GetWidth() int {
	return r.width
}

// GetHeight возвращает высоту рендера
func (r *GPURenderer) GetHeight() int {
	return r.height
}

// GetFPS возвращает FPS
func (r *GPURenderer) GetFPS() int {
	return r.fps
}

// IsInitialized проверяет, инициализирован ли рендерер
func (r *GPURenderer) IsInitialized() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.initialized
}

