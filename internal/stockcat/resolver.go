// Package stockcat 는 거래 종목의 (섹터, 산업)을 정한다. 국내·미국 종목은 moneyflow API 에 묶음으로 묻고,
// moneyflow 에 없는 종목(일본 등)은 config.yaml 의 stock_categories 에 적은 값을 쓴다.
//
// 표기:
//   - 일반 종목 — moneyflow 값 그대로(국내 한글 업종, 미국 영문 섹터/산업)
//   - ETF       — 섹터="ETF", 산업=종목명을 OpenAI 로 분류한 etfclass taxonomy 카테고리
//
// 확정된 값만 캐시 파일에 남긴다. 조회 실패·없는 종목·빈 업종은 남기지 않아 다음 실행에 다시 묻는다.
package stockcat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/kenshin579/auto-trading-journal/internal/etfclass"
	"github.com/kenshin579/auto-trading-journal/internal/moneyflow"
)

// cacheVersion 은 캐시 스키마·ETF taxonomy 버전. 올리면 이전 항목은 없는 것으로 보고 다시 조회한다.
const cacheVersion = 1

// Item 은 분류를 물을 종목. 국내 종목의 Currency 는 "KRW" 다.
// Name 은 ETF 분류에 쓰는 이름이고, 비면 moneyflow 가 준 이름을 쓴다.
type Item struct {
	Code     string
	Name     string
	Currency string
}

// Category 는 종목의 섹터·산업. 모르면 빈 값이다.
type Category struct {
	Sector   string
	Industry string
}

// Override 는 설정 파일에 직접 적은 분류. moneyflow 값과 캐시보다 먼저 본다.
type Override struct {
	Code     string `yaml:"code"`
	Currency string `yaml:"currency"`
	Sector   string `yaml:"sector"`
	Industry string `yaml:"industry"`
}

// Source 는 종목 분류의 출처(moneyflow.Client). 없는 종목은 결과 맵에 키가 없다.
type Source interface {
	Classifications(ctx context.Context, symbols []string) (map[string]moneyflow.Classification, error)
}

type entry struct {
	Sector   string `json:"sector"`
	Industry string `json:"industry"`
	Version  int    `json:"v"`
}

type overrideKey struct{ code, currency string }

// Resolver 는 종목 분류기. 동시에 쓰지 않는다.
type Resolver struct {
	src         Source
	classifyETF etfclass.Classifier // nil 이면 ETF 산업은 빈 값
	overrides   map[overrideKey]Category
	cachePath   string
	cache       map[string]entry
	unresolved  map[string]Category // 이번 실행에서 확정하지 못한 종목 → 돌려줄 값. 다시 묻지 않는다
	warned      map[string]bool     // 종목마다 한 번만 경고한다
	dirty       bool
}

func New(src Source, classify etfclass.Classifier, overrides []Override, cachePath string) (*Resolver, error) {
	r := &Resolver{
		src: src, classifyETF: classify, cachePath: cachePath,
		overrides: map[overrideKey]Category{}, cache: map[string]entry{},
		unresolved: map[string]Category{}, warned: map[string]bool{},
	}
	for _, o := range overrides {
		if o.Code == "" || o.Currency == "" || o.Sector == "" {
			return nil, fmt.Errorf("stock_categories: code·currency·sector 는 필수다: %+v", o)
		}
		if o.Sector == etfclass.SectorETF && !slices.Contains(etfclass.Categories, o.Industry) {
			return nil, fmt.Errorf("stock_categories: %s 의 ETF 산업 %q 은 정해진 분류가 아니다(가능: %s)",
				o.Code, o.Industry, strings.Join(etfclass.Categories, ", "))
		}
		r.overrides[overrideKey{o.Code, o.Currency}] = Category{o.Sector, o.Industry}
	}
	r.loadCache()
	return r, nil
}

func (r *Resolver) loadCache() {
	data, err := os.ReadFile(r.cachePath)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("종목 분류 캐시를 읽지 못해 빈 캐시로 시작", "path", r.cachePath, "err", err)
		}
		return
	}
	var m map[string]entry
	if err := json.Unmarshal(data, &m); err != nil {
		slog.Warn("종목 분류 캐시를 해석하지 못해 빈 캐시로 시작", "path", r.cachePath, "err", err)
		return
	}
	for code, e := range m {
		if e.Version == cacheVersion {
			r.cache[code] = e
		}
	}
}

// moneyflow 가 받는 심볼 형식. 어긋난 코드가 하나라도 섞이면 묶음 전체가 400 이 된다.
const maxSymbolLen = 16

var symbolPattern = regexp.MustCompile(`^[A-Z0-9]+(?:[./-][A-Z0-9]+)*$`)

// supported 는 moneyflow 가 종목을 갖고 있는 통화인지(국내·미국).
func supported(currency string) bool { return currency == "KRW" || currency == "USD" }

