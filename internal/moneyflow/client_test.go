package moneyflow

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func serve(t *testing.T, code int, body string) (*Client, *http.Request) {
	t.Helper()
	got := &http.Request{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*got = *r
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL + "/"), got
}

func TestClassifications(t *testing.T) {
	c, req := serve(t, 200, `{"items":[
		{"symbol":"AAPL","name":"애플","corp_name":"Apple Inc.","country":"US","type":"stock","sector":"Technology","industry":"Consumer Electronics"},
		{"symbol":"DUK/A","name":"듀크","corp_name":"","country":"US","type":"etf","sector":"","industry":""}],"not_found":["XYZ"]}`)

	got, err := c.Classifications(context.Background(), []string{"AAPL", "DUK/A", "XYZ"})

	require.NoError(t, err)
	assert.Equal(t, "/api/v1/stock/classifications", req.URL.Path)
	assert.Equal(t, "AAPL,DUK/A,XYZ", req.URL.Query().Get("symbols"))
	assert.Equal(t, Classification{Symbol: "AAPL", Name: "애플", CorpName: "Apple Inc.", Type: "stock",
		Sector: "Technology", Industry: "Consumer Electronics"}, got["AAPL"])
	assert.False(t, got["AAPL"].IsETF())
	assert.True(t, got["DUK/A"].IsETF())
	assert.NotContains(t, got, "XYZ")
}

// 실패를 빈 결과로 돌려주면 호출부가 "없는 종목" 으로 여긴다 — 전부 에러여야 한다.
func TestClassifications_Errors(t *testing.T) {
	for name, tc := range map[string]struct {
		code int
		body string
	}{
		"서버 오류": {500, `{"error":{"code":"INTERNAL_ERROR"}}`},
		"호출 한도": {429, `{}`},
		"HTML":  {200, `<html></html>`},
		"옛 서버":  {200, `{"symbol":"classifications"}`},
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := serve(t, tc.code, tc.body)
			_, err := c.Classifications(context.Background(), []string{"AAPL"})
			assert.Error(t, err)
		})
	}

	_, err := New("http://127.0.0.1:1").Classifications(context.Background(), []string{"AAPL"})
	assert.Error(t, err, "서버 꺼짐")
}
