// Package etfclass 는 ETF 라벨링 계약(섹터 판별자 + 카테고리 taxonomy + 종목명 분류 규칙)을 소유한다.
// 값을 쓰는 쪽(internal/stockcat)과 읽는 쪽(internal/summary)이 같은 체계를 공유한다.
package etfclass

import (
	"regexp"
	"strings"
)

// Categories 는 모든 ETF 를 종목명으로 분류할 고정 taxonomy.
// 국내 시장/섹터 ETF 와 해외·테마 ETF 를 하나의 일관된 카테고리 체계로 통일한다. 읽기 전용.
var Categories = []string{
	// 지역/시장대표 (미국은 추종 지수 단위로 분리)
	"한국주식", "S&P500", "나스닥", "미국주식(기타)",
	"중국주식", "일본주식", "인도주식", "베트남주식", "글로벌주식",
	// 섹터/테마
	"반도체", "2차전지", "바이오·헬스케어", "AI·로봇", "신재생에너지", "원자력",
	"방위·우주항공", "자동차", "금융", "건설", "필수소비재", "IT·인터넷",
	// 자산군·전략
	"배당", "팩터·스타일", "리츠·부동산", "원자재", "채권", "통화·단기금리",
	// 기타
	"기타테마",
}

// SectorETF 는 ETF/펀드로 판별된 종목의 섹터 값. stockcat 이 쓰고 summary 가 읽는
// 패키지 간 계약이라 리터럴 대신 이 상수를 쓴다(한쪽만 바뀌면 지수 집계가 조용히 0 이 된다).
//
// 이 값은 거래 시트에 문자열로 영속화된다. 바꾸면 기존 시트가 전부 무효가 되므로 다시 백필해야 한다.
const SectorETF = "ETF"

