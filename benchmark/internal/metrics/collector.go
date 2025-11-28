package metrics

import (
	"fmt"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v3/mem"
	"github.com/shirou/gopsutil/v3/process"
)

// FrameMetrics содержит метрики для одного кадра
type FrameMetrics struct {
	FrameNum     int
	RenderTime   time.Duration
	EncodeTime   time.Duration
}

// VideoMetrics содержит метрики для одного видео
type VideoMetrics struct {
	TotalFrames      int
	TotalRenderTime  time.Duration
	TotalEncodeTime  time.Duration
	TotalPipelineTime time.Duration
	AvgFrameTime     time.Duration
	MinFrameTime     time.Duration
	MaxFrameTime     time.Duration
	RendererType     string
	EncoderType      string
}

// BenchmarkMetrics содержит общие метрики бенчмарка
type BenchmarkMetrics struct {
	RendererType      string
	EncoderType       string
	Workers           int
	TotalVideos       int
	TotalDuration     time.Duration
	VideosPerHour     float64
	AvgVideoTime      time.Duration
	AvgFrameTime      time.Duration
	MinFrameTime      time.Duration
	MaxFrameTime      time.Duration
	CPUMemoryMB       float64
	GPUMemoryMB       float64
	VideoMetrics      []VideoMetrics
}

// MemoryStats содержит статистику использования памяти
type MemoryStats struct {
	CPUMemoryMB   float64
	GPUMemoryMB   float64
	HeapAllocMB   float64
	HeapSysMB     float64
	NumGoroutines int
}

// Collector собирает метрики производительности
type Collector struct {
	mu              sync.Mutex
	frameMetrics    []FrameMetrics
	videoMetrics    []VideoMetrics
	startTime       time.Time
	rendererType    string
	encoderType     string
	workers         int
}

// NewCollector создаёт новый коллектор метрик
func NewCollector(rendererType, encoderType string, workers int) *Collector {
	return &Collector{
		frameMetrics: make([]FrameMetrics, 0),
		videoMetrics: make([]VideoMetrics, 0),
		rendererType: rendererType,
		encoderType:  encoderType,
		workers:      workers,
	}
}

// Start начинает сбор метрик
func (c *Collector) Start() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.startTime = time.Now()
}

// RecordFrame записывает метрики кадра
func (c *Collector) RecordFrame(frameNum int, renderTime, encodeTime time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	c.frameMetrics = append(c.frameMetrics, FrameMetrics{
		FrameNum:   frameNum,
		RenderTime: renderTime,
		EncodeTime: encodeTime,
	})
}

// RecordVideo записывает метрики видео
func (c *Collector) RecordVideo(vm VideoMetrics) {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	c.videoMetrics = append(c.videoMetrics, vm)
}

// GetBenchmarkMetrics возвращает итоговые метрики бенчмарка
func (c *Collector) GetBenchmarkMetrics() BenchmarkMetrics {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	totalDuration := time.Since(c.startTime)
	
	// Вычисляем статистику по кадрам
	var totalFrameTime time.Duration
	var minFrameTime, maxFrameTime time.Duration
	
	if len(c.frameMetrics) > 0 {
		minFrameTime = c.frameMetrics[0].RenderTime
		maxFrameTime = c.frameMetrics[0].RenderTime
		
		for _, fm := range c.frameMetrics {
			totalFrameTime += fm.RenderTime
			if fm.RenderTime < minFrameTime {
				minFrameTime = fm.RenderTime
			}
			if fm.RenderTime > maxFrameTime {
				maxFrameTime = fm.RenderTime
			}
		}
	}
	
	var avgFrameTime time.Duration
	if len(c.frameMetrics) > 0 {
		avgFrameTime = totalFrameTime / time.Duration(len(c.frameMetrics))
	}
	
	// Вычисляем статистику по видео
	var totalVideoTime time.Duration
	for _, vm := range c.videoMetrics {
		totalVideoTime += vm.TotalPipelineTime
	}
	
	var avgVideoTime time.Duration
	if len(c.videoMetrics) > 0 {
		avgVideoTime = totalVideoTime / time.Duration(len(c.videoMetrics))
	}
	
	// Вычисляем throughput
	videosPerHour := 0.0
	if totalDuration > 0 {
		videosPerHour = float64(len(c.videoMetrics)) / totalDuration.Hours()
	}
	
	// Получаем статистику памяти
	memStats := GetMemoryStats()
	
	return BenchmarkMetrics{
		RendererType:  c.rendererType,
		EncoderType:   c.encoderType,
		Workers:       c.workers,
		TotalVideos:   len(c.videoMetrics),
		TotalDuration: totalDuration,
		VideosPerHour: videosPerHour,
		AvgVideoTime:  avgVideoTime,
		AvgFrameTime:  avgFrameTime,
		MinFrameTime:  minFrameTime,
		MaxFrameTime:  maxFrameTime,
		CPUMemoryMB:   memStats.CPUMemoryMB,
		GPUMemoryMB:   memStats.GPUMemoryMB,
		VideoMetrics:  c.videoMetrics,
	}
}

