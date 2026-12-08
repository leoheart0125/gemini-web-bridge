package protocol

import (
	"encoding/json"
	"testing"
)

func TestEnvelopeRoundTrip(t *testing.T) {
	autoConfirm := true
	env, err := NewEnvelope("req-123", TypeRequest, ActionChatSend, ChatSendPayload{
		TabID:       42,
		Prompt:      "hello\n```go\nfmt.Println(1)\n```",
		NewChat:     true,
		Model:       "Pro",
		AutoConfirm: &autoConfirm,
		TimeoutMS:   120000,
	}, nil)
	if err != nil {
		t.Fatalf("NewEnvelope failed: %v", err)
	}

	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var decoded Envelope
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if decoded.ID != "req-123" || decoded.Type != TypeRequest || decoded.Action != ActionChatSend {
		t.Fatalf("unexpected envelope header: %+v", decoded)
	}

	var payload ChatSendPayload
	if err := decoded.DecodePayload(&payload); err != nil {
		t.Fatalf("DecodePayload failed: %v", err)
	}
	if payload.TabID != 42 || !payload.NewChat || payload.Model != "Pro" || payload.TimeoutMS != 120000 {
		t.Fatalf("unexpected decoded payload: %+v", payload)
	}
	if payload.AutoConfirm == nil || !*payload.AutoConfirm {
		t.Fatalf("expected AutoConfirm=true, got %v", payload.AutoConfirm)
	}
}

func TestStandardErrorCodesCount(t *testing.T) {
	if len(AllStandardErrorCodes) != 9 {
		t.Fatalf("expected 9 standard error codes, got %d", len(AllStandardErrorCodes))
	}
	seen := make(map[string]bool)
	for _, code := range AllStandardErrorCodes {
		if seen[code] {
			t.Fatalf("duplicate error code: %s", code)
		}
		seen[code] = true
	}
}