// rules 는 종목명(대문자) → 카테고리 규칙. 위에서부터 보고 처음 걸리는 것을 쓴다 — 순서가 곧 규칙이다.
//
//  1. 운용 방식(커버드콜·배당·레버리지·혼합·팩터)이 먼저다. 이름에 지수가 들어가도 그 지수를 그대로
//     따라가지 않으므로 시장대표 지수로 세면 안 된다.
//  2. 채권·금리 다음에 섹터·테마, 그다음이 지수·지역이다. "미국반도체" 는 미국이 아니라 반도체다.
//  3. 지수·지역은 이름에 지수나 지역이 분명히 있을 때만 건다. 여기 잘못 들어가면 대시보드의 지수 비중이 부풀려진다.
var rules = []struct {
	category string
	pattern  *regexp.Regexp
}{
	// 운용 방식
	{"배당", regexp.MustCompile(`커버드콜|%프리미엄|타겟프리미엄|프리미엄인컴|인컴프리미엄|COVERED CALL|BUYWRITE|PREMIUM INCOME|ENHANCED .*INCOME|OPTION INCOME|HIGH INCOME|BUFFER|YIELDMAX`)},
	{"배당", regexp.MustCompile(`배당|우선주|DIVIDEND|PREFERRED`)},
	{"기타테마", regexp.MustCompile(`레버리지|인버스|곱버스|(^|[^A-Z0-9])-?[123](\.[0-9]+)?X([^A-Z0-9]|$)|\bBULL\b|\bBEAR\b|INVERSE|LEVERAGED|ULTRAPRO|PROSHARES (ULTRA|SHORT)`)},
	{"기타테마", regexp.MustCompile(`TDF|TRF|혼합|자산배분|멀티에셋|ALLOCATION|TARGET DATE`)},
	{"팩터·스타일", regexp.MustCompile(`성장주|성장기업|가치|밸류|퀄리티|모멘텀|저변동|로우볼|동일가중|중소형|멀티팩터|\bGROWTH\b|\bVALUE\b|\bQUALITY\b|MOMENTUM|LOW VOL|MIN(IMUM)? VOL|EQUAL[- ]WEIGHT|HIGH BETA|\bFACTOR\b|MOAT|CASH COWS`)},

	// 채권·현금
	{"채권", regexp.MustCompile(`채권|국채|국공채|국고채|통안|회사채|은행채|금융채|특수채|공사채|물가채|전단채|여전채|크레딧|하이일드|\bBONDS?\b|TREASURY|AGGREGATE|HIGH YIELD|\bTIPS\b|FIXED INCOME|FLOATING RATE|MUNICIPAL|SENIOR LOAN|\bCLO\b|\bMBS\b|CORPORATE|ULTRA[- ]SHORT|SHORT[- ](TERM|DURATION|MATURITY)|T-BILL`)},
	{"통화·단기금리", regexp.MustCompile(`금리|KOFR|SOFR|머니마켓|MMF|단기자금|달러선물|달러인덱스|엔선물|엔화|유로선물|위안화|US DOLLAR|CURRENCY|MONEY MARKET`)},

	// 섹터·테마
	// "필수소비재" 안에 "수소" 가 들어 있어 신재생에너지보다 먼저 본다.
	{"필수소비재", regexp.MustCompile(`필수소비재|생활소비재|음식료|푸드|CONSUMER STAPLES`)},
	{"바이오·헬스케어", regexp.MustCompile(`바이오|헬스케어|제약|의료|메디컬|신약|비만|BIOTECH|HEALTH ?CARE|PHARMA|GENOMIC|MEDICAL|GLP-1`)},
	{"반도체", regexp.MustCompile(`반도체|HBM|파운드리|SEMICONDUCTOR`)},
	{"방위·우주항공", regexp.MustCompile(`방산|방위|우주|항공|드론|AEROSPACE|\bDEFENSE\b|\bSPACE\b|\bDRONE`)},
	{"원자력", regexp.MustCompile(`원자력|원전|SMR|우라늄|NUCLEAR|URANIUM`)},
	{"2차전지", regexp.MustCompile(`2차전지|이차전지|배터리|리튬|BATTERY|LITHIUM`)},
	{"신재생에너지", regexp.MustCompile(`신재생|재생에너지|태양광|풍력|수소|친환경|탄소|CLEAN ENERGY|RENEWABLE|SOLAR|HYDROGEN`)},
	{"자동차", regexp.MustCompile(`자동차|전기차|자율주행|모빌리티|테슬라|ELECTRIC VEHICLE|SELF-DRIVING|AUTONOMOUS`)},
	{"AI·로봇", regexp.MustCompile(`인공지능|로봇|로보틱스|휴머노이드|ARTIFICIAL INTELLIGENCE|ROBOT|(^|[^A-Z])AI([^A-Z]|$)`)},
	{"금융", regexp.MustCompile(`은행|증권|보험|금융|핀테크|FINANCIAL|\bBANKS?\b|BANKING|INSURANCE|BROKER|FINTECH`)},
	{"건설", regexp.MustCompile(`건설|HOMEBUILDERS|HOME CONSTRUCTION`)},
	{"리츠·부동산", regexp.MustCompile(`리츠|부동산|\bREITS?\b|REAL ESTATE`)},
	{"IT·인터넷", regexp.MustCompile(`빅테크|테크TOP|테크놀로지|네트워크|인터넷|소프트웨어|클라우드|사이버|플랫폼|데이터센터|이커머스|INTERNET|SOFTWARE|CYBER|CLOUD|TECHNOLOGY|COMMUNICATION|\bTECH\b|(^|[^A-Z])IT([^A-Z]|$)`)},
	// 채굴·정유·소재처럼 원자재 이름이 들어가도 기업 주식에 투자하는 것은 원자재가 아니다.
	{"기타테마", regexp.MustCompile(`MINERS|MINING|희토류|전략자원|생산기업|RARE EARTH|EXPLORATION|OIL SERVICES|SELECT SECTOR|\bENERGY\b|UTILITIES|MATERIALS|INDUSTRIALS|CONSUMER DISCRETIONARY|에너지|전력|가스인프라|철강|소재|화학|산업재|중공업|조선|기계|운송|유틸리티|경기소비재|화장품|뷰티|여행|레저|게임|엔터|미디어|콘텐츠|K-?POP|럭셔리|그룹|지주|비트코인|BITCOIN|\bETHER|LEISURE|AIRLINE|체인`)},
	{"리츠·부동산", regexp.MustCompile(`인프라|INFRASTRUCTURE`)},
	{"원자재", regexp.MustCompile(`금현물|금선물|금액티브|국제금|골드|은선물|은현물|은액티브|실버|원유|WTI|천연가스|구리|농산물|팔라듐|백금|플래티넘|옥수수|콩선물|원자재|\bGOLD\b|\bSILVER\b|PLATINUM|PALLADIUM|\bCOPPER\b|\bOIL\b|COMMODITY|NATURAL GAS|AGRICULTURE`)},
	{"기타테마", regexp.MustCompile(`TOP ?[0-9]+|MAGNIFICENT|매그니피센트|포커스|INNOVATION|양자컴퓨팅|QUANTUM`)},

	// 지수·지역
	{"S&P500", regexp.MustCompile(`S&P ?500`)},
	{"미국주식(기타)", regexp.MustCompile(`나스닥넥스트|NEXT GEN`)},
	{"나스닥", regexp.MustCompile(`나스닥|NASDAQ[- ]?100|NASDAQ COMPOSITE|\bQQQ\b`)},
	{"중국주식", regexp.MustCompile(`중국|차이나|홍콩|항셍|심천|\bCHINA\b|HONG KONG|HANG SENG`)},
	{"일본주식", regexp.MustCompile(`일본|니케이|닛케이|TOPIX|\bJAPAN\b|NIKKEI`)},
	{"베트남주식", regexp.MustCompile(`베트남|VIETNAM`)},
	{"글로벌주식", regexp.MustCompile(`인도네시아|토탈월드|선진국|신흥국|이머징|유럽|유로|독일|영국|대만|브라질|멕시코|라틴|\bWORLD\b|INTERNATIONAL|EMERGING|DEVELOPED|\bEAFE\b|\bEUROPE|\bACWI\b|EX[- ]US|TAIWAN|BRAZIL|MEXICO`)},
	{"인도주식", regexp.MustCompile(`인도|니프티|NIFTY|\bINDIA\b`)},
	{"한국주식", regexp.MustCompile(`코스피|코스닥|KOSPI|KOSDAQ|KRX ?[13]00|KTOP|\bKOREA\b|(^|[^0-9])200($|[^0-9])`)},
	{"미국주식(기타)", regexp.MustCompile(`러셀|다우존스|RUSSELL|DOW JONES|TOTAL (U\.?S\.? )?STOCK|MSCI USA|S&P (MID|SMALL)|(LARGE|MID|SMALL|MEGA)[- ]?CAP|BROAD MARKET|EXTENDED MARKET`)},

	{"글로벌주식", regexp.MustCompile(`\bMSCI\b`)}, // 한국·미국이 아닌 나라별 펀드

	// 여기까지 왔으면 지수 이름이 없는 종목 선택형 펀드다.
	{"기타테마", regexp.MustCompile(`글로벌|액티브|\bACTIVE\b`)},
}

// Classify 는 ETF 종목명(한글·영문)의 카테고리를 정한다. 어느 규칙에도 안 걸리면 "" 이다 —
// 모르는 것을 기타테마로 넣으면 지수 ETF 가 빠져도 알 수 없으므로 호출부가 알리게 한다.
func Classify(name string) string {
	// "테슬라밸류체인" 의 "밸류" 는 가치주가 아니다.
	name = strings.ReplaceAll(strings.ToUpper(name), "밸류체인", "체인")
	for _, r := range rules {
		if r.pattern.MatchString(name) {
			return r.category
		}
	}
	return ""
}
