package ui

import "testing"

func TestSizes(t *testing.T) {
	tests := []struct {
		in          int64
		short, long string
	}{
		{512, "512B", "512 bytes"},
		{12288, "12K", "12.0 KiB (12288 bytes)"},
		{21585920, "20.6M", "20.6 MiB (21585920 bytes)"},
	}
	for _, tt := range tests {
		if got := shortSize(tt.in); got != tt.short {
			t.Errorf("shortSize(%d) = %q, want %q", tt.in, got, tt.short)
		}
		if got := longSize(tt.in); got != tt.long {
			t.Errorf("longSize(%d) = %q, want %q", tt.in, got, tt.long)
		}
	}
}

func TestShellQuote(t *testing.T) {
	tests := []struct{ in, want string }{
		{"nvme", "nvme"},
		{"pci:v00001022d000017F0sv000017AAsd00003820bc11sc80i00", "pci:v00001022d000017F0sv000017AAsd00003820bc11sc80i00"},
		{"usb:v*p*", "'usb:v*p*'"},
		{"it's", `'it'\''s'`},
	}
	for _, tt := range tests {
		if got := shellQuote(tt.in); got != tt.want {
			t.Errorf("shellQuote(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
