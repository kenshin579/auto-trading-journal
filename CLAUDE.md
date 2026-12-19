# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

Auto Trading Journal은 증권사별 CSV 파일을 파싱하여 구글 시트에 자동으로 매매일지를 작성하는 애플리케이션입니다. 국내/해외 주식을 지원하며, 증권사별 CSV 형식을 자동 감지합니다.

> **구현 언어: Go.** (Python 원본에서 1:1 포팅 후 Python 코드는 제거됨. 이력은 git `feature/go-porting` 브랜치 참조.) CSV는 CP949/UTF-8 모두 Go가 네이티브로 처리합니다(iconv 사전변환 불필요).

## Quick Start Commands (Go)

```bash
# 실행 (config/config.yaml + env GOOGLE_SPREADSHEET_ID / SERVICE_ACCOUNT_PATH 필요)
make run                 # = go run ./cmd/atj --log-level INFO
make dry                 # 드라이런 (시트 미반영)
make backfill-sectors    # 기존 국내 시트 행의 섹터/산업 열 일괄 채움(1회용)
go run ./cmd/atj --dry-run --log-level DEBUG

# 빌드 / 테스트
make build               # → ./atj 바이너리
make test                # = go test ./...
go test ./internal/parser/ -v
```

CLI 플래그: `--dry-run`, `--log-level DEBUG|INFO|WARNING|ERROR`.

## Architecture Overview

### Go 패키지 구조 (현재 메인)

```
cmd/atj/main.go              - 진입점 + 오케스트레이션 (StockDataProcessor 대응)
internal/
├── config   - config.yaml + env(GOOGLE_SPREADSHEET_ID / SERVICE_ACCOUNT_PATH) 로드
├── model    - Trade struct + 행 변환 + 중복키 (DupKey)
├── parser   - Parser 인터페이스 + registry(DetectParser) + mirae/hankook
│             (readCSVRows 가 CP949/UTF-8 네이티브 디코딩)
├── symbol   - KRX .mst → 종목코드 (fwf + cp949, 7일 캐시)
├── etfclass - ETF 라벨링 계약(섹터 판별자 + 고정 taxonomy + OpenAI 분류기). 국내/해외 공용
├── moneyflow - moneyflow API 클라이언트 (종목 분류 묶음 조회)
├── stockcat - 거래행 섹터/산업 결정 (설정에 적은 값 → 캐시 → moneyflow, ETF 산업은 OpenAI)
├── sector   - OpenAI 섹터 분류 (go-openai, JSON 캐시) — 요약 "섹터별 투자비중"용 (stockcat 과 별개)
├── sheets   - Google Sheets v4 래퍼 (값/포맷/색상/필터/차트 + 레이트리밋 재시도)
├── writer   - 시트 생성/중복필터/삽입 + ReadAllTrades
└── summary  - 단일 "대시보드" 시트 (요약/지표/인사이트/추이/차트)
```

### Data Processing Pipeline

1. **CSV 스캔**: `input/{증권사명}/` 하위 CSV 파일 탐색 (`sample/` 제외)
2. **파서 감지**: CSV 헤더를 읽어 파서 자동 선택
3. **파싱**: 증권사 형식에 맞춰 Trade 객체 리스트 생성
4. **종목코드 보강**: 국내 거래 중 종목코드가 빈 항목을 KRX 마스터에서 조회해 채움
4b. **섹터/산업 보강** (`internal/stockcat`): 국내·미국 종목은 moneyflow API 에 묻고, 거기 없는 종목(일본 등)은 `config.yaml` 의 `stock_categories` 값을 쓴다. ETF 는 섹터="ETF", 산업=종목명을 OpenAI 로 분류한 카테고리(`internal/etfclass`)
5. **시트 확인**: 시트가 없으면 자동 생성 + 헤더 삽입
6. **중복 필터**: 기존 시트 데이터와 비교하여 중복 제거
7. **데이터 삽입**: 신규 거래 일괄 삽입 + 숫자/통화 포맷 적용 (거래 시트 날짜별 배경색은 현재 미적용)
8. **대시보드 갱신**: 단일 "대시보드" 시트 초기화 후 재작성 (포트폴리오/월별/종목별/투자지표/인사이트/추이 + 차트)

