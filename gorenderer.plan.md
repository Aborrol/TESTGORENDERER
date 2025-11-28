# План: Тестирование производительности GPU-рендеринга на Go + Skia

## 1. Структура проекта

Создать новую директорию `benchmark/` в корне проекта со следующей структурой:

```
benchmark/
├── cmd/
│   └── benchmark/
│       └── main.go              # Точка входа приложения
├── internal/
│   ├── config/
│   │   └── template.go          # Парсинг JSON конфигураций
│   ├── renderer/
│   │   ├── skia.go              # Инициализация Skia GPU
│   │   ├── layers.go            # Рендеринг слоёв (фон, текст, изображения)
│   │   └── animations.go        # Анимации (fade, slide, rotate, scale)
│   ├── encoder/
│   │   └── ffmpeg.go            # Интеграция с FFmpeg + NVENC
│   ├── metrics/
│   │   └── collector.go         # Сбор метрик производительности
│   └── benchmark/
│       └── runner.go            # Оркестрация тестов
├── templates/
│   └── example/
│       ├── config.json          # Конфигурация шаблона
│       ├── assets/
│       │   ├── fonts/
│       │   │   └── Inter-Bold.ttf
│       │   ├── backgrounds/
│       │   │   └── bg.png
│       │   └── overlays/
│       └── products/
│           └── product.png
├── go.mod
├── go.sum
└── README.md
```

## 2. Формат конфигурации JSON

Создать JSON-схему для описания шаблонов:

```json
{
  "version": "1.0",
  "video": {
    "width": 1000,
    "height": 1000,
    "fps": 30,
    "duration": 12.5
  },
  "layers": [
    {
      "id": "background",
      "type": "image|color",
      "zIndex": 0,
      "source": "assets/backgrounds/bg.png",
      "color": "#FFFFFF",
      "animation": null
    },
    {
      "id": "product_image",
      "type": "image",
      "zIndex": 10,
      "source": "{{product_image_url}}",
      "position": { "x": 500, "y": 500 },
      "size": { "width": 400, "height": 400 },
      "anchor": "center",
      "animation": {
        "type": "scale",
        "from": 0.8,
        "to": 1.0,
        "easing": "easeOutCubic",
        "duration": 1.0,
        "delay": 0.5
      }
    },
    {
      "id": "title",
      "type": "text",
      "zIndex": 20,
      "content": "{{product_title}}",
      "font": "assets/fonts/Inter-Bold.ttf",
      "fontSize": 48,
      "color": "#000000",
      "position": { "x": 500, "y": 100 },
      "anchor": "center",
      "maxWidth": 800,
      "animation": {
        "type": "fade",
        "from": 0.0,
        "to": 1.0,
        "duration": 0.8,
        "delay": 0.2
      }
    },
    {
      "id": "usp",
      "type": "text",
      "zIndex": 21,
      "content": "{{product_usp}}",
      "font": "assets/fonts/Inter-Regular.ttf",
      "fontSize": 32,
      "color": "#FF5722",
      "position": { "x": 500, "y": 850 },
      "anchor": "center",
      "animation": {
        "type": "slide",
        "from": { "x": 500, "y": 1100 },
        "to": { "x": 500, "y": 850 },
        "easing": "easeOutQuad",
        "duration": 1.2,
        "delay": 0.8
      }
    }
  ]
}
```

## 3. Основные компоненты

### 3.1 Инициализация Skia GPU (`internal/renderer/skia.go`)

- Инициализация GPU контекста через `github.com/ddkwork/golibrary/skia`
- Создание GPU surface (1000×1000)
- Управление памятью GPU
- Поддержка нескольких параллельных воркеров

### 3.2 Рендеринг слоёв (`internal/renderer/layers.go`)

- **Background layer**: цвет или изображение
- **Image layer**: загрузка и размещение изображений товаров
- **Text layer**: рендеринг текста с кастомными шрифтами
- Применение z-index для правильного порядка слоёв

### 3.3 Анимации (`internal/renderer/animations.go`)

