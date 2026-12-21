package toolkit

import (
	"regexp"
	"strings"
	"testing"
)

func TestGeneratePassword(t *testing.T) {
	opt := PasswordOptions{Length: 20, Upper: true, Lower: true, Digits: true, Symbols: true, ExcludeAmbiguous: true}
	for i := 0; i < 10; i++ {
		pw, err := GeneratePassword(opt)
		if err != nil {
			t.Fatalf("GeneratePassword: %v", err)
		}
		if len(pw) != opt.Length {
			t.Errorf("长度 = %d, 期望 %d: %q", len(pw), opt.Length, pw)
		}
		if strings.ContainsAny(pw, "0O1lI") {
			t.Errorf("包含易混淆字符: %q", pw)
		}
		var hasUpper, hasLower, hasDigit, hasSymbol bool
		for _, r := range pw {
			switch {
			case r >= 'A' && r <= 'Z':
				hasUpper = true
			case r >= 'a' && r <= 'z':
				hasLower = true
			case r >= '0' && r <= '9':
				hasDigit = true
			default:
				hasSymbol = true
			}
		}
		if !hasUpper || !hasLower || !hasDigit || !hasSymbol {
			t.Errorf("未覆盖全部选中字符集: %q", pw)
		}
	}
}

func TestGeneratePasswordValidation(t *testing.T) {
	if _, err := GeneratePassword(PasswordOptions{Length: 10}); err == nil {
		t.Error("未选择字符集应报错")
	}
	if _, err := GeneratePassword(PasswordOptions{Length: 3, Digits: true}); err == nil {
		t.Error("长度过短应报错")
	}
	if _, err := GeneratePassword(PasswordOptions{Length: 129, Digits: true}); err == nil {
		t.Error("长度过长应报错")
	}
	pw, err := GeneratePassword(PasswordOptions{Length: 16, Digits: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Trim(pw, "0123456789") != "" {
		t.Errorf("只选数字时出现其它字符: %q", pw)
	}
}

func TestGenerateUUIDv4(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		id, err := GenerateUUIDv4()
		if err != nil {
			t.Fatal(err)
		}
		if !re.MatchString(id) {
			t.Errorf("UUID 格式错误: %q", id)
		}
		if seen[id] {
			t.Errorf("UUID 重复: %q", id)
		}
		seen[id] = true
	}
}
