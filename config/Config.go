package config

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/windows/registry"
)

type Config struct {
	OneLong         oneLong `json:"OneLong" comment:"一条龙配置"`
	BetterGIAddress string  `json:"BetterGIAddress" comment:"BetterGI地址"`
	RepoUrl         string  `json:"RepoUrl" comment:"仓库地址"`
	// ABGIRepositoryURL is read by the local repository bridge.  It is kept
	// separate from RepoUrl, which points at BetterGI's git-based script repo.
	// The URL is never returned by the public configuration endpoint.
	ABGIRepositoryURL string          `json:"ABGIRepositoryURL,omitempty" comment:"ABGI仓库服务地址"`
	Content           string          `json:"content" comment:"通知内容"`
	BagStatistics     string          `json:"BagStatistics" comment:"需要统计的物品"`
	Post              string          `json:"post" comment:"post地址"`
	BasePath          string          `json:"basePath"`
	Control           Control         `json:"Control" comment:"控制配置"`
	OneRemote         OneRemote       `json:"OneRemote" comment:"1Remote配置"`
	ScreenRecord      ScreenRecord    `json:"ScreenRecord" comment:"录屏配置"`
	BgiLog            string          `json:"BgiLog" comment:"bgi日志"`
	Notice            Notice          `json:"Notice" comment:"通知配置"`
	Yunzai            YunzaiConfig    `json:"Yunzai" comment:"云崽 OneBot WebSocket 配置"`
	CommandBot        CommandBot      `json:"CommandBot" comment:"命令机器人配置"`
	UpdatePath        []UpdatePathing `json:"UpdatePath" comment:"地图追踪更新配置"`
	// BGI 在线更新的仓库独立保存，所有更新入口共用最近一次选择。
	BGIUpdate      BGIUpdateConfig `json:"BGIUpdate" comment:"BGI在线更新仓库配置"`
	Account        Account         `json:"Account" comment:"账号配置"`
	OnlineFallback OnlineFallback  `json:"OnlineFallback" comment:"联机空房检测配置"` // 保存可选的检测房间和工坊脚本。
	AbgiAiConfig   AbgiAiConfig    `json:"AbgiAiConfig" comment:"abgiAi配置"`
	Tunnel         TunnelConfig    `json:"Tunnel" comment:"内网穿透配置"`
	WebDAV         WebDAVConfig    `json:"WebDAV" comment:"WebDAV User备份配置"`
	Backup         BackupConfig    `json:"Backup" comment:"统一备份管理配置"`
	Maa            MaaConfig       `json:"Maa" comment:"Maa配置"`
	WebTheme       string          `json:"WebTheme" comment:"网页主题(default/dark)"`
}

// NormalizeWebTheme 规范化网页主题标识，仅允许 default 与 dark。
func NormalizeWebTheme(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), "dark") {
		return "dark"
	}
	return "default"
}

// PreserveWebTheme 在旧版保存请求未携带 WebTheme 字段时保留现有主题配置。
func PreserveWebTheme(next *string, prev string, rawConfig map[string]json.RawMessage) {
	if rawConfig != nil {
		if _, exists := rawConfig["WebTheme"]; !exists {
			*next = NormalizeWebTheme(prev)
			return
		}
	}
	*next = NormalizeWebTheme(*next)
}

type MaaConfig struct {
	Enable          bool   `json:"Enable" comment:"是否启用Maa"`
	LibDir          string `json:"LibDir" comment:"MaaFramework动态库目录"`
	ResourceDir     string `json:"ResourceDir" comment:"Maa资源目录"`
	UserDir         string `json:"UserDir" comment:"Maa用户配置目录"`
	Controller      string `json:"Controller" comment:"控制器: win32或adb"`
	WindowName      string `json:"WindowName" comment:"Win32目标窗口标题关键字"`
	WindowClassName string `json:"WindowClassName" comment:"Win32目标窗口类名关键字"`
	ProcessName     string `json:"ProcessName" comment:"Win32目标进程名关键字"`
	AdbPath         string `json:"AdbPath" comment:"ADB路径"`
	AdbAddress      string `json:"AdbAddress" comment:"ADB设备地址"`
	AgentPath       string `json:"AgentPath" comment:"MaaAgentBinary路径"`
}

