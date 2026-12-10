package vars

import (
	crand "crypto/rand"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"
)

const alnum = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// DynamicValue 生成 {{$xxx}} 内置动态变量的值。
//
// 对齐 Java 版 BuiltInFunctionService：$guid/$uuid/$randomUUID 是 UUID v4，
// $timestamp 是秒级时间戳，$isoTimestamp 是 RFC3339，$randomInt 取 0~1000，
// $randomString/$randomAlphaNumeric 是 10 位字母数字。
// 未识别的名字返回 false，由 Resolve 原样保留占位符。
func DynamicValue(key string) (string, bool) {
	switch key {
	case "$guid", "$uuid", "$randomUUID":
		return newUUID(), true
	case "$timestamp":
		return strconv.FormatInt(time.Now().Unix(), 10), true
	case "$isoTimestamp":
		return time.Now().Format(time.RFC3339), true
	case "$randomInt":
		n, err := crand.Int(crand.Reader, big.NewInt(1001))
		if err != nil {
			return "0", true
		}
		return strconv.FormatInt(n.Int64(), 10), true
	case "$randomString", "$randomAlphaNumeric":
		return randomAlnum(10), true
	case "$randomBoolean":
		n, err := crand.Int(crand.Reader, big.NewInt(2))
		if err != nil {
			return "false", true
		}
		return strconv.FormatBool(n.Int64() == 0), true
	case "$randomTF":
		n, err := crand.Int(crand.Reader, big.NewInt(2))
		if err != nil {
			return "T", true
		}
		if n.Int64() == 0 {
			return "T", true
		}
		return "F", true
	default:
		return "", false
	}
}

// IsDynamic 判断一个占位符名字是否为内置动态变量（供悬停提示判断来源）。
// 不实际生成值，避免悬停一次就消耗随机数 / 产生误导性的固定展示值。
func IsDynamic(key string) bool {
	switch key {
	case "$guid", "$uuid", "$randomUUID", "$timestamp", "$isoTimestamp",
		"$randomInt", "$randomString", "$randomAlphaNumeric",
		"$randomBoolean", "$randomTF":
		return true
	default:
		return false
	}
}

func newUUID() string {
	b := make([]byte, 16)
	if _, err := crand.Read(b); err != nil {
		return fmt.Sprintf("%016x", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func randomAlnum(n int) string {
	raw := make([]byte, n)
	if _, err := crand.Read(raw); err != nil {
		return strings.Repeat("0", n)
	}
	out := make([]byte, n)
	for i := range out {
		out[i] = alnum[int(raw[i])%len(alnum)]
	}
	return string(out)
}
