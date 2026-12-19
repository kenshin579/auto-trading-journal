package stockcat

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kenshin579/auto-trading-journal/internal/moneyflow"
)

type fakeSource struct {
	data  map[string]moneyflow.Classification
	err   error
	calls [][]string
}

func (f *fakeSource) Classifications(_ context.Context, symbols []string) (map[string]moneyflow.Classification, error) {
	f.calls = append(f.calls, symbols)
	if f.err != nil {
		return nil, f.err
	}
	out := map[string]moneyflow.Classification{}
	for _, s := range symbols {
		if c, ok := f.data[s]; ok {
			out[s] = c
		}
	}
	return out, nil
}

func newSource() *fakeSource {
	return &fakeSource{data: map[string]moneyflow.Classification{
		"005930": {Symbol: "005930", Name: "삼성전자", Type: "stock", Sector: "전기·전자", Industry: "통신 및 방송 장비 제조업"},
		"AAPL":   {Symbol: "AAPL", Name: "애플", CorpName: "Apple Inc.", Type: "stock", Sector: "Technology", Industry: "Consumer Electronics"},
		"BN":     {Symbol: "BN", Name: "브룩필드", Type: "stock", Sector: "Financial Services", Industry: "Asset Management"},
		"360750": {Symbol: "360750", Name: "TIGER 미국S&P500", Type: "etf"},
		// ETF 에 업종이 채워져 와도 쓰지 않는다.
		"VOO":   {Symbol: "VOO", Name: "VANGUARD S&P 500", CorpName: "Vanguard S&P 500 ETF", Type: "etf", Sector: "Financial Services", Industry: "Asset Management"},
		"SGOV":  {Symbol: "SGOV", Name: "ISHARES 0-3M TREASURY BOND", Type: "etf"},
		"NEWCO": {Symbol: "NEWCO", Name: "새회사", Type: "stock"},
	}}
}

func newResolver(t *testing.T, src Source, ov ...Override) *Resolver {
	t.Helper()
	r, err := New(src, ov, filepath.Join(t.TempDir(), "cache.json"))
	require.NoError(t, err)
	return r
}

func TestResolve_StocksAndETFs(t *testing.T) {
	src := newSource()
	r := newResolver(t, src)

	got := r.Resolve(context.Background(), []Item{
		{Code: "005930", Name: "삼성전자", Currency: "KRW"},
		{Code: "AAPL", Currency: "USD"},
		{Code: "BN", Currency: "USD"},
		{Code: "360750", Name: "TIGER 미국S&P500", Currency: "KRW"},
		{Code: "VOO", Currency: "USD"},
		{Code: "SGOV", Currency: "USD"},
		{Code: "AAPL", Currency: "USD"},
		{Code: "", Currency: "KRW"},
	})

	assert.Equal(t, []Category{
		{"전기·전자", "통신 및 방송 장비 제조업"},
		{"Technology", "Consumer Electronics"},
		{"Financial Services", "Asset Management"}, // 산업 이름이 펀드 같아도 회사다
		{"ETF", "S&P500"},
		{"ETF", "S&P500"},
		{"ETF", "채권"}, // 정식 이름이 없으면 짧은 이름
		{"Technology", "Consumer Electronics"},
		{},
	}, got)
	assert.Equal(t, [][]string{{"005930", "AAPL", "BN", "360750", "VOO", "SGOV"}}, src.calls, "중복 없이 한 번에 묻는다")
}

func TestResolve_CachedItemsAreNotAskedAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	src := newSource()
	items := []Item{{Code: "005930", Currency: "KRW"}, {Code: "VOO", Currency: "USD"}}
	first, err := New(src, nil, path)
	require.NoError(t, err)
	want := first.Resolve(context.Background(), items)
	first.Save()

	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(raw), "전기·전자")
	assert.Contains(t, string(raw), "S&P", "& 를 이스케이프하지 않는다")

	// 서버가 꺼져도 캐시에 있는 종목은 값이 나온다.
	down := &fakeSource{err: errors.New("connection refused")}
	second, err := New(down, nil, path)
	require.NoError(t, err)
	assert.Equal(t, want, second.Resolve(context.Background(), items))
	assert.Empty(t, down.calls)
}

