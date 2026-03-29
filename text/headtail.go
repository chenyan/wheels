package text

import (
	"strings"

	"github.com/chenyan/wheels/funcs/seqs"
)

func HeadRunes(s string, n int) string {
	return string(seqs.Slice([]rune(s), 0, n))
}

func HeadLines(s string, n int, trimFunc func(string) string) string {
	xs := seqs.Slice([]string(strings.Split(s, "\n")), 0, n)
	if trimFunc != nil {
		xs = seqs.Map(xs, trimFunc)
	}
	return strings.Join(xs, "\n")
}

func TailRunes(s string, n int) string {
	return string(seqs.Slice([]rune(s), len(s)-n, len(s)))
}

func TailLines(s string, n int) string {
	xs := strings.Split(s, "\n")
	return strings.Join(seqs.Slice(xs, len(xs)-n, len(xs)), "\n")
}