### Key Data Model

**Trade** (Go struct, `internal/model/trade.go`):
- 18개 필드: Date, TradeType, StockName, StockCode, Quantity, Price, Amount, Currency, ExchangeRate, AmountKRW, Fee, Tax, Profit, ProfitKRW, ProfitRate, Account, Sector, Industry
- `ToDomesticRow()`: 국내 12컬럼 (일자, 구분, 종목코드, 종목명, **섹터, 산업**, 수량, 단가, 금액, 수수료, 손익금액, 수익률)
- `ToForeignRow()`: 해외 17컬럼 (종목명 뒤 **섹터, 산업** — `internal/stockcat` 이 채우며, ETF 는 국내·해외 모두 섹터="ETF" + taxonomy 산업이다)
- `DuplicateKey()`: (Date, TradeType, StockName, Quantity, Price) 로 만든 `DupKey`

### Package Responsibilities

**internal/model** (`trade.go`):
- `Trade` struct (Sector/Industry 포함) + `ToDomesticRow`(12컬럼)/`ToForeignRow`(17컬럼)/`ToSheetRow` + `DuplicateKey`(DupKey; 섹터/산업 미포함)

**internal/stockcat** · **internal/moneyflow** — 거래행 섹터/산업. 고칠 때 지킬 것:
- **확정된 값만 캐시한다.** 조회 실패·없는 종목·ETF 분류 실패를 캐시하면 빈칸이 굳고 `make backfill-sectors` 로 시트까지 번진다.
- ETF 는 moneyflow 의 `type` 으로 가린다. 산업 문자열 `Asset Management` 로 가리면 BDC(MAIN 등)·자산운용사(BN)가 ETF 로 들어간다.
- ETF taxonomy 를 바꾸면 `cacheVersion` 을 올린다(이전 캐시를 버리고 다시 묻는다).
- 응답 형식은 moneyflow 저장소의 `backend/internal/stock/classification.go` 와 함께 바꾼다.

**internal/parser** (`parser.go`, `mirae.go`, `hankook.go`, `registry.go`):
- `Parser` 인터페이스(Name/CanParse/Parse), `DetectParser`(헤더 기반 자동 선택, 순서 Mirae국내→Mirae해외→Hankook)
- `MiraeDomestic`(헤더 `일자,종목명,기간 중 매수`, 서브헤더 스킵), `MiraeForeign`(`매매일,통화,종목번호`), `HankookDomestic`(`매매일자,종목코드,매입단가`)
- `readCSVRows`: CP949/UTF-8 네이티브 디코딩 + 천단위/쌍따옴표 처리

**internal/symbol** (`resolver.go`):
- KRX 공개 마스터(`kospi/kosdaq_code.mst.zip`) 다운로드/cp949/fwf 파싱, `~/.cache/auto-trading-journal` 7일 캐시
- `Resolver.Resolve`: 종목명→단축코드(lazy, 무인증·오프라인). 국내 CSV 코드 보강용

**internal/sheets** (`client.go`, `format.go`, `chart.go`):
- Google Sheets API v4 래퍼(서비스계정 인증), 값 I/O, 포맷/색상/필터/차트, 레이트리밋 재시도(`executeWithRetry`)
- ⚠️ **모든** API 호출(읽기 `Spreadsheets.Get`/`Values.Get`, 쓰기 `values.update`/`batchUpdate`)은
  `executeWithRetry` 를 거쳐야 한다. Sheets 쿼터는 **읽기/쓰기 각각 분당 60회(프로젝트·사용자 단위)** 이고
  버킷이 비면 최대 60초를 기다려야 회복되므로, 재시도 누적 대기가 60초를 넘도록 `maxRetries=6`
  (1+2+4+8+16+32≈63초)으로 잡혀 있다(`retry_test.go` 의 `TestRetryWaitBudgetCoversQuotaWindow` 가 이 불변식을 지킨다).
