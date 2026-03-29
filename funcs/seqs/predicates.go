package seqs

import "slices"

func In[T comparable](v T, xs ...T) bool {
	return slices.Contains(xs, v)
}
