package seqs

import (
	"reflect"
	"testing"
)

func TestSlice(t *testing.T) {
	xs := []int{0, 1, 2, 3, 4}

	tests := []struct {
		name     string
		i, j     int
		expected []int
	}{
		// 正常情况
		{"normal", 1, 3, []int{1, 2}},
		{"full", 0, 5, []int{0, 1, 2, 3, 4}},
		{"single", 2, 3, []int{2}},

		// 负索引
		{"neg_i", -2, 5, []int{3, 4}},
		{"neg_j", 0, -1, []int{0, 1, 2, 3}},
		{"neg_both", -3, -1, []int{2, 3}},
		{"last_elem", -1, 5, []int{4}},

		// 越界截断
		{"j_overflow", 0, 100, []int{0, 1, 2, 3, 4}},
		{"i_overflow", 100, 200, []int{}},
		{"neg_underflow", -100, 3, []int{0, 1, 2}},
		{"both_overflow", -100, 100, []int{0, 1, 2, 3, 4}},

		// 空结果
		{"i_eq_j", 2, 2, []int{}},
		{"i_gt_j", 3, 1, []int{}},
		{"neg_empty", -1, -2, []int{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Slice(xs, tt.i, tt.j)
			if !reflect.DeepEqual(got, tt.expected) {
				t.Errorf("Slice(%v, %d, %d) = %v, want %v", xs, tt.i, tt.j, got, tt.expected)
			}
		})
	}
}

func TestSliceEmpty(t *testing.T) {
	var empty []int
	got := Slice(empty, 0, 10)
	if len(got) != 0 {
		t.Errorf("Slice on empty slice should return empty, got %v", got)
	}
}
