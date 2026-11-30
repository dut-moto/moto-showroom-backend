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
	activities := []string{"城市试驾体验", "探险车型讲解", "周末摩托交流会", "长途旅行装备分享", "运动车型开放日"}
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
		for index, title := range activities {
			var count int64
			if err := tx.Table("activity").Where("title = ?", title).Count(&count).Error; err != nil {
				return err
			}
			if count != 0 {
				continue
			}
			start := now.UTC().AddDate(0, 0, 7+index)
			item := Activity{Title: title, Cover: demoCover, Description: "实训演示活动。", Location: "MotoShowroom 展厅",
				StartAt: start, EndAt: start.Add(2 * time.Hour), Quota: int64(10 + index*5), Status: published}
			if err := tx.Table("activity").Create(&item).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
