package protocol

import (
	"regexp"
	"strings"
)

type F10News struct {
	Items []F10Article // 公司报道
}

func (p *F10News) read(s f10Part) (bool, error) {
	if s.name != "公司报道" {
		return false, nil
	}
	p.Items = s.articles()
	return true, nil
}

type F10Announcements struct {
	Items   []F10Article // 公告列表
	Reports []F10Article // 财报链接
	Index   []F10Article // 首页公告索引，与公告正文分开
}

func (p *F10Announcements) read(s f10Part) (bool, error) {
	switch s.name {
	case "公告列表":
		p.Items = s.articles()
		for _, line := range s.lines {
			if !strings.HasPrefix(line, "│") {
				continue
			}
			c := f10Cells(line)
			if len(c) != 2 {
				continue
			}
			if c[0] != "" {
				p.Index = append(p.Index, F10Article{Date: c[0], Title: c[1]})
			} else if len(p.Index) > 0 {
				p.Index[len(p.Index)-1].Title += c[1]
			}
		}

	case "财报链接":
		p.Reports = s.articles()

	default:
		return false, nil
	}
	return true, nil
}

type F10Topics struct {
	Concepts    []string     // 所属板块
	Themes      []F10Article // 主题投资
	Events      []F10Article // 事件驱动
	Information []F10Field   // 信息面面观
	Styles      []string     // 风格
	Indexes     []string     // 指数
	Other       []F10Field   // 其他板块
}

func (p *F10Topics) read(s f10Part) (bool, error) {
	var err error
	switch s.name {
	case "所属板块":
		var dst *[]string
		for _, l := range s.lines {
			v := strings.TrimSpace(l)
			if k, val, ok := strings.Cut(v, ":"); ok {
				switch k {
				case "概念":
					dst = &p.Concepts
				case "风格":
					dst = &p.Styles
				case "指数":
					dst = &p.Indexes
				default:
					p.Other = append(p.Other, F10Field{k, val})
					dst = nil
				}
				v = val
			} else if dst != nil && len(*dst) > 0 {
				v = (*dst)[len(*dst)-1] + v
				*dst = (*dst)[:len(*dst)-1]
			}
			if dst != nil && v != "" {
				*dst = append(*dst, strings.Split(v, "、")...)
			}
		}

	case "主题投资":
		p.Themes = s.articles()

	case "事件驱动":
		p.Events = s.articles()

	case "信息面面观":
		p.Information, err = f10Rows(s, 0, 2, func(r []string, _ f10Grid) F10Field { return F10Field{r[0], r[1]} })

	default:
		return false, nil
	}
	return true, err
}

// F10Article 按日期标题行划分记录。正文保留段落和上游截断标记。
type F10Article struct {
	Date         string // 可能带时分
	Title        string
	Agency       string // 研究机构
	Rating       string // 投资评级
	Relevance    string // 题材关联度
	Participants string // 参与本次调研的机构家数
	Text         string
	URL          string
}

var f10ArticleDate = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}( [0-9]{2}:[0-9]{2})?$`)

// 正文换行后也可能从网址开始，只有独占一行的链接属于附件。
var f10Link = regexp.MustCompile(`^https?://[!-~]+$`)

func (s f10Part) articles() []F10Article {
	var out []F10Article
	var body []string
	var article *F10Article
	title := false
	var participants string
	finish := func() {
		if article != nil {
			article.Text = strings.Join(body, "\n")
		}
		body = body[:0]
	}
	for _, line := range s.lines {
		v := strings.TrimSpace(line)
		if strings.HasPrefix(v, "─") || strings.HasPrefix(v, "┌") || strings.HasPrefix(v, "└") || strings.HasPrefix(v, "├") {
			title = strings.Contains(v, "┬")
			continue
		}
		if s.name == "机构调研" && strings.HasPrefix(v, "参与调研机构：") {
			participants = f10Between(v, "：", "家")
			continue
		}
		// 公告开头的带框索引重复了后面的部分标题。
		if strings.HasPrefix(line, "│") && article == nil {
			continue
		}
		if date, _, ok := strings.Cut(v, "│"); ok && (f10ArticleDate.MatchString(strings.TrimSpace(date)) || title && date == "---") {
			finish()
			parts := strings.Split(v, "│")
			out = append(out, F10Article{Date: f10Value(strings.TrimSpace(date)), Title: strings.TrimSpace(parts[1]), Participants: participants})
			participants = ""
			article = &out[len(out)-1]
			if len(parts) == 3 {
				article.Relevance = strings.TrimPrefix(strings.TrimSpace(parts[2]), "关联度：")
			}
			if len(parts) >= 4 {
				article.Agency = strings.TrimSpace(parts[2])
				article.Rating = strings.TrimSpace(parts[3])
			}
			continue
		}
		if article == nil {
			continue
		}
		if title && strings.HasPrefix(v, "│") {
			cells := strings.Split(v, "│")
			article.Title += strings.TrimSpace(cells[1])
			if len(cells) >= 4 {
				article.Agency += strings.TrimSpace(cells[2])
				article.Rating += strings.TrimSpace(cells[3])
			}
			continue
		}
		if f10Link.MatchString(v) {
			article.URL = v
			continue
		}
		body = append(body, v)
	}
	finish()
	return out
}
