package benchmark

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/user/gorenderer-benchmark/internal/config"
	"github.com/user/gorenderer-benchmark/internal/encoder"
	"github.com/user/gorenderer-benchmark/internal/metrics"
	"github.com/user/gorenderer-benchmark/internal/renderer"
)

// RunMode определяет режим запуска
type RunMode string

const (
	ModeRender    RunMode = "render"    // Рендеринг одного видео
	ModeBenchmark RunMode = "benchmark" // Бенчмарк производительности
	ModeCompare   RunMode = "compare"   // Сравнение GPU vs CPU
	ModeBatch     RunMode = "batch"     // Пакетный рендеринг с метриками
)

// RunConfig содержит конфигурацию запуска
type RunConfig struct {
	Mode         RunMode
	RendererType renderer.RendererType
	Template     *config.Template
	ProductData  *config.ProductData
	ProductList  *config.ProductList
	OutputPath   string
	OutputDir    string
	Workers      int
	Duration     time.Duration // Длительность бенчмарка
	Verbose      bool          // Подробный вывод
}

// Runner оркестрирует выполнение бенчмарков
type Runner struct {
	config RunConfig
}

// NewRunner создаёт новый runner
func NewRunner(cfg RunConfig) *Runner {
	return &Runner{config: cfg}
}

// Run выполняет задачу в зависимости от режима
func (r *Runner) Run(ctx context.Context) error {
	switch r.config.Mode {
	case ModeRender:
		return r.runRender(ctx)
	case ModeBenchmark:
		return r.runBenchmark(ctx)
	case ModeCompare:
		return r.runCompare(ctx)
	case ModeBatch:
		return r.runBatch(ctx)
	default:
		return fmt.Errorf("unknown mode: %s", r.config.Mode)
	}
}

// runRender выполняет рендеринг одного видео
func (r *Runner) runRender(ctx context.Context) error {
	fmt.Printf("Rendering video with %s renderer...\n", r.config.RendererType)
	
	// Создаём рендерер
	rendererCfg := renderer.RendererConfig{
		Width:  r.config.Template.Video.Width,
		Height: r.config.Template.Video.Height,
		FPS:    r.config.Template.Video.FPS,
	}
	
	rend, err := renderer.NewRenderer(r.config.RendererType, rendererCfg)
	if err != nil {
		return fmt.Errorf("failed to create renderer: %w", err)
	}
	defer rend.Cleanup()
	
	if err := rend.Initialize(); err != nil {
		return fmt.Errorf("failed to initialize renderer: %w", err)
	}
	
	// Применяем данные товара к шаблону
	template := r.config.Template
	if r.config.ProductData != nil {
		template = template.ApplyProductData(r.config.ProductData)
	}
	
	// Выбираем энкодер
	encoderType := encoder.SelectEncoderForRenderer(rend.GetType())
	
	// Создаём энкодер
	enc := encoder.NewFFmpegEncoder(encoder.EncoderConfig{
		Width:       template.Video.Width,
		Height:      template.Video.Height,
		FPS:         template.Video.FPS,
		OutputPath:  r.config.OutputPath,
		EncoderType: encoderType,
	})
	
	if err := enc.Start(); err != nil {
		return fmt.Errorf("failed to start encoder: %w", err)
	}
	
	totalFrames := template.TotalFrames()
	
	fmt.Printf("Rendering %d frames at %dx%d @ %d FPS\n",
		totalFrames, template.Video.Width, template.Video.Height, template.Video.FPS)
	fmt.Printf("Encoder: %s\n", enc.GetEncoderName())
	
	startTime := time.Now()
	
	// Рендерим каждый кадр
	for frame := 0; frame < totalFrames; frame++ {
		select {
		case <-ctx.Done():
			enc.Cancel()
			return ctx.Err()
		default:
		}
		
		pixels, err := rend.RenderFrame(frame, template)
		if err != nil {
			enc.Cancel()
			return fmt.Errorf("failed to render frame %d: %w", frame, err)
		}
		
		if err := enc.WriteFrame(pixels); err != nil {
			enc.Cancel()
			return fmt.Errorf("failed to encode frame %d: %w", frame, err)
		}
		
		// Прогресс
		if (frame+1)%30 == 0 || frame == totalFrames-1 {
			progress := float64(frame+1) / float64(totalFrames) * 100
			fmt.Printf("\rProgress: %.1f%% (%d/%d frames)", progress, frame+1, totalFrames)
		}
	}
	
	fmt.Println()
	
	if err := enc.Finish(); err != nil {
		return fmt.Errorf("failed to finish encoding: %w", err)
	}
	
	elapsed := time.Since(startTime)
	fmt.Printf("Video rendered successfully in %s\n", elapsed.Round(time.Millisecond))
	fmt.Printf("Output: %s\n", r.config.OutputPath)
	
	return nil
}

