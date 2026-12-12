package menu

import (
	"auto-bgi/auth"
	"auto-bgi/models"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type userHotKeyShortcutRequest struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
	Key  string `json:"key"`
}

func normalizeUserHotKeyShortcutRequest(req *userHotKeyShortcutRequest) {
	req.Name = strings.TrimSpace(req.Name)
	req.Key = strings.TrimSpace(req.Key)
}

func ListUserHotKeyShortcuts(c *gin.Context) {
	userKey := auth.GetAuthUserKey(c)
	var list []models.UserHotKeyShortcut
	if err := models.DB.Where("user_key = ?", userKey).
		Order("sort asc").
		Order("id asc").
		Find(&list).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "查询自定义快捷键失败",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": list,
	})
}

func SaveUserHotKeyShortcut(c *gin.Context) {
	var req userHotKeyShortcutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":  400,
			"error": "请求参数无效",
		})
		return
	}

	normalizeUserHotKeyShortcutRequest(&req)
	if req.Name == "" || req.Key == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":  400,
			"error": "快捷键名称和按键不能为空",
		})
		return
	}
	if len([]rune(req.Name)) > 128 || len([]rune(req.Key)) > 64 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":  400,
			"error": "快捷键名称或按键过长",
		})
		return
	}

	userKey := auth.GetAuthUserKey(c)
	var record models.UserHotKeyShortcut
	err := models.DB.Transaction(func(tx *gorm.DB) error {
		var queryErr error
		if req.ID != 0 {
			queryErr = tx.Where("user_key = ? AND id = ?", userKey, req.ID).First(&record).Error
		} else {
			queryErr = tx.Where("user_key = ? AND name = ?", userKey, req.Name).First(&record).Error
		}
		if queryErr != nil && !errors.Is(queryErr, gorm.ErrRecordNotFound) {
			return queryErr
		}

		if record.ID == 0 {
			var maxSort int
			if err := tx.Model(&models.UserHotKeyShortcut{}).
				Where("user_key = ?", userKey).
				Select("COALESCE(MAX(sort), -1)").
				Scan(&maxSort).Error; err != nil {
				return err
			}
			record.UserKey = userKey
			record.Sort = maxSort + 1
		}

		record.Name = req.Name
		record.KeyValue = req.Key
		return tx.Save(&record).Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "保存自定义快捷键失败",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": record,
	})
}

func DeleteUserHotKeyShortcut(c *gin.Context) {
	id, err := strconv.ParseUint(strings.TrimSpace(c.Query("id")), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":  400,
			"error": "快捷键 ID 无效",
		})
		return
	}

	userKey := auth.GetAuthUserKey(c)
	if err := models.DB.Where("user_key = ? AND id = ?", userKey, id).
		Delete(&models.UserHotKeyShortcut{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":  500,
			"error": "删除自定义快捷键失败",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
	})
}
