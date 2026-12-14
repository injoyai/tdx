package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// TypeFinance 财务信息（基本面：流通股本/总股本/行业/地域/股东户数/财务指标）。参考 pytdx GetFinanceInfo。
const TypeFinance uint16 = 0x0010

// FinanceInfo 单只标的财务/基本面信息。股票股本用股，金额用元，每股指标用元/股。
// 股本、股东户数与财报可能来自不同日期。指数和基金可能只提供部分字段。
type FinanceInfo struct {
	Market             uint8   // 证券市场编号
	Code               string  // 不含市场前缀的证券代码
	LiuTongGuBen       float64 // 流通股本，A 股查询对应流通 A 股
	Province           uint16  // 通达信地域板块代码，深圳单列
	Industry           uint16  // 报文头部行业码，与 CSRCIndustryCode 分开读取
	UpdatedDate        uint32  // 资料更新日期（YYYYMMDD），可能与财报公告日不同
	IPODate            uint32  // 上市日期（YYYYMMDD）
	ZongGuBen          float64 // 总股本
	CSRCIndustryCode   float64 // 通达信证监会行业分类数字码，保留原值
	TongQiJingLiRun    float64 // 上年同期归母净利润
	TongQiYingYeShouRu float64 // 上年同期营业收入
	BGu                float64 // B 股股数
	HGu                float64 // H 股股数
	MeiGuShouYi        float64 // 本期每股收益
	ZongZiChan         float64 // 总资产
	LiuDongZiChan      float64 // 流动资产
	GuDingZiChan       float64 // 固定资产
	WuXingZiChan       float64 // 无形资产
	GuDongRenShu       float64 // 股东户数，可含 B 股或 H 股股东，可在季末后更新

	LiuDongFuZhai       float64 // 流动负债
	ShaoShuGuDongQuanYi float64 // 少数股东权益
	ZiBenGongJiJin      float64 // 资本公积金
	JingZiChan          float64 // 归属于母公司股东的净资产

	ZhuYingShouRu      float64 // 本期营业收入
	YingYeChengBen     float64 // 营业成本，金融企业可对应营业支出或营业总支出
	YingShouZhangKuan  float64 // 应收账款，仅凭零值无法判断是否披露
	YingYeLiRun        float64 // 营业利润
	TouZiShouYi        float64 // 投资收益
	JingYingXianJinLiu float64 // 经营活动产生的现金流量净额
	ZongXianJinLiu     float64 // 经营、投资和筹资活动现金流量净额之和，不含汇率变动影响
	CunHuo             float64 // 存货
	LiRunZongHe        float64 // 利润总额
	ShuiHouLiRun       float64 // 合并净利润，含少数股东损益
	JingLiRun          float64 // 本期归母净利润
	WeiFenLiRun        float64 // 未分配利润
	MeiGuJingZiChan    float64 // 每股净资产（元/股），直接读取报文值
	BaoLiu2            float64 // 保留字段，直接读取报文值
}

type finance struct{}

// MFinance 财务信息协议单例。
var MFinance finance

// ParseInstrument 解析财务查询代码，拒绝无法按 FinanceInfo 解释的品种。
func (finance) ParseInstrument(code string) (Instrument, error) {
	i, err := ParseInstrument(code)
	if err != nil {
		return Instrument{}, err
	}
	_, err = financeRules(i)
	return i, err
}

func financeRules(i Instrument) (InstrumentRules, error) {
	rules, ok := i.Rules()
	if !ok || rules.Protocol != ProtocolStandard || rules.Security == SecurityBond {
		return InstrumentRules{}, fmt.Errorf("证券 %s 不支持财务信息查询", i)
	}
	return rules, nil
}

// Frame 构造财务信息请求帧。market: 0深 1沪 2京（= Exchange.Uint8()）。
func (finance) Frame(market uint8, code string) *Frame {
	data := make([]byte, 9) // 01 00 + market(1) + code(6)
	data[0] = 0x01
	data[1] = 0x00
	data[2] = market
	copy(data[3:9], code)
	return &Frame{Control: Control01, Type: TypeFinance, Data: data}
}

// Decode 解析财务信息响应。
func (finance) Decode(bs []byte) (*FinanceInfo, error) {
	if len(bs) < 145 {
		return nil, errors.New("finance 数据长度不足")
	}
	pos := 2 // 跳过 num
	fi := &FinanceInfo{
		Market: bs[pos],
		Code:   string(bs[pos+1 : pos+7]),
	}
	pos += 7
	info, err := financeRules(Instrument{Exchange: Exchange(fi.Market), Code: fi.Code})
	if err != nil {
		return nil, err
	}
	shares, amount := info.FinanceScales()
	readFloat := func(offset int) float64 {
		v := float64(math.Float32frombits(binary.LittleEndian.Uint32(bs[offset:])))
		if math.IsNaN(v) || math.IsInf(v, 0) {
			err = fmt.Errorf("财务响应偏移 %d 处的数值无效", offset)
		}
		return v
	}
	fi.LiuTongGuBen = readFloat(pos) * shares
	fi.Province = binary.LittleEndian.Uint16(bs[pos+4 : pos+6])
	fi.Industry = binary.LittleEndian.Uint16(bs[pos+6 : pos+8])
	fi.UpdatedDate = binary.LittleEndian.Uint32(bs[pos+8 : pos+12])
	fi.IPODate = binary.LittleEndian.Uint32(bs[pos+12 : pos+16])
	pos += 16
	// 后续 30 个 float32。
	flt := func(i int) float64 { return readFloat(pos + i*4) }
	fi.ZongGuBen = flt(0) * shares
	// 当前股票报文的偏移 29 对应 incon.dat 的 #ZJHHY 分类。
	// 前两位按 A=10、B=11 依次编码，后两位为行业大类，如 1003 对应 A03、1966 对应 J66。
	// 旧版曾将此处解释为国家股。保留报文原数，避免给历史数据套用股本倍率。
	fi.CSRCIndustryCode = flt(1)
	fi.TongQiJingLiRun = flt(2) * amount
	fi.TongQiYingYeShouRu = flt(3) * amount
	fi.BGu = flt(4) * shares
	fi.HGu = flt(5) * shares
	fi.MeiGuShouYi = flt(6)
	fi.ZongZiChan = flt(7) * amount
	fi.LiuDongZiChan = flt(8) * amount
	fi.GuDingZiChan = flt(9) * amount
	fi.WuXingZiChan = flt(10) * amount
	fi.GuDongRenShu = flt(11)
	fi.LiuDongFuZhai = flt(12) * amount
	fi.ShaoShuGuDongQuanYi = flt(13) * amount
	fi.ZiBenGongJiJin = flt(14) * amount
	fi.JingZiChan = flt(15) * amount
	fi.ZhuYingShouRu = flt(16) * amount
	fi.YingYeChengBen = flt(17) * amount
	fi.YingShouZhangKuan = flt(18) * amount
	fi.YingYeLiRun = flt(19) * amount
	fi.TouZiShouYi = flt(20) * amount
	fi.JingYingXianJinLiu = flt(21) * amount
	fi.ZongXianJinLiu = flt(22) * amount
	fi.CunHuo = flt(23) * amount
	fi.LiRunZongHe = flt(24) * amount
	fi.ShuiHouLiRun = flt(25) * amount
	fi.JingLiRun = flt(26) * amount
	fi.WeiFenLiRun = flt(27) * amount
	fi.MeiGuJingZiChan = flt(28)
	fi.BaoLiu2 = flt(29)
	if err != nil {
		return nil, err
	}
	return fi, nil
}
