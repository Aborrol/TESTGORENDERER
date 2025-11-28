package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/user/gorenderer-benchmark/internal/benchmark"
	"github.com/user/gorenderer-benchmark/internal/config"
	"github.com/user/gorenderer-benchmark/internal/encoder"
	"github.com/user/gorenderer-benchmark/internal/renderer"
)

var (
	// Флаги командной строки
	templatePath  string
	productImage  string
	productData   string
	productsFile  string
	workers       int
	mode          string
	rendererType  string
	outputPath    string
	outputDir     string
	duration      int
	verbose       bool
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "benchmark",
		Short: "GPU/CPU Video Rendering Benchmark",
		Long: `A benchmark tool for testing GPU and CPU video rendering performance
using Go and Skia. Supports comparison between GPU (NVENC) and CPU (x264) encoding.`,
		RunE: runBenchmark,
	}

	// Определяем флаги
	rootCmd.Flags().StringVarP(&templatePath, "template", "t", "templates/example", "Path to template directory")
	rootCmd.Flags().StringVarP(&productImage, "product-image", "i", "", "Path or URL to product image")
	rootCmd.Flags().StringVarP(&productData, "product-data", "d", "", "JSON with product data (title, usp)")
	rootCmd.Flags().StringVarP(&productsFile, "products-file", "p", "", "Path to JSON file with products list for batch mode")
	rootCmd.Flags().IntVarP(&workers, "workers", "w", 1, "Number of parallel workers")
	rootCmd.Flags().StringVarP(&mode, "mode", "m", "benchmark", "Mode: render|benchmark|compare|batch")
	rootCmd.Flags().StringVarP(&rendererType, "renderer", "r", "gpu", "Renderer type: gpu|cpu|both")
	rootCmd.Flags().StringVarP(&outputPath, "output", "o", "output.mp4", "Output video path")
	rootCmd.Flags().StringVar(&outputDir, "output-dir", "output", "Output directory for batch mode")
	rootCmd.Flags().IntVar(&duration, "duration", 60, "Benchmark duration in seconds")
	rootCmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "Verbose output with detailed metrics")

	// Добавляем подкоманды
	rootCmd.AddCommand(newInfoCmd())
	rootCmd.AddCommand(newVersionCmd())

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func runBenchmark(cmd *cobra.Command, args []string) error {
	// Проверяем наличие FFmpeg
	if !encoder.CheckFFmpegInstalled() {
		return fmt.Errorf("FFmpeg is not installed or not in PATH")
	}

	// Загружаем шаблон
	template, err := config.LoadTemplate(templatePath)
	if err != nil {
		return fmt.Errorf("failed to load template: %w", err)
	}

	// Парсим данные товара
	var product *config.ProductData
	if productData != "" {
		product = &config.ProductData{}
		if err := json.Unmarshal([]byte(productData), product); err != nil {
			return fmt.Errorf("failed to parse product data: %w", err)
		}
	}
	if productImage != "" {
		if product == nil {
			product = &config.ProductData{}
		}
		product.ImageURL = productImage
	}

	// Создаём контекст с обработкой сигналов
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Обработка Ctrl+C
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigChan
		fmt.Println("\nInterrupted, shutting down...")
		cancel()
	}()

	// Выводим информацию о системе
	printSystemInfo()

	// Определяем режим работы
	runMode := benchmark.RunMode(mode)

	switch runMode {
	case benchmark.ModeRender:
		return runRenderMode(ctx, template, product)
	case benchmark.ModeBenchmark:
		return runBenchmarkMode(ctx, template, product)
	case benchmark.ModeCompare:
		return runCompareMode(ctx, template, product)
	case benchmark.ModeBatch:
		return runBatchMode(ctx, template)
	default:
		return fmt.Errorf("unknown mode: %s", mode)
	}
}

func runRenderMode(ctx context.Context, template *config.Template, product *config.ProductData) error {
	// Парсим тип рендерера
	rType, err := renderer.ParseRendererType(rendererType)
	if err != nil {
		return err
	}

	runner := benchmark.NewRunner(benchmark.RunConfig{
		Mode:         benchmark.ModeRender,
		RendererType: rType,
		Template:     template,
		ProductData:  product,
		OutputPath:   outputPath,
		Workers:      workers,
	})

	return runner.Run(ctx)
}

