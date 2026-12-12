package mysaccount

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// DiaryResult 同时用于同步兼容接口、后台进度和最终结果，不包含账户凭据。
type DiaryResult struct {
	Status            string `json:"status"`
	Message           string `json:"message"`
	StartedAt         string `json:"started_at"`
	FinishedAt        string `json:"finished_at"`
	LastRecordTime    string `json:"last_record_time"`
	LatestRecordTime  string `json:"latest_record_time"`
	NextRetryAt       string `json:"next_retry_at"`
	RemotePages       int    `json:"remote_pages"`
	RemoteRecords     int    `json:"remote_records"`
	CandidateRecords  int    `json:"candidate_records"`
	InsertedRecords   int    `json:"inserted_records"`
	SkippedRecords    int    `json:"skipped_records"`
	IgnoredOldRecords int    `json:"ignored_old_records"`
	TotalMorale       int    `json:"total_morale"`
	CompactQueued     bool   `json:"compact_queued"`
	Interrupted       bool   `json:"interrupted"`
}

// DiaryJob 固定提交时的身份；最近成功时间跨失败、关闭以及宿主重启保留。
type DiaryJob struct {
	Selection
	ID            string      `json:"id"`
	Source        string      `json:"source"`
	CreatedAt     time.Time   `json:"createdAt"`
	LastSuccessAt string      `json:"lastSuccessAt,omitempty"`
	Result        DiaryResult `json:"result"`
}

// DiaryJobs 管理有界后台任务；实际联网仍由宿主所有入口共享的串行锁保护。
type DiaryJobs struct {
	mu      sync.Mutex
	dir     string
	jobs    map[string]DiaryJob
	latest  map[string]string
	onError func(error)
}

// NewDiaryJobs 按账户恢复公开状态；单个状态文件异常不会影响账户库和其他角色。
func NewDiaryJobs(dir string, onError func(error)) *DiaryJobs {
	s := &DiaryJobs{dir: dir, jobs: map[string]DiaryJob{}, latest: map[string]string{}, onError: onError}
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		s.report(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		var jobs []DiaryJob
		if err == nil {
			err = json.Unmarshal(raw, &jobs)
		}
		if err != nil {
			s.report(fmt.Errorf("读取摩拉任务状态失败: %w", err))
			continue
		}
		for _, job := range jobs {
			accountStatus := job.Source == "roles" && job.AccountID != "" && job.UID == "" && job.Region == ""
			if (!accountStatus && ValidateSelection(job.Selection) != nil) || job.ID == "" || filepath.Base(s.accountPath(job.AccountID)) != entry.Name() {
				continue
			}
			// 凭据只在内存闭包里，重启后不重放未完成任务，下一轮正常补采。
			if diaryJobActive(job) {
				job.Result.Status = "interrupted"
				job.Result.Message = "宿主已重启，上次更新中断，请重新更新"
				job.Result.Interrupted = true
				job.Result.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
			}
			s.jobs[job.ID] = job
			s.latest[diarySelectionKey(job.Selection)] = job.ID
		}
	}
	return s
}

// Start 重复点击同一身份复用活动任务，有限排队防止断网重试无限创建后台工作。
func (s *DiaryJobs) Start(selection Selection, source string, run func(func(DiaryResult)) DiaryResult) (DiaryJob, error) {
	if err := ValidateSelection(selection); err != nil {
		return DiaryJob{}, err
	}
	s.mu.Lock()
	key := diarySelectionKey(selection)
	previous := s.jobs[s.latest[key]]
	if diaryJobActive(previous) {
		s.mu.Unlock()
		return previous, nil
	}
	active := 0
	for _, job := range s.jobs {
		if diaryJobActive(job) {
			active++
		}
	}
	if active >= 128 {
		s.mu.Unlock()
		return DiaryJob{}, errors.New("摩拉更新队列已满，请稍后重试")
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		s.mu.Unlock()
		return DiaryJob{}, err
	}
	job := DiaryJob{Selection: selection, ID: hex.EncodeToString(nonce[:]), Source: source, CreatedAt: time.Now(), LastSuccessAt: previous.LastSuccessAt,
		Result: DiaryResult{Status: "queued", Message: "已排队，等待前一个角色完成"}}
	s.jobs[job.ID], s.latest[key] = job, job.ID
	s.pruneLocked()
	s.saveLocked(selection.AccountID)
	s.mu.Unlock()
	go func() {
		// 异常也必须落为终态，否则页面会永久等待且同角色无法再次提交。
		result := DiaryResult{Status: "failed", Message: "摩拉更新未完成"}
		defer func() {
			if recovered := recover(); recovered != nil {
				result = DiaryResult{Status: "failed", Message: fmt.Sprintf("摩拉更新异常: %v", recovered)}
			}
			if result.FinishedAt == "" {
				result.FinishedAt = time.Now().Format("2006-01-02 15:04:05")
			}
			s.update(job.ID, result, true)
		}()
		result = run(func(progress DiaryResult) { s.update(job.ID, progress, false) })
	}()
	return job, nil
}

