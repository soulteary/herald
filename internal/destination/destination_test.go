package destination

import (
	"strings"
	"testing"
)

func TestNormalizeDingTalkPreservesOpaqueIdentity(t *testing.T) {
	for _, channel := range []string{ChannelDingTalk, "DINGTALK"} {
		got, err := Validate(channel, "  Ding-A_Z9  ")
		if err != nil || got != "Ding-A_Z9" {
			t.Fatalf("opaque userid altered: got=%q error=%v", got, err)
		}
	}
	if Normalize(ChannelDingTalk, "Ding-A") == Normalize(ChannelDingTalk, "ding-a") {
		t.Fatal("distinct opaque recipient bytes collapsed")
	}
}

func TestValidate_Email(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"User@Example.COM", "user@example.com", false},
		{"  a@b.co  ", "a@b.co", false},
		{"no-at-sign", "", true},
		{"@nolocal.com", "", true},
		{"local@", "", true},
		{"local@nodot", "", true},
		{"Foo <a@b.com>", "", true}, // display-name form rejected
		{"", "", true},
	}
	for _, c := range cases {
		got, err := Validate(ChannelEmail, c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("Validate(email,%q) expected error, got %q", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("Validate(email,%q) unexpected error: %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("Validate(email,%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestValidateEmailLengthLimit(t *testing.T) {
	address := strings.Repeat("a", 64) + "@" + strings.Repeat("b", 63) + "." +
		strings.Repeat("c", 63) + "." + strings.Repeat("d", 61)
	if got, err := Validate(ChannelEmail, address); err != nil || got != address {
		t.Fatalf("254-byte email: got %q, err %v", got, err)
	}
	if got, err := Validate(ChannelEmail, address+"d"); err != ErrInvalidDestination || got != "" {
		t.Fatalf("255-byte email: got %q, err %v", got, err)
	}
}

func TestValidate_SMS(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"+1 (555) 123-4567", "+15551234567", false},
		{"+8613800138000", "+8613800138000", false},
		{"13800138000", "13800138000", false},
		{"12", "", true},                // too short
		{"+1234567890123456", "", true}, // too long
		{"+1-abc-def", "", true},
		{"", "", true},
	}
	for _, c := range cases {
		got, err := Validate(ChannelSMS, c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("Validate(sms,%q) expected error, got %q", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("Validate(sms,%q) unexpected error: %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("Validate(sms,%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestNormalize_VariantsCollapse proves that trivial variants of the same
// destination normalize to a single value so they cannot bypass rate limits or
// idempotency dedup.
func TestNormalize_VariantsCollapse(t *testing.T) {
	emailVariants := []string{"User@Example.com", "user@example.com", "  USER@EXAMPLE.COM "}
	first := Normalize(ChannelEmail, emailVariants[0])
	for _, v := range emailVariants[1:] {
		if got := Normalize(ChannelEmail, v); got != first {
			t.Errorf("email variant %q normalized to %q, want %q", v, got, first)
		}
	}

	smsVariants := []string{"+1 555 123 4567", "+1-555-123-4567", "+1(555)1234567"}
	firstSMS := Normalize(ChannelSMS, smsVariants[0])
	for _, v := range smsVariants[1:] {
		if got := Normalize(ChannelSMS, v); got != firstSMS {
			t.Errorf("sms variant %q normalized to %q, want %q", v, got, firstSMS)
		}
	}
}

func TestValidate_DingTalk(t *testing.T) {
	if _, err := Validate(ChannelDingTalk, "someuser"); err != nil {
		t.Errorf("unexpected error for valid dingtalk: %v", err)
	}
	long := make([]byte, MaxDingTalkLen+1)
	for i := range long {
		long[i] = 'a'
	}
	if _, err := Validate(ChannelDingTalk, string(long)); err == nil {
		t.Errorf("expected error for oversized dingtalk destination")
	}
}

// TestLimitKey_SMSPrefixVariantsCollapse proves that the '+' and "00"
// international prefixes of one number map to a single limiter identity, while
// distinct numbers and the national form stay separate.
func TestLimitKey_SMSPrefixVariantsCollapse(t *testing.T) {
	const want = "8613800138000"
	for _, v := range []string{"+8613800138000", "8613800138000", "008613800138000", "+86 138-0013-8000", "0086 138 0013 8000"} {
		normalized, err := Validate(ChannelSMS, v)
		if err != nil {
			t.Fatalf("Validate(sms,%q) unexpected error: %v", v, err)
		}
		if got := LimitKey(ChannelSMS, normalized); got != want {
			t.Errorf("LimitKey(sms,%q) = %q, want %q", v, got, want)
		}
	}

	distinct := map[string]string{
		"+8613800138001": "8613800138001", // different subscriber
		"13800138000":    "13800138000",   // national form: no country code is guessed
		"+15551234567":   "15551234567",
	}
	for in, wantKey := range distinct {
		got := LimitKey(ChannelSMS, in)
		if got != wantKey {
			t.Errorf("LimitKey(sms,%q) = %q, want %q", in, got, wantKey)
		}
		if got == want {
			t.Errorf("LimitKey(sms,%q) collapsed into an unrelated number", in)
		}
	}
}

// TestLimitKey_LeavesDeliveryFormAndOtherChannelsAlone proves LimitKey only
// affects SMS limiter identities.
func TestLimitKey_LeavesDeliveryFormAndOtherChannelsAlone(t *testing.T) {
	if got, _ := Validate(ChannelSMS, "008613800138000"); got != "008613800138000" {
		t.Errorf("Validate changed the delivery form to %q", got)
	}
	if got := LimitKey(ChannelEmail, "User@Example.com"); got != "user@example.com" {
		t.Errorf("LimitKey(email) = %q", got)
	}
	if got := LimitKey(ChannelDingTalk, "+00Ding"); got != "+00Ding" {
		t.Errorf("LimitKey(dingtalk) = %q", got)
	}
}
