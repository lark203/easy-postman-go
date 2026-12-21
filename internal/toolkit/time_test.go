package toolkit

import (
	"strings"
	"testing"
	"time"
)

func TestTimestampToTimeAuto(t *testing.T) {
	sec, err := TimestampToTime("1700000000", TimeUnitAuto)
	if err != nil {
		t.Fatal(err)
	}
	if sec.Unix() != 1700000000 {
		t.Errorf("秒时间戳解析错误: %v", sec)
	}
	ms, err := TimestampToTime("1700000000000", TimeUnitAuto)
	if err != nil {
		t.Fatal(err)
	}
	if ms.UnixMilli() != 1700000000000 {
		t.Errorf("毫秒时间戳解析错误: %v", ms)
	}
	if _, err := TimestampToTime("17000000000", TimeUnitAuto); err == nil {
		t.Error("11 位自动识别应报错")
	}
	if _, err := TimestampToTime("", TimeUnitAuto); err == nil {
		t.Error("空时间戳应报错")
	}
	if _, err := TimestampToTime("abc", TimeUnitAuto); err == nil {
		t.Error("非整数应报错")
	}
	explicit, err := TimestampToTime("1700000000000", TimeUnitMillis)
	if err != nil || explicit.UnixMilli() != 1700000000000 {
		t.Errorf("显式毫秒解析错误: %v, %v", explicit, err)
	}
}

func TestTimeFromString(t *testing.T) {
	utc, err := TimeFromString("2024-01-02 03:04:05", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	if !utc.Equal(want) {
		t.Errorf("解析结果 = %v, 期望 %v", utc, want)
	}
	leap, err := TimeFromString("2024-02-29", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if leap.Year() != 2024 || leap.Month() != 2 || leap.Day() != 29 {
		t.Errorf("闰年日期解析错误: %v", leap)
	}
	if _, err := TimeFromString("2023-02-29", time.UTC); err == nil {
		t.Error("非闰年 2 月 29 日应报错")
	}
	withZone, err := TimeFromString("2024-01-02T03:04:05+08:00", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := withZone.Unix(), time.Date(2024, 1, 1, 19, 4, 5, 0, time.UTC).Unix(); got != want {
		t.Errorf("带时区解析错误: %d, 期望 %d", got, want)
	}
	if _, err := TimeFromString("not a date", time.UTC); err == nil {
		t.Error("非法日期应报错")
	}
}

func TestDescribeTime(t *testing.T) {
	ts := time.Unix(1700000000, 0)
	info := DescribeTime(ts)
	if info.Seconds != 1700000000 || info.Millis != 1700000000000 {
		t.Errorf("时间戳字段错误: %+v", info)
	}
	if info.UTC != "2023-11-14 22:13:20.000 UTC" {
		t.Errorf("UTC = %q", info.UTC)
	}
	if wantLocal := ts.In(time.Local).Format("2006-01-02 15:04:05.000 MST"); info.Local != wantLocal {
		t.Errorf("本地时间 = %q, 期望 %q", info.Local, wantLocal)
	}
	if _, err := time.Parse(time.RFC3339Nano, info.ISO); err != nil {
		t.Errorf("ISO 8601 无法解析: %q, %v", info.ISO, err)
	}
	text := FormatTimeInfo(info)
	for _, part := range []string{"Unix 秒", "Unix 毫秒", "本地时间", "UTC 时间", "ISO 8601"} {
		if !strings.Contains(text, part) {
			t.Errorf("格式化结果缺少 %s: %s", part, text)
		}
	}
}
