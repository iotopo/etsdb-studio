package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/egoist/mygo"
	etsdb "github.com/iotopo/etsdb-clients/go"
)

type OperationTask struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Database  string `json:"database"`
	State     string `json:"state"`
	Phase     string `json:"phase"`
	Message   string `json:"message"`
	Bytes     int64  `json:"bytes"`
	Total     int64  `json:"total"`
	RemoteID  string `json:"remote_id"`
	Path      string `json:"path"`
	Started   string `json:"started"`
	Expires   string `json:"expires"`
	CanCancel bool   `json:"can_cancel"`
}

type operationScope struct{ baseURL, username, password, token string }
type operationRecord struct {
	view   OperationTask
	scope  operationScope
	cancel context.CancelFunc
}

var operations = struct {
	sync.Mutex
	next uint64
	jobs map[string]*operationRecord
}{jobs: make(map[string]*operationRecord)}

var errTaskStatusUnknown = errors.New("服务端任务状态待确认")

// A failed status request says nothing about the outcome of the remote job.
func pollServerTask(ctx context.Context, job *operationRecord, poll func(context.Context) (bool, error)) error {
	delay := time.Second
	for {
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("%w：%v", errTaskStatusUnknown, ctx.Err())
		case <-timer.C:
		}
		done, err := poll(ctx)
		if err != nil {
			var apiError *etsdb.APIError
			if errors.As(err, &apiError) && apiError.StatusCode >= 400 && apiError.StatusCode < 500 && apiError.StatusCode != 408 && apiError.StatusCode != 429 {
				return fmt.Errorf("%w：%v", errTaskStatusUnknown, clientError(err))
			}
			job.update(func(view *OperationTask) {
				view.Phase = "reconnecting"
				view.Message = "状态查询失败，正在重试。" + clientError(err).Error()
			})
			delay = min(delay*2, 30*time.Second)
			continue
		}
		job.update(func(view *OperationTask) { view.Phase = ""; view.Message = "" })
		if done {
			return nil
		}
		delay = time.Second
	}
}

func startOperation(scope operationScope, kind, database string, cancellable bool, run func(context.Context, *operationRecord) error) (string, error) {
	if database == "" || database == "_internal" {
		return "", fmt.Errorf("请选择用户数据库")
	}
	operations.Lock()
	// Bound the in-memory history while retaining every running task.
	if len(operations.jobs) >= 100 {
		var oldest *operationRecord
		for _, job := range operations.jobs {
			if job.view.State != "running" && (oldest == nil || job.view.Started < oldest.view.Started) {
				oldest = job
			}
		}
		if oldest == nil {
			operations.Unlock()
			return "", fmt.Errorf("运行中的任务过多，请等待完成")
		}
		delete(operations.jobs, oldest.view.ID)
	}
	operations.next++
	id := strconv.FormatUint(operations.next, 10)
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	job := &operationRecord{scope: scope, cancel: cancel, view: OperationTask{ID: id, Kind: kind, Database: database, State: "running", Started: time.Now().Format(time.RFC3339Nano), CanCancel: cancellable}}
	operations.jobs[id] = job
	operations.Unlock()
	go func() {
		defer cancel()
		err := run(ctx, job)
		job.update(func(view *OperationTask) {
			view.CanCancel = false
			view.State = "succeeded"
			if err != nil {
				view.State = "failed"
				if errors.Is(err, context.Canceled) {
					view.State = "canceled"
				}
				if view.Phase == "restoring" {
					view.State = "attention"
				}
				if errors.Is(err, errTaskStatusUnknown) {
					view.State = "unknown"
				}
				view.Message = clientError(err).Error()
			}
		})
	}()
	return id, nil
}

func (job *operationRecord) update(fn func(*OperationTask)) {
	operations.Lock()
	defer operations.Unlock()
	fn(&job.view)
}

func (Service) Tasks(baseURL, username, password, token string) []OperationTask {
	scope := operationScope{baseURL, username, password, token}
	operations.Lock()
	defer operations.Unlock()
	result := make([]OperationTask, 0)
	for _, job := range operations.jobs {
		if job.scope == scope {
			result = append(result, job.view)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Started > result[j].Started })
	return result
}

func (Service) CancelTask(baseURL, username, password, token, id string) error {
	operations.Lock()
	defer operations.Unlock()
	job := operations.jobs[id]
	if job == nil || job.scope != (operationScope{baseURL, username, password, token}) {
		return fmt.Errorf("任务不存在")
	}
	if job.view.State != "running" || !job.view.CanCancel {
		return fmt.Errorf("任务当前不能取消")
	}
	job.cancel()
	return nil
}

func operationClient(scope operationScope, timeout time.Duration) (*etsdb.Client, error) {
	return studioClient(scope.baseURL, scope.username, scope.password, scope.token, &http.Client{Timeout: timeout})
}

