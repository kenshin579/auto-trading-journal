package sheets

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gsheets "google.golang.org/api/sheets/v4"
)

// 종목코드 TEXT 포맷은 시트 끝까지 걸려야 한다. 행 수를 제한하면 그 아래에 넣는
// 코드가 숫자로 바뀌어 앞 0 이 사라진다("086790" → 86790).
func TestApplySheetFormattingBatch_TextFormatCoversWholeColumn(t *testing.T) {
	var sent gsheets.BatchUpdateSpreadsheetRequest
	c := newFakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&sent))
			_, _ = w.Write([]byte(`{}`))
			return
		}
		_, _ = w.Write([]byte(`{"sheets":[{"properties":{"title":"ISA","sheetId":7}}]}`))
	})

	require.NoError(t, c.ApplySheetFormattingBatch(context.Background(), "ISA", 1, 1, 1, 12, 1000, 26, 3))

	var text *gsheets.GridRange
	for _, req := range sent.Requests {
		if rc := req.RepeatCell; rc != nil && rc.Fields == "userEnteredFormat.numberFormat" {
			text = rc.Range
		}
	}
	require.NotNil(t, text)
	assert.Equal(t, int64(1), text.StartRowIndex, "헤더는 제외한다")
	assert.Zero(t, text.EndRowIndex, "끝 행을 생략해야 시트 끝까지 적용된다")
	assert.Equal(t, int64(2), text.StartColumnIndex)
	assert.Equal(t, int64(3), text.EndColumnIndex)
}
