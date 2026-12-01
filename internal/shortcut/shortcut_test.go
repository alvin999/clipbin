package shortcut

import (
	"errors"
	"testing"
)

func TestNormalizeKey(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"v", "V", false},
		{" V ", "V", false},
		{"9", "9", false},
		{"", "", true},
		{"vv", "", true},
		{"!", "", true},
		{"中", "", true},
	}

	for _, tc := range cases {
		got, err := NormalizeKey(tc.in)
		if tc.wantErr {
			if !errors.Is(err, ErrInvalidKey) {
				t.Fatalf("NormalizeKey(%q) err = %v, want ErrInvalidKey", tc.in, err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("NormalizeKey(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}
}

func TestValidateRequest(t *testing.T) {
	req, err := ValidateRequest(Request{
		Action:        ActionTUI,
		TransformerID: "ignored",
		Key:           "v",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.Key != "V" || req.TransformerID != "" {
		t.Fatalf("unexpected normalized req: %+v", req)
	}

	_, err = ValidateRequest(Request{
		Action:        ActionApply,
		TransformerID: "digits-only",
		Key:           "d",
	})
	if err != nil {
		t.Fatalf("unexpected error for valid apply request: %v", err)
	}

	_, err = ValidateRequest(Request{
		Action:        ActionApply,
		TransformerID: "bad;id",
		Key:           "d",
	})
	if !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("expected ErrInvalidAction for unsafe transformer id, got %v", err)
	}
}