// update 以任务 ID 写入进度，删除账户后的迟到结果不能恢复其状态文件。
func (s *DiaryJobs) update(id string, result DiaryResult, final bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.jobs[id]
	if !ok {
		return
	}
	job.Result = result
	if final && result.Status == "success" {
		job.LastSuccessAt = result.FinishedAt
	}
	s.jobs[id] = job
	if final {
		s.saveLocked(job.AccountID)
	}
}

// Get 返回值副本，调用方仍须校验任务身份与请求身份一致。
func (s *DiaryJobs) Get(id string) (DiaryJob, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.jobs[id]
	return job, ok
}

// Statuses 仅返回该账户各角色的最近任务，不暴露其他账户或内部闭包。
func (s *DiaryJobs) Statuses(accountID string) []DiaryJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statusesLocked(accountID)
}

// RecordAccountStatus 记录枚举角色阶段的错误；成功后清除它，保留各角色最近同步状态。
func (s *DiaryJobs) RecordAccountStatus(accountID, status, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	selection := Selection{AccountID: accountID}
	key := diarySelectionKey(selection)
	if id := s.latest[key]; id != "" {
		delete(s.jobs, id)
		delete(s.latest, key)
	}
	if status != "" {
		job := DiaryJob{Selection: selection, ID: "roles-" + accountID, Source: "roles", CreatedAt: time.Now(),
			Result: DiaryResult{Status: status, Message: message, FinishedAt: time.Now().Format("2006-01-02 15:04:05")}}
		s.jobs[job.ID], s.latest[key] = job, job.ID
	}
	s.saveLocked(accountID)
}

// statusesLocked 在持锁时构造稳定顺序的角色状态副本。
func (s *DiaryJobs) statusesLocked(accountID string) []DiaryJob {
	jobs := []DiaryJob{}
	for _, id := range s.latest {
		if job, ok := s.jobs[id]; ok && job.AccountID == accountID {
			jobs = append(jobs, job)
		}
	}
	sort.Slice(jobs, func(i, j int) bool {
		return diarySelectionKey(jobs[i].Selection) < diarySelectionKey(jobs[j].Selection)
	})
	return jobs
}

// Forget 删除账户后只清理同步状态，不触碰原神账本和同步水位。
func (s *DiaryJobs) Forget(accountID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, job := range s.jobs {
		if job.AccountID == accountID {
			delete(s.jobs, id)
			delete(s.latest, diarySelectionKey(job.Selection))
		}
	}
	if err := os.Remove(s.accountPath(accountID)); err != nil && !os.IsNotExist(err) {
		s.report(err)
	}
}

// 历史查询保留最新角色状态和最近已完成任务，避免长期开启后的内存增长。
func (s *DiaryJobs) pruneLocked() {
	var old []DiaryJob
	for _, job := range s.jobs {
		if !diaryJobActive(job) && s.latest[diarySelectionKey(job.Selection)] != job.ID {
			old = append(old, job)
		}
	}
	sort.Slice(old, func(i, j int) bool { return old[i].CreatedAt.After(old[j].CreatedAt) })
	for i := 128; i < len(old); i++ {
		delete(s.jobs, old[i].ID)
	}
}

// 状态只在入队和完成时原子保存，逐页进度留在内存，避免频繁写盘。
func (s *DiaryJobs) saveLocked(accountID string) {
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		s.report(err)
		return
	}
	raw, err := json.Marshal(s.statusesLocked(accountID))
	if err != nil {
		s.report(err)
		return
	}
	file, err := os.CreateTemp(s.dir, ".diary-*.tmp")
	if err != nil {
		s.report(err)
		return
	}
	defer os.Remove(file.Name())
	_, err = file.Write(raw)
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(file.Name(), s.accountPath(accountID))
	}
	if err != nil {
		s.report(err)
	}
}

// 文件名使用账户 ID 的摘要，不接受用户输入的路径片段。
func (s *DiaryJobs) accountPath(accountID string) string {
	hash := sha256.Sum256([]byte(accountID))
	return filepath.Join(s.dir, hex.EncodeToString(hash[:])+".json")
}

// report 把状态文件错误交给宿主记录，派生缓存失败不阻断账户服务。
func (s *DiaryJobs) report(err error) {
	if s.onError != nil {
		s.onError(err)
	}
}

// diarySelectionKey 将三个身份字段无歧义地组合为内部索引。
func diarySelectionKey(selection Selection) string {
	return selection.AccountID + "\x00" + selection.UID + "\x00" + selection.Region
}

// diaryJobActive 统一后台去重和重启恢复使用的活动状态定义。
func diaryJobActive(job DiaryJob) bool {
	return job.Result.Status == "queued" || job.Result.Status == "running"
}