Реализовать 4 типа анимаций:

- **Fade**: изменение прозрачности (0.0 → 1.0)
- **Slide**: перемещение по траектории
- **Rotate**: вращение вокруг точки
- **Scale**: масштабирование

Easing функции: linear, easeInQuad, easeOutQuad, easeInOutQuad, easeOutCubic

### 3.4 FFmpeg + NVENC (`internal/encoder/ffmpeg.go`)

- Стриминг кадров в FFmpeg через stdin pipe
- Использование NVENC для аппаратного кодирования
- Команда: `ffmpeg -f rawvideo -pix_fmt rgba -s 1000x1000 -r 30 -i pipe:0 -c:v h264_nvenc -preset p4 output.mp4`

### 3.5 Сбор метрик (`internal/metrics/collector.go`)

Измерять:

- Время рендеринга одного кадра (мс)
- Время кодирования видео (с)
- Полное время создания видео (с)
- Использование памяти CPU/GPU (MB)
- Пропускная способность (видео/час)
- Throughput при параллельном рендеринге (1, 2, 4, 8 воркеров)

## 4. Бенчмарк runner (`internal/benchmark/runner.go`)

Режимы тестирования:

1. **Single frame benchmark**: измерение времени рендеринга одного кадра
2. **Full video benchmark**: полный цикл рендеринга видео
3. **Parallel benchmark**: тесты с 1, 2, 4, 8 параллельными воркерами
4. **Stress test**: генерация максимального количества видео за 60 секунд

Вывод результатов в консоль в виде таблицы:

```
=== GPU Rendering Benchmark Results ===
Library: github.com/ddkwork/golibrary/skia
GPU: NVIDIA RTX 4080
Cores: 8

Frame Rendering:
  Average: 0.45 ms/frame
  Min: 0.32 ms/frame
  Max: 1.23 ms/frame

Video Encoding (NVENC):
  Average: 0.87 s/video

Full Video Pipeline:
  Average: 1.34 s/video (375 frames)

Parallel Throughput:
  1 worker:  2,686 videos/hour
  2 workers: 5,142 videos/hour
  4 workers: 9,876 videos/hour
  8 workers: 17,234 videos/hour

Memory Usage:
  CPU: 234 MB
  GPU: 1,456 MB

Estimated Daily Output:
  Videos: ~413,000
  Hours of content: ~1,437 hours
```

## 5. CLI интерфейс

Флаги командной строки:

- `--template`: путь к папке с шаблоном
- `--product-image`: URL или путь к изображению товара
- `--product-data`: JSON с данными товара (title, usp)
- `--workers`: количество параллельных воркеров (default: 1)
- `--mode`: режим (render|benchmark)
- `--output`: путь для сохранения видео
- `--duration`: длительность бенчмарка в секундах (default: 60)

Примеры использования:

```bash
# Рендеринг одного видео
go run cmd/benchmark/main.go \
  --mode render \
  --template templates/example \
  --product-image products/product.png \
  --product-data '{"title":"Смартфон","usp":"Скидка 20%"}' \
  --output output.mp4

# Бенчмарк с 8 воркерами
go run cmd/benchmark/main.go \
  --mode benchmark \
  --template templates/example \
  --workers 8 \
  --duration 60
```

## 6. Dependencies (go.mod)

```go
require (
    github.com/ddkwork/golibrary/skia v0.x.x
    github.com/spf13/cobra v1.8.0
    github.com/shirou/gopsutil/v3 v3.23.12  // для мониторинга памяти
)
```

## 7. Пример шаблона

Создать `templates/example/` с:

- `config.json` (структура выше)
- Тестовые шрифты из `public/fonts/`
- Тестовое фоновое изображение
- Демо-изображение товара

## 8. README с инструкциями

Документация должна включать:

- Требования к системе (Go 1.21+, CUDA, FFmpeg с NVENC)
- Установка зависимостей
- Примеры запуска
- Интерпретация результатов бенчмарков
- Troubleshooting (отсутствие GPU, проблемы с FFmpeg)
