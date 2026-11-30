package okx

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Ticker 行情数据
type Ticker struct {
	InstType    string `json:"instType"`    // 产品类型
	InstId      string `json:"instId"`      // 产品ID
	Last        string `json:"last"`        // 最新成交价
	LastSz      string `json:"lastSz"`      // 最新成交的数量
	AskPx       string `json:"askPx"`       // 卖一价
	AskSz       string `json:"askSz"`       // 卖一数量
	BidPx       string `json:"bidPx"`       // 买一价
	BidSz       string `json:"bidSz"`       // 买一数量
	Open24h     string `json:"open24h"`     // 24小时开盘价
	High24h     string `json:"high24h"`     // 24小时最高价
	Low24h      string `json:"low24h"`      // 24小时最低价
	VolCcy24h   string `json:"volCcy24h"`   // 24小时成交量，以币为单位
	VolCcyQuote string `json:"volCcyQuote"` // 24小时成交量，以计价货币为单位（如 USDT）
	Vol24h      string `json:"vol24h"`      // 24小时成交量，以张为单位
	SodUtc0     string `json:"sodUtc0"`     // UTC 0 时开盘价
	SodUtc8     string `json:"sodUtc8"`     // UTC+8 时开盘价
	Ts          string `json:"ts"`          // ticker数据产生时间
}

// GetTicker 获取单个产品行情信息
func (c *Client) GetTicker(instId string) (*Ticker, error) {
	path := fmt.Sprintf("/api/v5/market/ticker?instId=%s", instId)

	resp, err := c.Get(path)
	if err != nil {
		return nil, err
	}

	var tickers []Ticker
	if err := ParseResponse(resp, &tickers); err != nil {
		return nil, err
	}

	if len(tickers) == 0 {
		return nil, fmt.Errorf("no ticker data found")
	}

	return &tickers[0], nil
}

// GetTickers 获取所有产品行情信息
func (c *Client) GetTickers(instType string) ([]Ticker, error) {
	path := fmt.Sprintf("/api/v5/market/tickers?instType=%s", instType)

	resp, err := c.Get(path)
	if err != nil {
		return nil, err
	}

	var tickers []Ticker
	if err := ParseResponse(resp, &tickers); err != nil {
		return nil, err
	}

	return tickers, nil
}

// Orderbook 深度数据
type Orderbook struct {
	Asks [][]string `json:"asks"` // 卖方深度，[价格, 数量, 已废弃, 订单数量]
	Bids [][]string `json:"bids"` // 买方深度，[价格, 数量, 已废弃, 订单数量]
	Ts   string     `json:"ts"`   // 深度产生的时间
}

// GetOrderbook 获取产品深度
func (c *Client) GetOrderbook(instId string, sz int) (*Orderbook, error) {
	path := fmt.Sprintf("/api/v5/market/books?instId=%s", instId)
	if sz > 0 {
		path += fmt.Sprintf("&sz=%d", sz)
	}

	resp, err := c.Get(path)
	if err != nil {
		return nil, err
	}

	var orderbooks []Orderbook
	if err := ParseResponse(resp, &orderbooks); err != nil {
		return nil, err
	}

	if len(orderbooks) == 0 {
		return nil, fmt.Errorf("no orderbook data found")
	}

	return &orderbooks[0], nil
}

// Candle K线数据
type Candle struct {
	Ts       string `json:"ts"`       // 开始时间
	O        string `json:"o"`        // 开盘价格
	H        string `json:"h"`        // 最高价格
	L        string `json:"l"`        // 最低价格
	C        string `json:"c"`        // 收盘价格
	Vol      string `json:"vol"`      // 交易量（张）
	VolCcy   string `json:"volCcy"`   // 交易量（币）
	VolCcyQt string `json:"volCcyQt"` // 交易量（计价货币）
	Confirm  string `json:"confirm"`  // K线状态：0 K线未完结，1 K线已完结
}

// UnmarshalJSON OKX K 线接口将每行返回为字符串数组 [ts,o,h,l,c,vol,volCcy,volCcyQt,confirm]
func (c *Candle) UnmarshalJSON(data []byte) error {
	var row []string
	if err := json.Unmarshal(data, &row); err == nil {
		if len(row) < 5 {
			return fmt.Errorf("candle row: need at least 5 fields, got %d", len(row))
		}
		c.Ts, c.O, c.H, c.L, c.C = row[0], row[1], row[2], row[3], row[4]
		if len(row) > 5 {
			c.Vol = row[5]
		}
		if len(row) > 6 {
			c.VolCcy = row[6]
		}
		if len(row) > 7 {
			c.VolCcyQt = row[7]
		}
		if len(row) > 8 {
			c.Confirm = row[8]
		}
		return nil
	}
	type candleObj Candle
	var o candleObj
	if err := json.Unmarshal(data, &o); err != nil {
		return err
	}
	*c = Candle(o)
	return nil
}