type TunnelConfig struct {
	ServerAddr      string `json:"ServerAddr" comment:"穿透服务器地址"`
	Username        string `json:"Username" comment:"穿透账号"`
	Password        string `json:"Password" comment:"穿透密码"`
	RemotePort      string `json:"RemotePort" comment:"服务端分配的穿透端口"`
	TunnelSecretKey string `json:"TunnelSecretKey" comment:"穿透密钥"`
}

// WebDAVConfig 保存 WebDAV 连接所需的地址、账号和远端目录。
// 旧版 WebDAV 接口使用 User.zip；备份管理使用同一目录保存带时间戳的归档。
type WebDAVConfig struct {
	URL        string `json:"URL" comment:"WebDAV服务地址"`
	Username   string `json:"Username" comment:"WebDAV账号"`
	Password   string `json:"Password" comment:"WebDAV密码"`
	RemotePath string `json:"RemotePath" comment:"WebDAV远端目录"`
}

// BackupConfig 保存备份目录、保留数量、定时任务目标和坚果云 WebDAV 配置。
// 旧版 WebDAV 字段仍保留在 Config.WebDAV 中，由备份管理页面继续使用。
type BackupConfig struct {
	LocalPath        string       `json:"LocalPath" comment:"本地备份目录"`
	MaxBGICount      int          `json:"MaxBGICount" comment:"BGI最大备份数量"`
	MaxABGICount     int          `json:"MaxABGICount" comment:"ABGI最大备份数量"`
	Destinations     []string     `json:"Destinations" comment:"定时备份目标"`
	NotificationType string       `json:"NotificationType" comment:"备份结果通知方式"`
	Nutstore         WebDAVConfig `json:"Nutstore" comment:"坚果云 WebDAV 配置"`
}

const (
	// BackupNotificationSystem 表示沿用系统消息通知方式。
	BackupNotificationSystem = "System"
	// BackupNotificationDisabled 表示关闭备份结果通知。
	BackupNotificationDisabled = "None"
)

// IsValidBackupNotificationType 判断备份通知方式是否属于已支持的通知渠道。
func IsValidBackupNotificationType(value string) bool {
	switch strings.TrimSpace(value) {
	case BackupNotificationSystem, BackupNotificationDisabled, "Wechat", "TG", "FeiShu", "OneBot", "QQBot", "DingTalk":
		return true
	default:
		return false
	}
}

type Account struct {
	Uid              string `json:"Uid" comment:"账号UID"`
	Name             string `json:"Name" comment:"账号名称"`
	IsMultiUser      bool   `json:"IsMultiUser" comment:"是否是多用户"`
	GouLangGroupName string `json:"GouLangGroupName" comment:"狗粮联机配置组名称"`
	SecretKey        string `json:"SecretKey" comment:"加密密钥"`
}
type UpdatePathing struct {
	Name       string `json:"name" comment:"配置组"`
	FolderName string `json:"folderName" comment:"地图追踪文件夹名称"`
}
type Notice struct {
	Type     string         `json:"Type" comment:"通知类型"`
	Wechat   string         `json:"Wechat" comment:"企业微信webhook地址"`
	TGNotice TGNotice       `json:"TGNotice" comment:"TG通知配置"`
	OneBot   OneBot         `json:"OneBot" comment:"OneBot配置"`
	QQBot    QQBot          `json:"QQBot" comment:"腾讯官方QQ机器人配置"`
	FeiShu   FeiShu         `json:"FeiShu" comment:"飞书配置"`
	DingTalk DingTalk       `json:"DingTalk" comment:"钉钉配置"`
	Template NoticeTemplate `json:"Template" comment:"统一通知模板配置"`
}