// runBenchmark выполняет бенчмарк производительности
func (r *Runner) runBenchmark(ctx context.Context) error {
	fmt.Printf("=== %s Rendering Benchmark ===\n", r.config.RendererType)
	fmt.Printf("Workers: %d\n", r.config.Workers)
	fmt.Printf("Duration: %s\n", r.config.Duration)
	fmt.Println()
	
	// Создаём рендерер
	rendererCfg := renderer.RendererConfig{
		Width:  r.config.Template.Video.Width,
		Height: r.config.Template.Video.Height,
		FPS:    r.config.Template.Video.FPS,
	}
	
	rend, err := renderer.NewRenderer(r.config.RendererType, rendererCfg)
	if err != nil {
		return fmt.Errorf("failed to create renderer: %w", err)
	}
	defer rend.Cleanup()
	
	if err := rend.Initialize(); err != nil {
		return fmt.Errorf("failed to initialize renderer: %w", err)
	}
	
	// Применяем данные товара к шаблону
	template := r.config.Template
	if r.config.ProductData != nil {
		template = template.ApplyProductData(r.config.ProductData)
	}
	
	// Выбираем энкодер
	encoderType := encoder.SelectEncoderForRenderer(rend.GetType())
	
	// Создаём коллектор метрик
	collector := metrics.NewCollector(rend.GetType(), string(encoderType), r.config.Workers)
	collector.Start()
	
	// Запускаем бенчмарк
	ctx, cancel := context.WithTimeout(ctx, r.config.Duration)
	defer cancel()
	
	var videosCompleted int64
	var wg sync.WaitGroup
	
	// Запускаем воркеры
	for i := 0; i < r.config.Workers; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			r.benchmarkWorker(ctx, workerID, rend, template, encoderType, collector, &videosCompleted)
		}(i)
	}
	
	// Отображаем прогресс
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				count := atomic.LoadInt64(&videosCompleted)
				fmt.Printf("\rVideos completed: %d", count)
			}
		}
	}()
	
	wg.Wait()
	fmt.Println()
	
	// Выводим результаты
	benchMetrics := collector.GetBenchmarkMetrics()
	printBenchmarkResults(benchMetrics)
	
	return nil
}

// benchmarkWorker выполняет рендеринг видео в цикле
func (r *Runner) benchmarkWorker(
	ctx context.Context,
	workerID int,
	rend renderer.Renderer,
	template *config.Template,
	encoderType encoder.EncoderType,
	collector *metrics.Collector,
	videosCompleted *int64,
) {
	totalFrames := template.TotalFrames()
	
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		
		videoStart := time.Now()
		var totalRenderTime time.Duration
		
		// Рендерим все кадры
		for frame := 0; frame < totalFrames; frame++ {
			select {
			case <-ctx.Done():
				return
			default:
			}
			
			frameStart := time.Now()
			_, err := rend.RenderFrame(frame, template)
			if err != nil {
				continue
			}
			renderTime := time.Since(frameStart)
			totalRenderTime += renderTime
			
			collector.RecordFrame(frame, renderTime, 0)
		}
		
		// Записываем метрики видео
		videoTime := time.Since(videoStart)
		vm := metrics.VideoMetrics{
			TotalFrames:       totalFrames,
			TotalRenderTime:   totalRenderTime,
			TotalPipelineTime: videoTime,
			AvgFrameTime:      totalRenderTime / time.Duration(totalFrames),
			RendererType:      rend.GetType(),
			EncoderType:       string(encoderType),
		}
		collector.RecordVideo(vm)
		
		atomic.AddInt64(videosCompleted, 1)
	}
}

// runCompare выполняет сравнительный бенчмарк GPU vs CPU
func (r *Runner) runCompare(ctx context.Context) error {
	fmt.Println("=== GPU vs CPU Comparison Benchmark ===")
	fmt.Printf("Workers: %d\n", r.config.Workers)
	fmt.Printf("Duration per renderer: %s\n", r.config.Duration)
	fmt.Println()
	
	// Бенчмарк GPU
	fmt.Println("Running GPU benchmark...")
	gpuMetrics, err := r.runSingleBenchmark(ctx, renderer.RendererTypeGPU)
	if err != nil {
		return fmt.Errorf("GPU benchmark failed: %w", err)
	}
	
	fmt.Println()
	
	// Бенчмарк CPU
	fmt.Println("Running CPU benchmark...")
	cpuMetrics, err := r.runSingleBenchmark(ctx, renderer.RendererTypeCPU)
	if err != nil {
		return fmt.Errorf("CPU benchmark failed: %w", err)
	}
	
	fmt.Println()
	
	// Сравнение
	comparator := NewComparator(gpuMetrics, cpuMetrics)
	comparator.PrintComparison()
	
	return nil
}

