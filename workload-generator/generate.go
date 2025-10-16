package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"text/template"
)

// TemplateData holds data for rendering Dockerfile templates
type TemplateData struct {
	FileCount  int
	FileSizeMB int
}

// Config holds generator configuration
type Config struct {
	SizeMB     int
	Pattern    string
	Registry   string
	SkipBase   bool
	SkipEStargz bool
}

func main() {
	cfg := parseFlags()

	if err := validateConfig(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	baseRef, esgzRef, err := generateImage(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("\n✅ Generated images:")
	if !cfg.SkipBase {
		fmt.Printf("   Base: %s\n", baseRef)
	}
	if !cfg.SkipEStargz {
		fmt.Printf("   eStargz: %s\n", esgzRef)
	}
}

func parseFlags() *Config {
	cfg := &Config{}

	flag.IntVar(&cfg.SizeMB, "size", 0, "Size in MB (required, e.g., 1024 for 1GB)")
	flag.StringVar(&cfg.Pattern, "pattern", "", "File pattern: many-small or few-large (required)")
	flag.StringVar(&cfg.Registry, "registry", "localhost:5000", "Registry to push to")
	flag.BoolVar(&cfg.SkipBase, "skip-base", false, "Skip building base OCI image")
	flag.BoolVar(&cfg.SkipEStargz, "skip-estargz", false, "Skip building eStargz image")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [options]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Generate synthetic workload images for benchmarking.\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nExamples:\n")
		fmt.Fprintf(os.Stderr, "  %s -size=1024 -pattern=many-small\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s -size=8192 -pattern=few-large -registry=localhost:5000\n", os.Args[0])
	}

	flag.Parse()
	return cfg
}

func validateConfig(cfg *Config) error {
	if cfg.SizeMB <= 0 {
		return fmt.Errorf("size must be positive")
	}

	if cfg.Pattern != "many-small" && cfg.Pattern != "few-large" {
		return fmt.Errorf("pattern must be 'many-small' or 'few-large'")
	}

	if cfg.SkipBase && cfg.SkipEStargz {
		return fmt.Errorf("cannot skip both base and eStargz images")
	}

	return nil
}

func generateImage(cfg *Config) (string, string, error) {
	// Calculate file distribution
	var fileCount, fileSizeMB int
	if cfg.Pattern == "many-small" {
		fileCount = cfg.SizeMB
		fileSizeMB = 1
	} else { // few-large
		fileCount = 8
		fileSizeMB = cfg.SizeMB / 8
	}

	imageName := fmt.Sprintf("workload-%dmb-%s", cfg.SizeMB, cfg.Pattern)
	baseRef := fmt.Sprintf("%s/%s:latest", cfg.Registry, imageName)
	esgzRef := fmt.Sprintf("%s/%s:esgz", cfg.Registry, imageName)

	// Create build directory
	buildDir := filepath.Join("build", imageName)
	if err := os.MkdirAll(buildDir, 0755); err != nil {
		return "", "", fmt.Errorf("failed to create build directory: %w", err)
	}

	// Render Dockerfile from template
	templatePath := "templates/Dockerfile.tmpl"
	dockerfilePath := filepath.Join(buildDir, "Dockerfile")
	if err := renderTemplate(templatePath, dockerfilePath, TemplateData{
		FileCount:  fileCount,
		FileSizeMB: fileSizeMB,
	}); err != nil {
		return "", "", fmt.Errorf("failed to render Dockerfile: %w", err)
	}

	// Copy workload.py
	workloadSrc := "templates/workload.py"
	workloadDst := filepath.Join(buildDir, "workload.py")
	if err := copyFile(workloadSrc, workloadDst); err != nil {
		return "", "", fmt.Errorf("failed to copy workload.py: %w", err)
	}

	// Build base OCI image
	if !cfg.SkipBase {
		fmt.Printf("📦 Building base OCI image: %s\n", baseRef)
		if err := buildxBuild(buildDir, baseRef, false); err != nil {
			return "", "", fmt.Errorf("failed to build base image: %w", err)
		}
		fmt.Printf("✅ Pushed: %s\n", baseRef)
	}

	// Build eStargz image
	if !cfg.SkipEStargz {
		fmt.Printf("📦 Building eStargz image: %s\n", esgzRef)
		if err := buildxBuild(buildDir, esgzRef, true); err != nil {
			return "", "", fmt.Errorf("failed to build eStargz image: %w", err)
		}
		fmt.Printf("✅ Pushed: %s\n", esgzRef)
	}

	return baseRef, esgzRef, nil
}

func renderTemplate(templatePath, outputPath string, data TemplateData) error {
	tmplContent, err := os.ReadFile(templatePath)
	if err != nil {
		return fmt.Errorf("failed to read template: %w", err)
	}

	tmpl, err := template.New("dockerfile").Parse(string(tmplContent))
	if err != nil {
		return fmt.Errorf("failed to parse template: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return fmt.Errorf("failed to execute template: %w", err)
	}

	if err := os.WriteFile(outputPath, buf.Bytes(), 0644); err != nil {
		return fmt.Errorf("failed to write Dockerfile: %w", err)
	}

	return nil
}

func copyFile(src, dst string) error {
	content, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, content, 0644)
}

func buildxBuild(buildDir, imageRef string, estargz bool) error {
	args := []string{
		"buildx", "build",
		"--builder", "estargz-builder",
		"--platform", "linux/amd64",
		"-t", imageRef,
	}

	if estargz {
		args = append(args, "--output", "type=registry,oci-mediatypes=true,compression=estargz,force-compression=true")
	} else {
		args = append(args, "--output", "type=registry")
	}

	args = append(args, buildDir)

	cmd := exec.Command("docker", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}
