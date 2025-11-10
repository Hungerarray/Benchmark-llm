package commands

import (
	"bufio"
	"bytes"
	"common_bench/tracer"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/pelletier/go-toml/v2"
)

const (
	client = "nerdctl"
)
const (
	lazyPullOption = "--snapshotter=stargz"
	gpuOption      = "--gpus=1"
)

const CommandTypeAttr = "command_type"

const retryLimit = 5

const defaultDuration = time.Second

func PullImage(tracer *tracer.Tracer, image string, lazyPull bool) (time.Duration, error) {
	success := true
	attrs := map[string]string{
		CommandTypeAttr: "PullImage",
		"image":         image,
		"lazyPull":      fmt.Sprint(lazyPull),
	}
	t := tracer.StartTrace(attrs)

	defer func() { t.EndTrace(success) }()

	args := []string{"pull"}

	if lazyPull {
		args = append(args, lazyPullOption)
	}

	args = append(args, image)

	cmd := exec.Command(client, args...)

	for i := range retryLimit {
		t.ResetTrace()

		out, err := cmd.CombinedOutput()

		t.StopTrace()

		if err == nil {
			return t.Duration(), nil
		}

		if bytes.Contains(out, []byte("TLS handshake timeout")) {
			fmt.Printf("TLS handshake error during pulling image, re-trying (%d/%d)\n", i+1, retryLimit)
			continue
		}

		success = false
		return defaultDuration, fmt.Errorf("failed to pull image: %w\nCommand: %s %v\nOutput: %s", err, client, args, string(out))
	}

	success = false
	return defaultDuration, errors.New("retry limit exceeded")
}

func RemoveImage(tracer *tracer.Tracer, image string) (time.Duration, error) {
	success := true
	attrs := map[string]string{
		CommandTypeAttr: "RemoveImage",
		"image":         image,
	}
	t := tracer.StartTrace(attrs)

	defer func() { t.EndTrace(success) }()

	args := []string{"image", "rm", image}
	cmd := exec.Command(client, args...)

	t.ResetTrace()
	out, err := cmd.CombinedOutput()
	t.StopTrace()

	if err != nil {
		success = false
		return defaultDuration, fmt.Errorf("failed to remove image: %w\nCommand: %s %v\nOutput: %s", err, client, args, string(out))
	}

	return t.Duration(), nil
}

type CreateContainerOpts struct {
	Image    string
	LazyPull bool
	Gpus     bool
	Env      []string
}

func CreateContainer(tracer *tracer.Tracer, opts CreateContainerOpts) (string, time.Duration, error) {
	success := true
	attrs := map[string]string{
		CommandTypeAttr: "CreateContainer",
		"gpus":          fmt.Sprint(opts.Gpus),
		"env":           strings.Join(opts.Env, ":"),
		"image":         opts.Image,
	}
	t := tracer.StartTrace(attrs)

	defer func() { t.EndTrace(success) }()

	args := []string{"create"}

	if opts.LazyPull {
		args = append(args, lazyPullOption)
	}
	if opts.Gpus {
		args = append(args, gpuOption)
	}

	for _, e := range opts.Env {
		args = append(args, "-e", e)
	}

	args = append(args, opts.Image)

	cmd := exec.Command(client, args...)

	t.ResetTrace()
	out, err := cmd.CombinedOutput()
	t.StopTrace()

	if err != nil {
		success = false
		return "", defaultDuration, fmt.Errorf("failed to create container: %w\nCommand: %s %v\nOutput: %s", err, client, args, string(out))
	}

	return strings.TrimSpace(string(out)), t.Duration(), nil
}

func StartContainer(tracer *tracer.Tracer, containerId string, waitForStart func(string) error) (time.Duration, error) {
	success := true
	attrs := map[string]string{
		CommandTypeAttr: "StartContainer",
		"container_id":  containerId,
	}
	t := tracer.StartTrace(attrs)

	defer func() { t.EndTrace(success) }()

	cmd := exec.Command(client, "start", containerId)

	t.ResetTrace()
	out, err := cmd.CombinedOutput()
	if err != nil {
		success = false
		return defaultDuration, fmt.Errorf("failed to start container: %w\nCommand: %s start %s\nOutput: %s", err, client, containerId, string(out))
	}
	if err := waitForStart(containerId); err != nil {
		success = false
		return defaultDuration, fmt.Errorf("container started but failed to become ready: %w", err)
	}
	t.StopTrace()

	return t.Duration(), nil
}

