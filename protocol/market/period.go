package market

const (
	TypeKline5Minute  uint8 = 0  // 5分钟K 线
	TypeKline15Minute uint8 = 1  // 15分钟K 线
	TypeKline30Minute uint8 = 2  // 30分钟K 线
	TypeKline60Minute uint8 = 3  // 60分钟K 线
	TypeKlineHour     uint8 = 3  // 1小时K 线
	TypeKlineDay2     uint8 = 4  // 日 K 线，实际请求类型与量纲由品种规则决定
	TypeKlineWeek     uint8 = 5  // 周K 线
	TypeKlineMonth    uint8 = 6  // 月K 线
	TypeKlineMinute   uint8 = 7  // 1分钟
	TypeKlineMinute2  uint8 = 8  // 1分钟K 线,未知啥区别
	TypeKlineDay      uint8 = 9  // 日K 线
	TypeKlineQuarter  uint8 = 10 // 季K 线
	TypeKlineYear     uint8 = 11 // 年K 线
)

const (
	KindIndex = "index"
	KindStock = "stock"
)

// IsIntraday 判断 K 线周期是否携带时分。
func IsIntraday(category uint8) bool {
	return intradayMinutes(category) != 0
}

func intradayMinutes(category uint8) int {
	switch category {
	case TypeKlineMinute, TypeKlineMinute2:
		return 1
	case TypeKline5Minute:
		return 5
	case TypeKline15Minute:
		return 15
	case TypeKline30Minute:
		return 30
	case TypeKline60Minute:
		return 60
	}
	return 0
}
