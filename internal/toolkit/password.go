package toolkit

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
)

const (
	MinPasswordLength = 4
	MaxPasswordLength = 128
)

// PasswordOptions 控制随机密码的长度和字符集。
type PasswordOptions struct {
	Length           int
	Upper            bool
	Lower            bool
	Digits           bool
	Symbols          bool
	ExcludeAmbiguous bool
}

// GeneratePassword 使用密码学安全随机数生成密码，并保证每个选中的字符集至少出现一次。
func GeneratePassword(opt PasswordOptions) (string, error) {
	if opt.Length < MinPasswordLength || opt.Length > MaxPasswordLength {
		return "", fmt.Errorf("密码长度需要在 %d 到 %d 之间", MinPasswordLength, MaxPasswordLength)
	}
	const (
		lowerChars   = "abcdefghijklmnopqrstuvwxyz"
		upperChars   = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
		digitChars   = "0123456789"
		symbolChars  = "!@#$%^&*()-_=+[]{};:,.?/~"
		ambiguousSet = "0O1lI"
	)
	filter := func(s string) string {
		if !opt.ExcludeAmbiguous {
			return s
		}
		return strings.Map(func(r rune) rune {
			if strings.ContainsRune(ambiguousSet, r) {
				return -1
			}
			return r
		}, s)
	}
	var sets []string
	if opt.Lower {
		sets = append(sets, filter(lowerChars))
	}
	if opt.Upper {
		sets = append(sets, filter(upperChars))
	}
	if opt.Digits {
		sets = append(sets, filter(digitChars))
	}
	if opt.Symbols {
		sets = append(sets, filter(symbolChars))
	}
	if len(sets) == 0 {
		return "", fmt.Errorf("至少选择一种字符类型")
	}
	for _, set := range sets {
		if set == "" {
			return "", fmt.Errorf("排除易混淆字符后没有可用字符")
		}
	}
	pool := strings.Join(sets, "")
	if opt.Length < len(sets) {
		return "", fmt.Errorf("密码长度至少需要 %d 位才能包含所有选中的字符类型", len(sets))
	}

	out := make([]byte, 0, opt.Length)
	for _, set := range sets {
		ch, err := randomChar(set)
		if err != nil {
			return "", err
		}
		out = append(out, ch)
	}
	for len(out) < opt.Length {
		ch, err := randomChar(pool)
		if err != nil {
			return "", err
		}
		out = append(out, ch)
	}
	// Fisher-Yates 洗牌，避免各类字符固定出现在开头。
	for i := len(out) - 1; i > 0; i-- {
		j, err := randomInt(i + 1)
		if err != nil {
			return "", err
		}
		out[i], out[j] = out[j], out[i]
	}
	return string(out), nil
}

func randomChar(set string) (byte, error) {
	i, err := randomInt(len(set))
	if err != nil {
		return 0, err
	}
	return set[i], nil
}

func randomInt(n int) (int, error) {
	if n <= 0 {
		return 0, fmt.Errorf("随机范围无效")
	}
	max := big.NewInt(int64(n))
	v, err := rand.Int(rand.Reader, max)
	if err != nil {
		return 0, fmt.Errorf("生成安全随机数失败: %w", err)
	}
	return int(v.Int64()), nil
}

// GenerateUUIDv4 生成随机 UUID v4。
func GenerateUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("生成 UUID 失败: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