// GetCandles 获取K线数据
// bar: 时间粒度，默认值1m
// 如 [1m/3m/5m/15m/30m/1H/2H/4H]
// 香港时间开盘价k线：[6H/12H/1D/2D/3D/1W/1M/3M]
// UTC时间开盘价k线：[/6Hutc/12Hutc/1Dutc/2Dutc/3Dutc/1Wutc/1Mutc/3Mutc]
func (c *Client) GetCandles(instId, bar string, limit int) ([]Candle, error) {
	path := fmt.Sprintf("/api/v5/market/candles?instId=%s", instId)
	if bar != "" {
		path += fmt.Sprintf("&bar=%s", bar)
	}
	if limit > 0 {
		path += fmt.Sprintf("&limit=%d", limit)
	}

	resp, err := c.Get(path)
	if err != nil {
		return nil, err
	}

	var candles []Candle
	if err := ParseResponse(resp, &candles); err != nil {
		return nil, err
	}

	return candles, nil
}

// GetHistoryCandles 获取历史K线（近年数据，1s 粒度约最近 3 个月）
// after: 请求此时间戳之前（更旧）的数据，用于分页
// before: 请求此时间戳之后（更新）的数据；单独使用 before 时返回该 ts 之后的最新数据
// bar: 时间粒度，默认 1m；见 GetCandles 注释
// limit: 每页数量，默认 100，最大 300
func (c *Client) GetHistoryCandles(instId, bar string, after, before string, limit int) ([]Candle, error) {
	path := fmt.Sprintf("/api/v5/market/history-candles?instId=%s", instId)
	if bar != "" {
		path += fmt.Sprintf("&bar=%s", bar)
	}
	if after != "" {
		path += fmt.Sprintf("&after=%s", after)
	}
	if before != "" {
		path += fmt.Sprintf("&before=%s", before)
	}
	if limit > 0 {
		path += fmt.Sprintf("&limit=%d", limit)
	}

	resp, err := c.Get(path)
	if err != nil {
		return nil, err
	}

	var candles []Candle
	if err := ParseResponse(resp, &candles); err != nil {
		return nil, err
	}

	return candles, nil
}

const (
	// historyCandlesMaxLimit history-candles 单页 limit 上限
	historyCandlesMaxLimit = 300
	// historyCandlesMinGap history-candles 限速 20 次/2s，请求间隔略大于 100ms 留余量
	historyCandlesMinGap = 110 * time.Millisecond
	// historyCandlesMaxPages 防止异常时死循环；1 年日 K 约 2 页即可，多年按 n 倍放大
	historyCandlesMaxPages = 16
	// maxHistoryFetchPages 防止 bar 很细、n 很大时无限分页
	maxHistoryFetchPages = 250_000
)

// roughHistoryCandlesPerYear 按 bar 粗算每年约多少根 K，用于分页上限与 map 预分配；未知粒度取偏细上界以免截断。
func roughHistoryCandlesPerYear(bar string) int {
	b := strings.TrimSpace(bar)
	if b == "" {
		return 530_000
	}
	switch b {
	case "1m":
		return 530_000
	case "3m":
		return 176_000
	case "5m":
		return 106_000
	case "15m":
		return 35_000
	case "30m":
		return 17_600
	case "1H":
		return 8_800
	case "2H":
		return 4_400
	case "4H":
		return 2_200
	case "6H", "6Hutc":
		return 1_500
	case "12H", "12Hutc":
		return 740
	case "1D", "1Dutc", "2D", "2Dutc", "3D", "3Dutc":
		return 400
	case "1W", "1Wutc":
		return 55
	case "1M", "1Mutc", "3M", "3Mutc":
		return 15
	default:
		return 530_000
	}
}

// HistoryFetchProgress 为 RecentYearsHistoryCandles 分页拉取时的进度回调数据。
// Done 为 true 时表示网络分页与 cutoff 过滤已完成（Filtered 为最终根数）；此前字段表示当前页进度。
type HistoryFetchProgress struct {
	Page, MaxPages int
	AccRaw         int
	Done           bool
	Filtered       int
}

