# AGENTS.md

AI 코딩 도구(Claude Code, Antigravity, Codex 등)가 이 저장소에서 작업할 때 읽는 규칙이다. `CLAUDE.md`는 이 파일로 가는 심볼릭 링크이니 여기만 고친다.

> **이 파일에는 명령, 규칙, 어디를 볼지만 적는다.** 패키지 설명, 시트 컬럼, 처리 순서 같은 구현 상세와 바뀐 이력은 적지 않는다. 코드와 그 주석이 원본이고, 설치·설정·사용법은 `README.md` 에 있다.

## Project Overview

증권사(미래에셋·한국투자) 거래내역 CSV 를 읽어 구글 시트에 매매일지와 대시보드를 쓰는 로컬 CLI(`atj`). Go 로 만들었고 서버도 배포도 없다.

## 어디에 무엇이 있나

| 찾는 것 | 위치 |
|---|---|
| 실행 흐름 | `cmd/atj/main.go` |
| 거래 모델, 시트 행 변환, 중복 키 | `internal/model/` |
| 증권사별 CSV 파서 | `internal/parser/` |
| 종목명 → 종목코드 (KRX 마스터) | `internal/symbol/` |
| 섹터·산업 결정, moneyflow 조회, ETF 분류 규칙 | `internal/stockcat/`, `moneyflow/`, `etfclass/` |
| Google Sheets 호출과 재시도 | `internal/sheets/` |
| 시트 만들기·넣기·읽기·백필 | `internal/writer/` |
| 대시보드 | `internal/summary/` |
| 설정 | `config/config.yaml` (환경변수 `GOOGLE_SPREADSHEET_ID`, `SERVICE_ACCOUNT_PATH` 가 앞선다) |

## 명령

```bash
make dry                 # 드라이런 (시트에 쓰지 않는다)
make run                 # 시트에 쓴다
make backfill-sectors    # 이미 있는 행의 섹터·산업을 다시 채운다 (시트에 쓴다)
make test                # go test ./...
go test ./internal/parser/ -v
go run ./cmd/atj --dry-run --log-level DEBUG
```

## 규칙

### 시트에 쓸 때

- **모든 Sheets API 호출은 읽기도 `executeWithRetry` 를 거친다.** 쿼터가 읽기·쓰기 각각 분당 60회라, 재시도로 기다리는 시간의 합이 60초를 넘어야 한다(`retry_test.go` 가 지킨다). 호출은 차례로, 묶어서 한다.
- **읽기에 실패하면 멈춘다.** 일부 시트만 읽고 대시보드를 다시 쓰면 기존 내용을 잃는다. `ReadAllTrades` 는 실패를 건너뛰지 않고 오류로 돌려준다.
- **백필은 빈 값으로 덮지 않는다.** 조회 결과가 비면 시트의 값을 유지하고, 기존 값을 읽지 못한 시트는 건너뛴다. 사용자가 손으로 채운 값을 잃지 않게 한다.
- 섹터·산업 컬럼이 없는 옛 형식의 시트는 자동으로 바꾸지 않고 경고와 함께 건너뛴다.
- 중복은 (날짜, 구분, 종목명, 수량, 단가)로 가린다. 섹터·산업은 넣지 않는다.
- 대시보드의 차트 자료는 초기화 범위(`A1:Z`) 안에 둔다.

### 섹터와 산업

- **확정된 값만 캐시한다.** 조회 실패나 없는 종목을 캐시하면 빈칸이 굳고 백필로 시트까지 번진다.
- ETF 는 moneyflow 의 `type` 으로 가린다. 산업 문자열 `Asset Management` 로 가리면 BDC·자산운용사가 섞인다.
- ETF 종류는 `etfclass` 의 규칙 표로 정한다. **위에서부터 처음 걸리는 규칙이 이기므로 순서가 중요하다.** 짧은 낱말은 다른 낱말 안에 숨어 있을 수 있다("필수소비재" 안의 "수소"). 규칙을 고치면 `make backfill-sectors` 로 시트에 반영한다.
- 분류하지 못한 것은 비워 두고 경고한다. 기타나 다른 칸에 임의로 넣지 않는다.
- moneyflow 에 없는 종목은 `config.yaml` 의 `stock_categories` 에 적는다.
- moneyflow 응답 형식은 그 저장소의 `backend/internal/stock/classification.go` 와 함께 바꾼다.

### 새 증권사 파서

`internal/parser/` 에 `Parser` 를 구현하고 `registry.go` 에 등록한 뒤, 테스트와 `testdata/` CSV 를 함께 넣는다.

### Git

- `main` 에 직접 커밋하지 않는다. `feat/`·`fix/`·`chore/` 브랜치 → PR(`gh pr create`).
- 커밋은 한국어로 `[#이슈번호 또는 브랜치명] type: 설명`. 자세한 것은 `.github/git-commit-instructions.md`.
- 거래내역(`input/`)과 서비스 계정 키는 커밋하지 않는다.