type ServerBackup struct {
	ID           string `json:"id"`
	Database     string `json:"database"`
	Kind         string `json:"kind"`
	BaseBackupID string `json:"base_backup_id"`
	Chainable    bool   `json:"chainable"`
	State        string `json:"state"`
	ErrorCode    string `json:"error_code"`
	SizeBytes    int64  `json:"size_bytes"`
	CreatedAt    string `json:"created_at"`
	CompletedAt  string `json:"completed_at"`
	ExpiresAt    string `json:"expires_at"`
}

func (Service) Backups(baseURL, username, password, token, database string) ([]ServerBackup, error) {
	c, err := operationClient(operationScope{baseURL, username, password, token}, 15*time.Second)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	backups, err := c.ListBackups(ctx, database)
	if err != nil {
		return nil, clientError(err)
	}
	result := make([]ServerBackup, 0, len(backups))
	for _, backup := range backups {
		row := ServerBackup{ID: backup.ID, Database: backup.Database, Kind: backup.Kind,
			BaseBackupID: backup.BaseBackupID, Chainable: backup.Chainable,
			State: backup.State, ErrorCode: backup.ErrorCode, SizeBytes: backup.SizeBytes}
		if !backup.CreatedAt.IsZero() {
			row.CreatedAt = backup.CreatedAt.Format(time.RFC3339Nano)
		}
		if backup.CompletedAt != nil {
			row.CompletedAt = backup.CompletedAt.Format(time.RFC3339Nano)
		}
		if backup.ExpiresAt != nil {
			row.ExpiresAt = backup.ExpiresAt.Format(time.RFC3339Nano)
		}
		result = append(result, row)
	}
	return result, nil
}

func (Service) StartBackup(baseURL, username, password, token, database string) (string, error) {
	scope := operationScope{baseURL, username, password, token}
	c, err := operationClient(scope, 15*time.Second)
	if err != nil {
		return "", err
	}
	return startOperation(scope, "backup", database, false, func(ctx context.Context, job *operationRecord) error {
		backup, err := c.StartBackup(ctx, database, etsdb.BackupRequest{})
		if err != nil {
			return err
		}
		job.update(func(view *OperationTask) { view.RemoteID = backup.ID })
		if backup.State == "running" {
			id := backup.ID
			err = pollServerTask(ctx, job, func(ctx context.Context) (bool, error) {
				result, err := c.GetBackup(ctx, database, id)
				if err != nil {
					return false, err
				}
				backup = result
				return backup.State != "running", nil
			})
			if err != nil {
				return err
			}
		}
		if backup.State != "succeeded" {
			return fmt.Errorf("备份失败：%s", backup.ErrorCode)
		}
		job.update(func(view *OperationTask) {
			view.Total = backup.SizeBytes
			if backup.ExpiresAt != nil {
				view.Expires = backup.ExpiresAt.Format(time.RFC3339)
			}
		})
		return nil
	})
}

func (Service) StartCompaction(baseURL, username, password, token, database string) (string, error) {
	scope := operationScope{baseURL, username, password, token}
	c, err := operationClient(scope, 15*time.Second)
	if err != nil {
		return "", err
	}
	return startOperation(scope, "compact", database, false, func(ctx context.Context, job *operationRecord) error {
		compact, err := c.StartCompaction(ctx, database)
		if err != nil {
			return err
		}
		job.update(func(view *OperationTask) { view.RemoteID = compact.ID })
		if compact.State == "running" {
			id := compact.ID
			err = pollServerTask(ctx, job, func(ctx context.Context) (bool, error) {
				result, err := c.GetCompaction(ctx, database, id)
				if err != nil {
					return false, err
				}
				compact = result
				return compact.State != "running", nil
			})
			if err != nil {
				return err
			}
		}
		if compact.State != "succeeded" {
			return fmt.Errorf("压缩失败：%s", compact.ErrorCode)
		}
		return nil
	})
}

func (Service) StartTruncate(baseURL, username, password, token, database string, tables []string, allTables bool, sinceText, untilText string) (string, error) {
	since, err := queryTime(sinceText, "开始时间")
	if err != nil {
		return "", err
	}
	until, err := queryTime(untilText, "结束时间")
	if err != nil {
		return "", err
	}
	if allTables == (len(tables) > 0) {
		return "", fmt.Errorf("请选择全部数据表或指定数据表")
	}
	if since != nil && until != nil && !since.Before(*until) {
		return "", fmt.Errorf("开始时间须早于结束时间")
	}
	scope := operationScope{baseURL, username, password, token}
	c, err := operationClient(scope, 0)
	if err != nil {
		return "", err
	}
	return startOperation(scope, "truncate", database, false, func(ctx context.Context, job *operationRecord) error {
		return c.Truncate(ctx, database, etsdb.TruncateRequest{AllTables: allTables, Tables: tables, Since: since, Until: until})
	})
}

var backupFilter = []mygo.FileFilter{{Name: "ETSDB 备份", Extensions: []string{"etsdb"}}}

