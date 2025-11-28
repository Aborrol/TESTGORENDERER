package renderer

import (
	"fmt"

	"github.com/user/gorenderer-benchmark/internal/config"
)

// RendererType определяет тип рендерера
type RendererType string

const (
	RendererTypeGPU RendererType = "gpu"
	RendererTypeCPU RendererType = "cpu"
)

// Renderer определяет интерфейс для рендеринга кадров
type Renderer interface {
	// Initialize инициализирует рендерер
	Initialize() error

	// RenderFrame рендерит один кадр и возвращает данные в формате RGBA
	RenderFrame(frameNum int, template *config.Template) ([]byte, error)

	// Cleanup освобождает ресурсы
	Cleanup() error

	// GetType возвращает тип рендерера ("GPU" или "CPU")
	GetType() string

	// GetWidth возвращает ширину рендера
	GetWidth() int

	// GetHeight возвращает высоту рендера
	GetHeight() int
}

// RendererConfig содержит конфигурацию для создания рендерера
type RendererConfig struct {
	Width  int
	Height int
	FPS    int
}

// NewRenderer создаёт рендерер указанного типа
func NewRenderer(rendererType RendererType, cfg RendererConfig) (Renderer, error) {
	switch rendererType {
	case RendererTypeGPU:
		return NewGPURenderer(cfg)
	case RendererTypeCPU:
		return NewCPURenderer(cfg)
	default:
		return nil, fmt.Errorf("unknown renderer type: %s", rendererType)
	}
}

// NewRenderers создаёт оба рендерера для сравнения
func NewRenderers(cfg RendererConfig) (gpu Renderer, cpu Renderer, err error) {
	gpu, err = NewGPURenderer(cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create GPU renderer: %w", err)
	}

	cpu, err = NewCPURenderer(cfg)
	if err != nil {
		gpu.Cleanup()
		return nil, nil, fmt.Errorf("failed to create CPU renderer: %w", err)
	}

	return gpu, cpu, nil
}

// ParseRendererType парсит строку в тип рендерера
func ParseRendererType(s string) (RendererType, error) {
	switch s {
	case "gpu", "GPU":
		return RendererTypeGPU, nil
	case "cpu", "CPU":
		return RendererTypeCPU, nil
	default:
		return "", fmt.Errorf("invalid renderer type: %s (expected 'gpu' or 'cpu')", s)
	}
}
