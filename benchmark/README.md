# GPU/CPU Video Rendering Benchmark

Инструмент для тестирования производительности GPU и CPU рендеринга видео на Go с использованием Skia.

## Возможности

- **GPU рендеринг** через Skia с аппаратным ускорением
- **CPU рендеринг** через Skia software backend
- **Сравнительный бенчмарк** GPU vs CPU
- **Параллельный рендеринг** с настраиваемым количеством воркеров
- **Автоматический выбор энкодера**: NVENC (GPU) или x264 (CPU)
- **Детальные метрики** производительности

## Требования к системе

### Обязательные

- Go 1.21+
- FFmpeg с поддержкой libx264

### Для GPU рендеринга

- NVIDIA GPU с поддержкой CUDA
- NVIDIA драйверы 450.x+
- FFmpeg с поддержкой NVENC (h264_nvenc)

### Установка FFmpeg

**macOS:**

```bash
brew install ffmpeg
```

**Ubuntu/Debian:**

```bash
sudo apt update
sudo apt install ffmpeg
```

**Windows:**
Скачайте с [ffmpeg.org](https://ffmpeg.org/download.html) и добавьте в PATH.

## Установка

```bash
cd benchmark
go mod download
go build -o benchmark ./cmd/benchmark
```

## Использование

### Рендеринг одного видео

```bash
# GPU рендеринг
./benchmark --mode render --renderer gpu \
  --template templates/example \
  --product-image products/product.png \
  --product-data '{"title":"Смартфон","usp":"Скидка 20%"}' \
  --output output.mp4

# CPU рендеринг
./benchmark --mode render --renderer cpu \
  --template templates/example \
  --product-data '{"title":"Товар","usp":"Лучшая цена"}' \
  --output output_cpu.mp4
```

### Бенчмарк производительности

```bash
# Бенчмарк GPU с 4 воркерами на 60 секунд
./benchmark --mode benchmark --renderer gpu \
  --template templates/example \
  --workers 4 \
  --duration 60

# Бенчмарк CPU
./benchmark --mode benchmark --renderer cpu \
  --template templates/example \
  --workers 8 \
  --duration 60

# Бенчмарк обоих рендереров
./benchmark --mode benchmark --renderer both \
  --template templates/example \
  --workers 4 \
  --duration 30
```

### Сравнительный бенчмарк GPU vs CPU

```bash
./benchmark --mode compare \
  --template templates/example \
  --workers 8 \
  --duration 60
```

### Пакетный рендеринг товаров (batch)

Рендеринг списка товаров из JSON файла со сводной таблицей результатов:

```bash
# Рендеринг всех товаров из файла с таблицей метрик
./benchmark --mode batch --renderer cpu \
  --template templates/example \
  --products-file testdata/products.json \
  --output-dir output/batch \
  --workers 4

# С подробным выводом для анализа узких мест
./benchmark --mode batch --renderer cpu \
  --template templates/example \
  --products-file testdata/products.json \
  --output-dir output/batch \
  --workers 4 \
  --verbose
```

Пример вывода:

```
=== Batch Rendering Benchmark ===
Renderer: cpu
Products: 100
Workers: 4
Output directory: output/batch

Progress: 100/100 videos

╔════════╤════════════════════════════════════╤════════════════════════════════════════╤═══════════════╤═══════════════╤═══════════════╤═══════════╗
║   ID   │ Название товара                    │ Файл                                   │ Рендер        │ Кодирование   │ Всего         │ Статус    ║
╠════════╪════════════════════════════════════╪════════════════════════════════════════╪═══════════════╪═══════════════╪═══════════════╪═══════════╣
║      1 │ iPhone 15 Pro Max                  │ product_1.mp4                          │        12.34s │         2.45s │        14.79s │ ✓ OK      ║
║      2 │ Samsung Galaxy S24 Ultra           │ product_2.mp4                          │        11.98s │         2.51s │        14.49s │ ✓ OK      ║
...
╠════════╧════════════════════════════════════╧════════════════════════════════════════╧═══════════════╧═══════════════╧═══════════════╧═══════════╣
║ ИТОГО: 100/100 успешно                                                                                                                           ║
╟──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────╢
║ Среднее время:  Рендер: 12.15s        Кодирование: 2.48s        Всего: 14.63s                                                                    ║
║ Общее время:    Рендер: 20.25m        Кодирование: 4.13m        Всего: 24.38m                                                                    ║
╟──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────╢
║ Производительность: 246 видео/час                                                                                                                ║
╚══════════════════════════════════════════════════════════════════════════════════════════════════════════════════════════════════════════════════╝
```

#### Verbose режим (--verbose)

При включении флага `--verbose` выводится детальная информация по каждому товару:

```
┌─ [1/100] ✓ Product #1: iPhone 15 Pro Max
│  📁 Output: product_1.mp4
│  🎬 Frames: 375
│
│  ⏱️  TIME BREAKDOWN:
│  ├─ Prepare:        0.12s  (  0.8%)
│  ├─ Render:        11.45s  ( 77.3%) ███████████████
│  ├─ Write:          2.87s  ( 19.4%) ███
│  ├─ Finalize:       0.37s  (  2.5%)
│  └─ TOTAL:         14.81s
│
│  🖼️  FRAME STATS:
│  ├─ Avg:  30.53ms/frame
│  ├─ Min:  28.12ms/frame
│  └─ Max:  85.67ms/frame  (2.8x slower than avg)
│
│  ⚠️  SLOW FRAMES (>2x avg):
│  └─ Frame 0: 85.67ms (2.8x)
└──────────────────────────────────────────────────────────
```

В конце выводится анализ узких мест:

```
╔══════════════════════════════════════════════════════════════════════════════╗
║                          🔍 BOTTLENECK ANALYSIS                              ║
╠══════════════════════════════════════════════════════════════════════════════╣
║  STAGE BREAKDOWN (cumulative across all videos):                             ║
╟──────────────────────────────────────────────────────────────────────────────╢
║     Prepare:         12.34s  (  0.8%)
║  ⚠️ Render:       19m 5.23s  ( 77.1%) ███████████████
║     Write:        4m 47.89s  ( 19.3%) ███
║     Finalize:       37.45s  (  2.5%)
╟──────────────────────────────────────────────────────────────────────────────╢
║  FRAME TIME DISTRIBUTION:                                                    ║
╟──────────────────────────────────────────────────────────────────────────────╢
║  Min:           28.12ms                                                      ║
║  Avg:           30.53ms                                                      ║
║  P50:           29.87ms                                                      ║
║  P90:           35.21ms                                                      ║
║  P95:           42.15ms                                                      ║
║  P99:           67.89ms                                                      ║
║  Max:           85.67ms  (2.8x slower than avg)                              ║
╟──────────────────────────────────────────────────────────────────────────────╢
║  💡 RECOMMENDATIONS:                                                         ║
╟──────────────────────────────────────────────────────────────────────────────╢
║  • Render is the bottleneck (>50%). Consider:                               ║
║    - Using GPU renderer if not already                                      ║
║    - Reducing video resolution or frame count                               ║
║    - Simplifying layer effects and animations                               ║
╚══════════════════════════════════════════════════════════════════════════════╝
```

Пример вывода:

```
=== GPU vs CPU Rendering Benchmark Results ===
Workers: 8

+-------------------------+-----------------+-----------------+------------+
| Metric                  | GPU (Skia)      | CPU (Skia)      | Speedup    |
+-------------------------+-----------------+-----------------+------------+
| Avg Frame Time          | 0.45 ms         | 8.32 ms         | 18.5x      |
| Video Encoding          | 0.87 s (NVENC)  | 4.21 s (x264)   | 4.8x       |
| Full Pipeline           | 1.34 s          | 7.45 s          | 5.6x       |
| Throughput (8 workers)  | 17,234 video/h  | 2,847 video/h   | 6.1x       |
| CPU Memory              | 234 MB          | 412 MB          | -          |
| GPU Memory              | 1,456 MB        | 0 MB            | -          |
+-------------------------+-----------------+-----------------+------------+

Daily Output Estimate (8 workers):
  GPU: ~413,000 videos
  CPU: ~68,300 videos
```

### Информация о системе

```bash
./benchmark info
```

## Флаги командной строки

| Флаг              | Сокращение | Описание                                         | По умолчанию        |
| ----------------- | ---------- | ------------------------------------------------ | ------------------- |
| `--template`      | `-t`       | Путь к папке с шаблоном                          | `templates/example` |
| `--product-image` | `-i`       | Путь или URL к изображению товара                | -                   |
| `--product-data`  | `-d`       | JSON с данными товара                            | -                   |
| `--products-file` | `-p`       | Путь к JSON файлу со списком товаров (для batch) | -                   |
| `--workers`       | `-w`       | Количество параллельных воркеров                 | `1`                 |
| `--mode`          | `-m`       | Режим: `render`, `benchmark`, `compare`, `batch` | `benchmark`         |
| `--renderer`      | `-r`       | Рендерер: `gpu`, `cpu`, `both`                   | `gpu`               |
| `--output`        | `-o`       | Путь для сохранения видео                        | `output.mp4`        |
| `--output-dir`    | -          | Директория для видео в режиме batch              | `output`            |
| `--duration`      | -          | Длительность бенчмарка в секундах                | `60`                |
| `--verbose`       | `-v`       | Подробный вывод с детальными метриками           | `false`             |

## Формат шаблона

Шаблон состоит из директории с файлом `config.json` и ресурсами:

```
templates/example/
├── config.json
├── assets/
│   ├── fonts/
│   │   ├── Inter-Bold.ttf
│   │   └── Inter-Regular.ttf
│   ├── backgrounds/
│   │   └── bg.png
│   └── overlays/
└── products/
    └── product.png
```

### Структура config.json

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
      "type": "color",
      "zIndex": 0,
      "color": "#FFFFFF"
    },
    {
      "id": "product_image",
      "type": "image",
      "zIndex": 10,
      "source": "{{product_image_url}}",
      "position": { "x": 500, "y": 500 },
      "size": { "width": 400, "height": 400 },
      "anchor": "center",
      "animations": [
        {
          "type": "scale",
          "from": 0.8,
          "to": 1.0,
          "easing": "easeOutCubic",
          "duration": 1.0,
          "delay": 0.5
        },
        {
          "type": "fade",
          "from": 0.0,
          "to": 1.0,
          "easing": "easeOutQuad",
          "duration": 0.8,
          "delay": 0.5
        },
        {
          "type": "fade",
          "from": 1.0,
          "to": 0.0,
          "easing": "easeInQuad",
          "duration": 0.8,
          "delay": 11.5
        }
      ]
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
      "animation": {
        "type": "fade",
        "from": 0.0,
        "to": 1.0,
        "duration": 0.8,
        "delay": 0.2
      }
    }
  ]
}
```

### Анимации слоёв

Слой может иметь одну или несколько анимаций:

- **`animation`** - одиночная анимация (для простых случаев)
- **`animations`** - массив анимаций (для сложных сценариев)

Оба поля можно комбинировать - все анимации будут объединены.

#### Пример: появление и исчезновение

```json
{
  "id": "element",
  "type": "image",
  "animations": [
    {
      "type": "fade",
      "from": 0.0,
      "to": 1.0,
      "easing": "easeOutQuad",
      "duration": 0.8,
      "delay": 0.5
    },
    {
      "type": "fade",
      "from": 1.0,
      "to": 0.0,
      "easing": "easeInQuad",
      "duration": 0.8,
      "delay": 11.5
    }
  ]
}
```

#### Пример: комбинированные анимации

```json
{
  "id": "product",
  "type": "image",
  "animations": [
    {
      "type": "fade",
      "from": 0.0,
      "to": 1.0,
      "duration": 0.5,
      "delay": 0.0
    },
    {
      "type": "scale",
      "from": 0.8,
      "to": 1.0,
      "easing": "easeOutCubic",
      "duration": 1.0,
      "delay": 0.0
    },
    {
      "type": "slide",
      "from": { "x": 500, "y": 600 },
      "to": { "x": 500, "y": 500 },
      "easing": "easeOutQuad",
      "duration": 0.8,
      "delay": 0.0
    }
  ]
}
```

#### Пример: пульсация (несколько scale анимаций)

```json
{
  "animations": [
    {
      "type": "scale",
      "from": 1.0,
      "to": 1.1,
      "easing": "easeInOutQuad",
      "duration": 0.5,
      "delay": 2.0
    },
    {
      "type": "scale",
      "from": 1.1,
      "to": 1.0,
      "easing": "easeInOutQuad",
      "duration": 0.5,
      "delay": 2.5
    }
  ]
}
```

### Типы слоёв

- **color**: заливка цветом
- **image**: изображение
- **text**: текст с кастомным шрифтом

### Типы анимаций

- **fade**: изменение прозрачности
- **scale**: масштабирование
- **slide**: перемещение
- **rotate**: вращение

### Easing функции

- `linear`
- `easeInQuad`, `easeOutQuad`, `easeInOutQuad`
- `easeInCubic`, `easeOutCubic`, `easeInOutCubic`
- `easeOutElastic`
- `easeOutBounce`

### Переменные шаблона

- `{{product_title}}` - название товара
- `{{product_usp}}` - уникальное торговое предложение
- `{{product_image_url}}` - путь к изображению товара

### Формат файла товаров (для batch режима)

Файл `testdata/products.json`:

```json
{
  "products": [
    {
      "id": 1,
      "title": "iPhone 15 Pro Max",
      "usp": "Скидка 25%",
      "image": "products/product.png"
    },
    {
      "id": 2,
      "title": "Samsung Galaxy S24 Ultra",
      "usp": "Бесплатная доставка",
      "image": "products/product.png"
    }
  ]
}
```

Поля товара:

- `id` - уникальный идентификатор (используется для имени файла: `product_{id}.mp4`)
- `title` - название товара (подставляется в `{{product_title}}`)
- `usp` - уникальное торговое предложение (подставляется в `{{product_usp}}`)
- `image` или `image_url` - путь к изображению товара

## Интерпретация результатов

### Время кадра (Frame Time)

- **< 1 мс**: Отличная производительность
- **1-5 мс**: Хорошая производительность
- **5-16 мс**: Приемлемо (30+ FPS)
- **> 16 мс**: Медленно (< 60 FPS)

### Throughput (видео/час)

Зависит от:

- Разрешения видео
- Длительности видео
- Количества слоёв и анимаций
- Типа рендерера (GPU/CPU)
- Количества воркеров

### Рекомендации по выбору режима

| Сценарий                         | Рекомендация                          |
| -------------------------------- | ------------------------------------- |
| Высокий объём (>10K видео/день)  | GPU + NVENC                           |
| Средний объём (1-10K видео/день) | GPU или CPU (зависит от оборудования) |
| Низкий объём (<1K видео/день)    | CPU достаточно                        |
| Без NVIDIA GPU                   | CPU + x264                            |

## Troubleshooting

### FFmpeg не найден

```
Error: FFmpeg is not installed or not in PATH
```

Установите FFmpeg и убедитесь, что он доступен в PATH:

```bash
which ffmpeg  # Linux/macOS
where ffmpeg  # Windows
```

### NVENC недоступен

Если NVENC не обнаружен, проверьте:

1. Наличие NVIDIA GPU
2. Установку драйверов NVIDIA
3. Версию FFmpeg (должна быть собрана с поддержкой NVENC)

```bash
ffmpeg -encoders | grep nvenc
```

### Ошибка загрузки шрифта

Если шрифты не найдены, текст будет отображаться как цветной прямоугольник.
Убедитесь, что шрифты существуют в указанных путях.

### Высокое использование памяти

При параллельном рендеринге с большим количеством воркеров:

- Уменьшите количество воркеров
- Используйте меньшее разрешение для тестов
- Мониторьте GPU память через `nvidia-smi`

## Архитектура

```
benchmark/
├── cmd/benchmark/          # CLI приложение
├── internal/
│   ├── config/             # Парсинг JSON конфигураций
│   ├── renderer/           # GPU и CPU рендереры
│   │   ├── interface.go    # Интерфейс Renderer
│   │   ├── skia_gpu.go     # GPU реализация
│   │   ├── skia_cpu.go     # CPU реализация
│   │   ├── layers.go       # Рендеринг слоёв
│   │   └── animations.go   # Анимации
│   ├── encoder/            # FFmpeg интеграция
│   ├── metrics/            # Сбор метрик
│   └── benchmark/          # Оркестрация тестов
├── testdata/
│   └── products.json       # Тестовый набор из 100 товаров
└── templates/              # Шаблоны видео
```

## Тестовые данные

В директории `testdata/` находится файл `products.json` со 100 тестовыми товарами для проведения бенчмарков. Товары включают разнообразную электронику, компьютеры, периферию и аксессуары с различными USP (скидки, подарки, характеристики).

Пример запуска бенчмарка по всем товарам:

```bash
./benchmark --mode batch --renderer cpu \
  --template templates/example \
  --products-file testdata/products.json \
  --output-dir output/products \
  --workers 4
```

## Лицензия

MIT License
