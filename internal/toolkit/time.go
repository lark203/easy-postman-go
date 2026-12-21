package toolkit

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// 时间戳单位。
const (
	TimeUnitAuto    = "auto"
	TimeUnitSeconds = "s"
	TimeUnitMillis  = "ms"
)

// TimeInfo 是同一时刻的多种展示形式。
type TimeInfo struct {
	Seconds int64
	Millis  int64
	Local   string
	UTC     string
	ISO     string
}

// TimestampToTime 解析时间戳。auto 模式下 0-10 位按秒、13 位按毫秒；
// 其余位数请显式指定秒或毫秒。
func TimestampToTime(input, unit string) (time.Time, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return time.Time{}, fmt.Errorf("请输入时间戳")
	}
	digits := strings.TrimPrefix(strings.TrimPrefix(s, "-"), "+")
	if digits == "" {
		return time.Time{}, fmt.Errorf("时间戳必须是整数")
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return time.Time{}, fmt.Errorf("时间戳必须是整数")
		}
	}
	switch unit {
	case "", TimeUnitAuto:
		switch {
		case len(digits) <= 10:
			unit = TimeUnitSeconds
		case len(digits) == 13:
			unit = TimeUnitMillis
		default:
			return time.Time{}, fmt.Errorf("自动识别仅支持 0-10 位秒或 13 位毫秒时间戳，请手动选择单位")
		}
	case TimeUnitSeconds, TimeUnitMillis:
	default:
		return time.Time{}, fmt.Errorf("不支持的时间戳单位 %q", unit)
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("时间戳超出范围")
	}
	if unit == TimeUnitMillis {
		return time.UnixMilli(v), nil
	}
	return time.Unix(v, 0), nil
}

// TimeFromString 解析日期时间文本。带时区的 ISO 8601 按自身偏移解析；
// 其余常见格式（YYYY-MM-DD HH:mm:ss 等）按 loc 解释，loc 为 nil 时使用本机时区。
func TimeFromString(input string, loc *time.Location) (time.Time, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return time.Time{}, fmt.Errorf("请输入日期时间")
	}
	if loc == nil {
		loc = time.Local
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, nil
	}
	layouts := []string{
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04",
		"2006-01-02T15:04",
		"2006-01-02",
		"2006/01/02 15:04:05",
		"2006/01/02 15:04",
		"2006/01/02",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("无法识别时间格式，支持 ISO 8601、YYYY-MM-DD HH:mm:ss、YYYY/MM/DD 等")
}

// DescribeTime 返回时间戳、本地、UTC 与 ISO 8601 展示。
func DescribeTime(t time.Time) TimeInfo {
	return TimeInfo{
		Seconds: t.Unix(),
		Millis:  t.UnixMilli(),
		Local:   t.In(time.Local).Format("2006-01-02 15:04:05.000 MST"),
		UTC:     t.UTC().Format("2006-01-02 15:04:05.000 UTC"),
		ISO:     t.Format(time.RFC3339Nano),
	}
}

// FormatTimeInfo 把 TimeInfo 整理为可复制文本。
func FormatTimeInfo(info TimeInfo) string {
	return fmt.Sprintf("Unix 秒: %d\nUnix 毫秒: %d\n本地时间: %s\nUTC 时间: %s\nISO 8601: %s",
		info.Seconds, info.Millis, info.Local, info.UTC, info.ISO)
}
