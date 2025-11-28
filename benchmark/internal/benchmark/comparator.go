package benchmark

import (
	"fmt"
	"os"
	"strings"

	"github.com/olekukonko/tablewriter"
	"github.com/user/gorenderer-benchmark/internal/metrics"
)

// Comparator сравнивает результаты GPU и CPU бенчмарков
type Comparator struct {
	gpuMetrics *metrics.BenchmarkMetrics
	cpuMetrics *metrics.BenchmarkMetrics
}

// NewComparator создаёт новый компаратор
func NewComparator(gpu, cpu *metrics.BenchmarkMetrics) *Comparator {
	return &Comparator{
		gpuMetrics: gpu,
		cpuMetrics: cpu,
	}
}

// ComparisonResult содержит результат сравнения
type ComparisonResult struct {
	Metric      string
	GPUValue    string
	CPUValue    string
	Speedup     float64
	SpeedupStr  string
}

// Compare выполняет сравнение и возвращает результаты
func (c *Comparator) Compare() []ComparisonResult {
	results := []ComparisonResult{}
	
	// Среднее время кадра
	gpuFrameTime := c.gpuMetrics.AvgFrameTime
	cpuFrameTime := c.cpuMetrics.AvgFrameTime
	frameSpeedup := metrics.CalculateSpeedup(gpuFrameTime, cpuFrameTime)
	results = append(results, ComparisonResult{
		Metric:     "Avg Frame Time",
		GPUValue:   metrics.FormatDuration(gpuFrameTime),
		CPUValue:   metrics.FormatDuration(cpuFrameTime),
		Speedup:    frameSpeedup,
		SpeedupStr: formatSpeedup(frameSpeedup),
	})
	
	// Минимальное время кадра
	results = append(results, ComparisonResult{
		Metric:     "Min Frame Time",
		GPUValue:   metrics.FormatDuration(c.gpuMetrics.MinFrameTime),
		CPUValue:   metrics.FormatDuration(c.cpuMetrics.MinFrameTime),
		Speedup:    metrics.CalculateSpeedup(c.gpuMetrics.MinFrameTime, c.cpuMetrics.MinFrameTime),
		SpeedupStr: formatSpeedup(metrics.CalculateSpeedup(c.gpuMetrics.MinFrameTime, c.cpuMetrics.MinFrameTime)),
	})
	
	// Максимальное время кадра
	results = append(results, ComparisonResult{
		Metric:     "Max Frame Time",
		GPUValue:   metrics.FormatDuration(c.gpuMetrics.MaxFrameTime),
		CPUValue:   metrics.FormatDuration(c.cpuMetrics.MaxFrameTime),
		Speedup:    metrics.CalculateSpeedup(c.gpuMetrics.MaxFrameTime, c.cpuMetrics.MaxFrameTime),
		SpeedupStr: formatSpeedup(metrics.CalculateSpeedup(c.gpuMetrics.MaxFrameTime, c.cpuMetrics.MaxFrameTime)),
	})
	
	// Среднее время видео
	gpuVideoTime := c.gpuMetrics.AvgVideoTime
	cpuVideoTime := c.cpuMetrics.AvgVideoTime
	videoSpeedup := metrics.CalculateSpeedup(gpuVideoTime, cpuVideoTime)
	results = append(results, ComparisonResult{
		Metric:     "Avg Video Time",
		GPUValue:   metrics.FormatDuration(gpuVideoTime),
		CPUValue:   metrics.FormatDuration(cpuVideoTime),
		Speedup:    videoSpeedup,
		SpeedupStr: formatSpeedup(videoSpeedup),
	})
	
	// Throughput
	gpuThroughput := c.gpuMetrics.VideosPerHour
	cpuThroughput := c.cpuMetrics.VideosPerHour
	throughputSpeedup := 0.0
	if cpuThroughput > 0 {
		throughputSpeedup = gpuThroughput / cpuThroughput
	}
	results = append(results, ComparisonResult{
		Metric:     fmt.Sprintf("Throughput (%d workers)", c.gpuMetrics.Workers),
		GPUValue:   fmt.Sprintf("%s video/h", metrics.FormatThroughput(gpuThroughput)),
		CPUValue:   fmt.Sprintf("%s video/h", metrics.FormatThroughput(cpuThroughput)),
		Speedup:    throughputSpeedup,
		SpeedupStr: formatSpeedup(throughputSpeedup),
	})
	
	// Память CPU
	results = append(results, ComparisonResult{
		Metric:     "CPU Memory",
		GPUValue:   fmt.Sprintf("%.1f MB", c.gpuMetrics.CPUMemoryMB),
		CPUValue:   fmt.Sprintf("%.1f MB", c.cpuMetrics.CPUMemoryMB),
		Speedup:    0,
		SpeedupStr: "-",
	})
	
	// Память GPU
	results = append(results, ComparisonResult{
		Metric:     "GPU Memory",
		GPUValue:   fmt.Sprintf("%.1f MB", c.gpuMetrics.GPUMemoryMB),
		CPUValue:   "0 MB",
		Speedup:    0,
		SpeedupStr: "-",
	})
	
	return results
}

