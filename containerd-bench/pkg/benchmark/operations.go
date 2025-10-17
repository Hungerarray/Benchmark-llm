package benchmark

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
	"syscall"
	"time"

	"github.com/containerd/containerd"
	"github.com/containerd/containerd/cio"
	"github.com/containerd/containerd/images"
	"github.com/containerd/containerd/namespaces"
	"github.com/containerd/containerd/oci"
	"github.com/google/uuid"
)

// withNamespace creates a context with the namespace from options or default
func (tc *TraceContext) withNamespace(ctx context.Context) context.Context {
	return namespaces.WithNamespace(ctx, tc.namespace)
}

// PullImage pulls a container image from a registry with optional snapshotter
// If snapshotter is empty, uses the default snapshotter (typically overlayfs)
// For eStargz images, specify "stargz" to enable lazy pulling
func (tc *TraceContext) PullImage(ctx context.Context, imageRef, snapshotter string) error {
	metadata := map[string]interface{}{
		"image":       imageRef,
		"snapshotter": snapshotter,
	}

	// Time the pull operation
	duration, err := timeOperation(func() error {
		nsCtx := tc.withNamespace(ctx)

		// Build pull options
		pullOpts := []containerd.RemoteOpt{
			containerd.WithPullUnpack,
		}

		// Specify snapshotter if provided
		// This is crucial for eStargz images to enable lazy pulling
		if snapshotter != "" {
			pullOpts = append(pullOpts, containerd.WithPullSnapshotter(snapshotter))
		}

		// Pull image with options
		_, pullErr := tc.client.Pull(nsCtx, imageRef, pullOpts...)

		return pullErr
	})

	// Log the result
	tc.logResult("PullImage", duration, metadata, err)

	return err
}

// CreateContainer creates a container from an image with specified options
func (tc *TraceContext) CreateContainer(ctx context.Context, opts ...Option) (string, error) {
	// Apply options
	containerOpts := applyOptions(opts...)

	// Update namespace from options if provided
	if containerOpts.Namespace != "" {
		tc.namespace = containerOpts.Namespace
	}

	// Generate unique container ID
	containerID := fmt.Sprintf("bench-%s", uuid.New().String()[:8])

	// Create metadata
	metadata := map[string]interface{}{
		"container_id": containerID,
		"image":        containerOpts.Image,
		"snapshotter":  containerOpts.Snapshotter,
		"gpu_enabled":  containerOpts.GPUEnabled,
	}

	// Time the container creation
	duration, err := timeOperation(func() error {
		// Validate image is specified
		if containerOpts.Image == "" {
			return fmt.Errorf("image must be specified with WithImage option")
		}

		nsCtx := tc.withNamespace(ctx)

		// Get the image
		image, err := tc.client.GetImage(nsCtx, containerOpts.Image)
		if err != nil {
			return fmt.Errorf("failed to get image: %w", err)
		}

		// Generate snapshot ID
		snapshotID := fmt.Sprintf("snap-%s", uuid.New().String()[:8])

		// Build OCI spec options
		specOpts := []oci.SpecOpts{
			oci.WithImageConfig(image),
		}

		// Add command if specified
		if len(containerOpts.Command) > 0 {
			specOpts = append(specOpts, oci.WithProcessArgs(containerOpts.Command...))
		}

		// Add environment variables if specified
		if len(containerOpts.Env) > 0 {
			envVars := make([]string, 0, len(containerOpts.Env))
			for k, v := range containerOpts.Env {
				envVars = append(envVars, fmt.Sprintf("%s=%s", k, v))
			}
			specOpts = append(specOpts, oci.WithEnv(envVars))
		}

		// Build container options
		cOpts := []containerd.NewContainerOpts{
			containerd.WithImage(image),
		}

		// Add snapshotter if specified (must be before WithNewSnapshot)
		if containerOpts.Snapshotter != "" {
			cOpts = append(cOpts, containerd.WithSnapshotter(containerOpts.Snapshotter))
		}

		// Add snapshot and spec
		cOpts = append(cOpts,
			containerd.WithNewSnapshot(snapshotID, image),
			containerd.WithNewSpec(specOpts...),
		)

		// Add labels if specified
		if len(containerOpts.Labels) > 0 {
			cOpts = append(cOpts, containerd.WithContainerLabels(containerOpts.Labels))
		}

		// Create the container
		_, err = tc.client.NewContainer(nsCtx, containerID, cOpts...)
		return err
	})

	// Log the result
	tc.logResult("CreateContainer", duration, metadata, err)

	if err != nil {
		return "", err
	}

	return containerID, nil
}

