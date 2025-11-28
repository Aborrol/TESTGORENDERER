package encoder

import (
	"fmt"
	"io"
	"os/exec"
	"sync"
)

// EncoderType определяет тип энкодера
type EncoderType string

const (
	EncoderTypeNVENC  EncoderType = "nvenc"  // GPU кодирование (NVIDIA)
	EncoderTypeX264   EncoderType = "x264"   // CPU кодирование
	EncoderTypeAuto   EncoderType = "auto"   // Автоматический выбор
)

// FFmpegEncoder управляет кодированием видео через FFmpeg
type FFmpegEncoder struct {
	width       int
	height      int
	fps         int
	outputPath  string
	encoderType EncoderType
	
	cmd         *exec.Cmd
	stdin       io.WriteCloser
	mu          sync.Mutex
	started     bool
	finished    bool
}

// EncoderConfig содержит конфигурацию энкодера
type EncoderConfig struct {
	Width       int
	Height      int
	FPS         int
	OutputPath  string
	EncoderType EncoderType
}

// NewFFmpegEncoder создаёт новый FFmpeg энкодер
func NewFFmpegEncoder(cfg EncoderConfig) *FFmpegEncoder {
	encoderType := cfg.EncoderType
	if encoderType == EncoderTypeAuto {
		encoderType = detectBestEncoder()
	}
	
	return &FFmpegEncoder{
		width:       cfg.Width,
		height:      cfg.Height,
		fps:         cfg.FPS,
		outputPath:  cfg.OutputPath,
		encoderType: encoderType,
	}
}

// detectBestEncoder определяет лучший доступный энкодер
func detectBestEncoder() EncoderType {
	// Проверяем наличие NVENC
	if isNVENCAvailable() {
		return EncoderTypeNVENC
	}
	return EncoderTypeX264
}

// isNVENCAvailable проверяет доступность NVENC
func isNVENCAvailable() bool {
	cmd := exec.Command("ffmpeg", "-hide_banner", "-encoders")
	output, err := cmd.Output()
	if err != nil {
		return false
	}
	
	// Ищем h264_nvenc в списке энкодеров
	return containsString(string(output), "h264_nvenc")
}

// containsString проверяет наличие подстроки
func containsString(s, substr string) bool {
	return len(s) >= len(substr) && findSubstring(s, substr) != -1
}

func findSubstring(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}

// Start запускает процесс FFmpeg
func (e *FFmpegEncoder) Start() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	
	if e.started {
		return fmt.Errorf("encoder already started")
	}
	
	args := e.buildFFmpegArgs()
	e.cmd = exec.Command("ffmpeg", args...)
	
	var err error
	e.stdin, err = e.cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdin pipe: %w", err)
	}
	
	if err := e.cmd.Start(); err != nil {
		return fmt.Errorf("failed to start ffmpeg: %w", err)
	}
	
	e.started = true
	return nil
}

// buildFFmpegArgs формирует аргументы командной строки FFmpeg
func (e *FFmpegEncoder) buildFFmpegArgs() []string {
	args := []string{
		"-y",                    // Перезаписывать выходной файл
		"-f", "rawvideo",        // Формат входных данных
		"-pix_fmt", "rgba",      // Формат пикселей
		"-s", fmt.Sprintf("%dx%d", e.width, e.height), // Размер
		"-r", fmt.Sprintf("%d", e.fps),                // FPS
		"-i", "pipe:0",          // Вход из stdin
	}
	
	// Добавляем параметры энкодера
	switch e.encoderType {
	case EncoderTypeNVENC:
		args = append(args,
			"-c:v", "h264_nvenc",
			"-preset", "p4",         // Баланс скорости и качества
			"-tune", "hq",           // Высокое качество
			"-rc", "vbr",            // Variable bitrate
			"-cq", "23",             // Качество (ниже = лучше)
			"-b:v", "5M",            // Целевой битрейт
			"-maxrate", "10M",       // Максимальный битрейт
			"-bufsize", "10M",       // Размер буфера
		)
	case EncoderTypeX264:
		args = append(args,
			"-c:v", "libx264",
			"-preset", "medium",     // Баланс скорости и качества
			"-crf", "23",            // Качество (ниже = лучше)
			"-pix_fmt", "yuv420p",   // Совместимый формат пикселей
		)
	}
	
	args = append(args, e.outputPath)
	
	return args
}

