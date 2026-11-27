package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestInvalidCatalogRequests(t *testing.T) {
	api := New(nil, "")
	request(t, api, "GET", "/api/v1/app/bikes?page=0", "", "", 400)
	request(t, api, "GET", "/api/v1/app/bikes?minPrice=2&maxPrice=1", "", "", 400)
	request(t, api, "GET", "/api/v1/app/bikes/-1", "", "", 400)
	request(t, api, "POST", "/api/v1/admin/bikes", "", "{}", 401)
}

func TestCatalogMySQL(t *testing.T) {
	dsn := os.Getenv("MOTO_TEST_DSN")
	if dsn == "" {
		t.Skip("set MOTO_TEST_DSN to a disposable MySQL database initialized with db/init")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	api := New(db, "4000001234")
	const app, admin = "/api/v1/app", "/api/v1/admin"
	const password = "integration-test-only"
	username := fmt.Sprintf("verify-%d", time.Now().UnixNano())
	if err := BootstrapAdmin(db, username, password); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Exec("DELETE FROM admin_session WHERE admin_id IN (SELECT id FROM admin_user WHERE username = ?)", username).Error; err != nil {
			t.Error(err)
		}
		if err := db.Exec("DELETE FROM admin_user WHERE username = ?", username).Error; err != nil {
			t.Error(err)
		}
	})
	login := request(t, api, "POST", admin+"/auth/login", "", fmt.Sprintf(`{"username":%q,"password":%q}`, username, password), 200)
	token, ok := login["token"].(string)
	if !ok || token == "" {
		t.Fatalf("empty login token: %v", login)
	}
	request(t, api, "GET", "/healthz", "", "", 200)
	home := request(t, api, "GET", app+"/home", "", "", 200)
	if len(home["banners"].([]any)) < 3 || len(home["news"].([]any)) == 0 {
		t.Fatalf("missing initialized home content: %v", home)
	}
	input := fmt.Sprintf(`{"name":%q,"series":"Verification","price":110000,"params":{"Capacity":"200 cc"},"cover":"https://example.com/cover.png","status":"draft","images":[{"url":"https://example.com/detail.png","type":"detail","sort":10}]}`, username)
	created := request(t, api, "POST", admin+"/bikes", token, input, 200)
	id := int64(created["id"].(float64))
	t.Cleanup(func() {
		if err := db.Exec("DELETE FROM bike_image WHERE bike_id = ?", id).Error; err != nil {
			t.Error(err)
		}
		if err := db.Exec("DELETE FROM bike WHERE id = ?", id).Error; err != nil {
			t.Error(err)
		}
	})
	path := "/bikes/" + strconv.FormatInt(id, 10)
	request(t, api, "GET", app+path, "", "", 404)
	request(t, api, "PUT", admin+path, token, strings.Replace(input, `"draft"`, `"published"`, 1), 200)
	detail := request(t, api, "GET", app+path, "", "", 200)
	if len(detail["images"].([]any)) != 1 || detail["contactPhone"] != "4000001234" || detail["params"].(map[string]any)["Capacity"] != "200 cc" {
		t.Fatalf("unexpected published details: %v", detail)
	}
	filter := app + "/bikes?keyword=" + username + "&minPrice=110000&maxPrice=110000"
	page := request(t, api, "GET", filter, "", "", 200)
	if page["total"] != float64(1) || len(page["list"].([]any)) != 1 || page["pageSize"] != float64(10) {
		t.Fatalf("unexpected exact-price page: %v", page)
	}
	request(t, api, "DELETE", admin+path, token, "", 200)
	request(t, api, "GET", app+path, "", "", 404)
	page = request(t, api, "GET", filter, "", "", 200)
	if page["total"] != float64(0) || len(page["list"].([]any)) != 0 {
		t.Fatalf("deleted bike still listed: %v", page)
	}
	request(t, api, "POST", admin+"/auth/logout", token, "", 200)
	request(t, api, "GET", admin+"/me", token, "", 401)
}

func request(t *testing.T, api http.Handler, method, path, token, body string, status int) map[string]any {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	api.ServeHTTP(response, req)
	if response.Code != status {
		t.Fatalf("%s %s: expected status %d, got %d (%s)", method, path, status, response.Code, response.Body)
	}
	var envelope struct {
		Code int
		Data map[string]any
	}
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("%s %s: invalid JSON: %v", method, path, err)
	}
	if (status == 200) != (envelope.Code == 0) {
		t.Fatalf("%s %s: unexpected business code %d", method, path, envelope.Code)
	}
	return envelope.Data
}