// PrintComparison выводит сравнительную таблицу
func (c *Comparator) PrintComparison() {
	results := c.Compare()
	
	fmt.Println()
	fmt.Println("=== GPU vs CPU Rendering Benchmark Results ===")
	fmt.Printf("Workers: %d\n", c.gpuMetrics.Workers)
	fmt.Println()
	
	// Создаём таблицу
	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeader([]string{"Metric", "GPU (Skia)", "CPU (Skia)", "Speedup"})
	table.SetBorder(true)
	table.SetRowLine(true)
	table.SetAlignment(tablewriter.ALIGN_LEFT)
	table.SetHeaderAlignment(tablewriter.ALIGN_CENTER)
	
	for _, r := range results {
		table.Append([]string{r.Metric, r.GPUValue, r.CPUValue, r.SpeedupStr})
	}
	
	table.Render()
	
	// Дневная оценка
	fmt.Println()
	fmt.Printf("Daily Output Estimate (%d workers):\n", c.gpuMetrics.Workers)
	gpuDaily := c.gpuMetrics.VideosPerHour * 24
	cpuDaily := c.cpuMetrics.VideosPerHour * 24
	fmt.Printf("  GPU: ~%.0f videos\n", gpuDaily)
	fmt.Printf("  CPU: ~%.0f videos\n", cpuDaily)
	
	// Рекомендация
	fmt.Println()
	printRecommendation(c.gpuMetrics, c.cpuMetrics)
}

// PrintComparisonSimple выводит упрощённое сравнение без tablewriter
func (c *Comparator) PrintComparisonSimple() {
	results := c.Compare()
	
	fmt.Println()
	fmt.Println("=== GPU vs CPU Rendering Benchmark Results ===")
	fmt.Printf("Workers: %d\n", c.gpuMetrics.Workers)
	fmt.Println()
	
	// Находим максимальные длины для выравнивания
	maxMetricLen := 0
	maxGPULen := 0
	maxCPULen := 0
	
	for _, r := range results {
		if len(r.Metric) > maxMetricLen {
			maxMetricLen = len(r.Metric)
		}
		if len(r.GPUValue) > maxGPULen {
			maxGPULen = len(r.GPUValue)
		}
		if len(r.CPUValue) > maxCPULen {
			maxCPULen = len(r.CPUValue)
		}
	}
	
	// Заголовок
	headerFmt := fmt.Sprintf("%%-%ds | %%-%ds | %%-%ds | %%s\n", maxMetricLen, maxGPULen, maxCPULen)
	fmt.Printf(headerFmt, "Metric", "GPU (Skia)", "CPU (Skia)", "Speedup")
	fmt.Println(strings.Repeat("-", maxMetricLen+maxGPULen+maxCPULen+20))
	
	// Данные
	rowFmt := fmt.Sprintf("%%-%ds | %%-%ds | %%-%ds | %%s\n", maxMetricLen, maxGPULen, maxCPULen)
	for _, r := range results {
		fmt.Printf(rowFmt, r.Metric, r.GPUValue, r.CPUValue, r.SpeedupStr)
	}
	
	// Дневная оценка
	fmt.Println()
	fmt.Printf("Daily Output Estimate (%d workers):\n", c.gpuMetrics.Workers)
	gpuDaily := c.gpuMetrics.VideosPerHour * 24
	cpuDaily := c.cpuMetrics.VideosPerHour * 24
	fmt.Printf("  GPU: ~%.0f videos\n", gpuDaily)
	fmt.Printf("  CPU: ~%.0f videos\n", cpuDaily)
}

// formatSpeedup форматирует значение ускорения
func formatSpeedup(speedup float64) string {
	if speedup <= 0 {
		return "-"
	}
	if speedup >= 100 {
		return fmt.Sprintf("%.0fx", speedup)
	}
	if speedup >= 10 {
		return fmt.Sprintf("%.1fx", speedup)
	}
	return fmt.Sprintf("%.2fx", speedup)
}

// printRecommendation выводит рекомендацию на основе результатов
func printRecommendation(gpu, cpu *metrics.BenchmarkMetrics) {
	speedup := 0.0
	if cpu.VideosPerHour > 0 {
		speedup = gpu.VideosPerHour / cpu.VideosPerHour
	}
	
	fmt.Println("Recommendation:")
	
	if speedup >= 5 {
		fmt.Println("  GPU rendering is significantly faster (5x+).")
		fmt.Println("  Recommended for production workloads.")
	} else if speedup >= 2 {
		fmt.Println("  GPU rendering is notably faster (2-5x).")
		fmt.Println("  Consider GPU for high-volume production.")
	} else if speedup >= 1.2 {
		fmt.Println("  GPU rendering is slightly faster (1.2-2x).")
		fmt.Println("  GPU may be beneficial for large batches.")
	} else {
		fmt.Println("  CPU and GPU performance are similar.")
		fmt.Println("  CPU rendering may be sufficient for your needs.")
	}
	
	// Дополнительные рекомендации
	if gpu.GPUMemoryMB > 0 && gpu.GPUMemoryMB > 4000 {
		fmt.Println("  Note: High GPU memory usage detected. Monitor VRAM.")
	}
}

// GetSpeedupSummary возвращает краткую сводку ускорения
func (c *Comparator) GetSpeedupSummary() string {
	speedup := 0.0
	if c.cpuMetrics.VideosPerHour > 0 {
		speedup = c.gpuMetrics.VideosPerHour / c.cpuMetrics.VideosPerHour
	}
	
	return fmt.Sprintf("GPU is %.1fx faster than CPU", speedup)
}

// ExportJSON экспортирует результаты сравнения в JSON
func (c *Comparator) ExportJSON() map[string]interface{} {
	results := c.Compare()
	
	comparison := make([]map[string]interface{}, len(results))
	for i, r := range results {
		comparison[i] = map[string]interface{}{
			"metric":   r.Metric,
			"gpu":      r.GPUValue,
			"cpu":      r.CPUValue,
			"speedup":  r.Speedup,
		}
	}
	
	return map[string]interface{}{
		"workers":     c.gpuMetrics.Workers,
		"comparison":  comparison,
		"gpu_daily":   c.gpuMetrics.VideosPerHour * 24,
		"cpu_daily":   c.cpuMetrics.VideosPerHour * 24,
		"summary":     c.GetSpeedupSummary(),
	}
}