// runSingleBenchmark выполняет бенчмарк для одного типа рендерера
func (r *Runner) runSingleBenchmark(ctx context.Context, rendererType renderer.RendererType) (*metrics.BenchmarkMetrics, error) {
	// Создаём рендерер
	rendererCfg := renderer.RendererConfig{
		Width:  r.config.Template.Video.Width,
		Height: r.config.Template.Video.Height,
		FPS:    r.config.Template.Video.FPS,
	}
	
	rend, err := renderer.NewRenderer(rendererType, rendererCfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create renderer: %w", err)
	}
	defer rend.Cleanup()
	
	if err := rend.Initialize(); err != nil {
		return nil, fmt.Errorf("failed to initialize renderer: %w", err)
	}
	
	// Применяем данные товара к шаблону
	template := r.config.Template
	if r.config.ProductData != nil {
		template = template.ApplyProductData(r.config.ProductData)
	}
	
	// Выбираем энкодер
	encoderType := encoder.SelectEncoderForRenderer(rend.GetType())
	
	// Создаём коллектор метрик
	collector := metrics.NewCollector(rend.GetType(), string(encoderType), r.config.Workers)
	collector.Start()
	
	// Запускаем бенчмарк
	benchCtx, cancel := context.WithTimeout(ctx, r.config.Duration)
	defer cancel()
	
	var videosCompleted int64
	var wg sync.WaitGroup
	
	// Запускаем воркеры
	for i := 0; i < r.config.Workers; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			r.benchmarkWorker(benchCtx, workerID, rend, template, encoderType, collector, &videosCompleted)
		}(i)
	}
	
	// Отображаем прогресс
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		
		for {
			select {
			case <-benchCtx.Done():
				return
			case <-ticker.C:
				count := atomic.LoadInt64(&videosCompleted)
				fmt.Printf("\r%s: %d videos", rend.GetType(), count)
			}
		}
	}()
	
	wg.Wait()
	fmt.Println()
	
	benchMetrics := collector.GetBenchmarkMetrics()
	return &benchMetrics, nil
}

// printBenchmarkResults выводит результаты бенчмарка
func printBenchmarkResults(m metrics.BenchmarkMetrics) {
	fmt.Println()
	fmt.Printf("=== %s Benchmark Results ===\n", m.RendererType)
	fmt.Printf("Encoder: %s\n", m.EncoderType)
	fmt.Printf("Workers: %d\n", m.Workers)
	fmt.Println()
	
	fmt.Println("Frame Rendering:")
	fmt.Printf("  Average: %s/frame\n", metrics.FormatDuration(m.AvgFrameTime))
	fmt.Printf("  Min: %s/frame\n", metrics.FormatDuration(m.MinFrameTime))
	fmt.Printf("  Max: %s/frame\n", metrics.FormatDuration(m.MaxFrameTime))
	fmt.Println()
	
	fmt.Println("Video Pipeline:")
	fmt.Printf("  Average: %s/video\n", metrics.FormatDuration(m.AvgVideoTime))
	fmt.Println()
	
	fmt.Println("Throughput:")
	fmt.Printf("  Videos completed: %d\n", m.TotalVideos)
	fmt.Printf("  Videos/hour: %s\n", metrics.FormatThroughput(m.VideosPerHour))
	fmt.Println()
	
	fmt.Println("Memory Usage:")
	fmt.Printf("  CPU: %.1f MB\n", m.CPUMemoryMB)
	if m.GPUMemoryMB > 0 {
		fmt.Printf("  GPU: %.1f MB\n", m.GPUMemoryMB)
	}
	fmt.Println()
	
	// Оценка дневной производительности
	dailyVideos := m.VideosPerHour * 24
	fmt.Println("Daily Output Estimate:")
	fmt.Printf("  Videos: ~%.0f\n", dailyVideos)
}

// RunSingleFrameBenchmark выполняет бенчмарк одного кадра
func RunSingleFrameBenchmark(rend renderer.Renderer, template *config.Template, iterations int) (avg, min, max time.Duration) {
	times := make([]time.Duration, iterations)
	
	for i := 0; i < iterations; i++ {
		start := time.Now()
		_, _ = rend.RenderFrame(i%template.TotalFrames(), template)
		times[i] = time.Since(start)
	}
	
	// Вычисляем статистику
	min = times[0]
	max = times[0]
	var total time.Duration
	
	for _, t := range times {
		total += t
		if t < min {
			min = t
		}
		if t > max {
			max = t
		}
	}
	
	avg = total / time.Duration(iterations)
	return
}

// BatchResult содержит результат рендеринга одного товара
type BatchResult struct {
	ProductID    int
	ProductTitle string
	OutputFile   string
	
	// Детальные метрики времени
	PrepareTime    time.Duration // Подготовка шаблона и энкодера
	RenderTime     time.Duration // Общее время рендеринга кадров
	WriteTime      time.Duration // Время записи кадров в энкодер
	FinalizeTime   time.Duration // Финализация видео
	TotalTime      time.Duration
	
	// Метрики кадров
	TotalFrames  int
	AvgFrameTime time.Duration
	MinFrameTime time.Duration
	MaxFrameTime time.Duration
	
	// Детализация по этапам кадра
	FrameTimes   []time.Duration // Времена всех кадров (для анализа)
	
	Success bool
	Error   string
}

