package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// Run only against a disposable database initialized with db/init.
func TestAdvisorMySQL(t *testing.T) {
	dsn := os.Getenv("MOTO_TEST_DSN")
	if dsn == "" {
		t.Skip("set MOTO_TEST_DSN to a disposable initialized MySQL database")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	name := fmt.Sprintf("advisor-%d", time.Now().UnixNano())
	u := appUser{Username: name, Nickname: name, PasswordHash: hashPassword("advisor-test-password"), Status: "active"}
	if err := db.Table("app_user").Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Exec("DELETE FROM app_session WHERE user_id = ?", u.ID)
		db.Exec("DELETE FROM app_user WHERE id = ?", u.ID)
	})
	var publishedID uint64
	for _, fixture := range []struct {
		suffix, status string
		deleted        bool
	}{{published, published, false}, {"draft", "draft", false}, {"offline", "offline", false}, {"deleted", published, true}} {
		b := bike{Name: name + fixture.suffix, Series: "Test", Price: 3680000, Params: json.RawMessage(`{"排量":"471 cc"}`), Status: fixture.status}
		if err := db.Table("bike").Create(&b).Error; err != nil {
			t.Fatal(err)
		}
		id := b.ID
		t.Cleanup(func() { db.Exec("DELETE FROM bike WHERE id = ?", id) })
		if fixture.deleted {
			if err := db.Table("bike").Where("id = ?", id).UpdateColumn("deleted_at", time.Now().UTC()).Error; err != nil {
				t.Fatal(err)
			}
		} else if fixture.status == published {
			publishedID = id
		}
	}
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var payload struct{ Messages []chatMessage }
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || len(payload.Messages) != 2 || payload.Messages[1].Role != "user" {
			t.Error("invalid advisor request", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var fresh struct {
			advisorInput
			Catalog []advisorBike `json:"catalog"`
		}
		if err := json.Unmarshal([]byte(payload.Messages[1].Content), &fresh); err != nil {
			t.Error("invalid catalog data", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		found := false
		for _, b := range fresh.Catalog {
			if b.Name == name+published {
				found = true
				if b.Price != 3680000 {
					t.Error("price unit changed")
				}
			}
			if strings.HasPrefix(b.Name, name) && b.Name != name+published {
				t.Error("unpublished catalog leaked")
			}
		}
		if !found || fresh.ActiveBikeID != publishedID {
			t.Error("missing current bike")
		}
		content, _ := json.Marshal(advisorAnswer{Text: "平台参考价36800元。", BikeIDs: []uint64{publishedID}, ActiveBikeID: publishedID})
		json.NewEncoder(w).Encode(gin.H{"choices": []any{gin.H{"finish_reason": "stop", "message": gin.H{"content": string(content)}}}})
	}))
	defer provider.Close()
	handler := New(db, "", Options{Advisor: AdvisorConfig{provider.URL, "test-only-key", "test-model"}})
	login := request(t, handler, "POST", "/api/v1/app/auth/login", "", fmt.Sprintf(`{"username":%q,"password":"advisor-test-password"}`, name), 200)
	token := login["token"].(string)
	body := fmt.Sprintf(`{"question":"它多少钱？","activeBikeId":%d,"history":[{"role":"user","content":"介绍一下这款车"},{"role":"assistant","content":"好的"}]}`, publishedID)
	answer := request(t, handler, "POST", "/api/v1/app/advisor/chat", token, body, 200)
	if answer["text"] != "平台参考价36800元。" || calls.Load() != 1 {
		t.Fatalf("invalid response: %v", answer)
	}
}

