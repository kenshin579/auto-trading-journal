// Package moneyflow 는 moneyflow 서버의 공개 API 클라이언트다(종목 분류 묶음 조회).
package moneyflow

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// MaxSymbols 는 한 번에 물을 수 있는 종목 수. moneyflow 의 stock.MaxClassificationSymbols 와 같은 값이다.
const MaxSymbols = 100

const requestTimeout = 20 * time.Second

// Classification 은 종목 하나의 분류. 업종·산업은 국내가 KIS 한글, 미국이 FMP 영문이다.
type Classification struct {
	Symbol   string `json:"symbol"`
	Name     string `json:"name"`
	CorpName string `json:"corp_name"` // 정식 영문 이름(미국만, 모르면 "")
	Type     string `json:"type"`      // stock | etf | reit
	Sector   string `json:"sector"`
	Industry string `json:"industry"`
}

// IsETF 는 종목이 ETF 인지. ETF 는 Sector 가 대개 비어 있어 이것으로 가린다.
func (c Classification) IsETF() bool { return c.Type == "etf" }

type Client struct {
	baseURL string
	http    *http.Client
}

func New(baseURL string) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), http: &http.Client{Timeout: requestTimeout}}
}

// Classifications 는 종목들의 분류를 symbol→분류 맵으로 돌려준다. moneyflow 에 없는 종목은 키가 없다.
// symbols 는 MaxSymbols 개까지다(나누는 것은 호출부 몫).
func (c *Client) Classifications(ctx context.Context, symbols []string) (map[string]Classification, error) {
	u := c.baseURL + "/api/v1/stock/classifications?symbols=" + url.QueryEscape(strings.Join(symbols, ","))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("moneyflow 분류 조회: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return nil, fmt.Errorf("moneyflow 분류 조회: HTTP %d: %s", resp.StatusCode, body)
	}
	// Items 가 없는 응답(다른 주소, 이 API 가 없는 옛 서버)을 "전부 없는 종목" 으로 읽지 않는다.
	var body struct {
		Items *[]Classification `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("moneyflow 분류 응답 해석: %w", err)
	}
	if body.Items == nil {
		return nil, fmt.Errorf("moneyflow 분류 응답에 items 가 없다(%s)", c.baseURL)
	}
	out := make(map[string]Classification, len(*body.Items))
	for _, it := range *body.Items {
		out[it.Symbol] = it
	}
	return out, nil
}
