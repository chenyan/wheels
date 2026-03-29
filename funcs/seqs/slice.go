package seqs

// InitSlice initializes a slice with a given length and fill value
func InitSlice[T any](n int, fill T) []T {
	slice := make([]T, n)
	for i := range slice {
		slice[i] = fill
	}
	return slice
}

// InitSliceWith initializes a slice with a given length and fill function
func InitSliceWith[T any](n int, fill func(i int) T) []T {
	slice := make([]T, n)
	for i := range slice {
		slice[i] = fill(i)
	}
	return slice
}

// Slice 实现类似 Python 的切片逻辑
// 支持负索引（-1 表示最后一个元素），索引越界自动截断
func Slice[T any](xs []T, i int, j int) []T {
	n := len(xs)

	// 处理负索引
	if i < 0 {
		i += n
	}
	if j < 0 {
		j += n
	}

	// 边界截断到 [0, n]
	i = max(0, min(i, n))
	j = max(0, min(j, n))

	if i >= j {
		return []T{}
	}
	return xs[i:j]
}
