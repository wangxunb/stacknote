package content

import "testing"

func TestHeadingLevel(t *testing.T) {
	html := `<h2>A</h2><p>x</p><h3>B</h3><div><h4>C</h4></div><h1>ignored</h1><h5>ignored</h5><h2>D</h2>`
	got := HeadingLevel(html)
	want := []int{2, 3, 4, 2}
	if len(got) != len(want) {
		t.Fatalf("HeadingLevel = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("HeadingLevel = %v, want %v", got, want)
		}
	}
	if len(HeadingLevel("")) != 0 {
		t.Fatal("empty content should have no headings")
	}
}

func TestDefaultTOCLevels(t *testing.T) {
	html := `<h2>A</h2><h3>B</h3><h4>C</h4><h2>D</h2>`
	items := DefaultTOCLevels(html)
	want := map[int]uint8{0: 1, 1: 2, 3: 1}
	if len(items) != len(want) {
		t.Fatalf("DefaultTOCLevels = %v, want %v", items, want)
	}
	for index, level := range want {
		if items[index] != level {
			t.Fatalf("index %d = %d, want %d (%v)", index, items[index], level, items)
		}
	}
}
