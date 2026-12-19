package etfclass

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestClassify(t *testing.T) {
	for category, names := range map[string][]string{
		// 지수·지역
		"S&P500":   {"TIGER 미국S&P500", "KODEX 미국S&P500선물(H)", "Vanguard S&P 500 ETF", "SS SPDR PORTFOLIO S&P 500"},
		"나스닥":      {"KODEX 미국나스닥100", "INVESCO NASDAQ 100", "Invesco QQQ Trust"},
		"한국주식":     {"KODEX 200", "KIWOOM 200TR", "KODEX 코스닥150", "TIGER MSCI Korea TR", "iShares MSCI South Korea ETF"},
		"미국주식(기타)": {"TIGER 미국다우존스30", "Vanguard Total Stock Market ETF", "iShares Core S&P Total U.S. Stock Market ETF", "iShares Russell 2000 ETF", "SPDR Dow Jones Industrial Average ETF Trust"},
		"중국주식":     {"TIGER 차이나항셍테크", "iShares China Large-Cap ETF"},
		"일본주식":     {"TIGER 일본니케이225", "iShares MSCI Japan ETF"},
		"인도주식":     {"KODEX 인도Nifty50", "ISHARES MSCI INDIA"},
		"베트남주식":    {"ACE 베트남VN30(합성)", "VanEck Vietnam ETF"},
		"글로벌주식":    {"TIGER 토탈월드스탁액티브", "Vanguard Total International Stock ETF", "ACE 인도네시아MSCI(합성)", "iShares MSCI United Kingdom ETF"},

		// 섹터·테마는 지역이나 지수 이름보다 먼저다
		"반도체":      {"KODEX 미국반도체", "TIGER 미국필라델피아반도체나스닥", "SOL AI반도체소부장", "ISHARES SEMICONDUCTOR"},
		"2차전지":     {"TIGER 2차전지TOP10", "Global X Lithium & Battery Tech ETF"},
		"바이오·헬스케어": {"KODEX 미국나스닥바이오", "ROUNDHILL GLP-1 & WEIGHT LOSS", "Health Care Select Sector SPDR Fund"},
		"AI·로봇":    {"KODEX AI전력핵심설비", "KODEX 차이나휴머노이드로봇", "GLOBAL X ROBOTICS & ARTIFICIAL INTELLIGENCE"},
		"신재생에너지":   {"KoAct 수소전력ESS인프라액티브", "Invesco Solar ETF"},
		"원자력":      {"RISE 글로벌원자력", "Sprott Uranium Miners ETF"},
		"방위·우주항공":  {"PLUS K방산", "TIME 글로벌우주테크&방산액티브", "GLOBAL X DEFENSE TECH"},
		"자동차":      {"KODEX 자동차", "TIGER 차이나전기차SOLACTIVE"},
		"금융":       {"KODEX 은행", "Financial Select Sector SPDR Fund"},
		"건설":       {"TIGER 200 건설"},
		"필수소비재":    {"KODEX 필수소비재", "SS CONSUMER STAPLES SELECT SECTOR SPDR"}, // 이름 안의 "수소" 에 속지 않는다
		"IT·인터넷":   {"TIGER 200 IT", "KODEX 200IT TR", "SOL 미국테크TOP10", "HANARO 네트워크인프라", "FIRST TRUST NASDAQ CYBERSECURITY"},

		// 자산군
		"채권":      {"TIGER 미국초단기(3개월이하)국채", "PLUS 단기국공채액티브", "ISHARES 0-3M TREASURY BOND", "JPMorgan Ultra-Short Income ETF"},
		"통화·단기금리": {"TIGER CD금리투자KIS(합성)", "KODEX 머니마켓액티브", "KODEX 미국달러선물"},
		"원자재":     {"ACE KRX금현물", "KODEX 은선물(H)", "SPDR GOLD MINISHARES TRUST"},
		"리츠·부동산":  {"TIGER 리츠부동산인프라", "VANGUARD REAL ESTATE", "GLOBAL X US INFRASTRUCTURE DEVELOPMENT"},

		// 지수 이름이 들어가도 지수를 그대로 따라가지 않는 것들
		"배당": {"TIGER 미국배당다우존스", "KODEX 미국나스닥100데일리커버드콜OTM", "TIGER 미국30년국채커버드콜액티브(H)",
			"SCHWAB US DIVIDEND EQUITY", "ISHARES CORE DIVIDEND GROWTH", "JP MORGAN NASDAQ EQUITY PREMIUM INCOME"},
		"팩터·스타일": {"TIGER 미국S&P500동일가중", "KODEX 코리아밸류업", "Schwab U.S. Large-Cap Growth ETF", "Invesco S&P 500 Low Volatility ETF"},
		"기타테마": {"KODEX 코스닥150레버리지", "KODEX 200선물인버스2X", "ProShares Ultra S&P500", "Direxion Daily Semiconductor Bull 3X ETF",
			"TIGER 미국S&P500미국채혼합50액티브", "KODEX TDF2050액티브 적격", "ROUNDHILL MAGNIFICENT SEVEN",
			"GLOBAL X SILVER MINERS", "VanEck Gold Miners ETF", "SS ENERGY SELECT SECTOR SPDR", "SS UTILITIES SELECT SECTOR SPDR",
			"ACE 마이크로소프트밸류체인액티브", "KoAct 미국천연가스인프라액티브", "TIME 글로벌탑픽액티브"},

		// 모르는 것은 아는 척하지 않는다
		"": {"", "이름만으로 모르는 펀드", "HORIZON KINETICS INFLATION BENEFICIARIES"},
	} {
		for _, name := range names {
			assert.Equal(t, category, Classify(name), name)
		}
	}
}

// 규칙이 taxonomy 밖의 값을 돌려주면 대시보드에서 미분류로 빠진다.
func TestRules_OnlyKnownCategories(t *testing.T) {
	used := map[string]bool{}
	for _, r := range rules {
		assert.Contains(t, Categories, r.category)
		used[r.category] = true
	}
	for _, c := range Categories {
		assert.True(t, used[c], "규칙이 없는 카테고리: %s", c)
	}
}