// runBatch выполняет пакетный рендеринг товаров
func (r *Runner) runBatch(ctx context.Context) error {
	if r.config.ProductList == nil || len(r.config.ProductList.Products) == 0 {
		return fmt.Errorf("no products to render")
	}

	products := r.config.ProductList.Products
	totalProducts := len(products)

	fmt.Println("╔══════════════════════════════════════════════════════════════════════════════╗")
	fmt.Println("║                        BATCH RENDERING BENCHMARK                             ║")
	fmt.Println("╠══════════════════════════════════════════════════════════════════════════════╣")
	fmt.Printf("║  Renderer:        %-58s  ║\n", r.config.RendererType)
	fmt.Printf("║  Resolution:      %-58s  ║\n", fmt.Sprintf("%dx%d @ %d FPS", r.config.Template.Video.Width, r.config.Template.Video.Height, r.config.Template.Video.FPS))
	fmt.Printf("║  Duration:        %-58s  ║\n", fmt.Sprintf("%.1f sec (%d frames)", r.config.Template.Video.Duration, r.config.Template.TotalFrames()))
	fmt.Printf("║  Products:        %-58s  ║\n", fmt.Sprintf("%d", totalProducts))
	fmt.Printf("║  Workers:         %-58s  ║\n", fmt.Sprintf("%d", r.config.Workers))
	fmt.Printf("║  Output:          %-58s  ║\n", r.config.OutputDir)
	fmt.Printf("║  Verbose:         %-58s  ║\n", fmt.Sprintf("%v", r.config.Verbose))
	fmt.Println("╚══════════════════════════════════════════════════════════════════════════════╝")
	fmt.Println()

	// Создаём выходную директорию
	if err := os.MkdirAll(r.config.OutputDir, 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	// Создаём рендерер
	rendererCfg := renderer.RendererConfig{
		Width:  r.config.Template.Video.Width,
		Height: r.config.Template.Video.Height,
		FPS:    r.config.Template.Video.FPS,
	}

	initStart := time.Now()
	rend, err := renderer.NewRenderer(r.config.RendererType, rendererCfg)
	if err != nil {
		return fmt.Errorf("failed to create renderer: %w", err)
	}
	defer rend.Cleanup()

	if err := rend.Initialize(); err != nil {
		return fmt.Errorf("failed to initialize renderer: %w", err)
	}
	initTime := time.Since(initStart)

	// Выбираем энкодер
	encoderType := encoder.SelectEncoderForRenderer(rend.GetType())

	if r.config.Verbose {
		fmt.Printf("⚙️  Renderer initialized in %s\n", formatDurationShort(initTime))
		fmt.Printf("⚙️  Encoder: %s\n", encoderType)
		fmt.Println()
	}

	batchStart := time.Now()

	// Канал задач и результатов
	jobs := make(chan config.ProductData, totalProducts)
	results := make(chan BatchResult, totalProducts)

	// Запускаем воркеры
	var wg sync.WaitGroup
	for i := 0; i < r.config.Workers; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			r.batchWorker(ctx, workerID, rend, encoderType, jobs, results)
		}(i)
	}

	// Отправляем задачи
	go func() {
		for _, product := range products {
			select {
			case <-ctx.Done():
				close(jobs)
				return
			case jobs <- product:
			}
		}
		close(jobs)
	}()

	// Ожидаем завершения и закрываем канал результатов
	go func() {
		wg.Wait()
		close(results)
	}()

	// Собираем результаты с промежуточной статистикой
	var batchResults []BatchResult
	completed := 0
	lastReportTime := time.Now()
	reportInterval := 10 // Выводить статистику каждые N товаров

	// Для промежуточной статистики
	var runningTotalRender, runningTotalWrite, runningTotalFinalize time.Duration
	var runningMinFrame, runningMaxFrame time.Duration
	runningMinFrame = time.Hour // Начинаем с большого значения

	for result := range results {
		batchResults = append(batchResults, result)
		completed++

		if result.Success {
			runningTotalRender += result.RenderTime
			runningTotalWrite += result.WriteTime
			runningTotalFinalize += result.FinalizeTime
			if result.MinFrameTime < runningMinFrame {
				runningMinFrame = result.MinFrameTime
			}
			if result.MaxFrameTime > runningMaxFrame {
				runningMaxFrame = result.MaxFrameTime
			}
		}

		if r.config.Verbose {
			// Подробный вывод для каждого товара
			printVerboseResult(result, completed, totalProducts)
		}

		// Промежуточная статистика
		if completed%reportInterval == 0 || completed == totalProducts {
			elapsed := time.Since(batchStart)
			speed := float64(completed) / elapsed.Seconds()
			eta := time.Duration(float64(totalProducts-completed)/speed) * time.Second

			if !r.config.Verbose {
				fmt.Printf("\r⏳ Progress: %d/%d (%.1f%%) | Speed: %.2f video/s | ETA: %s",
					completed, totalProducts,
					float64(completed)/float64(totalProducts)*100,
					speed,
					formatDurationShort(eta))
			} else if time.Since(lastReportTime) >= 5*time.Second || completed == totalProducts {
				// В verbose режиме показываем промежуточную сводку каждые 5 секунд
				printIntermediateStats(completed, totalProducts, elapsed, 
					runningTotalRender, runningTotalWrite, runningTotalFinalize,
					runningMinFrame, runningMaxFrame)
				lastReportTime = time.Now()
			}
		}
	}
	
	if !r.config.Verbose {
		fmt.Println()
	}
	fmt.Println()

	totalBatchTime := time.Since(batchStart)

	// Сортируем по ID
	sort.Slice(batchResults, func(i, j int) bool {
		return batchResults[i].ProductID < batchResults[j].ProductID
	})

	// Выводим таблицу результатов
	printBatchResults(batchResults)

	// Детальный анализ узких мест
	printBottleneckAnalysis(batchResults, totalBatchTime)

	return nil
}

