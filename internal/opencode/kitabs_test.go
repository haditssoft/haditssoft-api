package opencode

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"github.com/haditssoft/haditssoft-backend/internal/shared/auth"
	"github.com/haditssoft/haditssoft-backend/internal/shared/database"
	"github.com/haditssoft/haditssoft-backend/models"
)

var newKitabTestCases = []struct {
	kitab string
	nomer uint
}{
	{"SunanAlKubraLinNasai", 14001},
	{"SunanAshShaghirLilBaihaqi", 15001},
	{"SunanAlKubraLilBaihaqi", 16001},
	{"MushannafIbnuAbiSyaibah", 17001},
	{"AlMujamAlKabirLithThabrani", 18001},
	{"AlMujamAlAusath", 19001},
	{"AlMujamAshShaghirLithThabrani", 20001},
}

func seedNewKitabMainRow(t *testing.T, kitab string, nomer uint) {
	t.Helper()
	t.Setenv("AI_PROVIDER", "")

	if err := database.DB.Exec(`CREATE TABLE IF NOT EXISTS "` + kitab + `" (` +
		`"Nomer" integer NOT NULL PRIMARY KEY, ` +
		`"Arabic" text, "Indonesia" text, "English" text, "Urdu" text, "Bengali" text` +
		`)`).Error; err != nil {
		t.Fatalf("failed to create table %s: %v", kitab, err)
	}
	if err := models.EnsureSummaryTables(); err != nil {
		t.Fatalf("failed to ensure summary tables: %v", err)
	}

	database.DB.Exec(`DELETE FROM "`+kitab+`" WHERE Nomer = ?`, nomer)
	database.DB.Exec(`DELETE FROM "`+kitab+`Summary" WHERE Nomer = ?`, nomer)

	if err := database.DB.Exec(`INSERT INTO "`+kitab+`" ("Nomer", "Arabic", "Indonesia", "English", "Urdu", "Bengali") VALUES (?, ?, ?, NULL, NULL, NULL)`,
		nomer, "نص عربي", "terjemahan lama").Error; err != nil {
		t.Fatalf("failed to seed %s Nomer %d: %v", kitab, nomer, err)
	}

	t.Cleanup(func() {
		if database.DB != nil {
			database.DB.Exec(`DELETE FROM "`+kitab+`" WHERE Nomer = ?`, nomer)
			database.DB.Exec(`DELETE FROM "`+kitab+`Summary" WHERE Nomer = ?`, nomer)
		}
	})
}

func seedNewKitabTitleRows(t *testing.T, kitab string, vmember, vmemberBab uint) {
	t.Helper()

	kitabTable := "Kitab" + kitab
	babTable := "Bab" + kitab

	if err := database.DB.Exec(`CREATE TABLE IF NOT EXISTS "` + kitabTable + `" (` +
		`"VMember" INTEGER PRIMARY KEY, "NKitabArab" TEXT, "NKitab" TEXT, "NKitabEng" TEXT, "NKitabBen" TEXT)`).Error; err != nil {
		t.Fatalf("failed to create %s: %v", kitabTable, err)
	}
	if err := database.DB.Exec(`CREATE TABLE IF NOT EXISTS "` + babTable + `" (` +
		`"VMemberBab" INTEGER PRIMARY KEY, "NBabArab" TEXT, "NBab" TEXT, "NBabEng" TEXT, "NBabBen" TEXT)`).Error; err != nil {
		t.Fatalf("failed to create %s: %v", babTable, err)
	}

	database.DB.Exec(`DELETE FROM "`+kitabTable+`" WHERE VMember = ?`, vmember)
	database.DB.Exec(`DELETE FROM "`+babTable+`" WHERE VMemberBab = ?`, vmemberBab)

	if err := database.DB.Exec(`INSERT INTO "`+kitabTable+`" ("VMember", "NKitabArab", "NKitab", "NKitabEng", "NKitabBen") VALUES (?, ?, ?, NULL, NULL)`,
		vmember, "كتاب عربي", "judul kitab").Error; err != nil {
		t.Fatalf("failed to seed %s: %v", kitabTable, err)
	}
	if err := database.DB.Exec(`INSERT INTO "`+babTable+`" ("VMemberBab", "NBabArab", "NBab", "NBabEng", "NBabBen") VALUES (?, ?, ?, NULL, NULL)`,
		vmemberBab, "باب عربي", "judul bab").Error; err != nil {
		t.Fatalf("failed to seed %s: %v", babTable, err)
	}

	t.Cleanup(func() {
		if database.DB != nil {
			database.DB.Exec(`DELETE FROM "`+kitabTable+`" WHERE VMember = ?`, vmember)
			database.DB.Exec(`DELETE FROM "`+babTable+`" WHERE VMemberBab = ?`, vmemberBab)
		}
	})
}

