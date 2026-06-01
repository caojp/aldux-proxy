package proxy

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var (
	ErrNoUpdateAvailable = errors.New("no update available")
	ErrInvalidChecksum   = errors.New("invalid checksum")
	ErrUpdateDownload    = errors.New("failed to download update")
	ErrUpdateApply       = errors.New("failed to apply update")
)

type UpdateInfo struct {
	Version     string `json:"version"`
	URL         string `json:"url"`
	Checksum    string `json:"checksum"`
	ReleaseDate string `json:"release_date"`
	Changelog   string `json:"changelog"`
}

type UpdateManager struct {
	currentVersion string
	updateURL      string
	downloadDir    string
	httpClient     *http.Client
}

func NewUpdateManager(currentVersion, updateURL string) *UpdateManager {
	return &UpdateManager{
		currentVersion: currentVersion,
		updateURL:      updateURL,
		downloadDir:    filepath.Join(os.TempDir(), "aldux-proxy-updates"),
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				TLSHandshakeTimeout: 10 * time.Second,
			},
		},
	}
}

func (u *UpdateManager) CheckForUpdate() (*UpdateInfo, error) {
	resp, err := u.httpClient.Get(u.updateURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("update server returned %d", resp.StatusCode)
	}

	var info UpdateInfo
	err = json.NewDecoder(resp.Body).Decode(&info)
	if err != nil {
		return nil, err
	}

	if !u.isNewerVersion(info.Version) {
		return nil, ErrNoUpdateAvailable
	}

	return &info, nil
}

func (u *UpdateManager) isNewerVersion(newVersion string) bool {
	currentParts := strings.Split(u.currentVersion, ".")
	newParts := strings.Split(newVersion, ".")

	for i := 0; i < len(currentParts) && i < len(newParts); i++ {
		var current, new int
		fmt.Sscanf(currentParts[i], "%d", &current)
		fmt.Sscanf(newParts[i], "%d", &new)

		if new > current {
			return true
		} else if new < current {
			return false
		}
	}

	return len(newParts) > len(currentParts)
}

func (u *UpdateManager) DownloadUpdate(info *UpdateInfo) (string, error) {
	err := os.MkdirAll(u.downloadDir, 0755)
	if err != nil {
		return "", err
	}

	fileName := filepath.Base(info.URL)
	localPath := filepath.Join(u.downloadDir, fileName)

	resp, err := u.httpClient.Get(info.URL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", ErrUpdateDownload
	}

	outFile, err := os.Create(localPath)
	if err != nil {
		return "", err
	}
	defer outFile.Close()

	hash := sha256.New()
	writer := io.MultiWriter(outFile, hash)

	_, err = io.Copy(writer, resp.Body)
	if err != nil {
		return "", err
	}

	checksum := hex.EncodeToString(hash.Sum(nil))
	if checksum != info.Checksum {
		os.Remove(localPath)
		return "", ErrInvalidChecksum
	}

	return localPath, nil
}

func (u *UpdateManager) ApplyUpdate(updatePath string) error {
	ext := filepath.Ext(updatePath)
	switch ext {
	case ".zip":
		return u.extractAndReplace(updatePath)
	case ".exe":
		return u.replaceExecutable(updatePath)
	default:
		return fmt.Errorf("unsupported update format: %s", ext)
	}
}

func (u *UpdateManager) extractAndReplace(zipPath string) error {
	zipReader, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zipReader.Close()

	exeName := "aldux-proxy"
	if runtime.GOOS == "windows" {
		exeName += ".exe"
	}

	var newExePath string
	for _, file := range zipReader.File {
		if strings.HasSuffix(file.Name, exeName) {
			newExePath = filepath.Join(u.downloadDir, exeName)
			outFile, err := os.Create(newExePath)
			if err != nil {
				return err
			}

			fileReader, err := file.Open()
			if err != nil {
				outFile.Close()
				return err
			}

			_, err = io.Copy(outFile, fileReader)
			fileReader.Close()
			outFile.Close()

			if err != nil {
				return err
			}

			break
		}
	}

	if newExePath == "" {
		return ErrUpdateApply
	}

	return u.replaceExecutable(newExePath)
}

func (u *UpdateManager) replaceExecutable(newExePath string) error {
	currentExe, err := os.Executable()
	if err != nil {
		return err
	}

	backupPath := currentExe + ".bak"
	err = os.Rename(currentExe, backupPath)
	if err != nil {
		return err
	}

	err = os.Rename(newExePath, currentExe)
	if err != nil {
		os.Rename(backupPath, currentExe)
		return err
	}

	os.Remove(backupPath)
	return nil
}

func (u *UpdateManager) UpdateAndRestart() error {
	info, err := u.CheckForUpdate()
	if err != nil {
		return err
	}

	fmt.Printf("Found update: %s\n", info.Version)
	fmt.Printf("Changelog: %s\n", info.Changelog)

	updatePath, err := u.DownloadUpdate(info)
	if err != nil {
		return err
	}

	err = u.ApplyUpdate(updatePath)
	if err != nil {
		return err
	}

	err = u.restart()
	if err != nil {
		return err
	}

	return nil
}

func (u *UpdateManager) restart() error {
	currentExe, err := os.Executable()
	if err != nil {
		return err
	}

	var cmd string
	var args []string

	if runtime.GOOS == "windows" {
		cmd = "cmd.exe"
		args = []string{"/c", "start", currentExe}
	} else {
		cmd = "/bin/sh"
		args = []string{"-c", "nohup " + currentExe + " &"}
	}

	_, err = os.StartProcess(cmd, args, &os.ProcAttr{
		Files: []*os.File{os.Stdin, os.Stdout, os.Stderr},
	})

	if err != nil {
		return err
	}

	os.Exit(0)
	return nil
}

func (u *UpdateManager) SetDownloadDir(dir string) {
	u.downloadDir = dir
}

func (u *UpdateManager) SetHTTPClient(client *http.Client) {
	u.httpClient = client
}

type UpdateScheduler struct {
	manager    *UpdateManager
	interval   time.Duration
	stopChan   chan struct{}
	isRunning  bool
	callback   func(*UpdateInfo)
}

func NewUpdateScheduler(manager *UpdateManager, interval time.Duration) *UpdateScheduler {
	return &UpdateScheduler{
		manager:  manager,
		interval: interval,
		stopChan: make(chan struct{}),
	}
}

func (s *UpdateScheduler) Start(callback func(*UpdateInfo)) {
	s.callback = callback
	s.isRunning = true

	go s.scheduleLoop()
}

func (s *UpdateScheduler) Stop() {
	s.isRunning = false
	close(s.stopChan)
}

func (s *UpdateScheduler) scheduleLoop() {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			info, err := s.manager.CheckForUpdate()
			if err == nil && info != nil && s.callback != nil {
				s.callback(info)
			}
		case <-s.stopChan:
			return
		}
	}
}

func (s *UpdateScheduler) CheckNow() (*UpdateInfo, error) {
	return s.manager.CheckForUpdate()
}