// batchWorker обрабатывает задачи из канала
func (r *Runner) batchWorker(
	ctx context.Context,
	workerID int,
	rend renderer.Renderer,
	encoderType encoder.EncoderType,
	jobs <-chan config.ProductData,
	results chan<- BatchResult,
) {
	for product := range jobs {
		select {
		case <-ctx.Done():
			return
		default:
		}

		result := r.renderSingleProduct(ctx, rend, encoderType, product)
		results <- result
	}
}

// renderSingleProduct рендерит одно видео для товара
func (r *Runner) renderSingleProduct(
	ctx context.Context,
	rend renderer.Renderer,
	encoderType encoder.EncoderType,
	product config.ProductData,
) BatchResult {
	result := BatchResult{
		ProductID:    product.ID,
		ProductTitle: product.Title,
		MinFrameTime: time.Hour, // Начинаем с большого значения
	}

	totalStart := time.Now()

	// === ЭТАП 1: ПОДГОТОВКА ===
	prepareStart := time.Now()

	// Формируем путь выходного файла
	outputFile := filepath.Join(r.config.OutputDir, fmt.Sprintf("product_%d.mp4", product.ID))
	result.OutputFile = outputFile

	// Применяем данные товара к шаблону
	productData := &config.ProductData{
		ID:       product.ID,
		Title:    product.Title,
		USP:      product.USP,
		ImageURL: product.GetImagePath(),
	}
	template := r.config.Template.ApplyProductData(productData)

	// Создаём энкодер
	enc := encoder.NewFFmpegEncoder(encoder.EncoderConfig{
		Width:       template.Video.Width,
		Height:      template.Video.Height,
		FPS:         template.Video.FPS,
		OutputPath:  outputFile,
		EncoderType: encoderType,
	})

	if err := enc.Start(); err != nil {
		result.Error = fmt.Sprintf("failed to start encoder: %v", err)
		result.PrepareTime = time.Since(prepareStart)
		return result
	}

	result.PrepareTime = time.Since(prepareStart)

	totalFrames := template.TotalFrames()
	result.TotalFrames = totalFrames
	result.FrameTimes = make([]time.Duration, 0, totalFrames)

	var totalRenderTime, totalWriteTime time.Duration

	// === ЭТАП 2: РЕНДЕРИНГ КАДРОВ ===
	for frame := 0; frame < totalFrames; frame++ {
		select {
		case <-ctx.Done():
			enc.Cancel()
			result.Error = "cancelled"
			return result
		default:
		}

		// Рендеринг кадра
		frameRenderStart := time.Now()
		pixels, err := rend.RenderFrame(frame, template)
		frameRenderTime := time.Since(frameRenderStart)
		
		if err != nil {
			enc.Cancel()
			result.Error = fmt.Sprintf("failed to render frame %d: %v", frame, err)
			return result
		}
		
		totalRenderTime += frameRenderTime
		result.FrameTimes = append(result.FrameTimes, frameRenderTime)

		// Обновляем min/max
		if frameRenderTime < result.MinFrameTime {
			result.MinFrameTime = frameRenderTime
		}
		if frameRenderTime > result.MaxFrameTime {
			result.MaxFrameTime = frameRenderTime
		}

		// Запись кадра в энкодер
		writeStart := time.Now()
		if err := enc.WriteFrame(pixels); err != nil {
			enc.Cancel()
			result.Error = fmt.Sprintf("failed to encode frame %d: %v", frame, err)
			return result
		}
		totalWriteTime += time.Since(writeStart)
	}

	result.RenderTime = totalRenderTime
	result.WriteTime = totalWriteTime

	// === ЭТАП 3: ФИНАЛИЗАЦИЯ ===
	finalizeStart := time.Now()
	if err := enc.Finish(); err != nil {
		result.Error = fmt.Sprintf("failed to finish encoding: %v", err)
		return result
	}
	result.FinalizeTime = time.Since(finalizeStart)

	result.TotalTime = time.Since(totalStart)
	result.AvgFrameTime = totalRenderTime / time.Duration(totalFrames)
	result.Success = true

	return result
}

