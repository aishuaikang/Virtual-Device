package protocol

import (
	"bytes"
	"errors"
	"testing"
)

func TestDirectionalDefenseFrameRoundTrip(t *testing.T) {
	t.Parallel()

	payload := []byte{0x00, DirectionalDefenseFrameStart, directionalDefenseEscapeByte, 0x01}
	raw := BuildDirectionalDefenseFrame(DirectionalDefenseFuncBroadcast, 0x05, DirectionalDefenseCmdWriteFrequency, 0x00, payload)

	frame, err := ParseDirectionalDefenseFrame(raw)
	if err != nil {
		t.Fatalf("ParseDirectionalDefenseFrame returned error: %v", err)
	}
	if frame.DeviceAddr != 0x05 || frame.Command != DirectionalDefenseCmdWriteFrequency {
		t.Fatalf("unexpected frame header: %#v", frame)
	}
	if !bytes.Equal(frame.Data, payload) {
		t.Fatalf("unexpected payload: got=% X want=% X", frame.Data, payload)
	}
}

func TestIsDirectionalDefenseFrameCompleteIgnoresEmbeddedFrameEnd(t *testing.T) {
	t.Parallel()

	raw := BuildDirectionalDefenseResponse(0x02, DirectionalDefenseCmdAmpStatusQuery, DirectionalDefenseResponseSuccess, []byte{
		0x7F, 0x01, 0x06, 0x23,
		0x6D, 0x60,
		0x13, 0x88,
		0x01, 0x2C,
		0x00, 0x05, 0xDB, 0x06, 0x05, 0x02, 0x00, 0x64, 0x00, 0x00,
	})
	embeddedEnd := bytes.IndexByte(raw[1:], DirectionalDefenseFrameEnd)
	if embeddedEnd < 0 {
		t.Fatal("expected frame payload to contain an embedded frame-end byte")
	}
	embeddedEnd++

	if IsDirectionalDefenseFrameComplete(raw[:embeddedEnd+1]) {
		t.Fatal("embedded frame-end byte must not complete the frame")
	}
	if !IsDirectionalDefenseFrameComplete(raw) {
		t.Fatal("expected the full frame to be complete")
	}
}

func TestParseDirectionalDefenseFrameRejectsChecksumMismatch(t *testing.T) {
	t.Parallel()

	raw := BuildDirectionalDefenseResponse(0x02, DirectionalDefenseCmdHeartbeat, DirectionalDefenseResponseSuccess, nil)
	raw[len(raw)-2]++

	_, err := ParseDirectionalDefenseFrame(raw)
	if !errors.Is(err, ErrDirectionalDefenseFrameChecksum) {
		t.Fatalf("expected checksum error, got %v", err)
	}
}
