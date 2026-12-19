package menu

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"auto-bgi/Mihoyo"
	"auto-bgi/MysSignIn"
	"auto-bgi/abgiAi"
	"auto-bgi/genshin/moongazer"
	"auto-bgi/genshin/teamrecommend"
	"github.com/gin-gonic/gin"
)

// moongazerRecommendationReader 将根模块共享数据库适配为子模块读取接口。
type moongazerRecommendationReader struct {
	db *sql.DB
}

// ReadMoongazer 读取用户明确指定的 UID 和快照，不执行数据源回退。
func (reader moongazerRecommendationReader) ReadMoongazer(ctx context.Context, uid string, snapshotID *int64) (teamrecommend.Snapshot, error) {
	snapshot, err := moongazer.ReadRecommendationSnapshot(ctx, reader.db, uid, snapshotID)
	if err != nil {
		return teamrecommend.Snapshot{}, err
	}
	return teamrecommend.SnapshotFromMoongazer(snapshot), nil
}

// mysRecommendationReader 通过账户管理器取得凭据，再调用已有米游社角色详情实现。
type mysRecommendationReader struct {
	manager *MysSignIn.Manager
}

// ReadMys 严格校验账户与 UID、区服的归属后读取角色面板。
func (reader mysRecommendationReader) ReadMys(ctx context.Context, request teamrecommend.MysRequest) (teamrecommend.Snapshot, error) {
	if reader.manager == nil {
		return teamrecommend.Snapshot{}, errors.New("米游社账户管理器未初始化")
	}
	accountID := strings.TrimSpace(string(request.AccountID))
	uid := strings.TrimSpace(string(request.UID))
	region := strings.TrimSpace(request.Region)
	matched, err := reader.manager.HasRole(accountID, uid, region)
	if err != nil {
		return teamrecommend.Snapshot{}, err
	}
	if !matched {
		return teamrecommend.Snapshot{}, errors.New("指定米游社账户不包含该 UID 和区服")
	}
	credentials, err := reader.manager.GetAccountCredentials(accountID)
	if err != nil {
		return teamrecommend.Snapshot{}, err
	}
	info, err := Mihoyo.FetchCharacterDetailsByCookie(credentials.Cookie, uid, region)
	if err != nil {
		return teamrecommend.Snapshot{}, err
	}
	result := teamrecommend.Snapshot{Source: "mys", UID: info.Role.GameUID, Characters: make([]teamrecommend.Character, 0, len(info.Avatars))}
	for _, avatar := range info.Avatars {
		item := teamrecommend.Character{Name: avatar.Name, Element: avatar.Element, Constellation: avatar.ActivedConstellationNum, Level: avatar.Level}
		if avatar.Weapon.Name != "" {
			item.CurrentWeapon = &teamrecommend.Weapon{Name: avatar.Weapon.Name, Level: avatar.Weapon.Level, Refinement: avatar.Weapon.AffixLevel}
		}
		result.Characters = append(result.Characters, item)
	}
	return result, nil
}

// registerTeamRecommendationRoutes 组装三个根模块适配器并挂载推荐接口。
func registerTeamRecommendationRoutes(authenticated *gin.RouterGroup, configDB *sql.DB) {
	manager, _ := MysSignIn.DefaultManager()
	teamrecommend.RegisterRoutes(authenticated, teamrecommend.Dependencies{AI: abgiAi.NewAIClient(), Moongazer: moongazerRecommendationReader{db: configDB}, Mys: mysRecommendationReader{manager: manager}})
}