// StartContainer starts a container by creating and starting its task
func (tc *TraceContext) StartContainer(ctx context.Context, containerID string) error {
	metadata := map[string]interface{}{
		"container_id": containerID,
	}

	// Time the start operation
	duration, err := timeOperation(func() error {
		nsCtx := tc.withNamespace(ctx)

		// Load the container
		container, err := tc.client.LoadContainer(nsCtx, containerID)
		if err != nil {
			return fmt.Errorf("failed to load container: %w", err)
		}

		// Create task with null IO (discard output)
		task, err := container.NewTask(nsCtx, cio.NullIO)
		if err != nil {
			return fmt.Errorf("failed to create task: %w", err)
		}

		// Start the task
		if err := task.Start(nsCtx); err != nil {
			// Clean up task if start fails
			task.Delete(nsCtx)
			return fmt.Errorf("failed to start task: %w", err)
		}

		return nil
	})

	// Log the result
	tc.logResult("StartContainer", duration, metadata, err)

	return err
}

// StopContainer stops a running container with graceful shutdown and timeout
func (tc *TraceContext) StopContainer(ctx context.Context, containerID string, timeout time.Duration) error {
	metadata := map[string]interface{}{
		"container_id":  containerID,
		"timeout_ms": timeout.Milliseconds(),
	}

	// Time the stop operation
	duration, err := timeOperation(func() error {
		nsCtx := tc.withNamespace(ctx)

		// Load the container
		container, err := tc.client.LoadContainer(nsCtx, containerID)
		if err != nil {
			return fmt.Errorf("failed to load container: %w", err)
		}

		// Get the task
		task, err := container.Task(nsCtx, nil)
		if err != nil {
			return fmt.Errorf("failed to get task: %w", err)
		}

		// Wait for task exit (non-blocking)
		exitStatusC, err := task.Wait(nsCtx)
		if err != nil {
			return fmt.Errorf("failed to wait for task: %w", err)
		}

		// Send SIGTERM for graceful shutdown
		if err := task.Kill(nsCtx, syscall.SIGTERM); err != nil {
			return fmt.Errorf("failed to send SIGTERM: %w", err)
		}

		// Wait for exit with timeout
		select {
		case <-exitStatusC:
			// Task exited gracefully
			return nil
		case <-time.After(timeout):
			// Timeout exceeded, force kill
			if err := task.Kill(nsCtx, syscall.SIGKILL); err != nil {
				return fmt.Errorf("failed to send SIGKILL: %w", err)
			}
			// Wait for forced exit
			<-exitStatusC
			return nil
		}
	})

	// Log the result
	tc.logResult("StopContainer", duration, metadata, err)

	return err
}

// RemoveContainer removes a container and its task
// If the task is still running, it waits for it to exit naturally with a timeout
func (tc *TraceContext) RemoveContainer(ctx context.Context, containerID string) error {
	metadata := map[string]interface{}{
		"container_id": containerID,
	}

	// Time the remove operation
	duration, err := timeOperation(func() error {
		nsCtx := tc.withNamespace(ctx)

		// Load the container
		container, err := tc.client.LoadContainer(nsCtx, containerID)
		if err != nil {
			return fmt.Errorf("failed to load container: %w", err)
		}

		// Try to get task if it exists
		task, err := container.Task(nsCtx, nil)
		if err == nil {
			// Task exists, wait for it to exit naturally (with timeout)
			exitStatusC, err := task.Wait(nsCtx)
			if err == nil {
				// Wait for task to exit with 30s timeout
				select {
				case <-exitStatusC:
					// Task exited naturally, now delete it
				case <-time.After(30 * time.Second):
					// Timeout - force kill and wait
					task.Kill(nsCtx, syscall.SIGKILL)
					<-exitStatusC
				}
			}

			// Delete the task
			_, err = task.Delete(nsCtx)
			if err != nil {
				return fmt.Errorf("failed to delete task: %w", err)
			}
		}

		// Delete the container
		if err := container.Delete(nsCtx); err != nil {
			return fmt.Errorf("failed to delete container: %w", err)
		}

		return nil
	})

	// Log the result
	tc.logResult("RemoveContainer", duration, metadata, err)

	return err
}

