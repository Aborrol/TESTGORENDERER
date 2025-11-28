package renderer

import (
	"math"
	"sort"

	"github.com/user/gorenderer-benchmark/internal/config"
)

// AnimationState содержит вычисленное состояние анимации для кадра
type AnimationState struct {
	Opacity  float64
	X        float64
	Y        float64
	Scale    float64
	Rotation float64 // в радианах
}

// CalculateAnimationState вычисляет состояние анимации для заданного кадра
// Поддерживает множественные анимации, комбинируя их эффекты
func CalculateAnimationState(layer *config.Layer, frameNum int, fps int) AnimationState {
	state := AnimationState{
		Opacity:  1.0,
		Scale:    1.0,
		Rotation: 0,
	}

	// Устанавливаем начальную позицию
	if layer.Position != nil {
		state.X = layer.Position.X
		state.Y = layer.Position.Y
	}

	// Получаем все анимации слоя
	animations := layer.GetAnimations()
	if len(animations) == 0 {
		return state
	}

	currentTime := float64(frameNum) / float64(fps)

	// Сортируем анимации по времени начала для правильного порядка применения
	sortedAnims := make([]config.Animation, len(animations))
	copy(sortedAnims, animations)
	sort.Slice(sortedAnims, func(i, j int) bool {
		return sortedAnims[i].Delay < sortedAnims[j].Delay
	})

	// Группируем анимации по типу для корректной обработки
	animsByType := groupAnimationsByType(sortedAnims)

	// Применяем анимации каждого типа
	state.Opacity = calculateAnimatedValue(animsByType["fade"], currentTime, 1.0, layer)
	state.Scale = calculateAnimatedValue(animsByType["scale"], currentTime, 1.0, layer)
	state.Rotation = calculateAnimatedValue(animsByType["rotate"], currentTime, 0, layer) * math.Pi / 180

	// Обрабатываем slide анимации отдельно (позиционные)
	if slideAnims, ok := animsByType["slide"]; ok && len(slideAnims) > 0 {
		state.X, state.Y = calculateSlideAnimation(slideAnims, currentTime, layer)
	}

	return state
}

// groupAnimationsByType группирует анимации по типу
func groupAnimationsByType(animations []config.Animation) map[string][]config.Animation {
	result := make(map[string][]config.Animation)
	for _, anim := range animations {
		result[anim.Type] = append(result[anim.Type], anim)
	}
	return result
}

// calculateAnimatedValue вычисляет значение для анимаций одного типа (fade, scale, rotate)
func calculateAnimatedValue(animations []config.Animation, currentTime float64, defaultValue float64, layer *config.Layer) float64 {
	if len(animations) == 0 {
		return defaultValue
	}

	// Находим активную анимацию или ближайшую завершённую/будущую
	var activeAnim *config.Animation
	var lastCompletedAnim *config.Animation
	var firstFutureAnim *config.Animation

	for i := range animations {
		anim := &animations[i]
		if anim.IsActive(currentTime) {
			activeAnim = anim
			break
		}
		if anim.IsCompleted(currentTime) {
			lastCompletedAnim = anim
		}
		if anim.IsNotStarted(currentTime) && firstFutureAnim == nil {
			firstFutureAnim = anim
		}
	}

	// Если есть активная анимация - используем её
	if activeAnim != nil {
		return interpolateValue(activeAnim, currentTime)
	}

	// Если есть завершённая анимация - используем её конечное значение
	if lastCompletedAnim != nil {
		_, _, _, toVal, _ := lastCompletedAnim.ParseAnimation()
		return toVal
	}

	// Если есть будущая анимация - используем её начальное значение
	if firstFutureAnim != nil {
		_, _, fromVal, _, _ := firstFutureAnim.ParseAnimation()
		return fromVal
	}

	return defaultValue
}

