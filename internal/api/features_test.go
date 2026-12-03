package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	schema "moto-showroom-backend/db"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestFeaturesMySQL(t *testing.T) {
	dsn := os.Getenv("MOTO_TEST_DSN")
	if dsn == "" {
		t.Skip("set MOTO_TEST_DSN to a disposable MySQL database initialized with db/init")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		TranslateError: true, Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	if err := schema.Upgrade(db); err != nil {
		t.Fatal(err)
	}

	const appPassword = "test-app-account"
	adminPassword := strings.Repeat("长密码", 40)
	runID := time.Now().UnixNano()
	usernameA := fmt.Sprintf("feature-a-%d", runID)
	usernameB := fmt.Sprintf("feature-b-%d", runID)
	appHash, err := bcrypt.GenerateFromPassword([]byte(appPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	userA := appUser{Username: usernameA, Nickname: "测试 A", Phone: "00000000001", PasswordHash: string(appHash), Status: "active"}
	userB := appUser{Username: usernameB, Nickname: "测试 B", Phone: "00000000002", PasswordHash: string(appHash), Status: "active"}
	if err := db.Table("app_user").Create(&[]appUser{userA, userB}).Error; err != nil {
		t.Fatal(err)
	}
	adminName := fmt.Sprintf("feature-admin-%d", runID)
	if err := BootstrapAdmin(db, adminName, adminPassword); err != nil {
		t.Fatal(err)
	}

	const client = "/api/v1/app"
	const admin = "/api/v1/admin"
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Model    string
			Messages []struct{ Role, Content string }
		}
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer local-test-key" ||
			json.NewDecoder(r.Body).Decode(&input) != nil || input.Model != "test" || len(input.Messages) != 2 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		prompt, metrics := input.Messages[0], input.Messages[1]
		if prompt.Role != "system" || !strings.Contains(prompt.Content, "摩托车展示小程序") ||
			metrics.Role != "user" || !strings.Contains(metrics.Content, `"date":"2026-11-23"`) ||
			strings.Contains(metrics.Content, `"source"`) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"测试解读"}}]}`)
	}))
	defer provider.Close()

	api := New(db, "4000001234", Options{
		MediaDir: t.TempDir(),
		Analysis: AnalysisConfig{Endpoint: provider.URL, APIKey: "local-test-key", Model: "test"},
	})
	loginBody := func(username, password string) string {
		return fmt.Sprintf(`{"username":%q,"password":%q}`, username, password)
	}
	login := func(path, username, password string) map[string]any {
		return request(t, api, "POST", path+"/auth/login", "", loginBody(username, password), 200)
	}
	adminToken := login(admin, adminName, adminPassword)["token"].(string)
	sessionA := login(client, usernameA, appPassword)
	tokenA := sessionA["token"].(string)
	tokenB := login(client, usernameB, appPassword)["token"].(string)
	userID := int64(sessionA["user"].(map[string]any)["id"].(float64))

	t.Run("register and sign in with an existing contact number", func(t *testing.T) {
		const phone = "13900000001"
		path := client + "/auth/register"
		username := fmt.Sprintf("feature-register-%d", runID)
		registration := func(username, phone, password string) string {
			return fmt.Sprintf(`{"username":%q,"phone":%q,"password":%q}`, username, phone, password)
		}
		for _, input := range []string{
			registration(" ", phone, "x"),
			registration(username, "123", "x"),
			registration(username, phone, ""),
		} {
			request(t, api, "POST", path, "", input, 400)
		}
		session := request(t, api, "POST", path, "", registration(" "+username+" ", " "+phone+" ", "x"), 200)
		account := session["user"].(map[string]any)
		if account["username"] != username || account["nickname"] != username || account["hasPhone"] != true ||
			account["phoneMasked"] != "139****0001" || account["phone"] != nil || session["expiresAt"] == nil {
			t.Fatalf("unexpected registration session: %v", account)
		}
		request(t, api, "GET", client+"/me", session["token"].(string), "", 200)
		if status, code := runAPI(api, "POST", path, "", registration(username, phone, "different")); status != 409 || code != 1010 {
			t.Fatalf("duplicate username got %d / %d", status, code)
		}
		request(t, api, "POST", path, "", registration(username+"-other", phone, "x"), 200)
		login(client, username, "x")
	})

	t.Run("demo passwords shorter and longer than the former limits", func(t *testing.T) {
		tx := db.Begin()
		if tx.Error != nil {
			t.Fatal(tx.Error)
		}
		t.Cleanup(func() { tx.Rollback() })
		// The rollback also preserves any demo accounts in a reused test database.
		if err := tx.Exec("DELETE FROM app_user WHERE username IN ('demo_a', 'demo_b')").Error; err != nil {
			t.Fatal(err)
		}
		if err := BootstrapDemoUsers(tx, "a", adminPassword); err != nil {
			t.Fatal(err)
		}
		demoAPI := New(tx, "")
		path := client + "/auth/login"
		request(t, demoAPI, "POST", path, "", loginBody("demo_a", "a"), 200)
		request(t, demoAPI, "POST", path, "", loginBody("demo_b", adminPassword), 200)
		request(t, demoAPI, "POST", path, "", loginBody("demo_b", adminPassword+"尾"), 401)
		request(t, demoAPI, "POST", path, "", loginBody("demo_a", ""), 400)
	})

	t.Run("account isolation and favorites", func(t *testing.T) {
		request(t, api, "POST", client+"/auth/login", "", loginBody(usernameA, "wrong"), 401)
		request(t, api, "GET", client+"/me", adminToken, "", 401)
		request(t, api, "GET", admin+"/me", tokenA, "", 401)
		request(t, api, "GET", client+"/me", tokenA, "", 200)
		if status, code := runAPI(api, "POST", client+"/favorites", "", `{"bikeId":1}`); status != 401 || code != 401 {
			t.Fatalf("anonymous write: %d / %d", status, code)
		}
		var wait sync.WaitGroup
		handled := make([]int, 4)
		for index := range handled {
			wait.Go(func() {
				handled[index], _ = runAPI(api, "POST", client+"/favorites", tokenA, `{"bikeId":1}`)
			})
		}
		wait.Wait()
		for _, status := range handled {
			if status != 200 {
				t.Fatalf("concurrent favorite got HTTP %d", status)
			}
		}
		detailA := request(t, api, "GET", client+"/bikes/1", tokenA, "", 200)
		detailB := request(t, api, "GET", client+"/bikes/1", tokenB, "", 200)
		if detailA["isFavorited"] != true || detailB["isFavorited"] != false {
			t.Fatalf("favorite flags A=%v B=%v", detailA["isFavorited"], detailB["isFavorited"])
		}
		for _, test := range []struct {
			token string
			total float64
		}{{tokenA, 1}, {tokenB, 0}} {
			page := request(t, api, "GET", client+"/me/favorites", test.token, "", 200)
			if page["total"] != test.total {
				t.Fatalf("favorite isolation: got %v, want %v", page["total"], test.total)
			}
			if test.total == 1 {
				first := page["list"].([]any)[0].(map[string]any)
				if first["id"] != float64(1) || first["name"] != "Trail 500" || first["available"] != true {
					t.Fatalf("favorite returned incorrect bike: %v", first)
				}
			}
		}
		for i := 0; i < 2; i++ {
			request(t, api, "DELETE", client+"/favorites/1", tokenA, "", 200)
		}
	})

	now := time.Now().UTC()
	start := now.Add(time.Hour)
	end := start.Add(2 * time.Hour)
	activityBody := func(label, status string, quota int, start, end time.Time) string {
		return fmt.Sprintf(`{"title":%q,"cover":"https://example.com/photo.png","description":"测试","location":"展厅","startAt":%q,"endAt":%q,"quota":%d,"status":%q}`,
			fmt.Sprintf("%s %d", label, runID), start.Format(time.RFC3339), end.Format(time.RFC3339), quota, status)
	}
	createActivity := func(t *testing.T, label, status string, quota int, start, end time.Time) string {
		t.Helper()
		result := request(t, api, "POST", admin+"/activities", adminToken, activityBody(label, status, quota, start, end), 200)
		return fmt.Sprintf("/activities/%.0f", result["id"])
	}

	t.Run("signup visibility capacity and duplicate requests", func(t *testing.T) {
		path := createActivity(t, "单名额", "published", 1, start, end)
		request(t, api, "POST", client+path+"/signups", "", "", 401)
		if response := request(t, api, "GET", client+path, "", "", 200); response["signupStatus"] != "open" {
			t.Fatalf("new activity is not open: %v", response)
		}
		var wait sync.WaitGroup
		results := make([]int, 2)
		begin := make(chan struct{})
		for index, token := range []string{tokenA, tokenB} {
			wait.Go(func() {
				<-begin
				_, results[index] = runAPI(api, "POST", client+path+"/signups", token, "")
			})
		}
		close(begin)
		wait.Wait()
		if results[0]+results[1] != 1003 || (results[0] != 0 && results[1] != 0) {
			t.Fatalf("last-seat race got %v, want one success and one full", results)
		}
		winner, loser := tokenA, tokenB
		if results[1] == 0 {
			winner, loser = tokenB, tokenA
		}
		if _, code := runAPI(api, "POST", client+path+"/signups", winner, ""); code != 1002 {
			t.Fatalf("retry got %d, want already signed up", code)
		}
		for _, test := range []struct {
			token  string
			signed bool
		}{{winner, true}, {loser, false}} {
			detail := request(t, api, "GET", client+path, test.token, "", 200)
			if detail["isSignedUp"] != test.signed || detail["signupCount"] != float64(1) || detail["signupStatus"] != "full" {
				t.Fatalf("unexpected signup detail: %v", detail)
			}
		}
		request(t, api, "GET", client+"/activities", winner, "", 200)
		request(t, api, "GET", client+"/me/signups", winner, "", 200)
		page := request(t, api, "GET", admin+path+"/signups", adminToken, "", 200)
		masked := page["list"].([]any)[0].(map[string]any)["phoneMasked"].(string)
		if !strings.Contains(masked, "****") {
			t.Fatalf("contact was not masked: %v", masked)
		}
		req := httptest.NewRequest("GET", admin+path+"/signups/export", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		response := httptest.NewRecorder()
		api.ServeHTTP(response, req)
		if response.Code != 200 || !strings.Contains(response.Body.String(), "报名编号") ||
			!strings.HasPrefix(response.Header().Get("Content-Type"), "text/csv") {
			t.Fatalf("invalid CSV export: %d", response.Code)
		}
		request(t, api, "PUT", admin+path, adminToken, activityBody("单名额", "offline", 1, start, end), 200)
		request(t, api, "GET", client+path, winner, "", 404)
		if _, code := runAPI(api, "POST", client+path+"/signups", loser, ""); code != 1004 {
			t.Fatalf("offline activity accepted signup: %d", code)
		}
		twoSeats := createActivity(t, "开放名额", "published", 3, start, end)
		request(t, api, "POST", client+twoSeats+"/signups", tokenA, "", 200)
		request(t, api, "POST", client+twoSeats+"/signups", tokenB, "", 200)
		if status, code := runAPI(api, "PUT", admin+twoSeats, adminToken, activityBody("开放名额", "published", 1, start, end)); status != 409 || code != 1003 {
			t.Fatalf("invalid quota adjustment got %d / %d", status, code)
		}
		ended := createActivity(t, "已截止", "published", 2, now.Add(-2*time.Hour), now.Add(-time.Hour))
		if _, code := runAPI(api, "POST", client+ended+"/signups", winner, ""); code != 1004 {
			t.Fatalf("ended activity accepted signup: %d", code)
		}
	})

	t.Run("cancel releases capacity and keeps personal history", func(t *testing.T) {
		path := createActivity(t, "允许取消", "published", 1, start, end)
		signupPath := client + path + "/signups"
		first := request(t, api, "POST", signupPath, tokenA, "", 200)
		request(t, api, "DELETE", signupPath, "", "", 401)
		request(t, api, "DELETE", signupPath, tokenB, "", 404)
		cancelled := request(t, api, "DELETE", signupPath, tokenA, "", 200)
		if cancelled["status"] != signupCancelled || cancelled["signupId"] != first["signupId"] || cancelled["cancelledAt"] == nil {
			t.Fatalf("unexpected cancelled signup: %v", cancelled)
		}
		repeated := request(t, api, "DELETE", signupPath, tokenA, "", 200)
		if repeated["cancelledAt"] != cancelled["cancelledAt"] {
			t.Fatalf("repeated cancellation overwrote the timestamp: %v", repeated)
		}
		detail := request(t, api, "GET", client+path, tokenA, "", 200)
		if detail["isSignedUp"] != false || detail["signupCount"] != float64(0) || detail["signupStatus"] != "open" {
			t.Fatalf("cancellation did not free the seat: %v", detail)
		}
		history := request(t, api, "GET", client+"/me/signups?keyword=允许取消", tokenA, "", 200)
		row := history["list"].([]any)[0].(map[string]any)
		if row["status"] != signupCancelled || row["activityStartAt"] == nil || row["cancelledAt"] != cancelled["cancelledAt"] {
			t.Fatalf("personal history lost the cancellation: %v", row)
		}
		adminList := request(t, api, "GET", admin+path+"/signups", adminToken, "", 200)
		if adminList["total"] != float64(0) {
			t.Fatalf("cancelled signup appeared on the admin roster: %v", adminList)
		}
		req := httptest.NewRequest("GET", admin+path+"/signups/export", nil)
		req.Header.Set("Authorization", "Bearer "+adminToken)
		response := httptest.NewRecorder()
		api.ServeHTTP(response, req)
		if response.Code != 200 || strings.Count(response.Body.String(), "\n") != 1 {
			t.Fatalf("cancelled signup appeared in CSV: %s", response.Body)
		}
		request(t, api, "POST", signupPath, tokenB, "", 200)
		if _, code := runAPI(api, "POST", signupPath, tokenA, ""); code != 1003 {
			t.Fatalf("rebooking ignored the available capacity: %d", code)
		}
		request(t, api, "DELETE", signupPath, tokenB, "", 200)
		second := request(t, api, "POST", signupPath, tokenA, "", 200)
		if second["status"] != signupConfirmed || second["signupId"] != first["signupId"] || second["cancelledAt"] != nil {
			t.Fatalf("rebooking did not restore the signup: %v", second)
		}
		request(t, api, "PUT", admin+path, adminToken, activityBody("允许取消", "offline", 1, start, end), 200)
		request(t, api, "DELETE", signupPath, tokenA, "", 200)
	})

	t.Run("activity start closes signup and cancellation", func(t *testing.T) {
		path := createActivity(t, "开始即截止", "published", 2, start, end)
		signupPath := client + path + "/signups"
		request(t, api, "POST", signupPath, tokenA, "", 200)
		request(t, api, "PUT", admin+path, adminToken, activityBody("开始即截止", "published", 2, now.Add(-time.Minute), end), 200)
		for _, operation := range []struct{ method, token string }{{"POST", tokenB}, {"DELETE", tokenA}} {
			if status, code := runAPI(api, operation.method, signupPath, operation.token, ""); status != 409 || code != 1004 {
				t.Fatalf("%s after start got %d / %d", operation.method, status, code)
			}
		}
		detail := request(t, api, "GET", client+path, tokenA, "", 200)
		if detail["signupStatus"] != "unavailable" || detail["signupCount"] != float64(1) || detail["isSignedUp"] != true {
			t.Fatalf("unexpected state for an ongoing activity: %v", detail)
		}
	})

	t.Run("content media roles and user disable", func(t *testing.T) {
		operator := fmt.Sprintf("feature-operator-%d", runID)
		accountBody := func(password string) string {
			return fmt.Sprintf(`{"username":%q,"password":%q,"role":"operator","status":"active"}`, operator, password)
		}
		request(t, api, "POST", admin+"/accounts", adminToken, accountBody(""), 400)
		created := request(t, api, "POST", admin+"/accounts", adminToken, accountBody("x"), 200)
		accountPath := fmt.Sprintf("%s/accounts/%d", admin, int64(created["id"].(float64)))
		oldToken := login(admin, operator, "x")["token"].(string)
		request(t, api, "PUT", accountPath, adminToken, accountBody(""), 200)
		request(t, api, "GET", admin+"/me", oldToken, "", 200)
		request(t, api, "PUT", accountPath, adminToken, accountBody(adminPassword), 200)
		request(t, api, "GET", admin+"/me", oldToken, "", 401)
		request(t, api, "POST", admin+"/auth/login", "", loginBody(operator, "x"), 401)
		operatorToken := login(admin, operator, adminPassword)["token"].(string)
		request(t, api, "GET", admin+"/users", operatorToken, "", 403)
		request(t, api, "GET", admin+"/accounts", operatorToken, "", 403)
		request(t, api, "GET", admin+"/activities/1/signups/export", operatorToken, "", 403)
		request(t, api, "GET", admin+"/users", adminToken, "", 200)
		request(t, api, "GET", admin+"/accounts", adminToken, "", 200)
		var imageBytes bytes.Buffer
		if err := png.Encode(&imageBytes, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
			t.Fatal(err)
		}
		sendFile := func(contents []byte, token string) *httptest.ResponseRecorder {
			var buffer bytes.Buffer
			writer := multipart.NewWriter(&buffer)
			part, err := writer.CreateFormFile("file", "upload.png")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.Copy(part, bytes.NewReader(contents)); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("POST", admin+"/media/images", &buffer)
			req.Header.Set("Content-Type", writer.FormDataContentType())
			req.Header.Set("Authorization", "Bearer "+token)
			response := httptest.NewRecorder()
			api.ServeHTTP(response, req)
			return response
		}
		if upload := sendFile([]byte("not an image"), operatorToken); upload.Code != 400 {
			t.Fatalf("invalid upload returned %d", upload.Code)
		}
		upload := sendFile(imageBytes.Bytes(), operatorToken)
		var media struct{ Data struct{ URL string } }
		if upload.Code != 200 || json.Unmarshal(upload.Body.Bytes(), &media) != nil || media.Data.URL == "" {
			t.Fatalf("upload failed: %d %s", upload.Code, upload.Body.String())
		}
		response := httptest.NewRecorder()
		api.ServeHTTP(response, httptest.NewRequest("GET", media.Data.URL, nil))
		if response.Code != 200 || !bytes.Equal(response.Body.Bytes(), imageBytes.Bytes()) {
			t.Fatalf("image was not served intact: %d", response.Code)
		}
		title := fmt.Sprintf("首页内容 %d", runID)
		input := fmt.Sprintf(`{"title":%q,"image":%q,"bikeId":1,"status":"published","sort":0}`, title, media.Data.URL)
		banner := request(t, api, "POST", admin+"/banners", operatorToken, input, 200)
		path := fmt.Sprintf("/banners/%.0f", banner["id"])
		request(t, api, "GET", admin+path, operatorToken, "", 200)
		home := request(t, api, "GET", client+"/home", "", "", 200)
		if home["banners"].([]any)[0].(map[string]any)["title"] != title {
			t.Fatal("published banner missing")
		}
		request(t, api, "PUT", admin+path, operatorToken, strings.Replace(input, "published", "offline", 1), 200)
		request(t, api, "GET", admin+"/banners", operatorToken, "", 200)
		request(t, api, "POST", admin+"/news", operatorToken, strings.Replace(input, "{", `{"summary":"新车试驾",`, 1), 200)
		request(t, api, "GET", admin+"/news", operatorToken, "", 200)

		userPath := fmt.Sprintf("/users/%d/status", userID)
		request(t, api, "PUT", admin+userPath, adminToken, `{"status":"disabled"}`, 200)
		request(t, api, "GET", client+"/me", tokenA, "", 401)
		for _, tc := range []struct {
			name, username, password string
			status, code             int
			message                  string
		}{
			{"disabled user with correct password", usernameA, appPassword, 403, 1011, "账号已被停用，请联系管理员"},
			{"disabled user with wrong password", usernameA, "wrong", 401, 401, "账号或密码错误"},
			{"active user with wrong password", usernameB, "wrong", 401, 401, "账号或密码错误"},
			{"unknown user", usernameA + "-missing", appPassword, 401, 401, "账号或密码错误"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodPost, client+"/auth/login",
					strings.NewReader(loginBody(tc.username, tc.password)))
				req.Header.Set("Content-Type", "application/json")
				response := httptest.NewRecorder()
				api.ServeHTTP(response, req)
				var envelope struct {
					Code    int
					Message string
					Data    json.RawMessage
				}
				if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
					t.Fatal(err)
				}
				if response.Code != tc.status || envelope.Code != tc.code ||
					envelope.Message != tc.message || string(envelope.Data) != "null" {
					t.Fatalf("login: got HTTP %d and %s, want HTTP %d, code %d, message %q and null data",
						response.Code, response.Body, tc.status, tc.code, tc.message)
				}
			})
		}
		var disabledSessions int64
		if err := db.Table("app_session").Where("user_id = ?", userID).Count(&disabledSessions).Error; err != nil {
			t.Fatal(err)
		}
		if disabledSessions != 0 {
			t.Fatalf("disabled user has %d sessions, want 0", disabledSessions)
		}
		request(t, api, "PUT", admin+userPath, adminToken, `{"status":"active"}`, 200)
		request(t, api, "GET", client+"/me", tokenA, "", 401)
		refreshed := login(client, usernameA, appPassword)["token"].(string)
		if err := db.Table("app_session").Where("token_digest = ?", tokenDigest(refreshed)).
			Update("expires_at", time.Now().UTC().Add(-time.Minute)).Error; err != nil {
			t.Fatal(err)
		}
		request(t, api, "GET", client+"/me", refreshed, "", 401)
		request(t, api, "POST", client+"/auth/logout", tokenB, "", 200)
		request(t, api, "GET", client+"/me", tokenB, "", 401)
	})

	t.Run("analytics and admin entrypoint", func(t *testing.T) {
		url := admin + "/analytics/overview?from=2026-11-23&to=2026-11-29"
		report := request(t, api, "GET", url, adminToken, "", 200)
		if report["source"] != "simulated" || len(report["trend"].([]any)) != 7 || len(report["funnel"].([]any)) != 3 {
			t.Fatalf("invalid reporting data: %v", report)
		}
		request(t, api, "GET", admin+"/analytics/overview?from=2026-01-01&to=2026-11-29", adminToken, "", 400)
		notes := request(t, api, "POST", admin+"/analytics/insights?from=2026-11-23&to=2026-11-29", adminToken, "", 200)
		if notes["text"] != "测试解读" {
			t.Fatal("model response was not returned")
		}
		if status, code := runAPI(New(db, ""), "POST", admin+"/analytics/insights", adminToken, ""); status != 503 || code != 1007 {
			t.Fatalf("model configuration fallback: %d / %d", status, code)
		}
		for _, path := range []string{"/admin/", "/admin/app.js", "/admin/style.css"} {
			response := httptest.NewRecorder()
			api.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
			if response.Code != 200 || response.Body.Len() == 0 {
				t.Fatalf("admin UI asset %s unavailable", path)
			}
		}
	})
}

func runAPI(api http.Handler, method, path, token, body string) (int, int) {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	api.ServeHTTP(response, req)
	var result struct{ Code int }
	if json.Unmarshal(response.Body.Bytes(), &result) != nil {
		return response.Code, -1
	}
	return response.Code, result.Code
}
