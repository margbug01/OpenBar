package market

import (
	"strings"
	"time"
)

// Chinese futures exchanges OpenBar names, as TradingView does: SHFE:au,
// DCE:i, CZCE:SA, CFFEX:IF, INE:sc, GFEX:si. The short code is the product;
// bars come from TqSdk's main continuous (KQ.m@EX.product) or a specific
// contract month when the id carries one (SHFE:au2506 → SHFE.au2506).
const (
	exSHFE  = "SHFE"
	exDCE   = "DCE"
	exCZCE  = "CZCE"
	exCFFEX = "CFFEX"
	exINE   = "INE"
	exGFEX  = "GFEX"
)

// CnFutures are the domestic futures products OpenBar offers by name.
// Ticker is TqSdk's main-continuous id; a month-coded id overrides it.
var CnFutures = []Instrument{
	cnFuture(exSHFE, "au", "黄金", "huang jin", 0.02, "上期所"),
	cnFuture(exSHFE, "ag", "白银", "bai yin", 1, "上期所"),
	cnFuture(exSHFE, "cu", "铜", "tong", 10, "上期所"),
	cnFuture(exSHFE, "al", "铝", "lv", 5, "上期所"),
	cnFuture(exSHFE, "zn", "锌", "xin", 5, "上期所"),
	cnFuture(exSHFE, "ni", "镍", "nie", 10, "上期所"),
	cnFuture(exSHFE, "sn", "锡", "xi", 10, "上期所"),
	cnFuture(exSHFE, "pb", "铅", "qian", 5, "上期所"),
	cnFuture(exSHFE, "rb", "螺纹钢", "luo wen gang", 1, "上期所"),
	cnFuture(exSHFE, "hc", "热轧卷板", "re zha juan ban", 1, "上期所"),
	cnFuture(exSHFE, "ss", "不锈钢", "bu xiu gang", 5, "上期所"),
	cnFuture(exSHFE, "bu", "沥青", "li qing", 1, "上期所"),
	cnFuture(exSHFE, "ru", "天然橡胶", "tian ran xiang jiao", 5, "上期所"),
	cnFuture(exSHFE, "fu", "燃料油", "ran liao you", 1, "上期所"),
	cnFuture(exSHFE, "sp", "纸浆", "zhi jiang", 2, "上期所"),
	cnFuture(exSHFE, "ao", "氧化铝", "yang hua lv", 1, "上期所"),
	cnFuture(exSHFE, "br", "丁二烯橡胶", "ding er xi xiang jiao", 5, "上期所"),

	cnFuture(exINE, "sc", "原油", "yuan you", 0.1, "上期能源"),
	cnFuture(exINE, "nr", "20号胶", "er shi hao jiao", 5, "上期能源"),
	cnFuture(exINE, "lu", "低硫燃料油", "di liu ran liao you", 1, "上期能源"),
	cnFuture(exINE, "bc", "国际铜", "guo ji tong", 10, "上期能源"),
	cnFuture(exINE, "ec", "集运指数欧线", "ji yun zhi shu", 0.1, "上期能源"),

	cnFuture(exDCE, "i", "铁矿石", "tie kuang shi", 0.5, "大商所"),
	cnFuture(exDCE, "j", "焦炭", "jiao tan", 0.5, "大商所"),
	cnFuture(exDCE, "jm", "焦煤", "jiao mei", 0.5, "大商所"),
	cnFuture(exDCE, "a", "豆一", "dou yi", 1, "大商所"),
	cnFuture(exDCE, "b", "豆二", "dou er", 1, "大商所"),
	cnFuture(exDCE, "m", "豆粕", "dou po", 1, "大商所"),
	cnFuture(exDCE, "y", "豆油", "dou you", 2, "大商所"),
	cnFuture(exDCE, "p", "棕榈油", "zong lv you", 2, "大商所"),
	cnFuture(exDCE, "c", "玉米", "yu mi", 1, "大商所"),
	cnFuture(exDCE, "cs", "玉米淀粉", "yu mi dian fen", 1, "大商所"),
	cnFuture(exDCE, "l", "聚乙烯", "ju yi xi", 1, "大商所"),
	cnFuture(exDCE, "v", "聚氯乙烯", "ju lv yi xi", 1, "大商所"),
	cnFuture(exDCE, "pp", "聚丙烯", "ju bing xi", 1, "大商所"),
	cnFuture(exDCE, "eg", "乙二醇", "yi er chun", 1, "大商所"),
	cnFuture(exDCE, "eb", "苯乙烯", "ben yi xi", 1, "大商所"),
	cnFuture(exDCE, "pg", "液化石油气", "ye hua shi you qi", 1, "大商所"),
	cnFuture(exDCE, "rr", "粳米", "jing mi", 1, "大商所"),
	cnFuture(exDCE, "lh", "生猪", "sheng zhu", 5, "大商所"),
	cnFuture(exDCE, "lg", "原木", "yuan mu", 0.5, "大商所"),

	cnFuture(exCZCE, "SR", "白糖", "bai tang", 1, "郑商所"),
	cnFuture(exCZCE, "CF", "棉花", "mian hua", 5, "郑商所"),
	cnFuture(exCZCE, "TA", "精对苯二甲酸", "jing dui ben er jia suan", 2, "郑商所"),
	cnFuture(exCZCE, "MA", "甲醇", "jia chun", 1, "郑商所"),
	cnFuture(exCZCE, "RM", "菜粕", "cai po", 1, "郑商所"),
	cnFuture(exCZCE, "OI", "菜油", "cai you", 1, "郑商所"),
	cnFuture(exCZCE, "FG", "玻璃", "bo li", 1, "郑商所"),
	cnFuture(exCZCE, "SA", "纯碱", "chun jian", 1, "郑商所"),
	cnFuture(exCZCE, "UR", "尿素", "niao su", 1, "郑商所"),
	cnFuture(exCZCE, "SF", "硅铁", "gui tie", 2, "郑商所"),
	cnFuture(exCZCE, "SM", "锰硅", "meng gui", 2, "郑商所"),
	cnFuture(exCZCE, "AP", "苹果", "ping guo", 1, "郑商所"),
	cnFuture(exCZCE, "CJ", "红枣", "hong zao", 5, "郑商所"),
	cnFuture(exCZCE, "PK", "花生", "hua sheng", 2, "郑商所"),
	cnFuture(exCZCE, "PF", "短纤", "duan xian", 2, "郑商所"),
	cnFuture(exCZCE, "SH", "烧碱", "shao jian", 1, "郑商所"),
	cnFuture(exCZCE, "PX", "对二甲苯", "dui er jia ben", 2, "郑商所"),

	cnFuture(exCFFEX, "IF", "沪深300股指", "hu shen", 0.2, "中金所"),
	cnFuture(exCFFEX, "IH", "上证50股指", "shang zheng", 0.2, "中金所"),
	cnFuture(exCFFEX, "IC", "中证500股指", "zhong zheng", 0.2, "中金所"),
	cnFuture(exCFFEX, "IM", "中证1000股指", "zhong zheng", 0.2, "中金所"),
	cnFuture(exCFFEX, "TS", "2年期国债", "guo zhai", 0.005, "中金所"),
	cnFuture(exCFFEX, "TF", "5年期国债", "guo zhai", 0.005, "中金所"),
	cnFuture(exCFFEX, "T", "10年期国债", "guo zhai", 0.005, "中金所"),
	cnFuture(exCFFEX, "TL", "30年期国债", "guo zhai", 0.01, "中金所"),

	cnFuture(exGFEX, "si", "工业硅", "gong ye gui", 5, "广期所"),
	cnFuture(exGFEX, "lc", "碳酸锂", "tan suan li", 50, "广期所"),
	cnFuture(exGFEX, "ps", "多晶硅", "duo jing gui", 5, "广期所"),
	cnFuture(exGFEX, "pt", "铂", "bo", 0.05, "广期所"),
	cnFuture(exGFEX, "pd", "钯", "ba", 0.05, "广期所"),
}

