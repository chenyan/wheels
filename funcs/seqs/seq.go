package seqs

import (
	"iter"
)

// Apply applies the function f to each element of the slice ts in place and returns the resulting slice.
func Apply[T any](ts []T, f func(T) T) []T {
	for i, t := range ts {
		ts[i] = f(t)
	}
	return ts
}

// ToMap converts a slice to a map by applying the function f to each element of the slice.
func ToMap[T any](ts []T, f func(T) (string, T)) map[string]T {
	m := make(map[string]T, len(ts))
	for _, t := range ts {
		k, v := f(t)
		m[k] = v
	}
	return m
}

// Map2 applies the function f to each element of the sequence ts and returns the new resulting sequence.
func Map2[T any, F any](ts iter.Seq[T], f func(T) F) iter.Seq[F] {
	return func(yield func(F) bool) {
		ts(func(t T) bool {
			return yield(f(t))
		})
	}
}

// Map2 applies the function f to each element of the sequence ts and returns the new resulting sequence.
func Map[T any, F any](ts []T, f func(T) F) []F {
	rs := make([]F, len(ts))
	for i, t := range ts {
		rs[i] = f(t)
	}
	return rs
}

// MapIf like `f(t) for t in ts if pred(t)`
func MapIf[T any, F any](ts []T, f func(T) F, pred func(T) bool) []F {
	rs := make([]F, 0, len(ts))
	for _, t := range ts {
		if pred(t) {
			rs = append(rs, f(t))
		}
	}
	return rs
}

func ToSeq[T any](ts []T) iter.Seq[T] {
	return func(yield func(T) bool) {
		for _, t := range ts {
			if !yield(t) {
				return
			}
		}
	}
}

// Zip zips two sequences together.
func Zip[A any, B any](as iter.Seq[A], bs iter.Seq[B]) iter.Seq2[A, B] {
	return func(yield func(A, B) bool) {
		next1, stop1 := iter.Pull(as)
		next2, stop2 := iter.Pull(bs)
		defer stop1()
		defer stop2()
		for {
			a, ok1 := next1()
			b, ok2 := next2()
			if !ok1 && !ok2 {
				return
			}
			if ok1 != ok2 {
				panic("zip: sequences have different lengths")
			}
			if !yield(a, b) {
				return
			}
		}
	}
}

func Filter[T any](ts []T, f func(T) bool) []T {
	rs := make([]T, 0, len(ts))
	for _, t := range ts {
		if f(t) {
			rs = append(rs, t)
		}
	}
	return rs
}

func Filter2[T any](ts iter.Seq[T], f func(T) bool) iter.Seq[T] {
	return func(yield func(T) bool) {
		ts(func(t T) bool {
			if f(t) {
				return yield(t)
			}
			return true
		})
	}
}
