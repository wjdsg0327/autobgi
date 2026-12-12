package pdu

import (
	"bytes"
	"testing"
)

func TestScancodeKeyEventSerializeNormalizesExtendedKey(t *testing.T) {
	tests := []struct {
		name  string
		event ScancodeKeyEvent
		want  []byte
	}{
		{
			name:  "windows key down",
			event: ScancodeKeyEvent{KeyCode: 0xE05B},
			want:  []byte{0x00, 0x01, 0x5B, 0x00, 0x00, 0x00},
		},
		{
			name: "windows key up",
			event: ScancodeKeyEvent{
				KeyboardFlags: KBDFLAGS_RELEASE,
				KeyCode:       0xE05B,
			},
			want: []byte{0x00, 0x81, 0x5B, 0x00, 0x00, 0x00},
		},
		{
			name:  "ordinary key unchanged",
			event: ScancodeKeyEvent{KeyCode: 0x20},
			want:  []byte{0x00, 0x00, 0x20, 0x00, 0x00, 0x00},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.event.Serialize(); !bytes.Equal(got, tt.want) {
				t.Fatalf("Serialize() = % X, want % X", got, tt.want)
			}
		})
	}
}

func TestScancodeKeyEventFastPathUsesSameExtendedEncoding(t *testing.T) {
	event := ScancodeKeyEvent{KeyCode: 0xE05B}
	want := []byte{
		byte(FASTPATH_INPUT_EVENT_SCANCODE<<5) | FASTPATH_INPUT_KBDFLAGS_EXTENDED,
		0x5B,
	}

	if got := event.FastPathEncode(nil); !bytes.Equal(got, want) {
		t.Fatalf("FastPathEncode() = % X, want % X", got, want)
	}
}
