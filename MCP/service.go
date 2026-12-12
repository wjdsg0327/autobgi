package MCP

import (
	"auto-bgi/CDCollectionManagement"
	"auto-bgi/MysSignIn"
	"auto-bgi/Notice"
	"auto-bgi/OneLong"
	"auto-bgi/abgiObs"
	"auto-bgi/autoLog"
	"auto-bgi/backupmanager"
	"auto-bgi/bgiStatus"
	"auto-bgi/config"
	"auto-bgi/control"
	taskTask "auto-bgi/task"
	"auto-bgi/webdavbackup"
	"context"
	"fmt"
	"github.com/iancoleman/orderedmap"
	"slices"
	"sort"
	"strings"
	"time"
)

type Res struct {
	Time    string
	Msg     string
	MapData []*orderedmap.OrderedMap
}

var OneLongService OneLong.OneLong

func GetBgiIndex() (Res, error) {

	info := bgiStatus.GetStatusInfoSnapshot()
	data := make([]*orderedmap.OrderedMap, 8)
	data[0] = orderedmap.New()
	data[0].Set("当前配置组：", info.Group+" ["+info.GroupProgress+"]")
	data[0].Set("预计：", info.Timestamp)
	data[0].Set("当前路线：", info.MapTrackingLine)
	data[0].Set("进度：", info.ConfigurationGroupExecutionProgress)
	data[0].Set("bgi运行状态：", info.Running)
	data[0].Set("js运行进度：", info.JSProgress)
	var res Res
	res.Time = time.Now().Format("2006-01-02")
	res.Msg = "bgi运行情况"
	res.MapData = data
	return res, nil
}

var taskOneLong OneLong.OneLong

var (
	listGroups        = taskTask.ListGroups
	startGroups       = taskTask.StartGroups
	startObsRecording = abgiObs.StartRecording
	stopObsRecording  = abgiObs.StopRecording
	addCookingRoutes  = CDCollectionManagement.AddCookingPathingScripts
	continueOneDragon = func(configName string) (bgiStatus.OneDragonResumeTarget, error) {
		return OneLongService.ContinueOneLong(configName)
	}
)

// 定时任务列表
var TaskMcp = make(map[string]func(string))

// managedLocalBackupConfig 将 MCP 备份任务的运行目录和保留数量转换为备份服务参数。
func managedLocalBackupConfig() backupmanager.Config {
	return backupmanager.Config{
		RuntimeRoot:     ".",
		BetterGIAddress: config.Cfg.BetterGIAddress,
		LocalPath:       config.Cfg.Backup.LocalPath,
		MaxBGICount:     config.Cfg.Backup.MaxBGICount,
		MaxABGICount:    config.Cfg.Backup.MaxABGICount,
		WebDAV: webdavbackup.Config{
			URL:        config.Cfg.WebDAV.URL,
			Username:   config.Cfg.WebDAV.Username,
			Password:   config.Cfg.WebDAV.Password,
			RemotePath: config.Cfg.WebDAV.RemotePath,
		},
		Nutstore: webdavbackup.Config{
			URL:        config.Cfg.Backup.Nutstore.URL,
			Username:   config.Cfg.Backup.Nutstore.Username,
			Password:   config.Cfg.Backup.Nutstore.Password,
			RemotePath: config.Cfg.Backup.Nutstore.RemotePath,
		},
	}
}

// managedBackupDestinations 读取备份管理页面保存的 MCP 定时任务目标。
func managedBackupDestinations() []backupmanager.Destination {
	return backupmanager.ConfiguredDestinations(config.Cfg.Backup.Destinations)
}

