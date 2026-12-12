package abgiObs

import (
	"time"

	"github.com/andreykaipov/goobs"
	"github.com/andreykaipov/goobs/api/events/subscriptions"
	obsconfig "github.com/andreykaipov/goobs/api/requests/config"
	"github.com/andreykaipov/goobs/api/requests/general"
	"github.com/andreykaipov/goobs/api/requests/inputs"
	"github.com/andreykaipov/goobs/api/requests/outputs"
	"github.com/andreykaipov/goobs/api/requests/record"
	"github.com/andreykaipov/goobs/api/requests/sceneitems"
	"github.com/andreykaipov/goobs/api/requests/scenes"
	"github.com/andreykaipov/goobs/api/requests/sources"
	"github.com/andreykaipov/goobs/api/requests/stream"
)

// obsClient 收敛业务实际使用的 SDK 能力，避免 Manager 与 goobs 的分类客户端强耦合，
// 同时允许测试通过假客户端覆盖连接、事件和失败场景。
type obsClient interface {
	Disconnect() error
	Listen(func(any))
	GetVersion() (*general.GetVersionResponse, error)
	GetStats() (*general.GetStatsResponse, error)
	GetRecordDirectory() (*obsconfig.GetRecordDirectoryResponse, error)
	StartRecord() error
	StopRecord() (*record.StopRecordResponse, error)
	GetRecordStatus() (*record.GetRecordStatusResponse, error)
	PauseRecord() error
	ResumeRecord() error
	SplitRecordFile() error
	CreateRecordChapter(string) error
	StartReplayBuffer() error
	StopReplayBuffer() error
	SaveReplayBuffer() (*outputs.SaveReplayBufferResponse, error)
	GetReplayBufferStatus() (*outputs.GetReplayBufferStatusResponse, error)
	GetLastReplayBufferReplay() (*outputs.GetLastReplayBufferReplayResponse, error)
	StartStream() error
	StopStream() error
	GetStreamStatus() (*stream.GetStreamStatusResponse, error)
	GetSceneList() (*scenes.GetSceneListResponse, error)
	SetCurrentProgramScene(string) error
	GetSceneItemList(string) (*sceneitems.GetSceneItemListResponse, error)
	SetSceneItemEnabled(SceneItemEnabledRequest) error
	GetInputList() (*inputs.GetInputListResponse, error)
	GetInputMute(string) (*inputs.GetInputMuteResponse, error)
	GetInputVolume(string) (*inputs.GetInputVolumeResponse, error)
	SetInputMute(InputMuteRequest) error
	SetInputVolume(InputVolumeRequest) error
	SaveSourceScreenshot(sourceName, path string) error
}

// clientFactory 将连接创建过程注入 Manager，生产环境使用 goobs，测试环境可替换。
type clientFactory func(address, password string) (obsClient, error)

// goobsAdapter 把 goobs 的分组 API 整理成 Manager 所需的扁平接口。
type goobsAdapter struct {
	client *goobs.Client
}

// newGoobsClient 创建真实连接，并只订阅 ABGI 会消费的事件分类。
func newGoobsClient(address, password string) (obsClient, error) {
	client, err := goobs.New(
		address,
		goobs.WithPassword(password),
		goobs.WithResponseTimeoutDuration(10*time.Second),
		goobs.WithEventSubscriptions(subscriptions.General|subscriptions.Outputs|subscriptions.Scenes|subscriptions.Inputs|subscriptions.SceneItems),
	)
	if err != nil {
		return nil, err
	}
	return &goobsAdapter{client: client}, nil
}