// Resolve 는 items 와 같은 순서·같은 길이로 분류를 돌려준다. 모르는 종목은 빈 값이다.
func (r *Resolver) Resolve(ctx context.Context, items []Item) []Category {
	r.fetchMissing(ctx, items)
	out := make([]Category, len(items))
	for i, it := range items {
		out[i] = r.lookup(it)
	}
	return out
}

func (r *Resolver) lookup(it Item) Category {
	if c, ok := r.overrides[overrideKey{it.Code, it.Currency}]; ok {
		return c
	}
	if it.Code == "" {
		return Category{}
	}
	if !supported(it.Currency) {
		r.warnOnce(it, "moneyflow 에 없는 시장의 종목이라 섹터/산업을 비운다 — config.yaml 의 stock_categories 에 추가할 것")
		return Category{}
	}
	if e, ok := r.cache[it.Code]; ok {
		return Category{e.Sector, e.Industry}
	}
	return r.unresolved[it.Code]
}

// fetchMissing 은 캐시에 없는 종목을 묶어서 조회한다.
func (r *Resolver) fetchMissing(ctx context.Context, items []Item) {
	var missing []Item
	seen := map[string]bool{}
	for _, it := range items {
		if _, ok := r.overrides[overrideKey{it.Code, it.Currency}]; ok || it.Code == "" || !supported(it.Currency) || seen[it.Code] {
			continue
		}
		if _, ok := r.cache[it.Code]; ok {
			continue
		}
		if _, ok := r.unresolved[it.Code]; ok {
			continue
		}
		seen[it.Code] = true
		if len(it.Code) > maxSymbolLen || !symbolPattern.MatchString(it.Code) {
			r.warnOnce(it, "종목코드 형식이 아니라 섹터/산업을 비운다")
			r.unresolved[it.Code] = Category{}
			continue
		}
		missing = append(missing, it)
	}

	for len(missing) > 0 {
		chunk := missing[:min(len(missing), moneyflow.MaxSymbols)]
		symbols := make([]string, len(chunk))
		for i, it := range chunk {
			symbols[i] = it.Code
		}
		found, err := r.src.Classifications(ctx, symbols)
		if err != nil {
			// 서버가 꺼져 있으면 나머지 묶음도 같은 이유로 실패한다 — 여기서 멈추고 다음 실행에 다시 묻는다.
			slog.Warn("moneyflow 조회 실패 — 캐시에 없는 종목의 섹터/산업을 비운다(다음 실행에 재시도)",
				"종목수", len(missing), "err", err)
			for _, it := range missing {
				r.unresolved[it.Code] = Category{}
			}
			return
		}
		for _, it := range chunk {
			r.settle(it, found)
		}
		missing = missing[len(chunk):]
	}
}

// settle 은 조회 결과 하나를 확정한다. 값이 확정된 종목만 캐시에 넣는다.
func (r *Resolver) settle(it Item, found map[string]moneyflow.Classification) {
	info, ok := found[it.Code]
	if !ok {
		r.warnOnce(it, "moneyflow 에 없는 종목이라 섹터/산업을 비운다")
		r.unresolved[it.Code] = Category{}
		return
	}
	if !info.IsETF() {
		if info.Sector == "" {
			r.warnOnce(it, "moneyflow 에 업종이 아직 없어 비운다")
			r.unresolved[it.Code] = Category{}
			return
		}
		r.store(it.Code, Category{info.Sector, info.Industry})
		return
	}

	if r.classifyETF == nil { // OpenAI 키 미설정
		r.unresolved[it.Code] = Category{Sector: etfclass.SectorETF}
		return
	}
	name := it.Name
	for _, alt := range []string{info.CorpName, info.Name, it.Code} {
		if name == "" {
			name = alt
		}
	}
	category, err := r.classifyETF(name)
	if err != nil || category == "" {
		// ETF 인 것은 확실하니 섹터는 채운다. 캐시하면 산업이 영영 빈칸으로 굳으므로 남기지 않는다.
		slog.Warn("ETF 산업 분류 실패 — 산업을 비운다(다음 실행에 재시도)", "code", it.Code, "name", name, "err", err)
		r.unresolved[it.Code] = Category{Sector: etfclass.SectorETF}
		return
	}
	r.store(it.Code, Category{etfclass.SectorETF, category})
}

func (r *Resolver) store(code string, c Category) {
	r.cache[code] = entry{Sector: c.Sector, Industry: c.Industry, Version: cacheVersion}
	r.dirty = true
}

func (r *Resolver) warnOnce(it Item, msg string) {
	key := it.Code + "|" + it.Currency
	if r.warned[key] {
		return
	}
	r.warned[key] = true
	slog.Warn(msg, "code", it.Code, "currency", it.Currency, "name", it.Name)
}

// Save 는 새로 확정된 값이 있으면 캐시 파일을 쓴다.
func (r *Resolver) Save() {
	if !r.dirty {
		return
	}
	if err := r.saveCache(); err != nil {
		slog.Warn("종목 분류 캐시 저장 실패", "err", err)
		return
	}
	r.dirty = false
}

func (r *Resolver) saveCache() error {
	f, err := os.Create(r.cachePath)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(r.cache)
}
