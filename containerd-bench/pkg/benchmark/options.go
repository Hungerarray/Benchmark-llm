package benchmark

// ContainerOptions holds configuration for creating a container
type ContainerOptions struct {
	Snapshotter string
	Namespace   string
	Command     []string
	Env         map[string]string
	Labels      map[string]string
	GPUEnabled  bool
	Image       string
}

// Option is a functional option for configuring ContainerOptions
type Option func(*ContainerOptions)

// NewContainerOptions creates a new ContainerOptions with default values
func NewContainerOptions() *ContainerOptions {
	return &ContainerOptions{
		Namespace: "default",
		Env:       make(map[string]string),
		Labels:    make(map[string]string),
	}
}

// WithSnapshotter sets the snapshotter to use for the container
func WithSnapshotter(s string) Option {
	return func(opts *ContainerOptions) {
		opts.Snapshotter = s
	}
}

// WithNamespace sets the containerd namespace for the container
func WithNamespace(ns string) Option {
	return func(opts *ContainerOptions) {
		opts.Namespace = ns
	}
}

// WithCommand sets the command to run in the container
func WithCommand(cmd []string) Option {
	return func(opts *ContainerOptions) {
		opts.Command = cmd
	}
}

// WithEnv sets environment variables for the container
func WithEnv(env map[string]string) Option {
	return func(opts *ContainerOptions) {
		opts.Env = env
	}
}

// WithLabels sets labels for the container
func WithLabels(labels map[string]string) Option {
	return func(opts *ContainerOptions) {
		opts.Labels = labels
	}
}

// WithGPU enables or disables GPU support for the container
func WithGPU(enabled bool) Option {
	return func(opts *ContainerOptions) {
		opts.GPUEnabled = enabled
	}
}

// WithImage sets the container image to use
func WithImage(img string) Option {
	return func(opts *ContainerOptions) {
		opts.Image = img
	}
}

// applyOptions applies a list of options to create a configured ContainerOptions
func applyOptions(opts ...Option) *ContainerOptions {
	containerOpts := NewContainerOptions()
	for _, opt := range opts {
		opt(containerOpts)
	}
	return containerOpts
}