// printBatchResults выводит таблицу результатов пакетного рендеринга
func printBatchResults(results []BatchResult) {
	fmt.Println("╔════════╤════════════════════════════════════╤════════════════════════════════════════╤═══════════════╤═══════════════╤═══════════════╤═══════════╗")
	fmt.Println("║   ID   │ Название товара                    │ Файл                                   │ Рендер        │ Кодирование   │ Всего         │ Статус    ║")
	fmt.Println("╠════════╪════════════════════════════════════╪════════════════════════════════════════╪═══════════════╪═══════════════╪═══════════════╪═══════════╣")

	var totalRenderTime, totalEncodeTime, totalTime time.Duration
	successCount := 0

	for _, r := range results {
		title := truncateString(r.ProductTitle, 34)
		file := truncateString(filepath.Base(r.OutputFile), 38)
		status := "✓ OK"
		encodeTime := r.WriteTime + r.FinalizeTime // Суммарное время кодирования
		if !r.Success {
			status = "✗ Error"
		} else {
			successCount++
			totalRenderTime += r.RenderTime
			totalEncodeTime += encodeTime
			totalTime += r.TotalTime
		}

		fmt.Printf("║ %6d │ %-34s │ %-38s │ %13s │ %13s │ %13s │ %-9s ║\n",
			r.ProductID,
			title,
			file,
			formatDurationShort(r.RenderTime),
			formatDurationShort(encodeTime),
			formatDurationShort(r.TotalTime),
			status,
		)
	}

	fmt.Println("╠════════╧════════════════════════════════════╧════════════════════════════════════════╧═══════════════╧═══════════════╧═══════════════╧═══════════╣")

	// Сводная статистика
	if successCount > 0 {
		avgRender := totalRenderTime / time.Duration(successCount)
		avgEncode := totalEncodeTime / time.Duration(successCount)
		avgTotal := totalTime / time.Duration(successCount)

		fmt.Printf("║ ИТОГО: %d/%d успешно                                                                                                                             ║\n", successCount, len(results))
		fmt.Println("╟──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────╢")
		fmt.Printf("║ Среднее время:  Рендер: %-12s  Кодирование: %-12s  Всего: %-12s                                                         ║\n",
			formatDurationShort(avgRender),
			formatDurationShort(avgEncode),
			formatDurationShort(avgTotal),
		)
		fmt.Printf("║ Общее время:    Рендер: %-12s  Кодирование: %-12s  Всего: %-12s                                                         ║\n",
			formatDurationShort(totalRenderTime),
			formatDurationShort(totalEncodeTime),
			formatDurationShort(totalTime),
		)

		// Оценка производительности
		videosPerHour := float64(successCount) / totalTime.Hours()
		if totalTime.Hours() > 0 {
			fmt.Println("╟──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────╢")
			fmt.Printf("║ Производительность: %.0f видео/час                                                                                                               ║\n", videosPerHour)
		}
	}

	fmt.Println("╚══════════════════════════════════════════════════════════════════════════════════════════════════════════════════════════════════════════════════╝")
}

// truncateString обрезает строку до указанной длины
func truncateString(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-3]) + "..."
}

// formatDurationShort форматирует время в короткий формат
func formatDurationShort(d time.Duration) string {
	if d < time.Millisecond {
		return fmt.Sprintf("%.2fµs", float64(d.Microseconds()))
	}
	if d < time.Second {
		return fmt.Sprintf("%.2fms", float64(d.Milliseconds()))
	}
	if d < time.Minute {
		return fmt.Sprintf("%.2fs", d.Seconds())
	}
	return fmt.Sprintf("%.1fm", d.Minutes())
}

// printVerboseResult выводит подробную информацию о рендеринге товара
func printVerboseResult(r BatchResult, current, total int) {
	status := "✓"
	if !r.Success {
		status = "✗"
	}

	fmt.Printf("\n┌─ [%d/%d] %s Product #%d: %s\n", current, total, status, r.ProductID, r.ProductTitle)
	
	if !r.Success {
		fmt.Printf("│  ❌ Error: %s\n", r.Error)
		fmt.Println("└──────────────────────────────────────────────────────────")
		return
	}

	// Расчёт процентного распределения времени
	totalNonzero := r.PrepareTime + r.RenderTime + r.WriteTime + r.FinalizeTime
	if totalNonzero == 0 {
		totalNonzero = r.TotalTime
	}

	prepPct := float64(r.PrepareTime) / float64(totalNonzero) * 100
	renderPct := float64(r.RenderTime) / float64(totalNonzero) * 100
	writePct := float64(r.WriteTime) / float64(totalNonzero) * 100
	finalizePct := float64(r.FinalizeTime) / float64(totalNonzero) * 100

	fmt.Printf("│  📁 Output: %s\n", filepath.Base(r.OutputFile))
	fmt.Printf("│  🎬 Frames: %d\n", r.TotalFrames)
	fmt.Println("│")
	fmt.Println("│  ⏱️  TIME BREAKDOWN:")
	fmt.Printf("│  ├─ Prepare:   %10s  (%5.1f%%) %s\n", formatDurationShort(r.PrepareTime), prepPct, getBar(prepPct))
	fmt.Printf("│  ├─ Render:    %10s  (%5.1f%%) %s\n", formatDurationShort(r.RenderTime), renderPct, getBar(renderPct))
	fmt.Printf("│  ├─ Write:     %10s  (%5.1f%%) %s\n", formatDurationShort(r.WriteTime), writePct, getBar(writePct))
	fmt.Printf("│  ├─ Finalize:  %10s  (%5.1f%%) %s\n", formatDurationShort(r.FinalizeTime), finalizePct, getBar(finalizePct))
	fmt.Printf("│  └─ TOTAL:     %10s\n", formatDurationShort(r.TotalTime))
	fmt.Println("│")
	fmt.Println("│  🖼️  FRAME STATS:")
	fmt.Printf("│  ├─ Avg:  %s/frame\n", formatDurationShort(r.AvgFrameTime))
	fmt.Printf("│  ├─ Min:  %s/frame\n", formatDurationShort(r.MinFrameTime))
	fmt.Printf("│  └─ Max:  %s/frame  (%.1fx slower than avg)\n", 
		formatDurationShort(r.MaxFrameTime),
		float64(r.MaxFrameTime)/float64(r.AvgFrameTime))
	
	// Выявление проблемных кадров
	if len(r.FrameTimes) > 0 {
		slowFrames := findSlowFrames(r.FrameTimes, r.AvgFrameTime)
		if len(slowFrames) > 0 {
			fmt.Println("│")
			fmt.Println("│  ⚠️  SLOW FRAMES (>2x avg):")
			for _, sf := range slowFrames {
				fmt.Printf("│  └─ Frame %d: %s (%.1fx)\n", sf.Index, formatDurationShort(sf.Time), sf.Ratio)
			}
		}
	}
	
	fmt.Println("└──────────────────────────────────────────────────────────")
}