func (a *goobsAdapter) Disconnect() error   { return a.client.Disconnect() }
func (a *goobsAdapter) Listen(fn func(any)) { a.client.Listen(fn) }
func (a *goobsAdapter) GetVersion() (*general.GetVersionResponse, error) {
	return a.client.General.GetVersion()
}
func (a *goobsAdapter) GetStats() (*general.GetStatsResponse, error) {
	return a.client.General.GetStats()
}
func (a *goobsAdapter) GetRecordDirectory() (*obsconfig.GetRecordDirectoryResponse, error) {
	return a.client.Config.GetRecordDirectory()
}
func (a *goobsAdapter) StartRecord() error {
	_, err := a.client.Record.StartRecord()
	return err
}
func (a *goobsAdapter) StopRecord() (*record.StopRecordResponse, error) {
	return a.client.Record.StopRecord()
}
func (a *goobsAdapter) GetRecordStatus() (*record.GetRecordStatusResponse, error) {
	return a.client.Record.GetRecordStatus()
}
func (a *goobsAdapter) PauseRecord() error {
	_, err := a.client.Record.PauseRecord()
	return err
}
func (a *goobsAdapter) ResumeRecord() error {
	_, err := a.client.Record.ResumeRecord()
	return err
}
func (a *goobsAdapter) SplitRecordFile() error {
	_, err := a.client.Record.SplitRecordFile()
	return err
}
func (a *goobsAdapter) CreateRecordChapter(name string) error {
	_, err := a.client.Record.CreateRecordChapter(record.NewCreateRecordChapterParams().WithChapterName(name))
	return err
}
func (a *goobsAdapter) StartReplayBuffer() error {
	_, err := a.client.Outputs.StartReplayBuffer()
	return err
}
func (a *goobsAdapter) StopReplayBuffer() error {
	_, err := a.client.Outputs.StopReplayBuffer()
	return err
}
func (a *goobsAdapter) SaveReplayBuffer() (*outputs.SaveReplayBufferResponse, error) {
	return a.client.Outputs.SaveReplayBuffer()
}
func (a *goobsAdapter) GetReplayBufferStatus() (*outputs.GetReplayBufferStatusResponse, error) {
	return a.client.Outputs.GetReplayBufferStatus()
}
func (a *goobsAdapter) GetLastReplayBufferReplay() (*outputs.GetLastReplayBufferReplayResponse, error) {
	return a.client.Outputs.GetLastReplayBufferReplay()
}
func (a *goobsAdapter) StartStream() error {
	_, err := a.client.Stream.StartStream()
	return err
}
func (a *goobsAdapter) StopStream() error {
	_, err := a.client.Stream.StopStream()
	return err
}
func (a *goobsAdapter) GetStreamStatus() (*stream.GetStreamStatusResponse, error) {
	return a.client.Stream.GetStreamStatus()
}
func (a *goobsAdapter) GetSceneList() (*scenes.GetSceneListResponse, error) {
	return a.client.Scenes.GetSceneList()
}
func (a *goobsAdapter) SetCurrentProgramScene(name string) error {
	_, err := a.client.Scenes.SetCurrentProgramScene(scenes.NewSetCurrentProgramSceneParams().WithSceneName(name))
	return err
}
func (a *goobsAdapter) GetSceneItemList(name string) (*sceneitems.GetSceneItemListResponse, error) {
	return a.client.SceneItems.GetSceneItemList(sceneitems.NewGetSceneItemListParams().WithSceneName(name))
}
func (a *goobsAdapter) SetSceneItemEnabled(req SceneItemEnabledRequest) error {
	_, err := a.client.SceneItems.SetSceneItemEnabled(
		sceneitems.NewSetSceneItemEnabledParams().
			WithSceneName(req.SceneName).
			WithSceneItemId(req.SceneItemID).
			WithSceneItemEnabled(req.Enabled),
	)
	return err
}
func (a *goobsAdapter) GetInputList() (*inputs.GetInputListResponse, error) {
	return a.client.Inputs.GetInputList()
}
func (a *goobsAdapter) GetInputMute(name string) (*inputs.GetInputMuteResponse, error) {
	return a.client.Inputs.GetInputMute(inputs.NewGetInputMuteParams().WithInputName(name))
}
func (a *goobsAdapter) GetInputVolume(name string) (*inputs.GetInputVolumeResponse, error) {
	return a.client.Inputs.GetInputVolume(inputs.NewGetInputVolumeParams().WithInputName(name))
}
func (a *goobsAdapter) SetInputMute(req InputMuteRequest) error {
	_, err := a.client.Inputs.SetInputMute(
		inputs.NewSetInputMuteParams().WithInputName(req.InputName).WithInputMuted(req.Muted),
	)
	return err
}
func (a *goobsAdapter) SetInputVolume(req InputVolumeRequest) error {
	_, err := a.client.Inputs.SetInputVolume(
		inputs.NewSetInputVolumeParams().WithInputName(req.InputName).WithInputVolumeMul(req.VolumePercent / 100),
	)
	return err
}
func (a *goobsAdapter) SaveSourceScreenshot(sourceName, path string) error {
	_, err := a.client.Sources.SaveSourceScreenshot(
		sources.NewSaveSourceScreenshotParams().
			WithSourceName(sourceName).
			WithImageFormat("png").
			WithImageCompressionQuality(90).
			WithImageFilePath(path),
	)
	return err
}
