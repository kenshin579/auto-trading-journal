package summary

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kenshin579/auto-trading-journal/internal/model"
)

func TestUnifyStockNames_MergesRenamedStock(t *testing.T) {
	// 최신 거래가 입력의 앞쪽에 있어도 날짜로 고른다.
	trades := []model.Trade{
		{Date: "2026-12-24", TradeType: "매도", StockName: "로빈후드", StockCode: "HOOD", Account: "해외", Currency: "USD", Quantity: 9},
		{Date: "2026-03-02", TradeType: "매수", StockName: "로빈훗 마케츠", StockCode: "HOOD", Account: "해외", Currency: "USD", Quantity: 15},
	}

	rows := aggregateStock(unifyStockNames(trades))

	require.Len(t, rows, 1)
	assert.Equal(t, "로빈후드", rows[0].name)
	assert.Equal(t, 15.0, rows[0].buyQty)
	assert.Equal(t, 9.0, rows[0].sellQty)
	assert.Equal(t, "로빈훗 마케츠", trades[1].StockName, "입력은 바꾸지 않는다")
}

func TestUnifyStockNames_KeepsDifferentStocks(t *testing.T) {
	trades := []model.Trade{
		// 코드가 없으면 같은 종목인지 알 수 없다.
		{Date: "2026-01-01", StockName: "가", Currency: "USD"},
		{Date: "2026-01-02", StockName: "나", Currency: "USD"},
		// 코드가 같아도 통화가 다르면 다른 종목이다.
		{Date: "2026-01-01", StockName: "다", StockCode: "1321", Currency: "JPY"},
		{Date: "2026-01-02", StockName: "라", StockCode: "1321", Currency: "USD"},
	}
	assert.Equal(t, trades, unifyStockNames(trades))
}