func readNewKitabColumn(t *testing.T, table, idCol string, id uint, column string) *string {
	t.Helper()
	var val sql.NullString
	row := database.DB.Raw(fmt.Sprintf(`SELECT "%s" FROM "%s" WHERE "%s" = ? LIMIT 1`, column, table, idCol), id).Row()
	if err := row.Scan(&val); err != nil {
		t.Fatalf("failed to read %s.%s for %s=%d: %v", table, column, idCol, id, err)
	}
	if !val.Valid {
		return nil
	}
	return &val.String
}

func assertNewKitabColumn(t *testing.T, table, idCol string, id uint, column, want string) {
	t.Helper()
	got := readNewKitabColumn(t, table, idCol, id, column)
	if got == nil {
		t.Errorf("%s.%s for %s=%d = nil, want %q", table, column, idCol, id, want)
		return
	}
	if *got != want {
		t.Errorf("%s.%s for %s=%d = %q, want %q", table, column, idCol, id, *got, want)
	}
}

// ============================================================
// POST /ai/ask on the 7 new kitabs
// ============================================================

func TestRoute_AskNewKitabs(t *testing.T) {
	for _, tc := range newKitabTestCases {
		t.Run(tc.kitab, func(t *testing.T) {
			app := setupTestApp(t)
			seedNewKitabMainRow(t, tc.kitab, tc.nomer)

			wantSummary := "Ringkasan hadits " + tc.kitab
			if err := models.SaveHadithSummary(tc.kitab, tc.nomer, "Indonesia", wantSummary); err != nil {
				t.Fatalf("failed to seed summary: %v", err)
			}

			jwt, err := auth.GenerateAccessToken(1, "test@example.com")
			if err != nil {
				t.Fatalf("failed to generate token: %v", err)
			}

			t.Run("summary_found", func(t *testing.T) {
				resp := makeRequestWithToken(t, app, "POST", "/ai/ask", map[string]interface{}{
					"kitab":    tc.kitab,
					"nomer":    strconv.FormatUint(uint64(tc.nomer), 10),
					"language": "Indonesia",
				}, jwt)
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
				}
				var body map[string]interface{}
				decodeJSON(t, resp, &body)
				if body["reply"] != wantSummary {
					t.Errorf("reply = %v, want %q", body["reply"], wantSummary)
				}
			})

			t.Run("summary_not_found", func(t *testing.T) {
				resp := makeRequestWithToken(t, app, "POST", "/ai/ask", map[string]interface{}{
					"kitab":    tc.kitab,
					"nomer":    strconv.FormatUint(uint64(tc.nomer+999), 10),
					"language": "Indonesia",
				}, jwt)
				if resp.StatusCode != http.StatusNotFound {
					t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
				}
				var body map[string]interface{}
				decodeJSON(t, resp, &body)
				if body["error"] != "summary not found" {
					t.Errorf("error = %v, want 'summary not found'", body["error"])
				}
			})
		})
	}
}

func TestRoute_AskNewKitabValidation(t *testing.T) {
	app := setupTestApp(t)

	jwt, err := auth.GenerateAccessToken(1, "test@example.com")
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}

	t.Run("unknown_kitab_spelling_variant", func(t *testing.T) {
		resp := makeRequestWithToken(t, app, "POST", "/ai/ask", map[string]interface{}{
			"kitab":    "SunanAlKabirLilBaihaqi",
			"nomer":    "1",
			"language": "Indonesia",
		}, jwt)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
		}
		var body map[string]interface{}
		decodeJSON(t, resp, &body)
		if body["error"] == nil {
			t.Errorf("expected 'error' key in response, got %v", body)
		}
	})

	t.Run("no_jwt_rejected", func(t *testing.T) {
		resp := makeRequest(t, app, "POST", "/ai/ask", map[string]interface{}{
			"kitab":    "SunanAlKubraLilBaihaqi",
			"nomer":    "1",
			"language": "Indonesia",
		})
		if resp.StatusCode == http.StatusOK {
			t.Error("request without JWT should not return 200")
		}
	})
}

