package codec

import (
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
)

func JSONs(v any) string {
	bs, err := json.Marshal(v)
	if err != nil {
		log.Println("json marshal error: ", err)
		return ""
	}
	return string(bs)
}

// JSON2Markdown 将 JSON 字节序列解析并格式化为 Markdown 文本（嵌套对象与数组会缩进展示）。
func JSON2Markdown(bs []byte) string {
	var v any
	if err := json.Unmarshal(bs, &v); err != nil {
		log.Println("json unmarshal error: ", err)
		return ""
	}
	s := jsonValueToMarkdown(v, 0)
	return strings.TrimSpace(s)
}

func jsonValueToMarkdown(v any, depth int) string {
	indent := strings.Repeat("  ", depth)
	switch x := v.(type) {
	case map[string]any:
		if len(x) == 0 {
			return indent + "*(empty object)*\n"
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var b strings.Builder
		for _, k := range keys {
			child := x[k]
			switch child.(type) {
			case map[string]any, []any:
				b.WriteString(indent)
				b.WriteString("- **")
				b.WriteString(k)
				b.WriteString("**:\n")
				b.WriteString(jsonValueToMarkdown(child, depth+1))
			default:
				b.WriteString(indent)
				b.WriteString("- **")
				b.WriteString(k)
				b.WriteString("**: ")
				b.WriteString(jsonScalarToMarkdown(child))
				b.WriteString("\n")
			}
		}
		return b.String()
	case []any:
		if len(x) == 0 {
			return indent + "*(empty array)*\n"
		}
		var b strings.Builder
		for i, item := range x {
			switch item.(type) {
			case map[string]any, []any:
				b.WriteString(indent)
				b.WriteString(strconv.Itoa(i + 1))
				b.WriteString(".\n")
				b.WriteString(jsonValueToMarkdown(item, depth+1))
			default:
				b.WriteString(indent)
				b.WriteString(strconv.Itoa(i + 1))
				b.WriteString(". ")
				b.WriteString(jsonScalarToMarkdown(item))
				b.WriteString("\n")
			}
		}
		return b.String()
	default:
		return indent + jsonScalarToMarkdown(x) + "\n"
	}
}

func jsonScalarToMarkdown(v any) string {
	switch t := v.(type) {
	case string:
		if strings.ContainsAny(t, "\n\r") {
			return "```\n" + t + "\n```"
		}
		return t
	case bool:
		return strconv.FormatBool(t)
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case nil:
		return "*null*"
	default:
		return fmt.Sprint(t)
	}
}
