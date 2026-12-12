package menu

import (
	"auto-bgi/auth"
	"auto-bgi/models"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type homeFavoriteMenuRequest struct {
	MenuKey    string `json:"menuKey"`
	MenuText   string `json:"menuText"`
	GroupKey   string `json:"groupKey"`
	GroupTitle string `json:"groupTitle"`
}

type homeFavoriteMenuOrderRequest struct {
	MenuKeys []string `json:"menuKeys"`
}

func normalizeFavoriteMenuRequest(req *homeFavoriteMenuRequest) {
	req.MenuKey = strings.TrimSpace(req.MenuKey)
	req.MenuText = strings.TrimSpace(req.MenuText)
	req.GroupKey = strings.TrimSpace(req.GroupKey)
	req.GroupTitle = strings.TrimSpace(req.GroupTitle)
}

func ListHomeFavoriteMenus(c *gin.Context) {
	userKey := auth.GetAuthUserKey(c)
	var list []models.HomeFavoriteMenu
	if err := models.DB.Where("user_key = ?", userKey).
		Order("sort asc").
		Order("id asc").
		Find(&list).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "查询常用菜单失败",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": list,
	})
}

func SaveHomeFavoriteMenu(c *gin.Context) {
	var req homeFavoriteMenuRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":  400,
			"error": "请求参数无效",
		})
		return
	}

	normalizeFavoriteMenuRequest(&req)
	if req.MenuKey == "" || req.MenuText == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":  400,
			"error": "菜单标识和名称不能为空",
		})
		return
	}

	userKey := auth.GetAuthUserKey(c)
	var record models.HomeFavoriteMenu
	err := models.DB.Transaction(func(tx *gorm.DB) error {
		queryErr := tx.Where("user_key = ? AND menu_key = ?", userKey, req.MenuKey).First(&record).Error
		if queryErr != nil && !errors.Is(queryErr, gorm.ErrRecordNotFound) {
			return queryErr
		}

		if err := tx.Model(&models.HomeFavoriteMenu{}).
			Where("user_key = ? AND menu_key <> ?", userKey, req.MenuKey).
			Update("sort", gorm.Expr("sort + 1")).Error; err != nil {
			return err
		}

		record.UserKey = userKey
		record.MenuKey = req.MenuKey
		record.MenuText = req.MenuText
		record.GroupKey = req.GroupKey
		record.GroupTitle = req.GroupTitle
		record.Sort = 0

		if record.ID == 0 {
			return tx.Create(&record).Error
		}
		return tx.Save(&record).Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "保存常用菜单失败",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": record,
	})
}

func ReorderHomeFavoriteMenus(c *gin.Context) {
	var req homeFavoriteMenuOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":  400,
			"error": "请求参数无效",
		})
		return
	}

	userKey := auth.GetAuthUserKey(c)
	var list []models.HomeFavoriteMenu
	if err := models.DB.Where("user_key = ?", userKey).
		Order("sort asc").
		Order("id asc").
		Find(&list).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "读取常用菜单失败",
		})
		return
	}

	existsMap := make(map[string]models.HomeFavoriteMenu, len(list))
	finalOrder := make([]string, 0, len(list))
	for _, item := range list {
		existsMap[item.MenuKey] = item
	}

	for _, menuKey := range req.MenuKeys {
		menuKey = strings.TrimSpace(menuKey)
		if menuKey == "" {
			continue
		}
		if _, ok := existsMap[menuKey]; !ok {
			continue
		}
		finalOrder = append(finalOrder, menuKey)
		delete(existsMap, menuKey)
	}

	for _, item := range list {
		if _, ok := existsMap[item.MenuKey]; ok {
			finalOrder = append(finalOrder, item.MenuKey)
		}
	}

	if err := models.DB.Transaction(func(tx *gorm.DB) error {
		for idx, menuKey := range finalOrder {
			if err := tx.Model(&models.HomeFavoriteMenu{}).
				Where("user_key = ? AND menu_key = ?", userKey, menuKey).
				Update("sort", idx).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "保存常用菜单排序失败",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": finalOrder,
	})
}

func DeleteHomeFavoriteMenu(c *gin.Context) {
	menuKey := strings.TrimSpace(c.Query("menuKey"))
	if menuKey == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":  400,
			"error": "menuKey 不能为空",
		})
		return
	}

	userKey := auth.GetAuthUserKey(c)
	if err := models.DB.Where("user_key = ? AND menu_key = ?", userKey, menuKey).
		Delete(&models.HomeFavoriteMenu{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "删除常用菜单失败",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
	})
}
