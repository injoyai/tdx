package protocol

import (
	"fmt"
	"io"
	"regexp"
	"strings"
)

// F10CategoryName 是 F10 目录中的分类名，可用于 GetF10 选择要读取的正文。
type F10CategoryName string

const (
	F10CategoryLatest        F10CategoryName = "最新提示" // 最新提示，对应 F10.Latest
	F10CategoryProfile       F10CategoryName = "公司概况" // 公司概况，对应 F10.Profile
	F10CategoryFinance       F10CategoryName = "财务分析" // 财务分析，对应 F10.Finance
	F10CategoryCapital       F10CategoryName = "股本结构" // 股本结构，对应 F10.Capital
	F10CategoryShareholders  F10CategoryName = "股东研究" // 股东研究，对应 F10.Shareholders
	F10CategoryInstitutions  F10CategoryName = "机构持股" // 机构持股，对应 F10.Institutions
	F10CategoryFinancing     F10CategoryName = "分红融资" // 分红融资，对应 F10.Financing
	F10CategoryManagement    F10CategoryName = "高管治理" // 高管治理，对应 F10.Management
	F10CategoryTrading       F10CategoryName = "资金动向" // 资金动向，对应 F10.Trading
	F10CategoryOperations    F10CategoryName = "资本运作" // 资本运作，对应 F10.Operations
	F10CategoryTopics        F10CategoryName = "热点题材" // 热点题材，对应 F10.Topics
	F10CategoryAnnouncements F10CategoryName = "公司公告" // 公司公告，对应 F10.Announcements
	F10CategoryNews          F10CategoryName = "公司报道" // 公司报道，对应 F10.News
	F10CategoryBusiness      F10CategoryName = "经营分析" // 经营分析，对应 F10.Business
	F10CategoryIndustry      F10CategoryName = "行业分析" // 行业分析，对应 F10.Industry
	F10CategoryResearch      F10CategoryName = "研报评级" // 研报评级，对应 F10.Research
)

// F10 是一只证券的分类资料。未请求或目录未提供的分类为 nil。
// 各分类按原文顺序返回，文本型指标保留披露精度、单位后缀和限定词。
type F10 struct {
	Code          string            // 不含市场前缀的证券代码
	Name          string            // 证券简称
	Categories    []F10Category     // 已读取的分类及更新日期
	Latest        *F10Latest        // 最新提示
	Profile       *F10Profile       // 公司概况
	Finance       *F10Finance       // 财务分析
	Capital       *F10Capital       // 股本结构
	Shareholders  *F10Shareholders  // 股东研究
	Institutions  *F10Institutions  // 机构持股
	Financing     *F10Financing     // 分红融资
	Management    *F10Management    // 高管治理
	Trading       *F10Trading       // 资金动向
	Operations    *F10Operations    // 资本运作
	Topics        *F10Topics        // 热点题材
	Announcements *F10Announcements // 公司公告
	News          *F10News          // 公司报道
	Business      *F10Business      // 经营分析
	Industry      *F10Industry      // 行业分析
	Research      *F10Research      // 研报评级
	Other         []F10Section      // 新出现的分类或子栏目，保留标题与内容
}

// F10Category 描述本次读取到的分类，更新日期不等同于表内报告期。
type F10Category struct {
	Name        F10CategoryName
	UpdatedDate string
	Sections    []string // 按原文顺序列出小节
}

// F10Section 保存当前版本未识别的栏目，便于识别上游格式变化。
type F10Section struct {
	Category F10CategoryName
	Title    string
	Text     string
}

// F10Field 是随行业、报告期或交易类型变化的字段。保留原名、单位和展示值。
type F10Field struct {
	Name  string
	Value string
}

type f10Part struct {
	name, note string
	lines      []string
}