// SlowFrame представляет медленный кадр
type SlowFrame struct {
	Index int
	Time  time.Duration
	Ratio float64
}

// findSlowFrames находит кадры, которые значительно медленнее среднего
func findSlowFrames(frameTimes []time.Duration, avg time.Duration) []SlowFrame {
	var slow []SlowFrame
	threshold := float64(avg) * 2.0 // Порог: 2x от среднего

	for i, ft := range frameTimes {
		ratio := float64(ft) / float64(avg)
		if float64(ft) > threshold {
			slow = append(slow, SlowFrame{Index: i, Time: ft, Ratio: ratio})
		}
	}

	// Ограничиваем вывод до 5 самых медленных
	if len(slow) > 5 {
		sort.Slice(slow, func(i, j int) bool {
			return slow[i].Time > slow[j].Time
		})
		slow = slow[:5]
	}

	return slow
}

// getBar возвращает визуальную полоску для процента
func getBar(pct float64) string {
	width := int(pct / 5) // Максимум 20 символов для 100%
	if width > 20 {
		width = 20
	}
	bar := ""
	for i := 0; i < width; i++ {
		bar += "█"
	}
	return bar
}

// printIntermediateStats выводит промежуточную статистику
func printIntermediateStats(completed, total int, elapsed, totalRender, totalWrite, totalFinalize, minFrame, maxFrame time.Duration) {
	fmt.Println()
	fmt.Println("┌────────────────────────────────────────────────────────────────────┐")
	fmt.Printf("│  📊 INTERMEDIATE STATS (%d/%d completed, %.1f%%)                      \n", 
		completed, total, float64(completed)/float64(total)*100)
	fmt.Println("├────────────────────────────────────────────────────────────────────┤")
	fmt.Printf("│  ⏱️  Elapsed: %s\n", formatDurationShort(elapsed))
	fmt.Printf("│  📈 Speed: %.2f videos/sec\n", float64(completed)/elapsed.Seconds())
	fmt.Println("│")
	fmt.Println("│  CUMULATIVE TIMES:")
	fmt.Printf("│  ├─ Total Render:    %s\n", formatDurationShort(totalRender))
	fmt.Printf("│  ├─ Total Write:     %s\n", formatDurationShort(totalWrite))
	fmt.Printf("│  └─ Total Finalize:  %s\n", formatDurationShort(totalFinalize))
	fmt.Println("│")
	fmt.Println("│  FRAME TIMES (global):")
	fmt.Printf("│  ├─ Min frame: %s\n", formatDurationShort(minFrame))
	fmt.Printf("│  └─ Max frame: %s\n", formatDurationShort(maxFrame))
	fmt.Println("└────────────────────────────────────────────────────────────────────┘")
	fmt.Println()
}