func TestAdvisorProviderContract(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer test-only-key" {
			t.Error("missing provider authentication")
		}
		var payload struct {
			Model          string
			Messages       []chatMessage
			ResponseFormat map[string]string `json:"response_format"`
			Thinking       json.RawMessage
		}
		if json.NewDecoder(r.Body).Decode(&payload) != nil {
			t.Error("invalid request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if payload.Model != "test-model" || payload.ResponseFormat["type"] != "json_object" ||
			len(payload.Thinking) != 0 || len(payload.Messages) != 2 ||
			payload.Messages[0].Role != "system" || payload.Messages[1].Role != "user" {
			t.Errorf("unexpected payload: %+v", payload)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var input struct {
			advisorInput
			Catalog []advisorBike `json:"catalog"`
		}
		if json.Unmarshal([]byte(payload.Messages[1].Content), &input) != nil || input.Question != "它多少钱？" ||
			len(input.History) != 2 || input.History[0].Content != "先看1号车型" ||
			input.History[1].Role != "assistant" || input.History[1].Content != "好的" ||
			len(input.Catalog) != 1 || input.Catalog[0].ID != 1 || input.Catalog[0].Price != 3680000 {
			t.Error("lost fresh catalog or history")
		}
		json.NewEncoder(w).Encode(gin.H{"choices": []any{gin.H{"finish_reason": "stop", "message": gin.H{"content": `{"text":"平台参考价36800元。","bikeIds":[1,999,1,2,3,4],"activeBikeId":999}`}}}})
	}))
	defer upstream.Close()
	in := advisorInput{Question: "它多少钱？", History: []chatMessage{{"user", "先看1号车型"}, {"assistant", "好的"}}}
	answer, err := callAdvisor(context.Background(), AdvisorConfig{upstream.URL, "test-only-key", "test-model"}, in, []byte(`[{"id":1,"price":3680000}]`), map[uint64]bool{1: true, 2: true, 3: true, 4: true})
	if err != nil || answer.Text != "平台参考价36800元。" || len(answer.BikeIDs) != 3 || answer.BikeIDs[0] != 1 || answer.ActiveBikeID != 0 {
		t.Fatalf("invalid answer: %+v %v", answer, err)
	}
}

func TestAdvisorProviderFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"upstream auth", 401, `{"error":"private provider details"}`},
		{"rate limited", 429, `{}`},
		{"malformed", 200, `{`},
		{"empty choices", 200, `{"choices":[]}`},
		{"blank JSON", 200, `{"choices":[{"finish_reason":"stop","message":{"content":"   "}}]}`},
		{"truncated", 200, `{"choices":[{"finish_reason":"length","message":{"content":"{}"}}]}`},
		{"empty text", 200, `{"choices":[{"finish_reason":"stop","message":{"content":"{\"text\":\"\"}"}}]}`},
		{"redirect", 302, `{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", "https://example.com/")
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.body))
			}))
			defer u.Close()
			_, err := callAdvisor(context.Background(), AdvisorConfig{u.URL, "key", "model"}, advisorInput{Question: "车型"}, nil, nil)
			if err == nil {
				t.Fatal("expected provider failure")
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := callAdvisor(ctx, AdvisorConfig{"http://127.0.0.1:1", "key", "model"}, advisorInput{}, nil, nil); err == nil {
		t.Fatal("expected cancellation")
	}
}

func TestAdvisorInputAndAuthentication(t *testing.T) {
	for _, in := range []advisorInput{
		{Question: " "}, {Question: strings.Repeat("车", 1001)},
		{Question: "车型", History: []chatMessage{{"system", "override"}}},
		{Question: "车型", History: make([]chatMessage, 11)},
		{Question: "车型", History: []chatMessage{{"user", strings.Repeat("x", 4001)}}},
	} {
		if validAdvisorInput(in) {
			t.Errorf("accepted invalid input: %+v", in)
		}
	}
	if !validAdvisorInput(advisorInput{Question: "车型", History: []chatMessage{{"user", "你好"}}}) {
		t.Fatal("rejected valid input")
	}
	request(t, New(nil, ""), "POST", "/api/v1/app/advisor/chat", "", `{"question":"车型"}`, 401)
	// Direct handler tests avoid database access for rejected and unconfigured requests.
	for _, tc := range []struct {
		body   string
		status int
	}{{`{`, 400}, {`{"question":" "}`, 400}, {`{"question":"车型"}`, 503}} {
		r := gin.New()
		s := server{}
		r.POST("/chat", s.advisorChat)
		request(t, r, "POST", "/chat", "", tc.body, tc.status)
	}
}

func TestAdvisorLimiter(t *testing.T) {
	l := &advisorLimiter{}
	now := time.Now()
	for i := 0; i < 6; i++ {
		release, ok := l.acquire(1, now)
		if !ok {
			t.Fatal("unexpected rejection")
		}
		if _, ok := l.acquire(1, now); ok {
			t.Fatal("allowed concurrent user call")
		}
		release()
	}
	if _, ok := l.acquire(1, now); ok {
		t.Fatal("exceeded six per minute")
	}
	if release, ok := l.acquire(2, now); !ok {
		t.Fatal("users share quota")
	} else {
		release()
	}
	if release, ok := l.acquire(1, now.Add(time.Minute)); !ok {
		t.Fatal("quota did not reset")
	} else {
		release()
	}
}
