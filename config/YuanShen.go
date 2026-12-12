package config

import (
	"auto-bgi/genshin/mysaccount"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"math/rand"
	"net/url"
	"sort"
	"strings"
	"time"
)

type GameRoleInfo struct {
	GameId     string `json:"game_uid"`
	Region     string `json:"region"`
	GameRoleId string `json:"game_role_id"`
	GameBiz    string `json:"game_biz"`
	NicName    string `json:"nickname"`
	Level      int    `json:"level"`
	IsChosen   bool   `json:"is_chosen"`
	RegionName string `json:"region_name"`
}

// GameRoleFromIdentity 保留旧调用方需要的角色字段，不维护第二份全局角色列表。
func GameRoleFromIdentity(identity mysaccount.Identity) GameRoleInfo {
	r := identity.Role
	return GameRoleInfo{GameId: identity.UID, Region: identity.Region, NicName: r.Nickname, Level: r.Level, RegionName: r.RegionName, GameRoleId: r.GameRoleID, GameBiz: r.GameBiz, IsChosen: true}
}

// CurrentGameRole 让所有旧查询统一读取账户管理中的默认身份。
func CurrentGameRole() (GameRoleInfo, bool) {
	identity, err := mysaccount.DefaultIdentity(false)
	if err != nil {
		return GameRoleInfo{}, false
	}
	return GameRoleFromIdentity(identity), true
}

func CreateSecret2(apiSalt2, urlStr string) string {
	t := time.Now().Unix()
	r := rand.Intn(100000) + 100000 // 100000-199999
	b := ""
	q := ""

	parsedUrl, err := url.Parse(urlStr)
	if err != nil {
		// handle error if necessary
		return ""
	}

	if parsedUrl.RawQuery != "" {
		queryParams := strings.Split(parsedUrl.RawQuery, "&")
		sort.Strings(queryParams)
		q = strings.Join(queryParams, "&")
	}

	data := fmt.Sprintf("salt=%s&t=%d&r=%d&b=%s&q=%s", apiSalt2, t, r, b, q)
	hashBytes := md5.Sum([]byte(data))
	check := hex.EncodeToString(hashBytes[:])

	result := fmt.Sprintf("%d,%d,%s", t, r, check)
	return result
}

// 旅行札记协议由原神账户服务维护，宿主保留类型别名以兼容现有调用。
type TravelsDiaryDetail = mysaccount.DiaryDetail
type TravelsDiaryDetailList = mysaccount.DiaryItem

// DefaultDiaryIdentity 一次性取得默认角色与凭据，禁止分别读取造成切换串号。
func DefaultDiaryIdentity() (GameRoleInfo, string, error) {
	identity, err := mysaccount.DefaultIdentity(true)
	if err != nil {
		return GameRoleInfo{}, "", err
	}
	return GameRoleFromIdentity(identity), identity.Cookie, nil
}

// GetTravelsDiaryDetailAsync 兼容旧入口，使用同一份默认快照完成请求。
func GetTravelsDiaryDetailAsync(month, typeID, page int) (TravelsDiaryDetail, error) {
	role, cookie, err := DefaultDiaryIdentity()
	if err != nil {
		return TravelsDiaryDetail{}, err
	}
	return GetTravelsDiaryDetailAsyncForRole(cookie, role.GameId, role.Region, month, typeID, page)
}

// GetTravelsDiaryDetailAsyncForRole 显式身份不回退到默认账户或旧文件。
func GetTravelsDiaryDetailAsyncForRole(cookie, uid, region string, month, typeID, page int) (TravelsDiaryDetail, error) {
	// 由札记模块根据已校验的角色区服选择国服或国际服服务。
	return mysaccount.FetchDiaryPage(nil, "", cookie, uid, region, month, typeID, page)
}