func InitTaskCron() {
	TaskMcp["启动一条龙"] = func(data string) {
		//参数校验
		longAllName := OneLongService.OneLongAllName()
		//判断参数是否包含
		if !slices.Contains(longAllName, data) {
			autoLog.Sugar.Errorf("没有这个一条龙，你的一条龙有：%s", strings.Join(longAllName, "、"))
		}

		taskOneLong.OneLongTask(data)
		go func() {
			Notice.SentText(fmt.Sprintf("MCP定时任务启动：一条龙-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data), config.Cfg.Notice.Type)
			Notice.SendScreenshot()
		}()
		autoLog.Sugar.Infof("MCP定时任务启动：一条龙-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
	}
	TaskMcp["关闭原神和关闭bgi"] = func(data string) {
		autoLog.Sugar.Infof("MCP定时任务启动：关闭原神和关闭bgi-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		control.CloseSoftware()
		control.CloseYuanShen()
	}
	TaskMcp["米游社签到"] = func(data string) {
		autoLog.Sugar.Infof("MCP定时任务启动：米游社签到-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		if batchID, err := MysSignIn.StartAll("mcp"); err != nil {
			autoLog.Sugar.Errorf("MCP 米游社签到启动失败: %v", err)
		} else {
			autoLog.Sugar.Infof("MCP 米游社签到已启动: batch=%s", batchID)
		}
	}
	TaskMcp["启动配置组"] = func(data string) {
		autoLog.Sugar.Infof("MCP定时任务启动：配置组-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		split := strings.Split(data, " ")
		if err := startGroups(split); err != nil {
			autoLog.Sugar.Errorf("启动配置组失败: %v", err)
		}
	}
	TaskMcp["备份user"] = func(data string) {
		autoLog.Sugar.Infof("MCP定时任务启动：备份user-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		// 中文注释：MCP 触发的 User 备份使用备份管理页面保存的全部目标和保留数量。
		backupConfig := managedLocalBackupConfig()
		destinations := managedBackupDestinations()
		autoLog.Sugar.Infof("MCP BGI 备份开始: destinations=%v localPath=%s maxKeep=%d", destinations, backupConfig.LocalPath, backupConfig.MaxBGICount)
		result, err := backupmanager.DefaultService().RunKind(context.Background(), backupConfig, destinations, backupmanager.KindBGI)
		for _, item := range result.Items {
			autoLog.Sugar.Infof("MCP BGI 备份目标完成: destination=%s file=%s createdAt=%s bytes=%d", item.Destination, item.Name, item.CreatedAt.Format(time.RFC3339), item.Bytes)
		}
		for _, item := range result.Errors {
			autoLog.Sugar.Errorf("MCP BGI 备份目标失败: destination=%s error=%s", item.Destination, item.Message)
		}
		Notice.SendBackupResultNotification(backupmanager.KindBGI, destinations, result, err, config.Cfg.Backup.NotificationType)
		if err != nil {
			autoLog.Sugar.Errorf("MCP BGI 备份失败: destinations=%v localPath=%s maxKeep=%d error=%v", destinations, backupConfig.LocalPath, backupConfig.MaxBGICount, err)
			return
		}
		if len(result.Errors) > 0 {
			autoLog.Sugar.Warnf("MCP BGI 备份部分完成: success=%d failed=%d", len(result.Items), len(result.Errors))
		}
		autoLog.Sugar.Infof("MCP BGI 备份完成: success=%d failed=%d destinations=%v", len(result.Items), len(result.Errors), destinations)
	}
	TaskMcp["备份ABGI"] = func(data string) {
		autoLog.Sugar.Infof("MCP定时任务启动：备份ABGI-现在时间:%s 参数:[%s]", time.Now().Format("15:04:05"), data)
		// 中文注释：MCP 触发的 ABGI 备份使用备份管理页面保存的全部目标和 ABGI 保留数量。
		backupConfig := managedLocalBackupConfig()
		destinations := managedBackupDestinations()
		autoLog.Sugar.Infof("MCP ABGI 备份开始: destinations=%v localPath=%s maxKeep=%d", destinations, backupConfig.LocalPath, backupConfig.MaxABGICount)
		result, err := backupmanager.DefaultService().RunKind(context.Background(), backupConfig, destinations, backupmanager.KindABGI)
		for _, item := range result.Items {
			autoLog.Sugar.Infof("MCP ABGI 备份目标完成: destination=%s file=%s createdAt=%s bytes=%d", item.Destination, item.Name, item.CreatedAt.Format(time.RFC3339), item.Bytes)
		}
		for _, item := range result.Errors {
			autoLog.Sugar.Errorf("MCP ABGI 备份目标失败: destination=%s error=%s", item.Destination, item.Message)
		}
		Notice.SendBackupResultNotification(backupmanager.KindABGI, destinations, result, err, config.Cfg.Backup.NotificationType)
		if err != nil {
			autoLog.Sugar.Errorf("MCP ABGI 备份失败: destinations=%v localPath=%s maxKeep=%d error=%v", destinations, backupConfig.LocalPath, backupConfig.MaxABGICount, err)
			return
		}
		if len(result.Errors) > 0 {
			autoLog.Sugar.Warnf("MCP ABGI 备份部分完成: success=%d failed=%d", len(result.Items), len(result.Errors))
		}
		autoLog.Sugar.Infof("MCP ABGI 备份完成: success=%d failed=%d destinations=%v", len(result.Items), len(result.Errors), destinations)
	}
}

func TaskMcpKeys() []string {
	var keys []string
	for k := range TaskMcp {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// 新增定时任务
func AddTaskMcp(taskName string, delay int, data string) (Res, error) {
	if delay < 0 {
		return Res{}, fmt.Errorf("延迟执行的秒数不能为负数")
	}

	fn := TaskMcp[taskName]
	if fn == nil {
		autoLog.Sugar.Errorf("没有这个定时任务，你的定时任务有：%s", strings.Join(TaskMcpKeys(), "、"))
		return Res{}, fmt.Errorf("没有这个定时任务，你的定时任务有：%s", strings.Join(TaskMcpKeys(), "、"))
	}

	//校验参数
	err := parameterValidation(taskName, data)
	if err != nil {
		return Res{
			Time: time.Now().Format("2006-01-02"),
			Msg:  err.Error(),
		}, err
	}

	if delay > 0 {
		// 新增定时任务
		time.AfterFunc(time.Duration(delay)*time.Second, func() {
			fn(data)
		})

	} else {
		go fn(data)
	}
	autoLog.Sugar.Infof("新增定时任务：%s-现在时间:%s 参数:[%s] 延迟:%d秒，任务类型：%s", taskName, time.Now().Format("15:04:05"), data, delay, taskName)
	return Res{
		Time: time.Now().Format("2006-01-02"),
		Msg:  fmt.Sprintf("新增定时任务：%s-现在时间:%s 参数:[%s] 延迟:%d秒，任务类型：%s", taskName, time.Now().Format("15:04:05"), data, delay, taskName),
	}, nil
}

// 参数校验
func parameterValidation(taskName, data string) error {
	switch taskName {
	case "启动一条龙":
		longAllName := OneLongService.OneLongAllName()
		//判断参数是否包含
		if !slices.Contains(longAllName, data) {
			autoLog.Sugar.Errorf("没有这个一条龙，你的一条龙有：%s", strings.Join(longAllName, "、"))
			return fmt.Errorf("没有这个一条龙，你的一条龙有：%s", strings.Join(longAllName, "、"))
		}
		return nil
	case "启动配置组":
		groups, _ := listGroups()
		//判断参数是否包含
		if !slices.Contains(groups, data) {
			autoLog.Sugar.Errorf("没有这个配置组，你的配置组有：%s", strings.Join(groups, "、"))
			return fmt.Errorf("没有这个配置组，你的配置组有：%s", strings.Join(groups, "、"))
		}
		return nil
	default:
		return nil
	}

}

func GetBackpackMaterialCount(name string) (interface{}, error) {
	// 默认账户或库存不可用时明确失败，禁止把未知数量报告成零。
	_, _, materials, err := config.DefaultBagInfo()
	if err != nil {
		return nil, err
	}
	count, exists := materials[name]
	if !exists {
		return nil, fmt.Errorf("默认角色背包中没有该材料的数据")
	}
	return fmt.Sprintf("此材料有%d个", count), nil
}

func CollectMaterialRoutes(materialName string, quantity int) (Res, error) {
	start := time.Now()
	autoLog.Sugar.Infof("MCP采集路线开始: material=%s quantity=%d", materialName, quantity)
	result, err := CDCollectionManagement.AddMaterialPathingScripts(materialName, quantity)
	if err != nil {
		autoLog.Sugar.Errorf("MCP采集路线失败: material=%s quantity=%d duration=%s err=%v", materialName, quantity, time.Since(start), err)
		return Res{}, err
	}
	autoLog.Sugar.Infof("MCP采集路线完成: material=%s quantity=%d cdType=%s remoteFolder=%s selected=%d selectedTotal=%d installed=%d skipped=%d duration=%s",
		result.MaterialName, result.Quantity, result.CDType, result.RemoteFolder, len(result.SelectedFiles), result.SelectedTotal, len(result.InstalledFiles), len(result.SkippedFiles), time.Since(start))

	data := make([]*orderedmap.OrderedMap, 1)
	data[0] = orderedmap.New()
	data[0].Set("材料", result.MaterialName)
	data[0].Set("目标数量", result.Quantity)
	data[0].Set("刷新CD", result.CDType)
	data[0].Set("远程目录", result.RemoteFolder)
	data[0].Set("选择路线", result.SelectedFiles)
	data[0].Set("路线总数量", result.SelectedTotal)
	data[0].Set("本地目录", result.DestinationFolder)
	data[0].Set("新增文件", result.InstalledFiles)
	data[0].Set("已存在文件", result.SkippedFiles)

	return Res{
		Time:    time.Now().Format("2006-01-02"),
		Msg:     fmt.Sprintf("已为%s加入采集路线：目标%d个，路线覆盖%d个", result.MaterialName, result.Quantity, result.SelectedTotal),
		MapData: data,
	}, nil
}

func CollectCookingRoutes(recipeName string, servings int) (Res, error) {
	start := time.Now()
	autoLog.Sugar.Infof("MCP料理路线开始: recipe=%s servings=%d", recipeName, servings)
	result, err := addCookingRoutes(recipeName, servings)
	if err != nil {
		autoLog.Sugar.Errorf("MCP料理路线失败: recipe=%s servings=%d duration=%s err=%v", recipeName, servings, time.Since(start), err)
		return Res{}, err
	}
	autoLog.Sugar.Infof("MCP料理路线完成: recipe=%s servings=%d added=%d existing=%d skipped=%d failed=%d duration=%s",
		result.Recipe.Name, result.Servings, result.AddedCount, result.ExistingCount, result.SkippedCount, result.FailedCount, time.Since(start))

	data := make([]*orderedmap.OrderedMap, 0, len(result.Ingredients)+1)
	summary := orderedmap.New()
	summary.Set("料理", result.Recipe.Name)
	summary.Set("份数", result.Servings)
	summary.Set("新增材料路线", result.AddedCount)
	summary.Set("已存在材料路线", result.ExistingCount)
	summary.Set("跳过材料", result.SkippedCount)
	summary.Set("失败材料", result.FailedCount)
	data = append(data, summary)

	for _, ingredient := range result.Ingredients {
		item := orderedmap.New()
		item.Set("材料", ingredient.Name)
		item.Set("单份数量", ingredient.UnitAmount)
		item.Set("需要数量", ingredient.RequiredAmount)
		item.Set("状态", ingredient.Status)
		item.Set("说明", ingredient.Message)
		if ingredient.Route != nil {
			item.Set("本地目录", ingredient.Route.DestinationFolder)
			item.Set("新增文件", ingredient.Route.InstalledFiles)
			item.Set("已存在文件", ingredient.Route.SkippedFiles)
		}
		data = append(data, item)
	}

	return Res{
		Time: time.Now().Format("2006-01-02"),
		Msg: fmt.Sprintf("已为%s准备%d份料理材料路线：新增%d种，已存在%d种，跳过%d种，失败%d种",
			result.Recipe.Name, result.Servings, result.AddedCount, result.ExistingCount, result.SkippedCount, result.FailedCount),
		MapData: data,
	}, nil
}

func ContinueOneDragonFromMarker(configName string) (Res, error) {
	target, err := continueOneDragon(configName)
	if err != nil {
		return Res{}, err
	}
	item := orderedmap.New()
	item.Set("一条龙配置", target.ConfigName)
	item.Set("从此执行任务", target.NextTaskName)
	item.Set("任务ID", target.NextTaskID)
	return Res{
		Time:    time.Now().Format("2006-01-02"),
		Msg:     fmt.Sprintf("已从「%s」继续一条龙「%s」", target.NextTaskName, target.ConfigName),
		MapData: []*orderedmap.OrderedMap{item},
	}, nil
}
