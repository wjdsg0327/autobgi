package abgiFunction

import (
	"auto-bgi/AbgiBot"
	"auto-bgi/LogKeyword"
	"auto-bgi/OneLong"
	"auto-bgi/TaskCron"
	"auto-bgi/abgiAi"
	"auto-bgi/abgiObs"
	"auto-bgi/abgiSSE"
	"auto-bgi/auth"
	"auto-bgi/autoLog"
	"auto-bgi/bgiStatus"
	"auto-bgi/config"
	"auto-bgi/control"
	"auto-bgi/frpc"
	"auto-bgi/models"
	"auto-bgi/redblood"
	"auto-bgi/task"
	"os"
)

var OneLongService OneLong.OneLong

func init() {
	//读取bgi配置
	config.ReadBgiConfig()
	// 本地版本读取完成后首次识别公版或茶包版，并持久化全局更新仓库选择。
	if err := config.EnsureBGIUpdateConfig(); err != nil {
		autoLog.Sugar.Errorf("初始化 BGI 更新仓库配置失败: %v", err)
	}
}

func InitFunction() {
	//检查BGI状态
	go bgiStatus.CheckBetterGIStatus()

	go bgiStatus.CheckGIStatus()

	//开启每隔一小时发送截图
	if config.Cfg.Control.SendWeChatImage {
		autoLog.Sugar.Infof("开启每隔一小时发送截图")
		go task.SendWeChatImageTask()
	} else {
		autoLog.Sugar.Infof("关闭每隔一小时发送截图")
	}

	if config.Cfg.Account.SecretKey != "" {
		//每天0点清空联机次数
		go task.ClearRunCount()
	}

	//实时读取文件
	go bgiStatus.LogM()

	//if config.Cfg.OneRemote.IsMonitor {
	//	go bgiStatus.Log1Remote()
	//	autoLog.Sugar.Infof("1Remote监控开启状态")
	//}

	//obs是否连接
	if config.Cfg.ScreenRecord.IsRecord {
		err := abgiObs.EnsureConnected()
		if err != nil {
			autoLog.Sugar.Infof("OBS连接失败")
		} else {
			autoLog.Sugar.Infof("OBS连接成功")
		}
	}

	if config.Cfg.CommandBot.TgBOT {
		go func() {
			err := AbgiBot.InitTG(config.Cfg.Notice.TGNotice.TGToken, config.Cfg.Notice.TGNotice.Proxy)
			if err != nil {
				autoLog.Sugar.Infof("TG机器人开启失败")
			} else {
				autoLog.Sugar.Infof("TG机器人开启状态")
			}
		}()
	}

	if config.Cfg.CommandBot.FeiShuBot {
		autoLog.Sugar.Infof("飞书机器人开启状态")
		go AbgiBot.InitFeiShuBot()
	}

	// 云崽桥接依赖官方 QQBot；只有官方 QQBot 传输层启用时才初始化。
	if config.Cfg.Notice.Type == "QQBot" || config.Cfg.CommandBot.QQBot {
		go func() {
			if err := AbgiBot.InitQQBot(); err != nil {
				autoLog.Sugar.Errorf("官方 QQ 机器人开启失败: %v", err)
			} else {
				autoLog.Sugar.Infof("官方 QQ 机器人初始化成功，Gateway 正在后台连接")
			}
		}()
	}

	//if config.Cfg.AbgiAiConfig.IsAbgiAi {
	//	autoLog.Sugar.Infof("AI开启状态")
	//	go abgiAi.InitAi()
	//}

	// 检查目标目录是否存在，若不存在则创建
	if _, err := os.Stat("Users"); os.IsNotExist(err) {
		autoLog.Sugar.Infof("目录不存在，正在创建：%s", "Users")
		err := os.MkdirAll("Users", os.ModePerm) // 创建多级目录
		if err != nil {
			autoLog.Sugar.Errorf("创建Users失败: %v", err)

		}
		autoLog.Sugar.Infof("目录Users成功：%s", "Users")
	}

	//定时任务
	TaskCron.InitTaskCron()

	//登录验证
	auth.InitAuth()

	go frpc.InitChisel()

	LogKeyword.AIConversationFunc = abgiAi.JsConversation
	LogKeyword.RunSummaryNoticeFunc = bgiStatus.TodayGroupsInfo
	LogKeyword.ControlTaskCronFunc = TaskCron.ControlTaskCron
	LogKeyword.CreateOnceTaskCronFunc = TaskCron.CreateOnceTaskFromLogKeyword
	LogKeyword.RunMaaPipelineFunc = TaskCron.QueueMaaPipeline
	go LogKeyword.InitLogKey()

	//检查重启文件
	check()

	// 默认原神身份由账户管理在后台任务启动前注册，不再初始化全局角色。
	// 定时摩拉更新直接读取统一账户库，首次没有默认角色也要注册，后续新增账户即可参与。
	go task.SendMoraleRankTask()

	abgiSSE.Status()
	control.GetSysTemUser()

	if config.Cfg.Control.IsRedBlood {
		bgiStatus.StartRedBloodDetection()
	}

	if config.Cfg.Control.IsReviveIcon {
		redblood.StartRevive()
	}

	if config.Cfg.Control.IsQScreenshot {
		err := redblood.InitDetector()
		if err != nil {
			autoLog.Sugar.Infof("Q检测初始化失败：%s", err.Error())
		} else {
			autoLog.Sugar.Infof("Q检测初始化成功")
		}
	}

	//go Ocr.PaddleOCR("连接失败")
	////Starward.StarwardDBInit()
	//err := abgiNewSEE.Connect(fmt.Sprintf("ws://1111:7102/abgiWs/%s/%s", auth.User.Auth.Username, auth.User.Auth.Password))
	//if err != nil {
	//	fmt.Println("连接失败", err)
	//	return
	//}

	//go func() {
	//	if err := Ocr.NewPaddleOcrEngine(); err != nil {
	//		autoLog.Sugar.Errorf("OCR 引擎初始化失败: %v", err)
	//		return
	//	}
	//
	//	f, err := os.Open("D:\\subject\\GO\\goWorks\\src\\study\\awesomeProject1\\test.png")
	//	if err != nil {
	//		autoLog.Sugar.Errorf("打开 OCR 测试图片失败: %v", err)
	//		return
	//	}
	//	defer f.Close()
	//
	//	img, _, err := image.Decode(f)
	//	if err != nil {
	//		autoLog.Sugar.Errorf("解码 OCR 测试图片失败: %v", err)
	//		return
	//	}
	//
	//	results, err := Ocr.RunOCR(img)
	//	if err != nil {
	//		autoLog.Sugar.Errorf("OCR 识别失败: %v", err)
	//		return
	//	}
	//	for _, r := range results {
	//		fmt.Printf("%s  score=%.3f box=%v\n", r.Text, r.Score, r.Box)
	//	}
	//}()

	models.CompactMoraleRecordsAsync()

	//info, err := CharacterPlanService.GetCharacterInfo("千织")
	//if err != nil {
	//	fmt.Println(err)
	//}
	//fmt.Println(info)
}