- `NewWithEndpoint` 는 테스트용 fake 서버(httptest)를 향하는 무인증 클라이언트다.

**internal/writer** (`writer.go`, `headers.go`, `reader.go`, `backfill.go`):
- `EnsureSheetExists`, `GetExistingKeys`(중복키), `InsertTrades`(포맷 적용), `ReadAllTrades`(대시보드 입력), 국내/해외 헤더 상수
- `BackfillSectors` 는 **조회 결과가 비면 시트의 기존 섹터/산업을 유지한다**(빈 값으로 덮지 않는다).
  그래서 쓰기 전에 쓸 범위(국내 `E2:F`, 해외 `F2:G`)를 그대로 한 번 읽는다 — 시트당 읽기 3회.
  키 미설정·일시 실패로 열이 지워지면 사용자가 손으로 채운 값까지 잃기 때문이다. 기존 값 읽기가
  실패하면 그 시트는 **스킵**한다(모르는 채로 쓰면 덮어버린다). 유지한 행은 경고 로그로 남는다 —
  옛 스키마 값이 남아 대시보드 지수 분류가 틀어질 수 있으므로 키를 갖춰 재실행할 신호다.
- 백필은 끝에 **요약 한 줄**(갱신시트/스킵시트/기존값유지행)을 남긴다. 전부 갱신되면 `Info`,
  스킵·유지 행이 있거나 에러로 멈췄으면 `Error` — 4~6분짜리 긴 로그 끝에서 레벨로 구분한다.
  스킵이 있어도 **에러를 반환하지 않는다**(일부만 갱신된 것도 유효한 상태). 구포맷·비매매일지
  시트 스킵은 정상이므로 스킵 수에 세지 않는다.
- `ReadAllTrades` 는 읽기 쿼터를 아끼기 위해 **시트당 그리드 조회 1회**(`A1:Q10000`, 헤더=1행)만 쓴다.
  또한 조회 실패를 스킵하지 않고 **에러로 전파**한다 — 일부 시트만 실패한 채 진행하면 대시보드가
  부분 데이터로 통째로 재작성되어 기존 내용을 잃는다.

**internal/summary** (`summary.go`, `sections.go`, `insights.go`, `index_weight.go`, `country_sector.go`, `formats.go`, `charts.go`):
- 단일 "대시보드" 시트 생성: 포트폴리오/월별 요약 + 투자지표 + **지수 vs 나머지 투자** +
  매매인사이트/월별추이/나라별 섹터비중/종목별 현황 + basic/pie 차트. 매 실행 초기화 후 재작성
- `index_weight.go`: ETF 카테고리를 지수(S&P500/나스닥/한국/기타지역)와 나머지(개별종목/테마·섹터/
  배당·전략/채권·금)로 매핑해 **누적 매수금액**과 **보유 원금** 두 기준으로 집계. 차트 데이터는
  `Y:Z`(초기화 범위 `A1:Z` 안이어야 한다)
- 보유원금 = 잔여수량 × 전 기간 평균매수단가(**시세가 아니다**). 매수가 매도보다 앞선 종목은
  정확하고, 매도 후 재매수한 종목은 실제 취득원가와 차이가 날 수 있다.
  이 주의사항은 표 제목 바로 아래 **안내행으로 시트에도 적힌다**(표는 제목행/안내행/컬럼헤더
  3줄로 시작하고 데이터는 `startRow+3` 부터 — 숫자 포맷 범위도 여기에 맞춰야 한다)
- taxonomy 밖 값이나 섹터가 빈 거래는 **미분류**로 따로 표시한다(임의로 다른 칸에 넣지 않는다).
  미분류 종목명과 `매도수량 > 매수수량` 종목은 실행 로그에 경고로 남는다

