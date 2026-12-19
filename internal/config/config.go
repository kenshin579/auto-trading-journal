package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"

	"github.com/kenshin579/auto-trading-journal/internal/stockcat"
)

type Config struct {
	GoogleSheets struct {
		SpreadsheetID      string `yaml:"spreadsheet_id"`
		ServiceAccountPath string `yaml:"service_account_path"`
	} `yaml:"google_sheets"`
	Logging struct {
		Level string `yaml:"level"`
	} `yaml:"logging"`
	OpenAI struct {
		Model           string `yaml:"model"`
		SectorCacheFile string `yaml:"sector_cache_file"`
	} `yaml:"openai"`
	Moneyflow struct {
		BaseURL string `yaml:"base_url"`
	} `yaml:"moneyflow"`
	// StockCategories 는 moneyflow 에 없는 종목(일본 등)의 섹터/산업을 직접 적는 자리.
	StockCategories []stockcat.Override `yaml:"stock_categories"`

	BatchSize int `yaml:"batch_size"`

	// 편의 접근자용 (YAML 외부)
	ServiceAccountPath string `yaml:"-"`
}

// SpreadsheetID 는 env(GOOGLE_SPREADSHEET_ID) 우선, 없으면 YAML 값.
func (c *Config) SpreadsheetID() string {
	if v := os.Getenv("GOOGLE_SPREADSHEET_ID"); v != "" {
		return v
	}
	return c.GoogleSheets.SpreadsheetID
}

// OpenAIAPIKey 는 env(STOCK_DATA_OPENAI_API_KEY). 미설정이면 "".
func (c *Config) OpenAIAPIKey() string { return os.Getenv("STOCK_DATA_OPENAI_API_KEY") }

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("설정 파일을 찾을 수 없습니다: %s: %w", path, err)
	}
	var c Config
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("config 파싱 실패: %w", err)
	}
	if c.Logging.Level == "" {
		c.Logging.Level = "INFO"
	}
	if c.OpenAI.Model == "" {
		c.OpenAI.Model = "gpt-4o-mini"
	}
	if c.Moneyflow.BaseURL == "" {
		c.Moneyflow.BaseURL = "https://moneyflow.advenoh.pe.kr"
	}
	if c.OpenAI.SectorCacheFile == "" {
		c.OpenAI.SectorCacheFile = "config/sector_cache.json"
	}
	// 서비스 계정 경로: yaml 우선, 비어있으면 env SERVICE_ACCOUNT_PATH 폴백
	// (Python GoogleSheetsClient.__init__ 와 동일 동작).
	c.ServiceAccountPath = c.GoogleSheets.ServiceAccountPath
	if c.ServiceAccountPath == "" {
		c.ServiceAccountPath = os.Getenv("SERVICE_ACCOUNT_PATH")
	}
	return &c, nil
}