func RemoveContainer(tracer *tracer.Tracer, containerId string) (time.Duration, error) {
	success := true
	attrs := map[string]string{
		CommandTypeAttr: "RemoveContainer",
		"container_id":  containerId,
	}

	t := tracer.StartTrace(attrs)

	defer func() { t.EndTrace(success) }()

	cmd := exec.Command(client, "rm", "--force", containerId)

	t.ResetTrace()
	out, err := cmd.CombinedOutput()
	t.StopTrace()

	if err != nil {
		success = false
		return defaultDuration, fmt.Errorf("failed to remove container: %w\nCommand: %s rm --force %s\nOutput: %s", err, client, containerId, string(out))
	}

	return t.Duration(), nil
}

func ContainerLogs(containerId string) (io.Reader, func(), error) {

	cmd := exec.Command(client, "logs", "-f", containerId)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, nil, err
	}

	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}

	reader, writer := io.Pipe()

	go func() {
		_, _ = io.Copy(writer, stdout)
	}()
	go func() {
		_, _ = io.Copy(writer, stderr)
	}()

	return reader, func() {
		cmd.Process.Signal(syscall.SIGTERM)

		cmd.Wait()
		writer.Close()
	}, nil
}

func Reset() error {
	return reset_v2()
}

func reset_v2() error {
	commands := []string{
		"rm -rf /var/lib/containerd-stargz-grpc/", // on some experiments, without this command the fs isn't unmounted properly
		"systemctl stop stargz-snapshotter",
		"systemctl stop containerd",
		"rm -rf /var/lib/containerd/",
		"rm -rf /var/lib/containerd-stargz-grpc/",
		"systemctl start stargz-snapshotter",
		"systemctl start containerd",
	}

	for _, cmdStr := range commands {
		cmdFields := strings.Fields(cmdStr)

		cmd := exec.Command(cmdFields[0], cmdFields[1:]...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			outStr := string(out)
			if strings.Contains(outStr, "rm: cannot remove") {
				fmt.Printf("<<error>> cmd: %s, output: %s, %v", cmdStr, outStr, err)
				continue
			}
			return fmt.Errorf("cmd: %s, output: %s, %w", cmdStr, outStr, err)
		}
	}

	cmdField := []string{"ls", "/var/lib/containerd-stargz-grpc/snapshotter/snapshots"}
	cmd := exec.Command(cmdField[0], cmdField[1:]...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("cmd: %s, output: %s, %w", strings.Join(cmdField, " "), string(out), err)
	}
	outStr := strings.TrimSpace(string(out))
	if len(outStr) != 0 {
		return fmt.Errorf("failed to reset snapshots")
	}

	return nil
}

func reset_v1() error {
	// Remove all the images
	if err := removeImages(); err != nil {
		return err
	}

	// Remove all the content
	if err := removeContents(); err != nil {
		return err
	}

	// Remove all snapshots
	if err := removeSnapshots(); err != nil {
		return err
	}

	return nil
}

func removeImages() error {
	lstImageCmd := exec.Command("ctr", "image", "ls", "-q")
	lstImageOut, err := lstImageCmd.Output()
	if err != nil {
		return err
	}

	var images []string
	imageScanner := bufio.NewScanner(bytes.NewReader(lstImageOut))

	for imageScanner.Scan() {
		img := imageScanner.Text()

		images = append(images, img)
	}
	rmImgArgs := []string{"image", "rm", "--sync"}
	rmImgArgs = append(rmImgArgs, images...)

	removeImageCmd := exec.Command("ctr", rmImgArgs...)
	out, err := removeImageCmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s, %w", string(out), err)
	}
	return nil
}

func removeContents() error {
	lstContentCmd := exec.Command("ctr", "content", "ls", "-q")
	lstContentOut, err := lstContentCmd.Output()
	if err != nil {
		return err
	}

	var contents []string
	contentScanner := bufio.NewScanner(bytes.NewReader(lstContentOut))

	for contentScanner.Scan() {
		content := contentScanner.Text()

		contents = append(contents, content)
	}
	rmCntArgs := []string{"content", "rm"}
	rmCntArgs = append(rmCntArgs, contents...)

	rmCntCmd := exec.Command("ctr", rmCntArgs...)
	out, err := rmCntCmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s, %w", string(out), err)
	}

	return nil
}

func removeSnapshots() error {
	lstSnapshotCmd := exec.Command("ctr", "snapshot", "tree")
	lstSnapshotOut, err := lstSnapshotCmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s, %w", string(lstSnapshotOut), err)
	}

	var snapshots []string
	scanner := bufio.NewScanner(bytes.NewReader(lstSnapshotOut))
	for scanner.Scan() {
		line := scanner.Text()

		line = strings.TrimFunc(line, func(r rune) bool {
			if unicode.IsSpace(r) {
				return true
			}
			if r == '\\' {
				return true
			}
			if r == '_' {
				return true
			}
			return false
		})

		snapshots = append(snapshots, line)
	}

	slices.Reverse(snapshots)
	for _, snapshot := range snapshots {
		rmCmd := exec.Command("ctr", "snapshot", "rm", snapshot)
		rmOut, err := rmCmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("%s, %w", string(rmOut), err)
		}
	}

	return nil
}