// ============================================================
// Single-hadith translate cron on the 7 new kitabs
// ============================================================

func TestTranslateHadiths_NewKitabs(t *testing.T) {
	setCronKey(t, "cron-secret")

	for _, tc := range newKitabTestCases {
		t.Run(tc.kitab, func(t *testing.T) {
			app := setupTestApp(t)
			seedNewKitabMainRow(t, tc.kitab, tc.nomer)

			wantEnglish := "English translation for " + tc.kitab
			captured := setSummarizeExecMock(t, []string{wantEnglish}, nil)

			resp := makeRequest(t, app, "POST", "/ai/cron/translate/"+tc.kitab+"?key=cron-secret&limit=5", nil)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
			}

			var result bulkTranslateResponse
			decodeJSON(t, resp, &result)
			if result.Processed != 1 || result.Updated != 1 || len(result.Failed) != 0 {
				t.Errorf("result = %+v, want processed=1 updated=1 failed=[]", result)
			}

			assertNewKitabColumn(t, tc.kitab, "Nomer", tc.nomer, "English", wantEnglish)
			assertNewKitabColumn(t, tc.kitab, "Nomer", tc.nomer, "Indonesia", "terjemahan lama")

			if len(*captured) != 1 {
				t.Fatalf("exec called %d times, want 1", len(*captured))
			}
			if !containsArg((*captured)[0], "translate") {
				t.Errorf("expected translate agent in args, got %v", (*captured)[0])
			}
		})
	}
}

// ============================================================
// Bulk translate (EN and ID) crons on the 7 new kitabs
// ============================================================

func TestTranslateHadithsBulk_NewKitabs(t *testing.T) {
	setCronKey(t, "cron-secret")

	for _, tc := range newKitabTestCases {
		t.Run(tc.kitab, func(t *testing.T) {
			app := setupTestApp(t)
			seedNewKitabMainRow(t, tc.kitab, tc.nomer)

			t.Run("english_bulk", func(t *testing.T) {
				wantEnglish := "Bulk English for " + tc.kitab
				captured := setBulkExecMock(t, bulkExecMockConfig{
					replyOverrides: map[int]string{
						1: fmt.Sprintf(`{"%d":%q}`, tc.nomer, wantEnglish),
					},
				})

				resp := makeRequest(t, app, "POST", "/ai/cron/translate/bulk/"+tc.kitab+"?key=cron-secret", nil)
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
				}
				var result bulkTranslateResponse
				decodeJSON(t, resp, &result)
				if result.Updated != 1 || len(result.Failed) != 0 {
					t.Errorf("result = %+v, want updated=1 failed=[]", result)
				}
				assertNewKitabColumn(t, tc.kitab, "Nomer", tc.nomer, "English", wantEnglish)
				if len(*captured) != 1 || !containsArg((*captured)[0], "translate-bulk") {
					t.Errorf("expected 1 call to translate-bulk agent, got %v", *captured)
				}
			})

			t.Run("indonesia_bulk_writes_bengali_only", func(t *testing.T) {
				if err := database.DB.Exec(`UPDATE "`+tc.kitab+`" SET "English" = ? WHERE "Nomer" = ?`, "Keep me English", tc.nomer).Error; err != nil {
					t.Fatalf("failed to preset English: %v", err)
				}

				wantID := "Terjemahan Indonesia diperbaiki " + tc.kitab
				captured := setBulkExecMock(t, bulkExecMockConfig{
					replyOverrides: map[int]string{
						1: fmt.Sprintf(`{"%d":%q}`, tc.nomer, wantID),
					},
				})

				resp := makeRequest(t, app, "POST", "/ai/cron/translate/bulk/id/"+tc.kitab+"?key=cron-secret", nil)
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
				}
				var result bulkTranslateResponse
				decodeJSON(t, resp, &result)
				if result.Updated != 1 || len(result.Failed) != 0 {
					t.Errorf("result = %+v, want updated=1 failed=[]", result)
				}
				assertNewKitabColumn(t, tc.kitab, "Nomer", tc.nomer, "Bengali", wantID)
				assertNewKitabColumn(t, tc.kitab, "Nomer", tc.nomer, "Indonesia", "terjemahan lama")
				assertNewKitabColumn(t, tc.kitab, "Nomer", tc.nomer, "English", "Keep me English")
				if len(*captured) != 1 || !containsArg((*captured)[0], "translate-bulk-id") {
					t.Errorf("expected 1 call to translate-bulk-id agent, got %v", *captured)
				}
			})
		})
	}
}

