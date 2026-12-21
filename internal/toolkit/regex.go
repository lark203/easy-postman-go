package toolkit

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dlclark/regexp2/v2"
)

// DefaultRegexTimeout 是单次匹配的安全时限，避免病态回溯长时间占用界面。
const DefaultRegexTimeout = 500 * time.Millisecond

// RegexOptions 控制正则标志、匹配范围与超时。
type RegexOptions struct {
	IgnoreCase bool
	Multiline  bool
	Singleline bool
	All        bool
	Timeout    time.Duration
}

// RegexGroup 是一个捕获组的结果。
type RegexGroup struct {
	Index   int
	Name    string
	Text    string
	Matched bool
}

// RegexMatch 是一次匹配及其捕获组。
type RegexMatch struct {
	Text   string
	Index  int // 0 基字符偏移
	Line   int // 1 基行号
	Column int // 1 基列号
	Groups []RegexGroup
}

// RegexMatches 执行正则匹配。All=false 时只返回第一个匹配。
func RegexMatches(pattern, input string, opt RegexOptions) ([]RegexMatch, error) {
	re, err := compileRegex(pattern, opt)
	if err != nil {
		return nil, err
	}
	pos := newRegexPositioner(input)
	var out []RegexMatch
	m, err := re.FindStringMatch(input)
	if err != nil {
		return nil, regexRunError(err, opt)
	}
	for m != nil {
		line, col := pos.at(m.RuneIndex)
		groups := make([]RegexGroup, 0, m.GroupCount())
		for i, g := range m.Groups() {
			if i == 0 {
				continue
			}
			name := g.Name
			if name == "" || name == strconv.Itoa(i) {
				name = ""
			}
			groups = append(groups, RegexGroup{
				Index:   i,
				Name:    name,
				Text:    g.String(),
				Matched: len(g.Captures) > 0,
			})
		}
		out = append(out, RegexMatch{
			Text:   m.String(),
			Index:  m.RuneIndex,
			Line:   line,
			Column: col,
			Groups: groups,
		})
		if !opt.All {
			break
		}
		m, err = re.FindNextMatch(m)
		if err != nil {
			return nil, regexRunError(err, opt)
		}
	}
	return out, nil
}

// RegexReplace 执行正则替换，返回替换后的文本与替换次数。
// 替换串使用 regexp2（.NET 风格）语法：$1 引用捕获组，$0 表示整个匹配。
func RegexReplace(pattern, input, replacement string, opt RegexOptions) (string, int, error) {
	re, err := compileRegex(pattern, opt)
	if err != nil {
		return "", 0, err
	}
	count := -1
	if !opt.All {
		count = 1
	}
	out, err := re.Replace(input, replacement, -1, count)
	if err != nil {
		return "", 0, regexRunError(err, opt)
	}
	n, err := countRegexMatches(re, input, opt.All)
	if err != nil {
		return "", 0, regexRunError(err, opt)
	}
	return out, n, nil
}

func countRegexMatches(re *regexp2.Regexp, input string, all bool) (int, error) {
	n := 0
	m, err := re.FindStringMatch(input)
	for m != nil && err == nil {
		n++
		if !all {
			break
		}
		m, err = re.FindNextMatch(m)
	}
	return n, err
}

func compileRegex(pattern string, opt RegexOptions) (*regexp2.Regexp, error) {
	if pattern == "" {
		return nil, fmt.Errorf("请输入正则表达式")
	}
	flags := regexp2.None
	if opt.IgnoreCase {
		flags |= regexp2.IgnoreCase
	}
	if opt.Multiline {
		flags |= regexp2.Multiline
	}
	if opt.Singleline {
		flags |= regexp2.Singleline
	}
	re, err := regexp2.Compile(pattern, flags)
	if err != nil {
		return nil, fmt.Errorf("正则表达式错误: %v", err)
	}
	timeout := opt.Timeout
	if timeout <= 0 {
		timeout = DefaultRegexTimeout
	}
	re.MatchTimeout = timeout
	return re, nil
}

func regexRunError(err error, opt RegexOptions) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, regexp2.ErrBacktrackingStackLimit) {
		return fmt.Errorf("正则匹配超出回溯限制，请简化表达式或输入")
	}
	if strings.Contains(strings.ToLower(err.Error()), "timeout") {
		timeout := opt.Timeout
		if timeout <= 0 {
			timeout = DefaultRegexTimeout
		}
		return fmt.Errorf("正则匹配超时（超过 %s），请检查是否存在灾难性回溯", timeout)
	}
	return fmt.Errorf("正则执行失败: %v", err)
}

// regexPositioner 预计算各行起始的字符偏移，供匹配位置换算行列号。
type regexPositioner struct {
	starts []int
}

func newRegexPositioner(input string) regexPositioner {
	starts := []int{0}
	for i, r := range []rune(input) {
		if r == '\n' {
			starts = append(starts, i+1)
		}
	}
	return regexPositioner{starts: starts}
}

func (p regexPositioner) at(index int) (line, col int) {
	if index < 0 {
		index = 0
	}
	// 找到最后一个小于等于 index 的行首。
	n := sort.Search(len(p.starts), func(i int) bool { return p.starts[i] > index })
	line = n
	if line < 1 {
		line = 1
	}
	col = index - p.starts[line-1] + 1
	return line, col
}
