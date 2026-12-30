package auth

import "testing"

func TestLimit(t *testing.T) {
	keys, err := New(t.Context(), nil, "abc,def", 1)
	if err != nil {
		t.Fatal(err)
	}
	for i, h := range []string{"", "Bearer unknown", "Bearer abc", "Bearer abc", "Bearer def"} {
		ctx, code := keys.Check(t.Context(), h)
		if code != []int{401, 401, 200, 429, 200}[i] || code == 200 && ID(ctx) == 0 {
			t.Fatal(i, code)
		}
	}
}