func TestResolve_OldCacheVersionIsIgnored(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"AAPL":{"sector":"옛값","industry":"옛값"}}`), 0o644))
	r, err := New(newSource(), nil, path)
	require.NoError(t, err)
	assert.Equal(t, []Category{{"Technology", "Consumer Electronics"}},
		r.Resolve(context.Background(), []Item{{Code: "AAPL", Currency: "USD"}}))
}

// 확정하지 못한 값은 캐시에 남기지 않는다 — 남기면 다음 실행에도 다시 묻지 않아 빈칸으로 굳는다.
func TestResolve_UnresolvedIsNotCached(t *testing.T) {
	for name, tc := range map[string]struct {
		src  *fakeSource
		code string
	}{
		"서버 꺼짐":     {&fakeSource{err: errors.New("down")}, "AAPL"},
		"없는 종목":     {newSource(), "ZZZZ"},
		"업종이 아직 없음": {newSource(), "NEWCO"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newResolver(t, tc.src)
			items := []Item{{Code: tc.code, Currency: "USD"}}
			assert.Equal(t, []Category{{}}, r.Resolve(context.Background(), items))
			assert.Equal(t, []Category{{}}, r.Resolve(context.Background(), items), "같은 실행에서는 같은 값")
			assert.Len(t, tc.src.calls, 1, "같은 실행에서 다시 묻지 않는다")
			r.Save()
			assert.NoFileExists(t, r.cachePath)
		})
	}
}

// 정식 이름 → 짧은 이름 순으로 보고, 거래에 적힌 이름이 있으면 그것을 먼저 본다.
func TestResolve_ETFNameOrder(t *testing.T) {
	src := &fakeSource{data: map[string]moneyflow.Classification{
		"KBE":    {Symbol: "KBE", Name: "SS SPDR BLOOMBERG HIGH YIELD BOND", CorpName: "State Street SPDR S&P Bank ETF", Type: "etf"},
		"ODD":    {Symbol: "ODD", Name: "ISHARES MSCI INDIA", CorpName: "Odd Trust", Type: "etf"},
		"069500": {Symbol: "069500", Name: "KODEX 200", Type: "etf"},
		"WHAT":   {Symbol: "WHAT", Name: "WHATEVER FUND", Type: "etf"},
	}}
	items := []Item{{Code: "KBE", Currency: "USD"}, {Code: "ODD", Currency: "USD"},
		{Code: "069500", Name: "이름이 바뀐 펀드", Currency: "KRW"}, {Code: "WHAT", Currency: "USD"}}
	r := newResolver(t, src)
	assert.Equal(t, []Category{{"ETF", "금융"}, {"ETF", "인도주식"}, {"ETF", "한국주식"}, {"ETF", ""}},
		r.Resolve(context.Background(), items))

	// 캐시에는 분류 결과가 아니라 이름을 남긴다 — 규칙을 고치면 바로 반영된다.
	r.Save()
	raw, err := os.ReadFile(r.cachePath)
	require.NoError(t, err)
	assert.Contains(t, string(raw), "WHATEVER FUND")
	assert.NotContains(t, string(raw), "한국주식")
}

func TestResolve_SplitsIntoChunks(t *testing.T) {
	src := &fakeSource{data: map[string]moneyflow.Classification{}}
	items := make([]Item, moneyflow.MaxSymbols+1)
	for i := range items {
		items[i] = Item{Code: fmt.Sprintf("T%d", i), Currency: "USD"}
	}
	newResolver(t, src).Resolve(context.Background(), items)
	require.Len(t, src.calls, 2)
	assert.Len(t, src.calls[0], moneyflow.MaxSymbols)
	assert.Len(t, src.calls[1], 1)

	down := &fakeSource{err: errors.New("down")}
	newResolver(t, down).Resolve(context.Background(), items)
	assert.Len(t, down.calls, 1, "서버가 꺼져 있으면 첫 묶음에서 멈춘다")
}

// 형식이 어긋난 코드 하나가 묶음 전체를 400 으로 만들지 않게 빼고 묻는다.
func TestResolve_InvalidCodeIsNotSent(t *testing.T) {
	src := newSource()
	got := newResolver(t, src).Resolve(context.Background(), []Item{
		{Code: "BRK B", Currency: "USD"}, {Code: "ABCDEFGHIJKLMNOPQ", Currency: "USD"}, {Code: "AAPL", Currency: "USD"}})
	assert.Equal(t, []Category{{}, {}, {"Technology", "Consumer Electronics"}}, got)
	assert.Equal(t, [][]string{{"AAPL"}}, src.calls)
}

func TestResolve_Overrides(t *testing.T) {
	src := newSource()
	r := newResolver(t, src,
		Override{Code: "1489", Currency: "JPY", Sector: "ETF", Industry: "배당"},
		Override{Code: "AAPL", Currency: "USD", Sector: "내 분류"})

	got := r.Resolve(context.Background(), []Item{
		{Code: "1489", Currency: "JPY"}, {Code: "7203", Currency: "JPY"}, {Code: "AAPL", Currency: "USD"}})

	assert.Equal(t, []Category{{"ETF", "배당"}, {}, {"내 분류", ""}}, got)
	assert.Empty(t, src.calls, "설정에 있거나 지원하지 않는 통화는 묻지 않는다")
}

func TestNew_InvalidOverride(t *testing.T) {
	for name, o := range map[string]Override{
		"통화 없음":     {Code: "1489", Sector: "ETF", Industry: "배당"},
		"섹터 없음":     {Code: "1489", Currency: "JPY"},
		"없는 ETF 분류": {Code: "1489", Currency: "JPY", Sector: "ETF", Industry: "배당주"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := New(newSource(), []Override{o}, "")
			assert.Error(t, err)
		})
	}
}