**internal/sector** (`classifier.go`):
- OpenAI(go-openai) 섹터 분류 + JSON 캐시(`config/sector_cache.json`). `STOCK_DATA_OPENAI_API_KEY` 있을 때만 활성

**internal/config** (`config.go`):
- `config.yaml` + env(`GOOGLE_SPREADSHEET_ID`, `SERVICE_ACCOUNT_PATH`, `STOCK_DATA_OPENAI_API_KEY`) 로드

## Configuration

### Required Files

**config/config.yaml**:
```yaml
google_sheets:
  spreadsheet_id: YOUR_SPREADSHEET_ID
  service_account_path: /path/to/service_account_key.json

logging:
  level: INFO
```

**Environment Variables** (optional override):
- `GOOGLE_SPREADSHEET_ID`: 스프레드시트 ID
- `SERVICE_ACCOUNT_PATH`: 서비스 계정 키 파일 경로
- `STOCK_DATA_OPENAI_API_KEY`: OpenAI 키(국내·해외 ETF 산업 분류 + 대시보드 섹터 분류). 없으면 해당 기능 비활성(ETF 는 섹터="ETF", 산업=공란)

**종목 섹터/산업** (`config.yaml`):
- `moneyflow.base_url`: 종목 분류를 묻는 서버. 생략하면 운영 주소
- `stock_categories`: moneyflow 에 없는 종목의 섹터/산업(`code`, `currency`, `sector`, `industry`). ETF 의 `industry` 는 `etfclass.Categories` 중 하나여야 하고, 아니면 시작할 때 오류로 멈춘다

### Google Sheets Setup

1. Google Cloud Console에서 서비스 계정 생성
2. Google Sheets API 활성화
3. JSON 키 파일 다운로드
4. 대상 스프레드시트에 서비스 계정 이메일 편집자 권한 부여

### Sheet Structure

하나의 Google Spreadsheet 내에 모든 시트가 탭으로 존재:
```
[미래에셋증권_국내계좌] [미래에셋증권_해외계좌] [한국투자증권_국내계좌] [요약_월별] [요약_종목별]
```

시트 이름 = `{증권사 폴더명}_{CSV 파일명(확장자 제외)}`

### 시트 컬럼 구조 (섹터/산업 포함)

국내계좌 시트는 **12컬럼**: 일자, 구분, 종목코드, 종목명, **섹터, 산업**, 수량, 단가, 금액,
수수료, 손익금액, 수익률(%). 해외계좌 시트는 **17컬럼**(종목명 뒤 섹터=F/산업=G, 미국 종목은 영문).
- 종목코드: CSV에 없으면 KRX 마스터(`internal/symbol`)에서 조회.
- 섹터/산업: `internal/stockcat` 이 채운다(위 4b). moneyflow 에도 설정에도 없는 종목은 공란.

**기존 시트 마이그레이션**: 섹터/산업(또는 종목코드) 컬럼 도입 이전 포맷(10/15/9컬럼) 시트는
헤더 불일치로 **경고 로그와 함께 스킵**됩니다(자동 변환 안 함). 시트를 삭제 후 재실행하거나
종목명 뒤에 `섹터`,`산업` 컬럼을 수동 삽입하세요.

## Input File Format

CSV 파일을 `input/{증권사명}/` 디렉토리에 배치:
```
input/
├── 미래에셋증권/
│   ├── 국내계좌.csv
│   └── 해외계좌.csv
├── 한국투자증권/
│   └── 국내계좌.csv
└── sample/          ← 처리 제외
```

## Git Branch Policy

**NEVER commit directly to main/master branch.** Always use feature branches.

1. **Create feature branch before making changes**:
   ```bash
   git checkout main && git pull origin main
   git checkout -b feature/{issue-number}-{feature-name}
   ```