func (Service) SelectRestoreFile() (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "选择 ETSDB 全量备份", Filters: backupFilter})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (Service) SelectRestoreFiles() ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "选择全量备份及增量备份", Filters: backupFilter, Multiple: true})
}

type taskWriter struct {
	io.Writer
	job *operationRecord
}

func (writer taskWriter) Write(data []byte) (int, error) {
	n, err := writer.Writer.Write(data)
	writer.job.update(func(view *OperationTask) { view.Bytes += int64(n) })
	return n, err
}

func (Service) DownloadBackup(baseURL, username, password, token, database, backupID string) (string, error) {
	scope := operationScope{baseURL, username, password, token}
	c, err := operationClient(scope, 0)
	if err != nil {
		return "", err
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Title: "保存 ETSDB 备份", DefaultPath: "backup-" + backupID + ".etsdb", Filters: backupFilter})
	if err != nil || path == "" {
		return "", err
	}
	return startOperation(scope, "download", database, true, func(ctx context.Context, job *operationRecord) error {
		return downloadToFile(ctx, c, job, database, backupID, path)
	})
}

func downloadToFile(ctx context.Context, c *etsdb.Client, job *operationRecord, database, backupID, path string) error {
	info, err := c.GetBackupFileInfo(ctx, database, backupID)
	if err != nil {
		return err
	}
	job.update(func(view *OperationTask) { view.Total = info.SizeBytes; view.Path = path })
	file, err := os.CreateTemp(filepath.Dir(path), ".etsdb-download-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	n, err := c.DownloadBackup(ctx, database, backupID, taskWriter{file, job}, etsdb.BackupDownloadOptions{})
	if err != nil {
		return err
	}
	if info.SizeBytes >= 0 && n != info.SizeBytes {
		return io.ErrUnexpectedEOF
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func (Service) StartRestore(baseURL, username, password, token, database, path string) (string, error) {
	return (Service{}).StartRestoreFiles(baseURL, username, password, token, database, []string{path})
}

func (Service) StartRestoreFiles(baseURL, username, password, token, database string, paths []string) (string, error) {
	scope := operationScope{baseURL, username, password, token}
	c, err := operationClient(scope, 0)
	if err != nil {
		return "", err
	}
	if len(paths) == 0 || len(paths) > 128 {
		return "", fmt.Errorf("请选择 1 至 128 个备份文件")
	}
	var files []*os.File
	var sizes []int64
	var total int64
	closeFiles := func() {
		for _, file := range files {
			file.Close()
		}
	}
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			closeFiles()
			return "", err
		}
		files = append(files, file)
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			closeFiles()
			return "", fmt.Errorf("请选择非空的备份文件")
		}
		if info.Size() > math.MaxInt64-total {
			closeFiles()
			return "", fmt.Errorf("备份总大小超出支持范围")
		}
		total += info.Size()
		sizes = append(sizes, info.Size())
	}
	id, err := startOperation(scope, "restore", database, true, func(ctx context.Context, job *operationRecord) error {
		defer closeFiles()
		return restoreFromFiles(ctx, c, job, database, files, sizes, total)
	})
	if err != nil {
		closeFiles()
	}
	return id, err
}

func restoreFromFiles(ctx context.Context, c *etsdb.Client, job *operationRecord, database string, files []*os.File, sizes []int64, size int64) error {
	options := etsdb.RestoreUploadRequest{SizeBytes: size}
	if len(files) > 1 {
		options.PartSizes = sizes
	}
	upload, err := c.StartRestoreUpload(ctx, database, options)
	if err != nil {
		return err
	}
	restoring := false
	uploadID := upload.ID
	defer func() {
		if restoring {
			return
		}
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = c.CancelRestoreUpload(cleanup, database, uploadID)
	}()
	job.update(func(view *OperationTask) {
		view.Total = size
		view.Phase = "uploading"
		view.RemoteID = upload.ID
		view.Path = files[0].Name()
		if len(files) > 1 {
			view.Path = fmt.Sprintf("%s 等 %d 个备份文件", files[0].Name(), len(files))
		}
	})
	for upload.Offset < size {
		start := upload.Offset
		part := 0
		localOffset := start
		for localOffset >= sizes[part] {
			localOffset -= sizes[part]
			part++
		}
		upload, err = c.AppendRestoreUpload(ctx, database, uploadID, start, io.NewSectionReader(files[part], localOffset, min(4<<20, sizes[part]-localOffset)))
		if err != nil {
			return err
		}
		if upload.Offset <= start || upload.Offset > size {
			return fmt.Errorf("恢复上传偏移异常")
		}
		job.update(func(view *OperationTask) { view.Bytes = upload.Offset })
	}
	operations.Lock()
	if err := ctx.Err(); err != nil {
		operations.Unlock()
		return err
	}
	job.view.CanCancel = false
	job.view.Phase = "restoring"
	operations.Unlock()
	restoring = true
	_, err = c.CompleteRestoreUpload(ctx, database, uploadID)
	if err == nil {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = c.CancelRestoreUpload(cleanup, database, uploadID)
	}
	return err
}
