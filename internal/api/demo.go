package api

import (
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/gorm"
)

const demoCover = "https://placehold.co/1000x600/png?text=MotoShowroom"

func SeedDemoCatalog(db *gorm.DB, now time.Time) error {
	bikes := []struct {
		name, series string
		price        int64
		cc           int
	}{
		{"Summit 800", "Adventure", 5980000, 799}, {"Summit 450", "Adventure", 2980000, 449},
		{"Ridge 700", "Adventure", 4980000, 689}, {"Ridge 900", "Adventure", 7280000, 895},
		{"Metro 250", "Street", 1480000, 249}, {"Metro 400", "Street", 2290000, 399},
		{"Metro 650", "Street", 3750000, 649}, {"Apex 500", "Street", 3290000, 471},
		{"Apex 750", "Street", 4780000, 745}, {"Vector 400", "Sport", 2590000, 399},
		{"Vector 650", "Sport", 4680000, 649}, {"Vector 900", "Sport", 6780000, 899},
		{"Horizon 800", "Touring", 6380000, 799}, {"Horizon 1100", "Touring", 8880000, 1084},
		{"Crosswind 700", "Touring", 5480000, 689}, {"Harbor 350", "Cruiser", 2180000, 348},
		{"Harbor 650", "Cruiser", 3890000, 649}, {"Harbor 900", "Cruiser", 6390000, 895},
	}
	activities := []struct {
		title, location, description string
	}{
		{
			title: "城市试驾体验", location: "滨河骑行体验中心",
			description: "从东门签到后，先在静态区试坐 Metro 250 和 City 300，比较座姿、脚踏位置和原地推车的手感。想参加试驾的车友须携带对应准驾车型的驾驶证，穿包脚鞋，佩戴头盔和护具，在教练引导下分组体验封闭场地的起步、转弯和制动。只想看车的朋友也可以在展示区参加讲解。",
		},
		{
			title: "探险车型讲解", location: "山麓摩托工坊",
			description: "把 Summit 450 和 Ridge 700 并排放上展台，从轮胎花纹、离地间隙和站姿骑行空间看两款探险车的差别。技师会用一套空边箱演示行李左右配重，再带大家沿着实车走一圈，逐项辨认出发前要检查的位置。欢迎带着自己的装载或选车问题来现场交流。",
		},
		{
			title: "周末摩托交流会", location: "旧仓车友会客厅",
			description: "签到时领一张路线卡，标出你最喜欢的周末短途和沿路值得停留的一站。上半场由三位车友分享通勤、第一次跑山和雨天返程的经历，下半场围桌交换路线卡。刚开始看车也可以参加，有路线照片或保养笔记的朋友可以带来一起聊。",
		},
		{
			title: "长途旅行装备分享", location: "北岸旅行装备馆",
			description: "同一辆旅行车，周末轻装和多日出行该怎么打包？现场准备了边箱、尾包、雨衣和随车工具，大家可以拿着两日行程清单试装一遍，看看哪些物件要放在伸手就能拿到的位置。最后用绑带固定软包，逐项检查松动、遮挡车灯和靠近排气管的问题。",
		},
		{
			title: "运动车型开放日", location: "海湾机车公园",
			description: "Vector 650 和 Vector 900 将并排展示。先绕车观察整流罩、制动组件和脚踏布局，再在工作人员扶车时依次试坐，比较手腕、膝盖和上身的姿势。维修区留有拍照和问答时间，本场为静态开放日，车辆全程熄火展示。",
		},
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for index, demo := range bikes {
			var count int64
			if err := tx.Table("bike").Where("name = ?", demo.name).Count(&count).Error; err != nil {
				return err
			}
			if count != 0 {
				continue
			}
			params, err := json.Marshal(map[string]string{"排量": fmt.Sprintf("%d cc", demo.cc)})
			if err != nil {
				return err
			}
			item := bike{Name: demo.name, Series: demo.series, Price: demo.price, Params: params, Cover: demoCover, Status: published, Sort: (index + 5) * 10}
			if err := tx.Table("bike").Create(&item).Error; err != nil {
				return err
			}
		}
		for index, demo := range activities {
			var count int64
			if err := tx.Table("activity").Where("title = ?", demo.title).Count(&count).Error; err != nil {
				return err
			}
			if count != 0 {
				continue
			}
			start := now.UTC().AddDate(0, 0, 7+index)
			item := Activity{Title: demo.title, Cover: demoCover, Description: demo.description, Location: demo.location,
				StartAt: start, EndAt: start.Add(2 * time.Hour), Quota: int64(10 + index*5), Status: published}
			if err := tx.Table("activity").Create(&item).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
