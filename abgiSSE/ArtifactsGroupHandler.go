package abgiSSE

import (
	"auto-bgi/ArtifactsBulkSupply"
	"auto-bgi/Notice"
	"auto-bgi/autoLog"
	"auto-bgi/config"
	"auto-bgi/tools"
	"auto-bgi/warehouse"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

var dogFood = ArtifactsBulkSupply.DogFood{}

func OnStart() {

	decrypt, err := tools.Decrypt(config.Cfg.Account.SecretKey)
	if err != nil {
		autoLog.Sugar.Infof("密钥错误")
		return
	}

	runDebug := false
	abgiType := "noDebug"
	//查询今天狗粮批发是什么线路
	dogFoodLine := dogFood.DogFoodIsAOrB()
	//读取联机文件
	num := ReadFile("dogFoodNum.txt")

	if dogFoodLine == "" {
		autoLog.Sugar.Errorf("查询今天狗粮批发线路失败")
		runDebug = true
		abgiType = "debug"
	} else if dogFoodLine == "B" {
		runDebug = true
		abgiType = "debug"
	} else if num >= 100 {
		autoLog.Sugar.Infof("今天狗粮已经跑完，无需再跑")
		runDebug = true
		abgiType = "debug"
	}

	autoLog.Sugar.Infof("当前狗粮批发线路为：%s，是否调试：%t，上线类型：%s", dogFoodLine, runDebug, abgiType)

	ConnectErr := Connect(fmt.Sprintf("ws://%s/api/abgiWs/%s/%s/%s", decrypt, abgiType, config.Cfg.Account.Uid, config.Cfg.Account.Name), runDebug, nil)
	if ConnectErr != nil {
		autoLog.Sugar.Infof("上线失败")
		return

	}
	autoLog.Sugar.Infof("上线成功")
}

// 调试上线
func OnStartDebug() {
	decrypt, err := tools.Decrypt(config.Cfg.Account.SecretKey)
	if err != nil {
		autoLog.Sugar.Infof("密钥错误")
		return
	}
	ConnectErr := Connect(fmt.Sprintf("ws://%s/api/abgiWs/%s/%s/%s", decrypt, "debug", config.Cfg.Account.Uid, config.Cfg.Account.Name), true, nil)
	if ConnectErr != nil {
		autoLog.Sugar.Infof("上线失败")
		return

	}
	autoLog.Sugar.Infof("上线成功")
}

// WriteDogFoodNum 将联机狗粮经验写入当天的批发记录。
func WriteDogFoodNum(num string) {
	dogFood.WriteDogFoodNum(num)

	//标记是否已经正常跑完联机
	b, _ := strconv.Atoi(num)
	if b >= 10 {
		//写入文件
		format := time.Now().Format("2006-01-02")
		WriteFile("dogFoodNum.txt", format+"--"+num)

	}
}

// WriteDogFoodMoraNum 将联机摩拉写入当天的批发记录。
func WriteDogFoodMoraNum(num string) {
	dogFood.WriteDogFoodMoraNum(num)
}

func WriteFile(fileName string, content string) {
	err := os.WriteFile(fileName, []byte(content), 0644)
	if err != nil {
		autoLog.Sugar.Errorf("写入文件失败：%s", err)
	} else {
		autoLog.Sugar.Infof("写入文件成功：%s", content)
	}
}

// 读取
func ReadFile(fileName string) int {
	data, err := os.ReadFile(fileName)
	if err != nil {
		autoLog.Sugar.Errorf("联机狗粮读取文件失败：%s", err)
		return 0
	} else {
		autoLog.Sugar.Infof("联机狗粮Num：%s", string(data))

		s := string(data)

		split := strings.Split(s, "--")
		if len(split) != 2 {
			return 0
		}
		s2 := split[0]
		format := time.Now().Format("2006-01-02")
		if s2 != format {
			return 0
		}
		b, _ := strconv.Atoi(split[1])
		return b
	}
}

// 判断联机狗粮版本是否是最新版
func IsNewestVersion() (is bool, newV, nowV string) {
	// 联机狗粮版本状态统一读取新脚本屋，以支持用户当前配置的仓库平台。
	state, found, err := warehouse.FindNewScriptHouseScriptState("ArtifactsGroupPurchasing")
	if err != nil {
		autoLog.Sugar.Errorf("读取联机狗粮版本失败：%s", err)
		return false, "未知", "未知"
	}
	if !found || state.Mark == "未知" {
		autoLog.Sugar.Errorf("新脚本屋未找到联机狗粮脚本版本")
		return false, "未知", "未知"
	}

	if state.Mark == "无更新" {
		autoLog.Sugar.Infof("联机狗粮版本:当前版本号是最新版,可以上线")
		return true, state.NewVersion, state.NowVersion
	}

	message := fmt.Sprintf("联机狗粮版本错误,隔壁老王提醒你,你的版本是:%s,:最新版本是:%s, 当前版本号不是最新版,需要更新哦,亲", state.NowVersion, state.NewVersion)
	autoLog.Sugar.Error(message)
	autoLog.Sugar.Errorf("联机狗粮版本错误:你的版本是:%s", state.NowVersion)
	autoLog.Sugar.Errorf("联机狗粮版本错误:最新版本是:%s", state.NewVersion)
	Notice.SentText(message, config.Cfg.Notice.Type)
	return false, state.NewVersion, state.NowVersion
}

// 切换账号
func ChangeAccount(data string) {
	split := strings.Split(data, "-")
	if len(split) != 2 {
		autoLog.Sugar.Warnf("切换账号失败,参数错误")
		return
	}
	uid := split[0]
	name := split[1]
	// 切换账号与后台房间查询共用快照锁，避免检测读取到写入中的 UID。
	fallbackConfigSaveMu.Lock()
	config.Cfg.Account.Uid = uid
	config.Cfg.Account.Name = name
	fallbackConfigSaveMu.Unlock()
}