func cnFuture(ex, code, name, pinyin string, tick float64, venue string) Instrument {
	product := code
	if ex == exCZCE {
		product = strings.ToUpper(code)
	} else if ex != exCFFEX {
		product = strings.ToLower(code)
	}
	idCode := product
	if ex == exCZCE || ex == exCFFEX {
		idCode = strings.ToUpper(code)
	}
	return Instrument{
		ID:     ex + ":" + idCode,
		Code:   idCode,
		Name:   name,
		Pinyin: pinyin,
		Ticker: "KQ.m@" + ex + "." + product, // TqSdk 主力连续
		Tick:   tick,
		Future: true,
		Loc:    shanghai,
		Opens:  hm(9, 0),
		Venue:  venue,
	}
}

// IsCnFuture is whether id is a domestic futures market OpenBar serves
// through TqSdk or CTP: SHFE:, DCE:, CZCE:, CFFEX:, INE:, GFEX:.
func IsCnFuture(id string) bool {
	ex, _, ok := strings.Cut(id, ":")
	if !ok || ex == "" {
		return false
	}
	switch ex {
	case exSHFE, exDCE, exCZCE, exCFFEX, exINE, exGFEX:
		return true
	}
	return false
}

// cnFutureOf is the instrument for a domestic futures id: a catalog product
// (SHFE:au) or a specific contract month (SHFE:au2506, CZCE:SR505).
func cnFutureOf(id string) (Instrument, bool) {
	ex, code, ok := strings.Cut(id, ":")
	if !ok || code == "" || !IsCnFuture(id) {
		return Instrument{}, false
	}
	for _, in := range CnFutures {
		if in.ID == id {
			return in, true
		}
	}
	product, month, ok := splitCnContract(ex, code)
	if !ok {
		return Instrument{}, false
	}
	for _, in := range CnFutures {
		if !strings.HasPrefix(in.ID, ex+":") || !strings.EqualFold(in.Code, product) {
			continue
		}
		out := in
		out.ID = id
		out.Code = code
		out.Ticker = ex + "." + tqContractCode(ex, product, month)
		if out.Name != "" && month != "" {
			out.Name = out.Name + " " + month
		}
		return out, true
	}
	// Unknown product: still routeable if the exchange prefix is valid.
	tqCode := code
	if ex == exCZCE {
		tqCode = strings.ToUpper(code)
	} else if ex != exCFFEX {
		tqCode = strings.ToLower(code)
	}
	return Instrument{
		ID: id, Code: code, Ticker: ex + "." + tqCode, Future: true,
		Loc: shanghai, Opens: hm(9, 0), Venue: cnVenue(ex), Tick: 0.01,
	}, true
}