// ============================================================
// Title bulk translate (EN and ID) crons on the 7 new kitabs
// ============================================================

func TestTranslateTitlesBulk_NewKitabs(t *testing.T) {
	setCronKey(t, "cron-secret")

	for _, tc := range newKitabTestCases {
		t.Run(tc.kitab, func(t *testing.T) {
			app := setupTestApp(t)
			seedNewKitabTitleRows(t, tc.kitab, tc.nomer, tc.nomer+1)

			vm := strconv.FormatUint(uint64(tc.nomer), 10)
			vb := strconv.FormatUint(uint64(tc.nomer+1), 10)

			t.Run("english_titles", func(t *testing.T) {
				captured := setBulkExecMock(t, bulkExecMockConfig{
					replyOverrides: map[int]string{
						1: fmt.Sprintf(`{%q:%q}`, vm, "Kitab EN "+tc.kitab),
						2: fmt.Sprintf(`{%q:%q}`, vb, "Bab EN "+tc.kitab),
					},
				})

				resp := makeRequest(t, app, "POST", "/ai/cron/translate/title/bulk/"+tc.kitab+"?key=cron-secret&type=both", nil)
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
				}
				var result titleBulkTranslateResponse
				decodeJSON(t, resp, &result)
				if result.Updated != 2 || result.Kitab.Updated != 1 || result.Bab.Updated != 1 || len(result.Failed) != 0 {
					t.Errorf("result = %+v, want updated=2 kitab=1 bab=1", result)
				}
				assertNewKitabColumn(t, "Kitab"+tc.kitab, "VMember", tc.nomer, "NKitabEng", "Kitab EN "+tc.kitab)
				assertNewKitabColumn(t, "Bab"+tc.kitab, "VMemberBab", tc.nomer+1, "NBabEng", "Bab EN "+tc.kitab)
				if len(*captured) != 2 || !containsArg((*captured)[0], "translate-title-bulk") {
					t.Errorf("expected 2 calls to translate-title-bulk agent, got %v", *captured)
				}
			})

			t.Run("id_titles", func(t *testing.T) {
				captured := setBulkExecMock(t, bulkExecMockConfig{
					replyOverrides: map[int]string{
						1: fmt.Sprintf(`{%q:%q}`, vm, "Kitab ID "+tc.kitab),
						2: fmt.Sprintf(`{%q:%q}`, vb, "Bab ID "+tc.kitab),
					},
				})

				resp := makeRequest(t, app, "POST", "/ai/cron/translate/title/bulk/id/"+tc.kitab+"?key=cron-secret&type=both", nil)
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
				}
				var result titleBulkTranslateResponse
				decodeJSON(t, resp, &result)
				if result.Updated != 2 || len(result.Failed) != 0 {
					t.Errorf("result = %+v, want updated=2 failed=[]", result)
				}
				assertNewKitabColumn(t, "Kitab"+tc.kitab, "VMember", tc.nomer, "NKitabBen", "Kitab ID "+tc.kitab)
				assertNewKitabColumn(t, "Bab"+tc.kitab, "VMemberBab", tc.nomer+1, "NBabBen", "Bab ID "+tc.kitab)
				if len(*captured) != 2 || !containsArg((*captured)[0], "translate-title-bulk-id") {
					t.Errorf("expected 2 calls to translate-title-bulk-id agent, got %v", *captured)
				}
			})

			t.Run("invalid_type_rejected", func(t *testing.T) {
				resp := makeRequest(t, app, "POST", "/ai/cron/translate/title/bulk/"+tc.kitab+"?key=cron-secret&type=bad", nil)
				if resp.StatusCode != http.StatusBadRequest {
					t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
				}
			})
		})
	}
}

// ============================================================
// Summarize cron + AI ask round-trip on the 7 new kitabs
// ============================================================

