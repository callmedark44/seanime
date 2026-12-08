package security

import "testing"

func TestValidateOutboundURL(t *testing.T) {
	t.Cleanup(func() {
		SetSecureMode("")
	})

	t.Run("allows localhost outside strict mode", func(t *testing.T) {
		SetSecureMode("")
		if err := ValidateOutboundUrl("http://127.0.0.1:8080"); err != nil {
			t.Fatalf("expected localhost to be allowed outside strict mode: %v", err)
		}
	})

	t.Run("blocks localhost in strict mode", func(t *testing.T) {
		SetSecureMode(SecureModeStrict)
		if err := ValidateOutboundUrl("http://localhost:8080"); err == nil {
			t.Fatal("expected localhost to be blocked in strict mode")
		}
	})

	t.Run("blocks loopback ip in strict mode", func(t *testing.T) {
		SetSecureMode(SecureModeStrict)
		if err := ValidateOutboundUrl("http://127.0.0.1:8080"); err == nil {
			t.Fatal("expected loopback ip to be blocked in strict mode")
		}
	})

	t.Run("blocks private ip in strict mode", func(t *testing.T) {
		SetSecureMode(SecureModeStrict)
		if err := ValidateOutboundUrl("http://192.168.1.10:8080"); err == nil {
			t.Fatal("expected private ip to be blocked in strict mode")
		}
	})

	t.Run("allows public ip in strict mode", func(t *testing.T) {
		SetSecureMode(SecureModeStrict)
		if err := ValidateOutboundUrl("https://1.1.1.1"); err != nil {
			t.Fatalf("expected public ip to be allowed in strict mode: %v", err)
		}
	})
}

func TestSafeDialControl(t *testing.T) {
	t.Run("blocks loopback at connect time in strict mode", func(t *testing.T) {
		SetSecureMode(SecureModeStrict)
		if err := SafeDialControl("tcp", "127.0.0.1:1", nil); err == nil {
			t.Fatal("expected loopback address to be rejected")
		}
	})

	t.Run("blocks private address at connect time in strict mode", func(t *testing.T) {
		SetSecureMode(SecureModeStrict)
		if err := SafeDialControl("tcp", "10.0.0.5:80", nil); err == nil {
			t.Fatal("expected private address to be rejected")
		}
	})

	t.Run("allows private address outside strict mode", func(t *testing.T) {
		SetSecureMode(SecureModeDefault)
		if err := SafeDialControl("tcp", "10.0.0.5:80", nil); err != nil {
			t.Fatalf("expected private address to be allowed outside strict mode: %v", err)
		}
	})

	t.Run("allows public address", func(t *testing.T) {
		SetSecureMode(SecureModeStrict)
		if err := SafeDialControl("tcp", "1.1.1.1:443", nil); err != nil {
			t.Fatalf("expected public address to be allowed: %v", err)
		}
	})
}