// NoticeTemplate 保存统一通知模板的编辑状态和图片模板资源。
// Enabled 为 false 或 Markdown 为空时，通知系统继续使用旧版格式。
type NoticeTemplate struct {
	Enabled         bool   `json:"Enabled" comment:"是否启用统一通知模板"`
	Type            string `json:"Type" comment:"模板类型:text或image"`
	Markdown        string `json:"Markdown" comment:"Markdown模板内容"`
	BackgroundImage string `json:"BackgroundImage" comment:"图片模板背景图相对路径"`
	TextColor       string `json:"TextColor" comment:"图片模板文字颜色"`
	FontSize        int    `json:"FontSize" comment:"图片模板文字字号，0表示默认"`
	TextPosition    string `json:"TextPosition" comment:"图片模板文字位置"`
	TextOffsetX     int    `json:"TextOffsetX" comment:"图片模板文字水平偏移"`
	TextOffsetY     int    `json:"TextOffsetY" comment:"图片模板文字垂直偏移"`
}

// QQBot 保存腾讯官方 QQ 机器人通知所需的应用凭据和接收目标。
// UserOpenID、GroupOpenID 使用官方机器人接口返回的 OpenID，不是普通 QQ 号或群号。
type QQBot struct {
	AppID        string            `json:"AppID" comment:"官方QQ机器人AppID"`
	AppSecret    string            `json:"AppSecret" comment:"官方QQ机器人AppSecret"`
	ClientSecret string            `json:"ClientSecret,omitempty" comment:"兼容旧配置的官方QQ机器人ClientSecret"`
	UserOpenID   string            `json:"UserOpenID" comment:"私聊接收者OpenID"`
	GroupOpenID  string            `json:"GroupOpenID" comment:"群聊接收群OpenID"`
	GatewayURL   string            `json:"GatewayURL" comment:"官方QQ机器人网关地址，可选"`
	APIBase      string            `json:"APIBase" comment:"官方QQ机器人接口地址，可选"`
	Intents      int64             `json:"Intents,omitempty" comment:"官方QQ机器人事件订阅掩码，可选"`
	CustomMenus  []QQBotCustomMenu `json:"CustomMenus" comment:"官方QQ机器人“我的”二级菜单"`
}

// QQBotCustomMenu 描述官方 QQ 机器人“我的”菜单下的一个自定义命令项。
type QQBotCustomMenu struct {
	Name    string `json:"Name" comment:"QQ菜单显示名称"`
	Command string `json:"Command" comment:"点击后发送的命令文本"`
}

const (
	// QQBotCustomMenuLimit 是官方 QQ 机器人二级菜单允许的最大自定义项数量。
	QQBotCustomMenuLimit = 5
	// QQBotCustomMenuNameMaxRunes 是官方 QQ 机器人二级菜单名称的最大字符数。
	QQBotCustomMenuNameMaxRunes = 14
)

// ValidateQQBotCustomMenus 校验官方 QQ 机器人“我的”菜单配置。
func ValidateQQBotCustomMenus(items []QQBotCustomMenu) error {
	if len(items) > QQBotCustomMenuLimit {
		return fmt.Errorf("官方 QQ 机器人“我的”菜单最多配置 %d 项", QQBotCustomMenuLimit)
	}
	for index, item := range items {
		name := strings.TrimSpace(item.Name)
		command := strings.TrimSpace(item.Command)
		if name == "" {
			return fmt.Errorf("官方 QQ 机器人“我的”菜单第 %d 项名称不能为空", index+1)
		}
		if command == "" {
			return fmt.Errorf("官方 QQ 机器人“我的”菜单第 %d 项命令不能为空", index+1)
		}
		if utf8.RuneCountInString(name) > QQBotCustomMenuNameMaxRunes {
			return fmt.Errorf("官方 QQ 机器人“我的”菜单第 %d 项名称不能超过 %d 个字符", index+1, QQBotCustomMenuNameMaxRunes)
		}
	}
	return nil
}

