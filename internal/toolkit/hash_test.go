package toolkit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHashTextKnownVectors(t *testing.T) {
	results := HashText("abc")
	want := map[string]string{
		"MD5":     "900150983cd24fb0d6963f7d28e17f72",
		"SHA-1":   "a9993e364706816aba3e25717850c26c9cd0d89d",
		"SHA-256": "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
		"SHA-512": "ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f",
	}
	if len(results) != len(HashAlgorithms) {
		t.Fatalf("摘要数量 = %d", len(results))
	}
	for _, r := range results {
		if r.Hex != want[r.Algorithm] {
			t.Errorf("%s hex = %s, 期望 %s", r.Algorithm, r.Hex, want[r.Algorithm])
		}
		if r.Base64 == "" {
			t.Errorf("%s 结果不完整: %+v", r.Algorithm, r)
		}
	}
}

func TestHashFileMatchesText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.txt")
	content := "hello 世界\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	fileResults, err := HashFile(path)
	if err != nil {
		t.Fatalf("HashFile: %v", err)
	}
	if FormatHashResults(fileResults) != FormatHashResults(HashText(content)) {
		t.Error("文件哈希与文本哈希不一致")
	}
	if _, err := HashFile(""); err == nil {
		t.Error("空文件路径应报错")
	}
	if _, err := HashFile(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("不存在的文件应报错")
	}
}

func TestHMACKnownVectors(t *testing.T) {
	cases := []struct {
		algorithm string
		want      string
	}{
		{"SHA-1", "effcdf6ae5eb2fa2d27416d5f184df9c259a7c79"},
		{"SHA-256", "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843"},
		{"SHA-384", "af45d2e376484031617f78d2b58a6b1b9c7ef464f5a01b47e42ec3736322445e8e2240ca5e69e2c78b3239ecfab21649"},
		{"SHA-512", "164b7a7bfcf819e2e395fbe73b56e0a387bd64222e831fd610270cd7ea2505549758bf75c05a994a6d034f65f8f0e6fdcaeab1a34d4a6b4b636e070a38bce737"},
	}
	for _, tc := range cases {
		sum, err := HMAC(tc.algorithm, []byte("Jefe"), []byte("what do ya want for nothing?"))
		if err != nil {
			t.Fatalf("HMAC %s: %v", tc.algorithm, err)
		}
		got, _ := EncodeBytes(sum, DigestHex)
		if got != tc.want {
			t.Errorf("HMAC-%s = %s, 期望 %s", tc.algorithm, got, tc.want)
		}
	}
	if _, err := HMAC("SHA-999", nil, nil); err == nil {
		t.Error("未知算法应报错")
	}
}
