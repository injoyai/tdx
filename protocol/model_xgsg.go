package protocol

import "strings"

// FileXgsg 新股申购配置文件名(随 zhb.zip 下发)。
const FileXgsg = "xgsg.cfg"

// TdxXgsg 表示 xgsg.cfg 中的一条新股申购记录。文件使用 GBK 编码，字段以 | 分隔。
type TdxXgsg struct {
	Market     uint8    // [0] 市场 0=深 1=沪 2=京
	Code       string   // [1] 申购代码
	Date       string   // [2] 申购日期 YYYYMMDD
	IssuePrice float64  // [3] 发行价，元/股
	Name       string   // [14] 证券名称
	Fields     []string // 按原顺序保留该行的全部字段，下标从 0 开始
}

// ParseXgsg 解析 xgsg.cfg → 新股申购列表。
func ParseXgsg(data []byte) []*TdxXgsg {
	lines := strings.Split(string(GBKToUTF8(data)), "\n")
	out := make([]*TdxXgsg, 0, len(lines))
	for _, ln := range lines {
		ln = strings.TrimRight(ln, "\r")
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		f := strings.Split(ln, "|")
		if len(f) < 15 || f[1] == "" {
			continue
		}
		out = append(out, &TdxXgsg{
			Market:     uint8(Uint16FromStr(f[0])),
			Code:       f[1],
			Date:       field(f, 2),
			IssuePrice: Float64FromStr(field(f, 3)),
			Name:       field(f, 14),
			Fields:     f,
		})
	}
	return out
}