// YunzaiConfig 保存连接 TRSS-Yunzai OneBotv11 反向 WebSocket 所需的可配置项。
// URL、Authorization 和 SelfID 保留用于兼容旧配置，但不再从配置读写，
// 桥接运行时使用固定地址、固定鉴权和 QQBot AppID。
type YunzaiConfig struct {
	Enabled       bool     `json:"Enabled" comment:"是否启用云崽 桥接"`
	URL           string   `json:"-" comment:"固定云崽 地址（兼容字段）"`
	Authorization string   `json:"-" comment:"固定云崽 Authorization（兼容字段）"`
	SelfID        string   `json:"-" comment:"QQBot AppID（兼容字段）"`
	Prefixes      []string `json:"Prefixes" comment:"转发给云崽的命令前缀"`
	ReconnectMin  int      `json:"ReconnectMin" comment:"最小重连间隔秒数"`
	ReconnectMax  int      `json:"ReconnectMax" comment:"最大重连间隔秒数"`
}

type FeiShu struct {
	FeiShuWebhookURL string `json:"FeiShuWebhookURL" comment:"飞书webhook地址"`
	AppID            string `json:"AppID" comment:"飞书AppID"`
	AppSecret        string `json:"AppSecret" comment:"飞书AppSecret"`
}

type DingTalk struct {
	WebhookURL string `json:"WebhookURL" comment:"钉钉机器人webhook地址"`
	Secret     string `json:"Secret" comment:"钉钉机器人加签密钥"`
	// 钉钉通过此实例的公网入口取回单次截图，允许反向代理带路径前缀。
	ScreenshotBaseURL string `json:"ScreenshotBaseURL" comment:"钉钉获取桌面截图的 ABGI HTTPS 基础地址"`
}

// DesktopScreenshotBaseURL 检查实例入口，凭据和查询参数不能拼入发给钉钉的图片链接。
func (d DingTalk) DesktopScreenshotBaseURL() (string, error) {
	raw := strings.TrimSpace(d.ScreenshotBaseURL)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.ContainsAny(raw, " \t\r\n<>\\#") {
		return "", fmt.Errorf("请填写可供钉钉访问的 ABGI HTTPS 基础地址")
	}
	// 将 URL 内的括号编码为同义字符，防止 Markdown 提前结束图片链接。
	return strings.TrimRight(strings.NewReplacer("(", "%28", ")", "%29").Replace(u.String()), "/"), nil
}

// OneBot 封装配置
type OneBot struct {
	APIBase  string `json:"APIBase" comment:"OneBot API 地址，例如 http://127.0.0.1:3000"`
	Token    string `json:"Token" comment:"可选 Token，用于鉴权"`
	QQNum    string `json:"QQNum" comment:"机器人QQ号或腾讯官方机器人UUID"`
	GroupNum string `json:"GroupNum" comment:"QQ群号或腾讯官方群UUID"`
	Secret   string `json:"Secret" comment:"上报消息的签名密钥"`
}

