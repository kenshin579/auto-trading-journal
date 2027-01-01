package summary

import "github.com/kenshin579/auto-trading-journal/internal/model"

// unifyStockNames 는 (종목코드, 통화)가 같은 거래의 종목명을 가장 최근 거래의 이름으로 맞춘
// 복사본을 돌려준다. 증권사가 CSV 의 종목명을 바꾸면("로빈훗 마케츠" → "로빈후드") 같은 종목이
// 둘로 집계되기 때문이다. 종목명만으로 묶는 섹션도 있어 집계 키가 아니라 입력에서 맞춘다.
//
// 날짜가 같으면 뒤에 나온 거래의 이름을 쓴다. 코드가 없는 거래는 그대로 둔다.
// 시트의 종목명은 중복 판정 키라서 고치지 않는다.
func unifyStockNames(trades []model.Trade) []model.Trade {
	type codeKey struct{ code, currency string }
	type named struct{ date, name string }
	latest := map[codeKey]named{}
	for _, t := range trades {
		if t.StockCode == "" || t.StockName == "" {
			continue
		}
		k := codeKey{t.StockCode, t.Currency}
		if cur, ok := latest[k]; !ok || t.Date >= cur.date {
			latest[k] = named{t.Date, t.StockName}
		}
	}

	out := make([]model.Trade, len(trades))
	copy(out, trades)
	for i := range out {
		if n, ok := latest[codeKey{out[i].StockCode, out[i].Currency}]; ok {
			out[i].StockName = n.name
		}
	}
	return out
}
