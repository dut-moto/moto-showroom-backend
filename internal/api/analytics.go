package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type AnalysisConfig struct {
	Endpoint string
	APIKey   string
	Model    string
}

const deepSeekChatEndpoint = "https://api.deepseek.com/chat/completions"

const analyticsInsightsPrompt = `你在为摩托车展示小程序的运营人员撰写数据解读。首页引导用户浏览车型和活动，车型页帮助用户了解和挑选摩托车，活动详情页帮助用户了解活动并报名。
用简洁中文写三段纯文本。第一段用每日 PV 概括访问趋势。第二段分别比较各页面的访问量和平均停留时长，并结合页面用途解读。第三段比较首页到活动详情、活动详情到报名成功的转化，选一个优先优化的环节，围绕活动时间、地点、名额或报名入口给出一项具体动作。
每段从指标或运营动作写起。模块指标按页面比较，转化路径以漏斗为准，转化率以上一阶段为分母。原因尚未明确时，直接写可验证的运营动作。使用给定指标及可直接计算的比例，省略导语、来源说明和自我声明。`

type dailyVisits struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type moduleVisits struct {
	Name       string `json:"name"`
	Count      int    `json:"count"`
	AvgSeconds int    `json:"avgSeconds"`
}

type analyticsReport struct {
	Source  string         `json:"source,omitempty"`
	Trend   []dailyVisits  `json:"trend"`
	Modules []moduleVisits `json:"modules"`
	Funnel  []moduleVisits `json:"funnel"`
}

// Each simulated visit starts on the home page. The same session can continue
// to the catalog, activity detail and a successful signup.
func simulatedReport(start, end time.Time) analyticsReport {
	report := analyticsReport{
		Trend:   []dailyVisits{},
		Modules: []moduleVisits{{Name: "首页"}, {Name: "车型"}, {Name: "活动详情"}},
		Funnel:  []moduleVisits{{Name: "访问首页"}, {Name: "浏览活动详情"}, {Name: "报名成功"}},
	}
	var seconds [3]int
	for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
		seed := day.YearDay()
		count := 20 + seed%19
		daily := dailyVisits{Date: day.Format(time.DateOnly)}
		for visitor := 0; visitor < count; visitor++ {
			daily.Count++
			report.Modules[0].Count++
			seconds[0] += 8 + (seed+visitor)%25
			report.Funnel[0].Count++
			if (seed+visitor)%3 != 0 {
				daily.Count++
				report.Modules[1].Count++
				seconds[1] += 16 + (seed+visitor)%28
			}
			if (seed+visitor)%2 == 0 {
				daily.Count++
				report.Modules[2].Count++
				seconds[2] += 30 + (seed+visitor)%30
				report.Funnel[1].Count++
				if (seed+visitor)%4 == 0 {
					report.Funnel[2].Count++
				}
			}
		}
		report.Trend = append(report.Trend, daily)
	}
	for i, module := range report.Modules {
		if module.Count != 0 {
			report.Modules[i].AvgSeconds = seconds[i] / module.Count
		}
	}
	return report
}

func analyticsDates(c *gin.Context) (time.Time, time.Time, bool) {
	today := time.Now().In(time.FixedZone("CST", 8*3600)).Format(time.DateOnly)
	end, endErr := time.Parse(time.DateOnly, c.DefaultQuery("to", today))
	start, startErr := time.Parse(time.DateOnly, c.DefaultQuery("from", end.AddDate(0, 0, -6).Format(time.DateOnly)))
	if startErr != nil || endErr != nil || end.Before(start) || end.After(start.AddDate(0, 0, 30)) {
		invalid(c, "日期格式为 YYYY-MM-DD，区间最长 31 天")
		return start, end, false
	}
	return start, end, true
}

func (s server) analyticsOverview(c *gin.Context) {
	start, end, valid := analyticsDates(c)
	if valid {
		report := simulatedReport(start, end)
		report.Source = "simulated"
		ok(c, report)
	}
}

func (s server) analyticsInsights(c *gin.Context) {
	start, end, valid := analyticsDates(c)
	if !valid {
		return
	}
	if s.analysis.Endpoint == "" || s.analysis.Model == "" {
		fail(c, http.StatusServiceUnavailable, 1007, "尚未配置分析模型，图表仍可使用")
		return
	}
	deepSeek := s.analysis.Endpoint == deepSeekChatEndpoint
	if deepSeek && strings.TrimSpace(s.analysis.APIKey) == "" {
		fail(c, http.StatusServiceUnavailable, 1007, "尚未配置 DeepSeek API Key，图表仍可使用")
		return
	}
	input, err := json.Marshal(simulatedReport(start, end))
	if err != nil {
		internalError(c, err)
		return
	}
	payload := gin.H{
		"model": s.analysis.Model,
		"messages": []gin.H{
			{"role": "system", "content": analyticsInsightsPrompt},
			{"role": "user", "content": string(input)},
		},
	}
	if deepSeek {
		payload["thinking"] = gin.H{"type": "disabled"}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		internalError(c, err)
		return
	}
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, s.analysis.Endpoint, bytes.NewReader(body))
	if err != nil {
		fail(c, http.StatusBadGateway, 1007, "分析模型地址无效")
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if s.analysis.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.analysis.APIKey)
	}
	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		fail(c, http.StatusBadGateway, 1007, "分析模型请求失败，请重试")
		return
	}
	defer resp.Body.Close()
	var result struct {
		Choices []struct {
			Message struct{ Content string }
		}
	}
	if resp.StatusCode != http.StatusOK ||
		json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result) != nil ||
		len(result.Choices) == 0 || strings.TrimSpace(result.Choices[0].Message.Content) == "" {
		fail(c, http.StatusBadGateway, 1007, fmt.Sprintf("分析模型未返回解读（HTTP %d）", resp.StatusCode))
		return
	}
	ok(c, gin.H{"text": result.Choices[0].Message.Content, "source": "simulated"})
}
