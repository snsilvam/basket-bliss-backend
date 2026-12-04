package anchetas

import (
	"slices"
	"testing"
)

func TestNormalizeOccasions(t *testing.T) {
	got, err := normalizeOccasions([]string{"navidad", " cumpleanos", "navidad"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"cumpleanos", "navidad"}; !slices.Equal(got, want) {
		t.Errorf("normalizeOccasions() = %v, quería %v (sin repetidas y en el orden de Occasions)", got, want)
	}
	if got, err := normalizeOccasions(nil); err != nil || len(got) != 0 {
		t.Errorf("sin ocasiones = (%v, %v), quería lista vacía", got, err)
	}
	if _, err := normalizeOccasions([]string{"halloween"}); err == nil {
		t.Error("aceptó una ocasión que no está en la lista")
	}
}

func TestAvailable(t *testing.T) {
	stock := map[string]int{"vino": 5, "queso": 9, "pan": 0}

	tests := []struct {
		name  string
		items []Item
		want  int
	}{
		{"sin items", nil, 0},
		{"un producto", []Item{{ProductID: "vino", Quantity: 2}}, 2},
		{"el producto más escaso manda", []Item{{ProductID: "vino", Quantity: 1}, {ProductID: "queso", Quantity: 3}}, 3},
		{"producto agotado", []Item{{ProductID: "vino", Quantity: 1}, {ProductID: "pan", Quantity: 1}}, 0},
		{"producto que ya no existe", []Item{{ProductID: "borrado", Quantity: 1}}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := available(tt.items, stock); got != tt.want {
				t.Errorf("available() = %d, want %d", got, tt.want)
			}
		})
	}
}