var (
	f10Heading = regexp.MustCompile(`^【[0-9]+[.]([^】]+)】(.*)$`)
	f10Date    = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}`)
)

func (out *F10) read(category F10CategoryName, data []byte) error {
	text := string(GBKToUTF8(data))
	title, _, _ := strings.Cut(text, "\n")
	meta := F10Category{Name: category}
	if name, info, ok := strings.Cut(title, "☆"); ok {
		if strings.TrimSpace(name) != string(category) {
			return fmt.Errorf("正文分类不符: %q", name)
		}
		if _, info, ok = strings.Cut(info, "◇"); ok {
			code, detail, _ := strings.Cut(strings.TrimSpace(info), " ")
			if out.Code != "" && code != out.Code {
				return fmt.Errorf("正文代码不符: %q", code)
			}
			out.Code = code
			if name, updated, ok := strings.Cut(detail, "更新日期"); ok {
				out.Name = strings.TrimSpace(name)
				meta.UpdatedDate = f10Date.FindString(updated)
			}
		}
	}
	parts, err := f10Parts(category, text)
	if err != nil {
		return err
	}
	var read func(f10Part) (bool, error)
	switch category {
	case F10CategoryLatest:
		out.Latest = new(F10Latest)
		read = out.Latest.read
	case F10CategoryProfile:
		out.Profile = new(F10Profile)
		read = out.Profile.read
	case F10CategoryFinance:
		out.Finance = new(F10Finance)
		read = out.Finance.read
	case F10CategoryCapital:
		out.Capital = new(F10Capital)
		read = out.Capital.read
	case F10CategoryShareholders:
		out.Shareholders = new(F10Shareholders)
		read = out.Shareholders.read
	case F10CategoryInstitutions:
		out.Institutions = new(F10Institutions)
		read = out.Institutions.read
	case F10CategoryFinancing:
		out.Financing = new(F10Financing)
		read = out.Financing.read
	case F10CategoryManagement:
		out.Management = new(F10Management)
		read = out.Management.read
	case F10CategoryTrading:
		out.Trading = new(F10Trading)
		read = out.Trading.read
	case F10CategoryOperations:
		out.Operations = new(F10Operations)
		read = out.Operations.read
	case F10CategoryTopics:
		out.Topics = new(F10Topics)
		read = out.Topics.read
	case F10CategoryAnnouncements:
		out.Announcements = new(F10Announcements)
		read = out.Announcements.read
	case F10CategoryNews:
		out.News = new(F10News)
		read = out.News.read
	case F10CategoryBusiness:
		out.Business = new(F10Business)
		read = out.Business.read
	case F10CategoryIndustry:
		out.Industry = new(F10Industry)
		read = out.Industry.read
	case F10CategoryResearch:
		out.Research = new(F10Research)
		read = out.Research.read
	}
	recognized := false
	for _, s := range parts {
		meta.Sections = append(meta.Sections, s.name)
		var known bool
		if read != nil {
			known, err = read(s)
		}
		recognized = recognized || known
		if err != nil {
			return fmt.Errorf("%s: %w", s.name, err)
		}
		if !known {
			out.Other = append(out.Other, F10Section{category, s.name, strings.TrimSpace(s.note + "\n" + strings.Join(s.lines, "\n"))})
		}
	}
	if category == F10CategoryProfile {
		p := out.Profile
		if p.Code != "" && out.Code != "" && p.Code != out.Code {
			return fmt.Errorf("公司概况证券代码不一致: %q", p.Code)
		}
		if !recognized {
			return fmt.Errorf("未找到 F10 公司概况字段")
		}
	}
	out.Categories = append(out.Categories, meta)
	return nil
}

// 目录索引也包含【编号.标题】，只有独占行首的标题才开始新小节。
// 保留行首空格，固定宽度表格依靠 GBK 字节列对齐。
func f10Parts(category F10CategoryName, text string) ([]f10Part, error) {
	var parts []f10Part
	boxed := false
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, " \r\n\t")
		trimmed := strings.TrimSpace(line)
		if trimmed == "〖免责条款〗" {
			break
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "★本栏包括") || strings.Contains(trimmed, "☆ ◇") {
			continue
		}
		if strings.HasPrefix(trimmed, "┌") {
			boxed = true
		}
		if strings.HasPrefix(trimmed, "└") {
			boxed = false
		}
		m := f10Heading.FindStringSubmatch(line)
		if category == F10CategoryProfile && (line == "【基本资料】" || line == "【公司资料】" || line == "【发行上市】" || line == "【发行和交易】") {
			m = []string{line, strings.Trim(line, "【】"), ""}
		}
		if m != nil && !strings.Contains(m[2], "【") {
			if boxed {
				return nil, io.ErrUnexpectedEOF
			}
			parts = append(parts, f10Part{name: m[1], note: strings.TrimSpace(m[2])})
			continue
		}
		if len(parts) == 0 {
			if strings.HasPrefix(trimmed, "【1.") || f10Heading.MatchString(trimmed) {
				continue
			}
			parts = append(parts, f10Part{name: string(category)})
		}
		last := &parts[len(parts)-1]
		last.lines = append(last.lines, line)
	}
	if boxed {
		return nil, io.ErrUnexpectedEOF
	}
	if len(parts) == 0 {
		return nil, fmt.Errorf("正文为空")
	}
	return parts, nil
}

var f10Separators = strings.NewReplacer("｜", "│", "|", "│")

func f10Cells(line string) []string {
	line = strings.TrimSpace(line)
	line = f10Separators.Replace(line)
	cells := strings.Split(strings.TrimSuffix(strings.TrimPrefix(line, "│"), "│"), "│")
	for i, v := range cells {
		cells[i] = strings.TrimSpace(v)
	}
	return cells
}

func f10Value(v string) string {
	if v == "---" {
		return ""
	}
	return v
}

// 每列独立拼接换行，遇到下一条键值或表格边界时直接写入目标结构体。
func f10Pairs(lines []string, set func(string, string) error) error {
	var pending []F10Field
	flush := func(i int) error {
		pair := pending[i]
		pending[i] = F10Field{}
		if pair.Name != "" && pair.Value != "" {
			return set(pair.Name, pair.Value)
		}
		return nil
	}
	finish := func() error {
		for i := range pending {
			if err := flush(i); err != nil {
				return err
			}
		}
		return nil
	}
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.IndexAny(line, "│｜|") != 0 {
			if err := finish(); err != nil {
				return err
			}
			continue
		}
		cells := f10Cells(line)
		if len(cells)%2 != 0 || !strings.HasSuffix(line, "|") && !strings.HasSuffix(line, "│") && !strings.HasSuffix(line, "｜") {
			return fmt.Errorf("键值表格行不完整")
		}
		if len(pending) != len(cells)/2 {
			if err := finish(); err != nil {
				return err
			}
			pending = make([]F10Field, len(cells)/2)
		}
		for i := range pending {
			k, v := cells[2*i], cells[2*i+1]
			// 股权激励表的单位可能折到下一行，与空值的新字段区分。
			wrappedUnit := v == "" && strings.HasSuffix(k, ")") && pending[i].Name != "" && (strings.HasSuffix(pending[i].Name, "/万") || k == "(%)")
			if k != "" && !wrappedUnit {
				if err := flush(i); err != nil {
					return err
				}
			}
			pending[i].Name += k
			pending[i].Value += f10Value(v)
		}
	}
	return finish()
}