// printBottleneckAnalysis выводит анализ узких мест
func printBottleneckAnalysis(results []BatchResult, totalTime time.Duration) {
	var (
		totalPrepare, totalRender, totalWrite, totalFinalize time.Duration
		minFrameGlobal, maxFrameGlobal                        time.Duration
		successCount                                          int
		allFrameTimes                                         []time.Duration
	)
	minFrameGlobal = time.Hour

	for _, r := range results {
		if !r.Success {
			continue
		}
		successCount++
		totalPrepare += r.PrepareTime
		totalRender += r.RenderTime
		totalWrite += r.WriteTime
		totalFinalize += r.FinalizeTime

		if r.MinFrameTime < minFrameGlobal {
			minFrameGlobal = r.MinFrameTime
		}
		if r.MaxFrameTime > maxFrameGlobal {
			maxFrameGlobal = r.MaxFrameTime
		}

		allFrameTimes = append(allFrameTimes, r.FrameTimes...)
	}

	if successCount == 0 {
		return
	}

	// Сортируем для расчёта перцентилей
	sort.Slice(allFrameTimes, func(i, j int) bool {
		return allFrameTimes[i] < allFrameTimes[j]
	})

	totalProcessing := totalPrepare + totalRender + totalWrite + totalFinalize

	fmt.Println()
	fmt.Println("╔══════════════════════════════════════════════════════════════════════════════╗")
	fmt.Println("║                          🔍 BOTTLENECK ANALYSIS                              ║")
	fmt.Println("╠══════════════════════════════════════════════════════════════════════════════╣")
	fmt.Println("║  STAGE BREAKDOWN (cumulative across all videos):                             ║")
	fmt.Println("╟──────────────────────────────────────────────────────────────────────────────╢")

	// Определяем узкое место
	stages := []struct {
		name string
		time time.Duration
	}{
		{"Prepare", totalPrepare},
		{"Render", totalRender},
		{"Write", totalWrite},
		{"Finalize", totalFinalize},
	}

	maxStage := stages[0]
	for _, s := range stages {
		if s.time > maxStage.time {
			maxStage = s
		}
	}

	for _, s := range stages {
		pct := float64(s.time) / float64(totalProcessing) * 100
		bar := getBar(pct)
		marker := "  "
		if s.name == maxStage.name {
			marker = "⚠️"
		}
		fmt.Printf("║  %s %-10s %12s  (%5.1f%%) %s\n", marker, s.name+":", formatDurationShort(s.time), pct, bar)
	}

	fmt.Println("╟──────────────────────────────────────────────────────────────────────────────╢")
	fmt.Println("║  FRAME TIME DISTRIBUTION:                                                    ║")
	fmt.Println("╟──────────────────────────────────────────────────────────────────────────────╢")

	if len(allFrameTimes) > 0 {
		p50 := allFrameTimes[len(allFrameTimes)*50/100]
		p90 := allFrameTimes[len(allFrameTimes)*90/100]
		p95 := allFrameTimes[len(allFrameTimes)*95/100]
		p99 := allFrameTimes[len(allFrameTimes)*99/100]
		avgFrame := totalRender / time.Duration(len(allFrameTimes))

		fmt.Printf("║  Min:      %12s                                                       ║\n", formatDurationShort(minFrameGlobal))
		fmt.Printf("║  Avg:      %12s                                                       ║\n", formatDurationShort(avgFrame))
		fmt.Printf("║  P50:      %12s                                                       ║\n", formatDurationShort(p50))
		fmt.Printf("║  P90:      %12s                                                       ║\n", formatDurationShort(p90))
		fmt.Printf("║  P95:      %12s                                                       ║\n", formatDurationShort(p95))
		fmt.Printf("║  P99:      %12s                                                       ║\n", formatDurationShort(p99))
		fmt.Printf("║  Max:      %12s  (%.1fx slower than avg)                              ║\n", 
			formatDurationShort(maxFrameGlobal),
			float64(maxFrameGlobal)/float64(avgFrame))
	}

	fmt.Println("╟──────────────────────────────────────────────────────────────────────────────╢")
	fmt.Println("║  💡 RECOMMENDATIONS:                                                         ║")
	fmt.Println("╟──────────────────────────────────────────────────────────────────────────────╢")

	// Рекомендации на основе анализа
	renderPct := float64(totalRender) / float64(totalProcessing) * 100
	writePct := float64(totalWrite) / float64(totalProcessing) * 100
	finalizePct := float64(totalFinalize) / float64(totalProcessing) * 100

	if renderPct > 50 {
		fmt.Println("║  • Render is the bottleneck (>50%). Consider:                               ║")
		fmt.Println("║    - Using GPU renderer if not already                                      ║")
		fmt.Println("║    - Reducing video resolution or frame count                               ║")
		fmt.Println("║    - Simplifying layer effects and animations                               ║")
	}
	if writePct > 30 {
		fmt.Println("║  • Write stage is significant (>30%). Consider:                             ║")
		fmt.Println("║    - Using faster storage (SSD/NVMe)                                        ║")
		fmt.Println("║    - Reducing color depth or compression level                              ║")
	}
	if finalizePct > 20 {
		fmt.Println("║  • Finalize stage is slow (>20%). Consider:                                 ║")
		fmt.Println("║    - Using hardware encoder (NVENC) if available                            ║")
		fmt.Println("║    - Adjusting FFmpeg encoding preset (faster/ultrafast)                    ║")
	}
	if maxFrameGlobal > minFrameGlobal*10 {
		fmt.Println("║  • Large frame time variance detected. Check:                               ║")
		fmt.Println("║    - First frame (cold start / resource loading)                            ║")
		fmt.Println("║    - Frames with complex animations or effects                              ║")
	}

	fmt.Println("╚══════════════════════════════════════════════════════════════════════════════╝")
}