// RecentYearsHistoryCandles 快捷拉取最近 n 个自然年的 history-candles（bar 含义与 GetCandles / GetHistoryCandles 一致，香港或 utc 后缀见 OKX 文档）。
// 时间下界为当前 UTC 时刻往前 n 年（time.AddDate(-n,0,0)）；n 须为正整数。
// 使用 history-candles 分页（每页 limit=300），请求之间 sleep 以满足 20 次/2s 的 IP 限速。
// bar 时间粒度，默认值1m
//
//	如 [1s/1m/3m/5m/15m/30m/1H/2H/4H]
//	香港时间开盘价k线：[6H/12H/1D/2D/3D/1W/1M/3M]
//	UTC+0开盘价k线：[6Hutc/12Hutc/1Dutc/2Dutc/3Dutc/1Wutc/1Mutc/3Mutc]
//
// 可选参数 onProgress：每页结束后调用一次；全部处理结束前再调用一次 Done=true。
// 若传入多个回调，仅使用第一个。
//
// 返回按 K 线开始时间从早到晚排序；若历史不足 n 年则返回可用区间内全部 K 线。
func (c *Client) RecentYearsHistoryCandles(instId, bar string, n int, onProgress ...func(HistoryFetchProgress)) ([]Candle, error) {
	if n <= 0 {
		return nil, fmt.Errorf("n must be positive, got %d", n)
	}
	var report func(HistoryFetchProgress)
	if len(onProgress) > 0 && onProgress[0] != nil {
		report = onProgress[0]
	}

	cutoffMs := time.Now().UTC().AddDate(-n, 0, 0).UnixMilli()
	perYear := roughHistoryCandlesPerYear(bar)
	chunk := historyCandlesMaxLimit
	maxPages := (perYear*n+chunk-1)/chunk + 2*n + 16
	if maxPages < historyCandlesMaxPages*n {
		maxPages = historyCandlesMaxPages * n
	}
	if maxPages > maxHistoryFetchPages {
		maxPages = maxHistoryFetchPages
	}

	hint := perYear * n
	if hint < 384*n {
		hint = 384 * n
	}
	if hint > 1_000_000 {
		hint = 1_000_000
	}

	var acc []Candle
	seen := make(map[string]struct{}, hint)
	after := ""

	for pages := 0; pages < maxPages; pages++ {
		if pages > 0 {
			time.Sleep(historyCandlesMinGap)
		}

		batch, err := c.GetHistoryCandles(instId, bar, after, "", historyCandlesMaxLimit)
		if err != nil {
			return nil, err
		}
		if len(batch) == 0 {
			if report != nil {
				report(HistoryFetchProgress{Page: pages + 1, MaxPages: maxPages, AccRaw: len(acc)})
			}
			break
		}

		var minMsInPage int64
		first := true
		var oldestTs string
		for _, ca := range batch {
			ms, perr := strconv.ParseInt(ca.Ts, 10, 64)
			if perr != nil {
				return nil, fmt.Errorf("parse candle ts %q: %w", ca.Ts, perr)
			}
			if first {
				minMsInPage = ms
				first = false
				oldestTs = ca.Ts
			} else {
				if ms < minMsInPage {
					minMsInPage = ms
				}
				if ca.Ts < oldestTs {
					oldestTs = ca.Ts
				}
			}
			if _, ok := seen[ca.Ts]; ok {
				continue
			}
			seen[ca.Ts] = struct{}{}
			acc = append(acc, ca)
		}

		if report != nil {
			report(HistoryFetchProgress{Page: pages + 1, MaxPages: maxPages, AccRaw: len(acc)})
		}

		if minMsInPage <= cutoffMs {
			break
		}

		after = oldestTs
	}

	filtered := make([]Candle, 0, len(acc))
	for _, ca := range acc {
		ms, err := strconv.ParseInt(ca.Ts, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("parse candle ts %q: %w", ca.Ts, err)
		}
		if ms >= cutoffMs {
			filtered = append(filtered, ca)
		}
	}

	sort.Slice(filtered, func(i, j int) bool { return filtered[i].Ts < filtered[j].Ts })

	if report != nil {
		report(HistoryFetchProgress{
			Done:     true,
			MaxPages: maxPages,
			AccRaw:   len(acc),
			Filtered: len(filtered),
		})
	}

	return filtered, nil
}

// Instrument 产品信息
type Instrument struct {
	InstType  string `json:"instType"`  // 产品类型
	InstId    string `json:"instId"`    // 产品ID
	Uly       string `json:"uly"`       // 标的指数
	Category  string `json:"category"`  // 手续费类别
	BaseCcy   string `json:"baseCcy"`   // 交易货币币种
	QuoteCcy  string `json:"quoteCcy"`  // 计价货币币种
	SettleCcy string `json:"settleCcy"` // 盈亏结算和保证金币种
	CtVal     string `json:"ctVal"`     // 合约面值
	CtMult    string `json:"ctMult"`    // 合约乘数
	CtValCcy  string `json:"ctValCcy"`  // 合约面值币种
	OptType   string `json:"optType"`   // 期权类型：C看涨期权 P看跌期权
	Stk       string `json:"stk"`       // 行权价格
	ListTime  string `json:"listTime"`  // 上线日期
	ExpTime   string `json:"expTime"`   // 产品下线时间
	Lever     string `json:"lever"`     // 该instId交易时可用的最高杠杆倍数
	TickSz    string `json:"tickSz"`    // 下单价格精度
	LotSz     string `json:"lotSz"`     // 下单数量精度
	MinSz     string `json:"minSz"`     // 最小下单数量
	CtType    string `json:"ctType"`    // 合约类型：linear 正向合约 inverse 反向合约
	Alias     string `json:"alias"`     // 合约日期别名
	State     string `json:"state"`     // 产品状态
}

// GetInstruments 获取交易产品基础信息
func (c *Client) GetInstruments(instType, instId string) ([]Instrument, error) {
	path := fmt.Sprintf("/api/v5/public/instruments?instType=%s", instType)
	if instId != "" {
		path += fmt.Sprintf("&instId=%s", instId)
	}

	resp, err := c.Get(path)
	if err != nil {
		return nil, err
	}

	var instruments []Instrument
	if err := ParseResponse(resp, &instruments); err != nil {
		return nil, err
	}

	return instruments, nil
}