// UnmarshalJSON 兼容历史配置中的数字 QQNum，同时允许使用腾讯官方 QQ 机器人 UUID 字符串。
func (o *OneBot) UnmarshalJSON(data []byte) error {
	var raw struct {
		APIBase  string          `json:"APIBase"`
		Token    string          `json:"Token"`
		QQNum    json.RawMessage `json:"QQNum"`
		GroupNum json.RawMessage `json:"GroupNum"`
		Secret   string          `json:"Secret"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	o.APIBase = raw.APIBase
	o.Token = raw.Token
	o.Secret = raw.Secret
	var err error
	if o.QQNum, err = oneBotStringID(raw.QQNum, "QQNum"); err != nil {
		return err
	}
	if o.GroupNum, err = oneBotStringID(raw.GroupNum, "GroupNum"); err != nil {
		return err
	}
	return nil
}

func oneBotStringID(raw json.RawMessage, field string) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err == nil {
		return value, nil
	}
	var number json.Number
	if err := json.Unmarshal(raw, &number); err != nil {
		return "", fmt.Errorf("%s 必须是数字或字符串: %w", field, err)
	}
	return number.String(), nil
}

type TGNotice struct {
	TGToken string `json:"TGToken" comment:"TG机器人token"`
	ChatID  int64  `json:"ChatID" comment:"TG聊天ID"`
	Proxy   string `json:"Proxy" comment:"TG代理"`
}

type ScreenRecord struct {
	IsRecord    bool   `json:"IsRecord" comment:"是否开启录屏"`
	StartScreen string `json:"StartScreen" comment:"OBS WebSocket 地址"`
	EndScreen   string `json:"EndScreen" comment:"OBS WebSocket 密码"`
	ObsSavePath string `json:"ObsSavePath" comment:"OBS录屏保存路径"`
}

type OneRemote struct {
	AllowedRemoteAddresses []string `json:"AllowedRemoteAddresses" comment:"RDP允许的远程IP或CIDR"`
	MaxActiveSessions      int      `json:"MaxActiveSessions" comment:"RDP最大活动会话数"`
	MaxDesktopMemoryMB     int      `json:"MaxDesktopMemoryMB" comment:"RDP桌面最大预留内存MB"`
	MaxReconnectAttempts   int      `json:"MaxReconnectAttempts" comment:"RDP最大重连次数"`
	IsMonitor              bool     `json:"IsMonitor" comment:"是否开启1Remote监控"`
	Mode                   string   `json:"Mode" comment:"多用户后端: embedded或external"`
	LocalPort              int      `json:"LocalPort" comment:"本机RDP端口"`
	LogFilePath            string   `json:"LogFilePath" comment:"外部1Remote程序路径"`
}

type Control struct {
	IsCloseYuanShen bool `json:"IsCloseYuanShen" comment:"bgi关闭需要是否关闭原神"`
	// BetterGI 关闭后仅对确认未完成的任务执行所选行为，默认只通知。
	BgiCloseAction               string `json:"BgiCloseAction" comment:"BGI关闭后未完成任务行为"`
	BgiCloseScriptManagementType string `json:"BgiCloseScriptManagementType" comment:"BGI关闭后工坊目标类型"`
	BgiCloseScriptManagementID   uint   `json:"BgiCloseScriptManagementID" comment:"BGI关闭后工坊目标编号"`
	SendWeChatImage              bool   `json:"SendWeChatImage" comment:"是否开启每隔一小时发送截图"`
	StartOpenBrowser             bool   `json:"StartOpenBrowser" comment:"是否开启启动时打开浏览器"`
	AutoStart                    bool   `json:"AutoStart" comment:"是否开启开机自启动"`
	AutoStartArgs                string `json:"AutoStartArgs" comment:"开机自启动参数"`
	AbgiScreen                   bool   `json:"AbgiScreen" comment:"是否开启bgi实时屏幕"`
	OBSReplayBuffer              bool   `json:"OBSReplayBuffer" comment:"一条龙启动是否开启OBS重放缓冲"`
	IsRedBlood                   bool   `json:"IsRedBlood" comment:"是否开启血条检测"`
	RedBloodCount                int    `json:"RedBloodCount" comment:"检测到红血，吃药次数"`
	IsReviveIcon                 bool   `json:"IsReviveIcon" comment:"红血检测时是否检测复活图标"`
	IsQScreenshot                bool   `json:"IsQScreenshot" comment:"是否开启Q检测"`
	IsMcp                        bool   `json:"IsMcp" comment:"是否开启MCP"`
}

type oneLong struct {
	AutoUpdateJs bool `json:"AutoUpdateJs" comment:"是否开启自动更新js"`
}

type CommandBot struct {
	TgBOT     bool `json:"TgBOT" comment:"是否开启TG机器人"`
	FeiShuBot bool `json:"FeiShuBot" comment:"是否开启飞书机器人"`
	QQBot     bool `json:"QQBot" comment:"是否开启官方QQ机器人"`
}

type AbgiAiConfig struct {
	IsAbgiAi bool   `json:"IsAbgiAi" comment:"是否开启bgiai"`
	ApiKey   string `json:"ApiKey" comment:"密钥"`
	BaseURL  string `json:"BaseUrl" comment:"地址"`
	Model    string `json:"Model" comment:"模型"`
}

var Cfg Config

func init() {

	err := ReloadConfig()
	if err != nil {
		//autoLog.Sugar.Fatalf("首次加载配置失败: %v", err)
		fmt.Printf("首次加载配置失败: %v\n", err)
	}
}

// WriteConfig 重新写入main.json
func WriteConfig() error {
	// 序列化为JSON字符串，格式化输出
	data, err := json.MarshalIndent(Cfg, "", "  ")
	if err != nil {
		fmt.Printf("writeConfig序列化失败: %v\n", err)
		return err
	}

	// 写入 main.json，路径可以自定义，这里示例写当前运行目录
	filePath := filepath.Join(".", "main.json")
	err = os.WriteFile(filePath, data, 0644)
	if err != nil {
		fmt.Printf("writeConfig写文件失败: %v\n", err)
		return err
	}
	return nil
}

// ReloadConfig 重新加载配置文件
func ReloadConfig() error {

	file, err := os.Open("main.json")
	if err != nil {
		fmt.Printf("ReloadConfig打开配置文件失败: %v\n", err)
		//创建配置文件
		Cfg = Config{
			OneRemote: OneRemote{
				Mode: "embedded", LocalPort: 3389, AllowedRemoteAddresses: []string{},
				MaxActiveSessions: 8, MaxDesktopMemoryMB: 512, MaxReconnectAttempts: 3,
			},
			// 首次创建配置时也保存关闭状态和默认五分钟检测间隔。
			OnlineFallback: NormalizeLoadedOnlineFallback(OnlineFallback{}),
		}
		WriteConfig()
		return err
	}
	defer file.Close()

	bytes, err := ioutil.ReadAll(file)
	if err != nil {

		fmt.Printf("ReloadConfig读取配置文件失败: %v\n", err)
		return err
	}

	// 独立配置从零值重新读取，避免重复加载旧文件时沿用内存中的旧选择。
	loadedConfig := Cfg
	loadedConfig.OnlineFallback = OnlineFallback{}
	loadedConfig.BGIUpdate = BGIUpdateConfig{}
	if err := json.Unmarshal(bytes, &loadedConfig); err != nil {

		fmt.Printf("ReloadConfig解析配置文件失败: %v\n", err)
		return err
	}
	Cfg = loadedConfig
	// 旧配置缺少房间时关闭检测，保留已选脚本和间隔供用户确认后再次启用。
	Cfg.OnlineFallback = NormalizeLoadedOnlineFallback(Cfg.OnlineFallback)
	var rawConfig map[string]json.RawMessage
	if err := json.Unmarshal(bytes, &rawConfig); err == nil {
		if rawTunnel, hasTunnel := rawConfig["Tunnel"]; hasTunnel {
			_ = json.Unmarshal(rawTunnel, &Cfg.Tunnel)
		} else if rawChisel, hasChisel := rawConfig["Chisel"]; hasChisel {
			_ = json.Unmarshal(rawChisel, &Cfg.Tunnel)
		} else {
			Cfg.Tunnel = TunnelConfig{}
		}
	}

	// 更新 BasePath 为当前可执行文件目录
	ex, err := os.Executable()
	if err != nil {
		log.Printf("无法获取可执行文件路径: %v", err)
		// 不返回错误，继续执行
	} else {
		Cfg.BasePath = filepath.Dir(ex)
	}

	//读取bgi日志
	logDir := filepath.Clean(fmt.Sprintf("%s\\log", Cfg.BetterGIAddress))
	files, err := FindLogFiles(logDir)
	if len(files) == 0 {
		Cfg.BgiLog = "无"
	} else {
		Cfg.BgiLog = files[0]
	}
	DefaultConfig()

	//重新写入
	// 写入 main.json，路径可以自定义，这里示例写当前运行目录
	filePath := filepath.Join(".", "main.json")
	data, err := json.MarshalIndent(Cfg, "", "  ")
	err = os.WriteFile(filePath, data, 0644)
	if err != nil {
		fmt.Printf("ReloadConfig写文件失败: %v\n", err)
		return err
	}

	return nil
}

// 配置验证补全
func DefaultConfig() {
	// 旧配置缺少关闭行为时补全默认值，并规范化用户输入。
	NormalizeBgiCloseControl(&Cfg.Control)

	if Cfg.BetterGIAddress == "" {

		addr, err := BetterGIAddr()
		if err != nil {
			Cfg.BetterGIAddress = "D:\\BetterGI"
		} else {
			Cfg.BetterGIAddress = addr
		}

	}
	// 旧版配置没有备份管理字段时，沿用 Users 目录和有限保留数量。
	if strings.TrimSpace(Cfg.Backup.LocalPath) == "" {
		Cfg.Backup.LocalPath = "Users"
	}
	if Cfg.Backup.MaxBGICount <= 0 || Cfg.Backup.MaxBGICount > 100 {
		Cfg.Backup.MaxBGICount = 10
	}
	if Cfg.Backup.MaxABGICount <= 0 || Cfg.Backup.MaxABGICount > 100 {
		Cfg.Backup.MaxABGICount = 10
	}
	// 旧版配置没有目标字段时默认只使用本地目录；显式保存的空数组仍表示不执行目标备份。
	if Cfg.Backup.Destinations == nil {
		Cfg.Backup.Destinations = []string{"local"}
	} else {
		Cfg.Backup.Destinations = normalizeBackupDestinations(Cfg.Backup.Destinations)
	}
	// 旧版配置没有备份通知字段时默认跟随系统通知。
	if !IsValidBackupNotificationType(Cfg.Backup.NotificationType) {
		Cfg.Backup.NotificationType = BackupNotificationSystem
	}

	if Cfg.Notice.Type == "" {
		Cfg.Notice.Type = "Wechat"
	}

	if Cfg.UpdatePath == nil {
		Cfg.UpdatePath = []UpdatePathing{}
	}
	if Cfg.Control.RedBloodCount == 0 {
		Cfg.Control.RedBloodCount = 1
	}
	Cfg.OneRemote.Mode = strings.ToLower(strings.TrimSpace(Cfg.OneRemote.Mode))
	if Cfg.OneRemote.Mode != "embedded" && Cfg.OneRemote.Mode != "external" {
		if strings.TrimSpace(Cfg.OneRemote.LogFilePath) != "" {
			Cfg.OneRemote.Mode = "external"
		} else {
			Cfg.OneRemote.Mode = "embedded"
		}
	}
	if Cfg.OneRemote.LocalPort <= 0 || Cfg.OneRemote.LocalPort > 65535 {
		Cfg.OneRemote.LocalPort = 3389
	}
	if Cfg.OneRemote.AllowedRemoteAddresses == nil {
		Cfg.OneRemote.AllowedRemoteAddresses = []string{}
	}
	if Cfg.OneRemote.MaxActiveSessions <= 0 || Cfg.OneRemote.MaxActiveSessions > 8 {
		Cfg.OneRemote.MaxActiveSessions = 8
	}
	if Cfg.OneRemote.MaxDesktopMemoryMB < 64 || Cfg.OneRemote.MaxDesktopMemoryMB > 512 {
		Cfg.OneRemote.MaxDesktopMemoryMB = 512
	}
	if Cfg.OneRemote.MaxReconnectAttempts <= 0 || Cfg.OneRemote.MaxReconnectAttempts > 3 {
		Cfg.OneRemote.MaxReconnectAttempts = 3
	}
	if Cfg.Maa.LibDir == "" {
		Cfg.Maa.LibDir = "lib\\MaaFramework\\bin"
	}
	if Cfg.Maa.ResourceDir == "" {
		Cfg.Maa.ResourceDir = "MaaResources"
	}
	if Cfg.Maa.UserDir == "" {
		Cfg.Maa.UserDir = "MaaUser"
	}
	if Cfg.Maa.Controller == "" {
		Cfg.Maa.Controller = "win32"
	}
	if Cfg.Maa.WindowName == "" && Cfg.Maa.WindowClassName == "" && Cfg.Maa.ProcessName == "" {
		Cfg.Maa.WindowName = "原神"
	}
	if len(Cfg.Yunzai.Prefixes) == 0 {
		Cfg.Yunzai.Prefixes = []string{"#"}
	}
	if Cfg.Yunzai.ReconnectMin <= 0 {
		Cfg.Yunzai.ReconnectMin = 1
	}
	if Cfg.Yunzai.ReconnectMax <= 0 {
		Cfg.Yunzai.ReconnectMax = 30
	}
	if Cfg.Yunzai.ReconnectMax < Cfg.Yunzai.ReconnectMin {
		Cfg.Yunzai.ReconnectMax = Cfg.Yunzai.ReconnectMin
	}
	if !Cfg.CommandBot.QQBot {
		Cfg.Yunzai.Enabled = false
	}
}

// normalizeBackupDestinations 清理配置文件中的目标名称并保留支持的顺序。
func normalizeBackupDestinations(values []string) []string {
	if len(values) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, rawValue := range values {
		value := strings.ToLower(strings.TrimSpace(rawValue))
		if value != "local" && value != "webdav" && value != "nutstore" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	if len(result) == 0 {
		return []string{"local"}
	}
	return result
}

func FindLogFiles(dirPath string) ([]string, error) {
	pattern := filepath.Join(dirPath, "*.log")

	files, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}

	// 保存文件名和时间
	type fileInfo struct {
		name string
		time time.Time
	}

	var fileInfos []fileInfo
	for _, f := range files {
		info, err := os.Stat(f)
		if err != nil {
			continue // 读取失败跳过
		}
		fileInfos = append(fileInfos, fileInfo{
			name: filepath.Base(f),
			time: info.ModTime(),
		})
	}

	// 按时间倒序排序
	sort.Slice(fileInfos, func(i, j int) bool {
		return fileInfos[i].time.After(fileInfos[j].time)
	})

	// 只返回文件名
	var filenames []string
	for _, fi := range fileInfos {
		filenames = append(filenames, fi.name)
	}

	return filenames, nil
}

// BetterGIAddr 获取bgi安装地址
func BetterGIAddr() (string, error) {
	// 这里的协议头就是冒号前面的部分
	protocolName := "bettergi"

	// 拼接注册表路径: HKEY_CLASSES_ROOT\bettergi\shell\open\command
	keyPath := fmt.Sprintf(`%s\shell\open\command`, protocolName)

	// 1. 打开对应的注册表键
	k, err := registry.OpenKey(registry.CLASSES_ROOT, keyPath, registry.READ)
	if err != nil {
		return "", fmt.Errorf("未找到 '%s://' 协议的注册信息，软件可能未运行过或未注册: %v", protocolName, err)
	}
	defer k.Close()

	// 2. 读取“默认”键值 (存有程序的启动命令)
	cmdString, _, err := k.GetStringValue("")
	if err != nil {
		return "", fmt.Errorf("读取默认键值失败: %v", err)
	}

	fmt.Printf("查找到的原始唤醒命令: %s\n", cmdString)

	// 3. 提取纯净路径
	// 唤醒命令通常长这样: "D:\Software\BetterGI\BetterGI.exe" "%1"
	purePath := extractPath(cmdString)

	fmt.Printf("✅ 成功提取到 BetterGI 的实际所在路径: %s\n", purePath)
	addr := strings.ReplaceAll(purePath, "\\BetterGI.exe", "")
	return addr, nil
}

// extractPath 从带有参数的命令中提取 .exe 的绝对路径
func extractPath(cmd string) string {
	cmd = strings.TrimSpace(cmd)
	if len(cmd) == 0 {
		return ""
	}

	// 最标准的情况：路径被双引号包裹
	if cmd[0] == '"' {
		endQuoteIdx := strings.Index(cmd[1:], `"`)
		if endQuoteIdx != -1 {
			return cmd[1 : endQuoteIdx+1]
		}
	}

	// 容错处理：如果没有双引号，按第一个空格截断
	spaceIdx := strings.Index(cmd, " ")
	if spaceIdx != -1 {
		return cmd[:spaceIdx]
	}

	return cmd
}