// calculateSlideAnimation вычисляет позицию для slide анимаций
func calculateSlideAnimation(animations []config.Animation, currentTime float64, layer *config.Layer) (x, y float64) {
	// Начальная позиция из слоя
	if layer.Position != nil {
		x = layer.Position.X
		y = layer.Position.Y
	}

	if len(animations) == 0 {
		return x, y
	}

	// Находим активную анимацию или ближайшую завершённую/будущую
	var activeAnim *config.Animation
	var lastCompletedAnim *config.Animation
	var firstFutureAnim *config.Animation

	for i := range animations {
		anim := &animations[i]
		if anim.IsActive(currentTime) {
			activeAnim = anim
			break
		}
		if anim.IsCompleted(currentTime) {
			lastCompletedAnim = anim
		}
		if anim.IsNotStarted(currentTime) && firstFutureAnim == nil {
			firstFutureAnim = anim
		}
	}

	// Если есть активная анимация
	if activeAnim != nil {
		progress := activeAnim.GetProgress(currentTime)
		easedProgress := applyEasing(progress, activeAnim.Easing)
		fromPos, toPos, _, _, _ := activeAnim.ParseAnimation()
		if fromPos != nil && toPos != nil {
			return lerp(fromPos.X, toPos.X, easedProgress), lerp(fromPos.Y, toPos.Y, easedProgress)
		}
	}

	// Если есть завершённая анимация - используем конечную позицию
	if lastCompletedAnim != nil {
		_, toPos, _, _, _ := lastCompletedAnim.ParseAnimation()
		if toPos != nil {
			return toPos.X, toPos.Y
		}
	}

	// Если есть будущая анимация - используем начальную позицию
	if firstFutureAnim != nil {
		fromPos, _, _, _, _ := firstFutureAnim.ParseAnimation()
		if fromPos != nil {
			return fromPos.X, fromPos.Y
		}
	}

	return x, y
}

// interpolateValue интерполирует значение анимации
func interpolateValue(anim *config.Animation, currentTime float64) float64 {
	progress := anim.GetProgress(currentTime)
	easedProgress := applyEasing(progress, anim.Easing)
	_, _, fromVal, toVal, _ := anim.ParseAnimation()
	return lerp(fromVal, toVal, easedProgress)
}

// getInitialState возвращает начальное состояние для первой анимации каждого типа
func getInitialState(layer *config.Layer, anim *config.Animation) AnimationState {
	state := AnimationState{
		Opacity:  1.0,
		Scale:    1.0,
		Rotation: 0,
	}

	if layer.Position != nil {
		state.X = layer.Position.X
		state.Y = layer.Position.Y
	}

	if anim == nil {
		return state
	}

	fromPos, _, fromVal, _, isPositional := anim.ParseAnimation()

	switch anim.Type {
	case "fade":
		state.Opacity = fromVal
	case "scale":
		state.Scale = fromVal
	case "rotate":
		state.Rotation = fromVal * math.Pi / 180
	case "slide":
		if isPositional && fromPos != nil {
			state.X = fromPos.X
			state.Y = fromPos.Y
		}
	}

	return state
}

// lerp выполняет линейную интерполяцию между двумя значениями
func lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

// applyEasing применяет функцию сглаживания к прогрессу
func applyEasing(t float64, easingType string) float64 {
	switch easingType {
	case "linear", "":
		return t

	case "easeInQuad":
		return t * t

	case "easeOutQuad":
		return t * (2 - t)

	case "easeInOutQuad":
		if t < 0.5 {
			return 2 * t * t
		}
		return -1 + (4-2*t)*t

	case "easeOutCubic":
		t--
		return t*t*t + 1

	case "easeInCubic":
		return t * t * t

	case "easeInOutCubic":
		if t < 0.5 {
			return 4 * t * t * t
		}
		return (t-1)*(2*t-2)*(2*t-2) + 1

	case "easeOutElastic":
		if t == 0 || t == 1 {
			return t
		}
		p := 0.3
		s := p / 4
		return math.Pow(2, -10*t)*math.Sin((t-s)*(2*math.Pi)/p) + 1

	case "easeOutBounce":
		return easeOutBounce(t)

	default:
		return t
	}
}

// easeOutBounce реализует bounce эффект
func easeOutBounce(t float64) float64 {
	n1 := 7.5625
	d1 := 2.75

	if t < 1/d1 {
		return n1 * t * t
	} else if t < 2/d1 {
		t -= 1.5 / d1
		return n1*t*t + 0.75
	} else if t < 2.5/d1 {
		t -= 2.25 / d1
		return n1*t*t + 0.9375
	} else {
		t -= 2.625 / d1
		return n1*t*t + 0.984375
	}
}
