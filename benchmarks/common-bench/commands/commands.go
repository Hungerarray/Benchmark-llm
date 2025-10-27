package commands

import (
	"bufio"
	"bytes"
	"common_bench/tracer"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"syscall"
	"time"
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
		args = append(args, fmt.Sprintf("-e %s", e))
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

	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}

	return stdout, func() {
		cmd.Process.Signal(syscall.SIGTERM)

		cmd.Wait()
	}, nil
}

func Reset() error {
	// Remove all the images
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

	// Remove all the content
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
	out, err = rmCntCmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s, %w", string(out), err)
	}

	return nil
}
