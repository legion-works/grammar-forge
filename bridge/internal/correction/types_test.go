package correction

import (
	"strings"
	"testing"
)

func TestApplyReplacesSpan(t *testing.T) {
	original := "I has a cat"
	s := Suggestion{
		Span:        Span{Start: 2, End: 5}, // "has"
		Replacement: "have",
		Model:       ModelGECToR,
	}
	got := s.Apply(original)
	want := "I have a cat"
	if got != want {
		t.Fatalf("Apply() = %q, want %q", got, want)
	}
}

func TestSpanValidateRejectsInverted(t *testing.T) {
	if err := (Span{Start: 5, End: 2}).Validate(11); err == nil {
		t.Fatal("expected error for inverted span")
	}
	if err := (Span{Start: 0, End: 12}).Validate(11); err == nil {
		t.Fatal("expected error for out-of-range span")
	}
	if err := (Span{Start: 2, End: 5}).Validate(11); err != nil {
		t.Fatalf("unexpected error for valid span: %v", err)
	}
}

func TestApplyMultibyteByteOffsets(t *testing.T) {
	original := "café costs €5" // 'é' and '€' are multibyte UTF-8
	// replace "€5" (byte offsets): compute with strings.Index
	start := strings.Index(original, "€5")
	s := Suggestion{Span: Span{Start: start, End: start + len("€5")}, Replacement: "$6", Model: ModelLLM}
	if got := s.Apply(original); got != "café costs $6" {
		t.Fatalf("Apply() = %q", got)
	}
}

func TestValidateUsesByteLength(t *testing.T) {
	original := "café" // 5 bytes, 4 runes
	if err := (Span{Start: 0, End: 5}).Validate(len(original)); err != nil {
		t.Fatalf("byte span [0,5) should be valid for 5-byte string: %v", err)
	}
}

func TestSpanValidateText(t *testing.T) {
	for _, tt := range []struct {
		name    string
		text    string
		span    Span
		wantErr string
	}{
		{"negative start", "café", Span{Start: -1, End: 3}, "invalid byte span [-1,3) for text length 5"},
		{"past end", "café", Span{Start: 0, End: 6}, "invalid byte span [0,6) for text length 5"},
		{"inverted", "café", Span{Start: 3, End: 2}, "invalid byte span [3,2) for text length 5"},
		{"start inside rune", "café", Span{Start: 4, End: 5}, "byte span [4,5) splits a UTF-8 rune"},
		{"end inside rune", "café", Span{Start: 3, End: 4}, "byte span [3,4) splits a UTF-8 rune"},
		{"zero width at end", "café", Span{Start: 5, End: 5}, ""},
		{"empty text", "", Span{}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.span.ValidateText(tt.text)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("ValidateText() = %v, want nil", err)
				}
			} else if err == nil || err.Error() != tt.wantErr {
				t.Fatalf("ValidateText() = %v, want %q", err, tt.wantErr)
			}
		})
	}
}