2. **Branch naming conventions**:
   - `feature/{issue-number}-{name}` or `feat/{name}` - New features
   - `fix/{issue-number}-{name}` or `fix/{name}` - Bug fixes
   - `chore/{name}` - Maintenance tasks

3. **After completing work, create PR via `gh` CLI** (not GitHub MCP):
   ```bash
   gh pr create --assignee kenshin579 --title "type: 작업 요약" --body "$(cat <<'EOF'
   ## Summary
   - 변경 사항

   ## Test plan
   - [ ] 테스트 항목
   EOF
   )"
   ```

## Important Implementation Notes

### 실행 흐름 (cmd/atj)
- `context.Context` 를 모든 Sheets 호출에 전달. Sheets 작업은 순차 + 배치(레이트리밋 최소화)
- 진입점: `cmd/atj/main.go` → scan → 파일별 처리(파서감지/파싱/코드보강/중복필터/삽입) → 대시보드 갱신
- `STOCK_DATA_OPENAI_API_KEY` 설정 시에만 섹터 분류 활성

### Duplicate Detection
`(date, trade_type, stock_name, quantity, price)` 5-tuple로 중복 판별

### Color Coding
거래 시트의 날짜별 8색 배경 팔레트는 제거됨(현재 미적용). 배경색은 "대시보드" 시트의
헤더 행에만 적용된다(`summary` 패키지).

### Adding a New Broker Parser

1. `internal/parser/` 에 새 파서 파일 생성
2. `Parser` 인터페이스(`Name`/`CanParse`/`Parse`) 구현
3. `internal/parser/registry.go` 의 `registry` 슬라이스에 등록
4. `internal/parser/{broker}_test.go` 테스트 + 루트 `testdata/` CSV 픽스처 추가
5. `make test` 로 전체 통과 확인

### Text Encoding (Korean Content)

**Encoding Standard**: All files MUST be UTF-8 encoded (한글 콘텐츠 필수)

1. **Verify encoding after file creation**:
   ```bash
   file -I path/to/file.md
   ```

2. **If encoding is broken (charset=binary)**:
   ```bash
   cat > file.md << 'EOF'
   한글 내용...
   EOF
   ```

## Troubleshooting

### "파서 감지 실패"
CSV 헤더가 지원되는 형식과 일치하지 않음. `--log-level DEBUG`로 헤더 확인.

### "시트를 찾을 수 없습니다"
서비스 계정에 스프레드시트 편집 권한이 있는지 확인.

### Duplicate trades keep inserting
(date, trade_type, stock_name, quantity, price) 5개 필드의 정확한 일치 여부 확인.

### Service account authentication errors
1. `config/config.yaml`의 JSON 키 파일 경로 확인
2. 서비스 계정 이메일에 편집자 권한 부여 확인
3. Google Cloud Console에서 Sheets API 활성화 확인

### 섹터/산업이 빈 거래가 있다
빈칸인 채 시트에 들어간 거래는 다음 실행이 다시 채우지 않는다(중복 거래로 건너뛴다). 원인을 고친 뒤 `make backfill-sectors` 를 실행한다.
실행 로그의 경고로 원인을 가른다.
- `moneyflow 조회 실패`: 서버가 꺼졌거나 주소가 틀렸다
- `moneyflow 에 없는 시장의 종목`·`moneyflow 에 없는 종목`: `config.yaml` 의 `stock_categories` 에 추가한다
- `moneyflow 에 업종이 아직 없어`: moneyflow 가 수집하면 채워진다
- ETF 의 산업만 비었다: `STOCK_DATA_OPENAI_API_KEY` 가 없거나 분류가 실패했다

### 대시보드 "지수 vs 나머지" 에 미분류가 크게 잡힌다
분류가 빠진 금액이다. 실행 로그의 `지수 분류 미분류 종목` 경고에 상위 종목명과 금액이 찍힌다.
거래 시트의 섹터나 ETF 산업이 빈 종목이다 — 위 "섹터/산업이 빈 거래가 있다" 를 본다.
