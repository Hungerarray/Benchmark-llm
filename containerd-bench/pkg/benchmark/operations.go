package benchmark

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
	"syscall"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/core/images"
	"github.com/containerd/containerd/v2/core/remotes/docker"
	"github.com/containerd/containerd/v2/core/snapshots"
	"github.com/containerd/containerd/v2/pkg/cio"
	"github.com/containerd/containerd/v2/pkg/namespaces"
	"github.com/containerd/containerd/v2/pkg/oci"
	stargzconfig "github.com/containerd/stargz-snapshotter/fs/config"
	"github.com/containerd/stargz-snapshotter/fs/source"
	"github.com/google/uuid"
)

// withNamespace creates a context with the namespace from options or default
func (tc *TraceContext) withNamespace(ctx context.Context) context.Context {
	return namespaces.WithNamespace(ctx, tc.namespace)
}

// PullImage pulls a container image from a registry with optional snapshotter
// If snapshotter is empty, uses the default snapshotter (typically overlayfs)
// For eStargz images, specify "stargz" to enable lazy pulling
// If plainHttp is true, uses plain HTTP for registry communication
func (tc *TraceContext) PullImage(ctx context.Context, imageRef, snapshotter string, plainHttp bool) error {
	metadata := map[string]interface{}{
		"image":       imageRef,
		"snapshotter": snapshotter,
		"plain_http":  plainHttp,
	}

	// Time the pull operation
	duration, err := timeOperation(func() error {
		nsCtx := tc.withNamespace(ctx)

		// Build pull options
		pullOpts := []client.RemoteOpt{
			client.WithPullUnpack,
		}

		// Configure plain HTTP resolver if needed
		if plainHttp {
			resolver := docker.NewResolver(docker.ResolverOptions{
				PlainHTTP: true,
			})
			pullOpts = append(pullOpts, client.WithResolver(resolver))
		}

		// Specify snapshotter if provided
		// This is crucial for eStargz images to enable lazy pulling
		if snapshotter != "" {
			pullOpts = append(pullOpts, client.WithPullSnapshotter(snapshotter))
		}

		// Pull image with options
		_, pullErr := tc.client.Pull(nsCtx, imageRef, pullOpts...)

		return pullErr
	})

	// Log the result
	tc.logResult("PullImage", duration, metadata, err)

	return err
}

// RPullConfig holds configuration options for lazy pulling with RPullImage
type RPullConfig struct {
	PrefetchSize int64 // Size of data to prefetch (default: 10MB)
	SkipVerify   bool  // Skip content verification for speed
}

// RPullOption is a functional option for configuring RPullImage
type RPullOption func(*RPullConfig)

// WithPrefetchSize sets the prefetch size for lazy pulling
func WithPrefetchSize(size int64) RPullOption {
	return func(c *RPullConfig) {
		c.PrefetchSize = size
	}
}

// WithSkipVerify skips content verification during lazy pulling (use for benchmarks)
func WithSkipVerify(skip bool) RPullOption {
	return func(c *RPullConfig) {
		c.SkipVerify = skip
	}
}

// RPullImage pulls an eStargz image with lazy pulling enabled using stargz-snapshotter.
// This uses special label handlers from the stargz-snapshotter module to register layers
// as "remote" rather than downloading them immediately. Only metadata (manifest, config, TOC)
// is downloaded during the pull operation.
//
// This is the equivalent of `ctr-remote image rpull` but using pure Go APIs.
// Only use this for eStargz-formatted images with the stargz snapshotter.
//
// IMPORTANT: The plainHttp parameter is ignored for RPullImage. Custom resolvers break
// lazy pulling by forcing full blob downloads. For plain HTTP registries, you MUST
// configure containerd's host settings instead:
//   - Create: /etc/containerd/certs.d/<registry-host>/hosts.toml
//   - Or use localhost/127.0.0.1 (automatically uses plain HTTP)
//
// Example:
//
//	trace := client.NewTrace("lazy-pull-bench")
//	err := trace.RPullImage(ctx, "localhost:5000/workload:esgz", false)
//	// Or with options:
//	err := trace.RPullImage(ctx, "localhost:5000/workload:esgz", false,
//	    WithPrefetchSize(20*1024*1024),  // 20MB prefetch
//	    WithSkipVerify(true),             // Skip verification
//	)
func (tc *TraceContext) RPullImage(ctx context.Context, imageRef string, plainHttp bool, opts ...RPullOption) error {
	// Apply options with defaults
	config := &RPullConfig{
		PrefetchSize: 10 * 1024 * 1024, // 10MB default
		SkipVerify:   false,
	}
	for _, opt := range opts {
		opt(config)
	}

	metadata := map[string]interface{}{
		"image":         imageRef,
		"snapshotter":   "stargz",
		"prefetch_size": config.PrefetchSize,
		"skip_verify":   config.SkipVerify,
		"plain_http":    plainHttp,
	}

	// Time the rpull operation
	duration, err := timeOperation(func() error {
		nsCtx := tc.withNamespace(ctx)

		// Create label handler for lazy pulling
		// This is what enables on-demand layer fetching
		labelHandler := source.AppendDefaultLabelsHandlerWrapper(
			imageRef,
			config.PrefetchSize,
		)

		// Build pull options with stargz handlers
		pullOpts := []client.RemoteOpt{
			client.WithPullUnpack,
			client.WithImageHandlerWrapper(labelHandler),
		}

		// NOTE: Plain HTTP must be configured in stargz-snapshotter daemon config
		// at /etc/containerd-stargz-grpc/config.toml:
		//   [[resolver.host."<registry-host>".mirrors]]
		//   host = "<registry-host>"
		//   insecure = true
		//
		// DO NOT use client.WithResolver() here as it breaks lazy pulling!
		// The plainHttp parameter is ignored for this reason.

		// Configure snapshotter options
		var snOpts []snapshots.Opt
		if config.SkipVerify {
			snOpts = append(snOpts, snapshots.WithLabels(map[string]string{
				stargzconfig.TargetSkipVerifyLabel: "true",
			}))
		}

		// Add snapshotter with options
		pullOpts = append(pullOpts, client.WithPullSnapshotter("stargz", snOpts...))

		// Pull with lazy pulling enabled
		_, pullErr := tc.client.Pull(nsCtx, imageRef, pullOpts...)
		return pullErr
	})

	// Log the result
	tc.logResult("RPullImage", duration, metadata, err)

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
		cOpts := []client.NewContainerOpts{
			client.WithImage(image),
		}

		// Add snapshotter if specified (must be before WithNewSnapshot)
		if containerOpts.Snapshotter != "" {
			cOpts = append(cOpts, client.WithSnapshotter(containerOpts.Snapshotter))
		}

		// Add snapshot and spec
		cOpts = append(cOpts,
			client.WithNewSnapshot(snapshotID, image),
			client.WithNewSpec(specOpts...),
		)

		// Add labels if specified
		if len(containerOpts.Labels) > 0 {
			cOpts = append(cOpts, client.WithContainerLabels(containerOpts.Labels))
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