func runBenchmarkMode(ctx context.Context, template *config.Template, product *config.ProductData) error {
	if rendererType == "both" {
		// Запускаем бенчмарк для обоих рендереров последовательно
		fmt.Println("Running benchmark for GPU renderer...")
		if err := runSingleBenchmark(ctx, template, product, renderer.RendererTypeGPU); err != nil {
			fmt.Printf("GPU benchmark error: %v\n", err)
		}

		fmt.Println()
		fmt.Println("Running benchmark for CPU renderer...")
		if err := runSingleBenchmark(ctx, template, product, renderer.RendererTypeCPU); err != nil {
			fmt.Printf("CPU benchmark error: %v\n", err)
		}

		return nil
	}

	// Парсим тип рендерера
	rType, err := renderer.ParseRendererType(rendererType)
	if err != nil {
		return err
	}

	return runSingleBenchmark(ctx, template, product, rType)
}

func runSingleBenchmark(ctx context.Context, template *config.Template, product *config.ProductData, rType renderer.RendererType) error {
	runner := benchmark.NewRunner(benchmark.RunConfig{
		Mode:         benchmark.ModeBenchmark,
		RendererType: rType,
		Template:     template,
		ProductData:  product,
		Workers:      workers,
		Duration:     time.Duration(duration) * time.Second,
	})

	return runner.Run(ctx)
}

func runCompareMode(ctx context.Context, template *config.Template, product *config.ProductData) error {
	runner := benchmark.NewRunner(benchmark.RunConfig{
		Mode:        benchmark.ModeCompare,
		Template:    template,
		ProductData: product,
		Workers:     workers,
		Duration:    time.Duration(duration) * time.Second,
	})

	return runner.Run(ctx)
}

func runBatchMode(ctx context.Context, template *config.Template) error {
	if productsFile == "" {
		return fmt.Errorf("--products-file is required for batch mode")
	}

	// Загружаем список товаров
	productList, err := config.LoadProductList(productsFile)
	if err != nil {
		return fmt.Errorf("failed to load products: %w", err)
	}

	// Парсим тип рендерера
	rType, err := renderer.ParseRendererType(rendererType)
	if err != nil {
		return err
	}

	runner := benchmark.NewRunner(benchmark.RunConfig{
		Mode:         benchmark.ModeBatch,
		RendererType: rType,
		Template:     template,
		ProductList:  productList,
		OutputDir:    outputDir,
		Workers:      workers,
		Verbose:      verbose,
	})

	return runner.Run(ctx)
}

func printSystemInfo() {
	fmt.Println("=== System Information ===")
	fmt.Printf("OS: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Printf("CPUs: %d\n", runtime.NumCPU())
	fmt.Printf("Go Version: %s\n", runtime.Version())

	// Проверяем доступные энкодеры
	encoders := encoder.GetAvailableEncoders()
	fmt.Printf("Available encoders: ")
	for i, enc := range encoders {
		if i > 0 {
			fmt.Print(", ")
		}
		fmt.Print(enc)
	}
	fmt.Println()
	fmt.Println()
}

// newInfoCmd создаёт команду info
func newInfoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "info",
		Short: "Show system information",
		RunE: func(cmd *cobra.Command, args []string) error {
			printSystemInfo()

			// Дополнительная информация
			fmt.Println("=== FFmpeg Information ===")
			if encoder.CheckFFmpegInstalled() {
				fmt.Println("FFmpeg: installed")
				encoders := encoder.GetAvailableEncoders()
				fmt.Printf("Hardware encoders: ")
				hasHW := false
				for _, enc := range encoders {
					if enc == encoder.EncoderTypeNVENC {
						fmt.Print("NVENC ")
						hasHW = true
					}
				}
				if !hasHW {
					fmt.Print("none")
				}
				fmt.Println()
			} else {
				fmt.Println("FFmpeg: NOT installed")
			}

			return nil
		},
	}
}

// newVersionCmd создаёт команду version
func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Show version information",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Println("GPU/CPU Video Rendering Benchmark")
			fmt.Println("Version: 1.0.0")
			fmt.Println("Go Version:", runtime.Version())
		},
	}
}