func cnVenue(ex string) string {
	switch ex {
	case exSHFE:
		return "上期所"
	case exINE:
		return "上期能源"
	case exDCE:
		return "大商所"
	case exCZCE:
		return "郑商所"
	case exCFFEX:
		return "中金所"
	case exGFEX:
		return "广期所"
	}
	return ex
}

// splitCnContract pulls the product and YYMM (or YMM for CZCE) from a code.
func splitCnContract(ex, code string) (product, month string, ok bool) {
	if code == "" {
		return "", "", false
	}
	// Product-only: au, IF, SR
	if !strings.ContainsFunc(code, func(r rune) bool { return r >= '0' && r <= '9' }) {
		if ex == exCZCE || ex == exCFFEX {
			return strings.ToUpper(code), "", true
		}
		return strings.ToLower(code), "", true
	}
	i := strings.IndexFunc(code, func(r rune) bool { return r >= '0' && r <= '9' })
	if i <= 0 {
		return "", "", false
	}
	product, month = code[:i], code[i:]
	switch ex {
	case exCZCE:
		// Zhengzhou: SR505 (one-digit year) or SR2505
		if len(month) != 3 && len(month) != 4 {
			return "", "", false
		}
		return strings.ToUpper(product), month, digits(month, len(month))
	case exCFFEX:
		if len(month) != 4 || !digits(month, 4) {
			return "", "", false
		}
		return strings.ToUpper(product), month, true
	default:
		if len(month) != 4 || !digits(month, 4) {
			return "", "", false
		}
		return strings.ToLower(product), month, true
	}
}

func tqContractCode(ex, product, month string) string {
	if month == "" {
		if ex == exCZCE || ex == exCFFEX {
			return strings.ToUpper(product)
		}
		return strings.ToLower(product)
	}
	if ex == exCZCE || ex == exCFFEX {
		return strings.ToUpper(product) + month
	}
	return strings.ToLower(product) + month
}

// TqSymbol is the TqSdk / DIFF instrument id for an OpenBar futures id.
func TqSymbol(id string) (string, bool) {
	in, ok := cnFutureOf(id)
	if !ok {
		return "", false
	}
	return in.Ticker, true
}

// cnFutureSessions are the common day session parts; night hours vary by
// product, so trading() treats evenings as open on weekdays until 2:30.
func cnFutureSessions(in Instrument) []session {
	if !in.Future || in.Loc != shanghai || !IsCnFuture(in.ID) {
		return nil
	}
	// Index / bond futures: day only. Commodity: day + night (approx).
	day := []session{
		{hm(9, 0), hm(10, 15)},
		{hm(10, 30), hm(11, 30)},
		{hm(13, 30), hm(15, 0)},
	}
	switch {
	case strings.HasPrefix(in.ID, exCFFEX+":"):
		if strings.HasPrefix(in.Code, "T") { // TS/TF/T/TL
			return []session{{hm(9, 30), hm(11, 30)}, {hm(13, 0), hm(15, 15)}}
		}
		return []session{{hm(9, 30), hm(11, 30)}, {hm(13, 0), hm(15, 0)}}
	default:
		night := []session{{hm(21, 0), 24 * time.Hour}, {0, hm(2, 30)}}
		return append(day, night...)
	}
}
