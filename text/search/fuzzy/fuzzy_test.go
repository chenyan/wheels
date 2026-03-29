package fuzzy

import (
	"fmt"
	"reflect"
	"testing"
)

func TestFind(t *testing.T) {
	tests := []struct {
		pattern string
		data    []string
		want    Matches
	}{
		{pattern: "foo", data: []string{"foo", "bar", "baz"}, want: Matches{{Str: "foo", Index: 0, MatchedIndexes: []int{0}, Score: 10}}},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%v", tt.pattern), func(t *testing.T) {
			got := Find(tt.pattern, tt.data)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Find() = %v, want %v", got, tt.want)
			}
		})
	}
}

func BenchmarkFind(b *testing.B) {
	for b.Loop() {
		Find("foo", []string{"foo", "bar", "baz"})
	}
}