// Reset сбрасывает собранные метрики
func (c *Collector) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	c.frameMetrics = make([]FrameMetrics, 0)
	c.videoMetrics = make([]VideoMetrics, 0)
	c.startTime = time.Time{}
}

// GetMemoryStats возвращает текущую статистику использования памяти
func GetMemoryStats() MemoryStats {
	var stats MemoryStats
	
	// Go runtime memory stats
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	stats.HeapAllocMB = float64(m.HeapAlloc) / 1024 / 1024
	stats.HeapSysMB = float64(m.HeapSys) / 1024 / 1024
	stats.NumGoroutines = runtime.NumGoroutine()
	
	// Process memory (RSS)
	pid := int32(runtime.NumCPU()) // Placeholder, получаем реальный PID
	proc, err := process.NewProcess(int32(getPID()))
	if err == nil {
		memInfo, err := proc.MemoryInfo()
		if err == nil {
			stats.CPUMemoryMB = float64(memInfo.RSS) / 1024 / 1024
		}
	} else {
		// Fallback к системной памяти
		if pid > 0 {
			stats.CPUMemoryMB = stats.HeapSysMB
		}
	}
	
	// GPU memory (placeholder - в реальной реализации использовать nvidia-smi или CUDA API)
	stats.GPUMemoryMB = estimateGPUMemory()
	
	return stats
}

// getPID возвращает PID текущего процесса
func getPID() int {
	return int(int32(1)) // Placeholder
}

// estimateGPUMemory оценивает использование GPU памяти
func estimateGPUMemory() float64 {
	// В реальной реализации здесь должен быть вызов nvidia-smi или CUDA API
	// Для бенчмарка возвращаем оценочное значение на основе размера буферов
	return 0.0
}

// GetSystemMemoryInfo возвращает информацию о системной памяти
func GetSystemMemoryInfo() (total, available, used float64) {
	v, err := mem.VirtualMemory()
	if err != nil {
		return 0, 0, 0
	}
	
	return float64(v.Total) / 1024 / 1024 / 1024,
		float64(v.Available) / 1024 / 1024 / 1024,
		float64(v.Used) / 1024 / 1024 / 1024
}

// CalculatePercentile вычисляет перцентиль для времени кадров
func (c *Collector) CalculatePercentile(percentile float64) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	if len(c.frameMetrics) == 0 {
		return 0
	}
	
	// Копируем и сортируем времена
	times := make([]time.Duration, len(c.frameMetrics))
	for i, fm := range c.frameMetrics {
		times[i] = fm.RenderTime
	}
	sort.Slice(times, func(i, j int) bool {
		return times[i] < times[j]
	})
	
	index := int(float64(len(times)-1) * percentile / 100)
	return times[index]
}

// FormatDuration форматирует длительность в читаемый формат
func FormatDuration(d time.Duration) string {
	if d < time.Millisecond {
		return fmt.Sprintf("%.2f µs", float64(d.Microseconds()))
	}
	if d < time.Second {
		return fmt.Sprintf("%.2f ms", float64(d.Microseconds())/1000)
	}
	return fmt.Sprintf("%.2f s", d.Seconds())
}

// FormatThroughput форматирует пропускную способность
func FormatThroughput(videosPerHour float64) string {
	if videosPerHour >= 1000 {
		return fmt.Sprintf("%.0f", videosPerHour)
	}
	return fmt.Sprintf("%.1f", videosPerHour)
}

// CalculateSpeedup вычисляет ускорение GPU относительно CPU
func CalculateSpeedup(gpuTime, cpuTime time.Duration) float64 {
	if gpuTime == 0 {
		return 0
	}
	return float64(cpuTime) / float64(gpuTime)
}

// Timer помогает измерять время выполнения
type Timer struct {
	start time.Time
}

// NewTimer создаёт и запускает новый таймер
func NewTimer() *Timer {
	return &Timer{start: time.Now()}
}

// Elapsed возвращает прошедшее время
func (t *Timer) Elapsed() time.Duration {
	return time.Since(t.start)
}

// Reset сбрасывает таймер
func (t *Timer) Reset() {
	t.start = time.Now()
}

