package models

import "time"

type HomeFavoriteMenu struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	UserKey    string    `gorm:"size:128;index:idx_home_favorite_user_menu,unique" json:"userKey"`
	MenuKey    string    `gorm:"size:128;index:idx_home_favorite_user_menu,unique" json:"menuKey"`
	MenuText   string    `gorm:"size:128" json:"menuText"`
	GroupKey   string    `gorm:"size:64" json:"groupKey"`
	GroupTitle string    `gorm:"size:64" json:"groupTitle"`
	Sort       int       `gorm:"column:sort;index" json:"sort"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

func (HomeFavoriteMenu) TableName() string {
	return "home_favorite_menu"
}
