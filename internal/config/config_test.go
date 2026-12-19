package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kenshin579/auto-trading-journal/internal/stockcat"
)

func TestLoad_YAMLAndEnvOverride(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(
		"google_sheets:\n  spreadsheet_id: from_yaml\n  service_account_path: /sa.json\n"+
			"logging:\n  level: INFO\n"+
			"openai:\n  model: gpt-4o-mini\n  sector_cache_file: config/sector_cache.json\n"), 0o644))

	t.Setenv("GOOGLE_SPREADSHEET_ID", "from_env")
	t.Setenv("STOCK_DATA_OPENAI_API_KEY", "sk-test")

	cfg, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, "from_env", cfg.SpreadsheetID())   // env 우선
	require.Equal(t, "/sa.json", cfg.ServiceAccountPath)
	require.Equal(t, "gpt-4o-mini", cfg.OpenAI.Model)
	require.Equal(t, "sk-test", cfg.OpenAIAPIKey())
}

func TestLoad_FileMissing(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "nonexistent.yaml"))
	require.Error(t, err)
}

func TestLoad_AppliesDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(
		"google_sheets:\n  spreadsheet_id: x\n  service_account_path: /sa.json\n"), 0o644))

	cfg, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, "INFO", cfg.Logging.Level)
	require.Equal(t, "gpt-4o-mini", cfg.OpenAI.Model)
	require.Equal(t, "config/sector_cache.json", cfg.OpenAI.SectorCacheFile)
	require.Equal(t, "https://moneyflow.advenoh.pe.kr", cfg.Moneyflow.BaseURL)
	require.Empty(t, cfg.StockCategories)
}

// 저장소에 든 설정 파일의 stock_categories 가 실제로 쓸 수 있는 값인지 본다(ETF 산업 오타 등).
func TestLoad_ShippedStockCategories(t *testing.T) {
	for _, name := range []string{"config.yaml", "config.yaml.example"} {
		cfg, err := Load(filepath.Join("..", "..", "config", name))
		require.NoError(t, err)
		require.Contains(t, cfg.StockCategories, stockcat.Override{Code: "1489", Currency: "JPY", Sector: "ETF", Industry: "배당"})
		_, err = stockcat.New(nil, nil, cfg.StockCategories, filepath.Join(t.TempDir(), "cache.json"))
		require.NoError(t, err)
	}
}