func TestSummarizeHadiths_NewKitabs(t *testing.T) {
	setCronKey(t, "cron-secret")

	for _, tc := range newKitabTestCases {
		t.Run(tc.kitab, func(t *testing.T) {
			app := setupTestApp(t)
			seedNewKitabMainRow(t, tc.kitab, tc.nomer)

			wantSummary := "Ringkasan AI " + tc.kitab
			captured := setSummarizeExecMock(t, []string{wantSummary}, nil)

			resp := makeRequest(t, app, "POST", "/ai/cron/summarize/"+tc.kitab+"?key=cron-secret&language=Indonesia", nil)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
			}

			var result summarizeResponse
			decodeJSON(t, resp, &result)
			if result.Processed != 1 || result.Updated != 1 || len(result.Failed) != 0 {
				t.Errorf("result = %+v, want processed=1 updated=1 failed=[]", result)
			}

			got, ok, err := models.GetHadithSummary(tc.kitab, strconv.FormatUint(uint64(tc.nomer), 10), "Indonesia")
			if err != nil || !ok {
				t.Fatalf("GetHadithSummary ok=%v err=%v, want stored summary", ok, err)
			}
			if got != wantSummary {
				t.Errorf("stored summary = %q, want %q", got, wantSummary)
			}
			if len(*captured) != 1 || !containsArg((*captured)[0], "summarize") {
				t.Errorf("expected 1 call to summarize agent, got %v", *captured)
			}

			// Stored summary is immediately served by /ai/ask for the new kitab.
			jwt, err := auth.GenerateAccessToken(1, "test@example.com")
			if err != nil {
				t.Fatalf("failed to generate token: %v", err)
			}
			askResp := makeRequestWithToken(t, app, "POST", "/ai/ask", map[string]interface{}{
				"kitab":    tc.kitab,
				"nomer":    strconv.FormatUint(uint64(tc.nomer), 10),
				"language": "Indonesia",
			}, jwt)
			if askResp.StatusCode != http.StatusOK {
				t.Fatalf("/ai/ask after summarize status = %d, want %d", askResp.StatusCode, http.StatusOK)
			}
			var askBody map[string]interface{}
			decodeJSON(t, askResp, &askBody)
			if askBody["reply"] != wantSummary {
				t.Errorf("/ai/ask reply = %v, want %q", askBody["reply"], wantSummary)
			}
		})
	}
}

// ============================================================
// Guard checks on new kitab cron endpoints
// ============================================================

func TestCronEndpoints_NewKitabGuards(t *testing.T) {
	setCronKey(t, "right-key")
	app := setupTestApp(t)

	cronPaths := []string{
		"/ai/cron/translate/",
		"/ai/cron/translate/bulk/",
		"/ai/cron/translate/bulk/id/",
		"/ai/cron/translate/title/bulk/",
		"/ai/cron/translate/title/bulk/id/",
		"/ai/cron/summarize/",
	}

	for _, tc := range newKitabTestCases {
		t.Run(tc.kitab, func(t *testing.T) {
			for _, base := range cronPaths {
				t.Run(base, func(t *testing.T) {
					// Wrong cron key → 401 with status=error.
					respWrong := makeRequest(t, app, "POST", base+tc.kitab+"?key=wrong-key&language=Indonesia", nil)
					if respWrong.StatusCode != http.StatusUnauthorized {
						t.Errorf("wrong key %s status = %d, want %d", base, respWrong.StatusCode, http.StatusUnauthorized)
					}
					var wrongBody map[string]interface{}
					decodeJSON(t, respWrong, &wrongBody)
					if wrongBody["status"] != "error" {
						t.Errorf("wrong key body status = %v, want 'error'", wrongBody["status"])
					}

					// Missing cron key → 401.
					respMissing := makeRequest(t, app, "POST", base+tc.kitab+"?language=Indonesia", nil)
					if respMissing.StatusCode != http.StatusUnauthorized {
						t.Errorf("missing key %s status = %d, want %d", base, respMissing.StatusCode, http.StatusUnauthorized)
					}
				})
			}
		})
	}

	// Unknown kitab with valid cron key → 400 on all cron routes.
	for _, base := range cronPaths {
		resp := makeRequest(t, app, "POST", base+"SunanAlKabirLilBaihaqi?key=right-key&language=Indonesia", nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("unknown kitab %s status = %d, want %d", base, resp.StatusCode, http.StatusBadRequest)
		}
		var body map[string]interface{}
		decodeJSON(t, resp, &body)
		if body["status"] != "error" {
			t.Errorf("unknown kitab body status = %v, want 'error'", body["status"])
		}
	}
}