// RemoveImage removes an image from containerd with optional synchronous deletion
// When sync=true, triggers immediate garbage collection to remove content blobs
// When sync=false (default), only removes image metadata (content may remain cached)
func (tc *TraceContext) RemoveImage(ctx context.Context, imageRef string, sync ...bool) error {
	syncDelete := false
	if len(sync) > 0 {
		syncDelete = sync[0]
	}

	metadata := map[string]interface{}{
		"image":           imageRef,
		"sync_delete": syncDelete,
	}

	// Time the remove operation
	duration, err := timeOperation(func() error {
		nsCtx := tc.withNamespace(ctx)

		// Get image service
		imageService := tc.client.ImageService()

		// Delete the image with optional synchronous GC
		var deleteOpts []images.DeleteOpt
		if syncDelete {
			deleteOpts = append(deleteOpts, images.SynchronousDelete())
		}

		if err := imageService.Delete(nsCtx, imageRef, deleteOpts...); err != nil {
			return fmt.Errorf("failed to delete image: %w", err)
		}

		return nil
	})

	// Log the result
	tc.logResult("RemoveImage", duration, metadata, err)

	return err
}

// StartContainerAndWaitForReady starts a container and waits for it to output "READY"
// This measures the complete cold/warm start time including file loading
func (tc *TraceContext) StartContainerAndWaitForReady(ctx context.Context, containerID string, readySignal string, timeout time.Duration) error {
	metadata := map[string]interface{}{
		"container_id":  containerID,
		"ready_signal":  readySignal,
		"timeout_s": timeout.Seconds(),
	}

	// Time the complete operation
	duration, err := timeOperation(func() error {
		nsCtx := tc.withNamespace(ctx)

		// Load the container
		container, err := tc.client.LoadContainer(nsCtx, containerID)
		if err != nil {
			return fmt.Errorf("failed to load container: %w", err)
		}

		// Create pipes for stdout
		r, w := io.Pipe()
		defer r.Close()

		// Create task with stdout capture
		task, err := container.NewTask(nsCtx, cio.NewCreator(cio.WithStreams(nil, w, w)))
		if err != nil {
			w.Close()
			return fmt.Errorf("failed to create task: %w", err)
		}

		// Channel to signal when ready is found
		readyChan := make(chan error, 1)

		// Start goroutine to scan for READY signal
		go func() {
			defer w.Close()
			scanner := bufio.NewScanner(r)
			for scanner.Scan() {
				line := scanner.Text()
				if strings.Contains(line, readySignal) {
					readyChan <- nil
					return
				}
			}
			if err := scanner.Err(); err != nil {
				readyChan <- fmt.Errorf("scanner error: %w", err)
			}
		}()

		// Start the task
		if err := task.Start(nsCtx); err != nil {
			task.Delete(nsCtx)
			return fmt.Errorf("failed to start task: %w", err)
		}

		// Wait for READY signal or timeout
		select {
		case err := <-readyChan:
			if err != nil {
				return fmt.Errorf("error waiting for ready signal: %w", err)
			}
			return nil
		case <-time.After(timeout):
			return fmt.Errorf("timeout waiting for ready signal after %v", timeout)
		case <-ctx.Done():
			return ctx.Err()
		}
	})

	// Log the result
	tc.logResult("StartAndWaitForReady", duration, metadata, err)

	return err
}