// WriteFrame записывает кадр в FFmpeg
func (e *FFmpegEncoder) WriteFrame(pixels []byte) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	
	if !e.started {
		return fmt.Errorf("encoder not started")
	}
	
	if e.finished {
		return fmt.Errorf("encoder already finished")
	}
	
	expectedSize := e.width * e.height * 4 // RGBA = 4 bytes per pixel
	if len(pixels) != expectedSize {
		return fmt.Errorf("invalid frame size: expected %d, got %d", expectedSize, len(pixels))
	}
	
	_, err := e.stdin.Write(pixels)
	return err
}

// Finish завершает кодирование и ждёт окончания FFmpeg
func (e *FFmpegEncoder) Finish() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	
	if !e.started {
		return fmt.Errorf("encoder not started")
	}
	
	if e.finished {
		return nil
	}
	
	// Закрываем stdin чтобы сигнализировать FFmpeg о конце данных
	if err := e.stdin.Close(); err != nil {
		return fmt.Errorf("failed to close stdin: %w", err)
	}
	
	// Ждём завершения FFmpeg
	if err := e.cmd.Wait(); err != nil {
		return fmt.Errorf("ffmpeg finished with error: %w", err)
	}
	
	e.finished = true
	return nil
}

// Cancel отменяет кодирование
func (e *FFmpegEncoder) Cancel() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	
	if !e.started || e.finished {
		return nil
	}
	
	if e.cmd.Process != nil {
		return e.cmd.Process.Kill()
	}
	
	return nil
}

// GetEncoderType возвращает тип используемого энкодера
func (e *FFmpegEncoder) GetEncoderType() EncoderType {
	return e.encoderType
}

// GetEncoderName возвращает человекочитаемое название энкодера
func (e *FFmpegEncoder) GetEncoderName() string {
	switch e.encoderType {
	case EncoderTypeNVENC:
		return "NVENC (GPU)"
	case EncoderTypeX264:
		return "x264 (CPU)"
	default:
		return "Unknown"
	}
}

// IsGPUEncoder проверяет, использует ли энкодер GPU
func (e *FFmpegEncoder) IsGPUEncoder() bool {
	return e.encoderType == EncoderTypeNVENC
}

// GetFFmpegCommand возвращает полную команду FFmpeg для отладки
func (e *FFmpegEncoder) GetFFmpegCommand() string {
	args := e.buildFFmpegArgs()
	cmd := "ffmpeg"
	for _, arg := range args {
		cmd += " " + arg
	}
	return cmd
}

// CheckFFmpegInstalled проверяет, установлен ли FFmpeg
func CheckFFmpegInstalled() bool {
	_, err := exec.LookPath("ffmpeg")
	return err == nil
}

// GetAvailableEncoders возвращает список доступных энкодеров
func GetAvailableEncoders() []EncoderType {
	encoders := []EncoderType{EncoderTypeX264} // x264 всегда доступен с FFmpeg
	
	if isNVENCAvailable() {
		encoders = append(encoders, EncoderTypeNVENC)
	}
	
	return encoders
}

// SelectEncoderForRenderer выбирает оптимальный энкодер для типа рендерера
func SelectEncoderForRenderer(rendererType string) EncoderType {
	switch rendererType {
	case "GPU":
		// Для GPU рендерера предпочитаем NVENC
		if isNVENCAvailable() {
			return EncoderTypeNVENC
		}
		return EncoderTypeX264
	case "CPU":
		// Для CPU рендерера используем x264
		return EncoderTypeX264
	default:
		return EncoderTypeAuto
	}
}