// LayerStats represents the stats for a single layer
type LayerStats struct {
	Digest         string  `json:"digest"`
	Size           int64   `json:"size"`
	FetchedSize    int64   `json:"fetchedSize"`
	FetchedPercent float64 `json:"fetchedPercent"`
}

// AggregateStats represents aggregated statistics across all layers
type AggregateStats struct {
	TotalSize           int64
	TotalFetchedSize    int64
	TotalFetchedPercent float64
	LayerCount          int
	Layers              []LayerStats
}

// GetStargzStats executes cat command inside container to get stargz statistics
func GetStargzStats(containerID string) (*AggregateStats, error) {
	cmd := exec.Command(client, "exec", containerID, "sh", "-c", "cat /.stargz-snapshotter/*")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to get stargz stats: %w\nOutput: %s", err, string(out))
	}

	stats := &AggregateStats{
		Layers: make([]LayerStats, 0),
	}

	// Parse each line as a separate JSON object
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}

		var layer LayerStats
		if err := json.Unmarshal([]byte(line), &layer); err != nil {
			continue // Skip malformed lines
		}

		stats.Layers = append(stats.Layers, layer)
		stats.TotalSize += layer.Size
		stats.TotalFetchedSize += layer.FetchedSize
		stats.LayerCount++
	}

	if stats.LayerCount > 0 && stats.TotalSize > 0 {
		stats.TotalFetchedPercent = (float64(stats.TotalFetchedSize) / float64(stats.TotalSize)) * 100
	}

	return stats, nil
}

// PrintStargzStats prints formatted stargz statistics
func PrintStargzStats(stats *AggregateStats) {
	if stats == nil || stats.LayerCount == 0 {
		fmt.Printf("  ℹ No stargz stats available\n")
		return
	}

	fmt.Printf("  📊 Stargz Statistics:\n")
	fmt.Printf("     Total Layers: %d\n", stats.LayerCount)
	fmt.Printf("     Total Size: %d bytes (%.2f MB)\n", stats.TotalSize, float64(stats.TotalSize)/1024/1024)
	fmt.Printf("     Fetched Size: %d bytes (%.2f MB)\n", stats.TotalFetchedSize, float64(stats.TotalFetchedSize)/1024/1024)
	fmt.Printf("     Fetched Percent: %.2f%%\n", stats.TotalFetchedPercent)
	fmt.Printf("     Savings: %d bytes (%.2f MB)\n\n", stats.TotalSize-stats.TotalFetchedSize, float64(stats.TotalSize-stats.TotalFetchedSize)/1024/1024)
}

// UpdateStargzConfig updates the chunk_size in the stargz-grpc config file
func UpdateStargzConfig(chunkSize int64) error {
	configPath := "/etc/containerd-stargz-grpc/config.toml"

	// Read current config
	currentConfig, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read config: %w", err)
	}

	// Parse TOML into a generic map to preserve all fields
	var config map[string]interface{}
	if err := toml.Unmarshal(currentConfig, &config); err != nil {
		return fmt.Errorf("failed to parse TOML config: %w", err)
	}

	// Ensure blob section exists
	if config["blob"] == nil {
		config["blob"] = make(map[string]interface{})
	}

	// Update chunk_size in the blob section
	blobSection := config["blob"].(map[string]interface{})
	blobSection["chunk_size"] = chunkSize

	// Marshal back to TOML
	newConfig, err := toml.Marshal(config)
	if err != nil {
		return fmt.Errorf("failed to marshal TOML config: %w", err)
	}

	// Write updated config
	if err := os.WriteFile(configPath, newConfig, 0644); err != nil {
		return fmt.Errorf("failed to write config: %w", err)
	}

	return nil
}

// RestartStargzSnapshotter restarts the stargz-snapshotter service
func RestartStargzSnapshotter() error {
	commands := []string{
		"systemctl stop stargz-snapshotter",
		"systemctl stop containerd",
		"systemctl start stargz-snapshotter",
		"systemctl start containerd",
	}

	for _, cmdStr := range commands {
		cmdFields := strings.Fields(cmdStr)
		cmd := exec.Command(cmdFields[0], cmdFields[1:]...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("cmd: %s, output: %s, %w", cmdStr, string(out), err)
		}

		// Wait a bit for service to fully start
		if strings.Contains(cmdStr, "start") {
			time.Sleep(2 * time.Second)
		}
	}

	return nil
}
