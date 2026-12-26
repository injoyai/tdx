package protocol

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
)

// F10 公司信息协议。参考 pytdx GetCompanyInfoCategory / GetCompanyInfoContent。
const (
	TypeF10Category uint16 = 0x02CF // 公司信息分类（F10 目录）
	TypeF10         uint16 = 0x02D0 // 公司信息内容
)

// F10Entry 是 F10 目录项，给出分类正文在资讯文件中的位置。
type F10Entry struct {
	Name     string // 分类名（公司概况、财务分析、分红融资等）
	Filename string // 资讯文件名
	Start    uint32 // 文件内偏移
	Length   uint32 // 内容长度
}

type f10Category struct{}
type f10 struct{}

// MF10Category / MF10 协议单例。
var (
	MF10Category f10Category
	MF10         f10
)

// Frame 构造 F10 分类请求帧。market: 0深 1沪 2京。
func (f10Category) Frame(market uint8, code string) *Frame {
	data := make([]byte, 12)
	binary.LittleEndian.PutUint16(data[0:2], uint16(market))
	copy(data[2:8], code)
	// data[8:12] = 0 (uint32)
	return &Frame{Control: Control01, Type: TypeF10Category, Data: data}
}

// Decode 解析 F10 分类列表。
func (f10Category) Decode(bs []byte) ([]F10Entry, error) {
	if len(bs) < 2 {
		return nil, io.ErrUnexpectedEOF
	}
	num := int(Uint16(bs[0:2]))
	if len(bs)-2 < num*152 {
		return nil, io.ErrUnexpectedEOF
	}
	pos := 2
	out := make([]F10Entry, 0, num)
	for i := 0; i < num; i++ {
		name := decodeGBKName(bs[pos : pos+64])
		filename := cutAtNull(bs[pos+64 : pos+144])
		start := Uint32(bs[pos+144 : pos+148])
		length := Uint32(bs[pos+148 : pos+152])
		pos += 152
		out = append(out, F10Entry{Name: name, Filename: filename, Start: start, Length: length})
	}
	return out, nil
}

// cutAtNull 截取到首个 0x00（GBK 字段名/文件名定长 null 填充）。
func cutAtNull(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

// decodeGBKName 取首个 null 前的字节并 GBK 解码（去尾随定长填充与杂字节）。
func decodeGBKName(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(GBKToUTF8(b))
}

// Frame 构造 F10 内容请求帧。
func (f10) Frame(market uint8, code, filename string, start, length uint32) *Frame {
	data := make([]byte, 102)
	binary.LittleEndian.PutUint16(data[0:2], uint16(market))
	copy(data[2:8], code)
	// data[8:10] = 0 (uint16)
	copy(data[10:90], filename) // 80s
	binary.LittleEndian.PutUint32(data[90:94], start)
	binary.LittleEndian.PutUint32(data[94:98], length)
	// data[98:102] = 0 (uint32)
	return &Frame{Control: Control01, Type: TypeF10, Data: data}
}

// F10Cache 保存一只证券在一次 GetF10 查询中的续读进度和已解析的分类。
// 同一分类收齐后才可切换 Category，出错后丢弃本次查询的缓存。
type F10Cache struct {
	Instrument Instrument
	Category   F10Entry
	data       []byte
	result     F10
}

// Frame 按已收到的 GBK 字节数请求当前分类剩余的正文。
func (c *F10Cache) Frame() (*Frame, error) {
	cat := c.Category
	offset := uint32(len(c.data))
	if offset >= cat.Length || uint64(cat.Start)+uint64(cat.Length) > 1<<32 {
		return nil, fmt.Errorf("目录范围无效: %d+%d", cat.Start, cat.Length)
	}
	i := c.Instrument
	return MF10.Frame(i.Exchange.Uint8(), i.Code, cat.Filename, cat.Start+offset, cat.Length-offset), nil
}

// Decode 解码一帧 F10 正文。分类尚未收齐时返回 nil, nil，调用方用同一缓存继续请求。
// 收齐时返回本次查询已完成的所有分类，后续分类继续写入同一结果。
func (f10) Decode(bs []byte, c *F10Cache) (*F10, error) {
	if c == nil {
		return nil, fmt.Errorf("缺少 F10 查询缓存")
	}
	if len(bs) < 12 {
		return nil, io.ErrUnexpectedEOF
	}
	length := int(Uint16(bs[10:12]))
	if length == 0 || length > len(bs)-12 {
		return nil, io.ErrUnexpectedEOF
	}
	chunk := bs[12 : 12+length]
	i := c.Instrument
	if Uint16(bs[:2]) != uint16(i.Exchange.Uint8()) || string(bs[2:8]) != i.Code {
		return nil, fmt.Errorf("F10 正文响应与请求品种 %s 不一致", i)
	}
	size := uint64(len(c.data)) + uint64(len(chunk))
	if size > uint64(c.Category.Length) {
		return nil, fmt.Errorf("正文响应超出目录范围")
	}
	// 分段边界可能落在一个 GBK 汉字中间，完整单帧可以直接读取。
	if size < uint64(c.Category.Length) {
		c.data = append(c.data, chunk...)
		return nil, nil
	}
	if len(c.data) != 0 {
		chunk = append(c.data, chunk...)
		c.data = nil
	}
	// 解码成功后再发布，避免有误的分类改写前一次返回的结果。
	next := c.result
	next.Code = i.Code
	if err := next.read(F10CategoryName(c.Category.Name), chunk); err != nil {
		return nil, err
	}
	c.result = next
	return &c.result, nil
}
