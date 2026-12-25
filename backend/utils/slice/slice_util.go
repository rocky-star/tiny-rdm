package sliceutil

// Map maps items to a new slice.
func Map[S ~[]T, T any, R any](arr S, mappingFunc func(int) R) []R {
	total := len(arr)
	result := make([]R, total)
	for i := 0; i < total; i++ {
		result[i] = mappingFunc(i)
	}
	return result
}

// FilterMap filters and maps items to a new slice.
func FilterMap[S ~[]T, T any, R any](arr S, mappingFunc func(int) (R, bool)) []R {
	total := len(arr)
	result := make([]R, 0, total)
	for i := 0; i < total; i++ {
		if mapItem, ok := mappingFunc(i); ok {
			result = append(result, mapItem)
		}
	}
	return result
}

// Unique returns a slice with duplicate elements removed while preserving order.
func Unique[S ~[]T, T comparable](arr S) S {
	result := make(S, 0, len(arr))
	seen := make(map[T]struct{}, len(arr))
	for _, item := range arr {
		if _, exists := seen[item]; !exists {
			seen[item] = struct{}{}
			result = append(result, item)
		}
	}
	return result
}
