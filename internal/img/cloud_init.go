// SPDX-License-Identifier: GPL-3.0-or-later
// SPDX-FileCopyrightText: 2025 Jesper Devantier <jwd@defmacro.it>
package img

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"qqmgr/internal/argparse"
	"qqmgr/internal/debug"
	"qqmgr/internal/downloader"
)

// CloudInitImageBuilder creates cloud-init images
type CloudInitImageBuilder struct {
	*BaseImageBuilder
	*CloudInitImageBuilderExtras
	downloader        *downloader.Downloader
	templateProcessor *TemplateProcessor
	env               map[string]any // cache generated env
}

type CloudInitImageBuilderExtras struct {
	BaseImg   *BaseImageConfig `json:"base_img,omitempty"`
	Templates []TemplateConfig `json:"templates,omitempty"`
	Sources   []SourceConfig   `json:"sources,omitempty"`
	BuildArgs []string         `json:"build_args,omitempty"`
	QemuBin   string           `json:"qemu_bin"`
}

// NewCloudInitImageBuilder creates a new cloud-init image builder
func NewCloudInitImageBuilder(name string, base *BaseImageBuilder, downloader *downloader.Downloader) (ImageBuilder, error) {
	extras, err := DecodeExtraConfig[CloudInitImageBuilderExtras](base.config.Extra)
	if err != nil {
		return nil, fmt.Errorf("failed to decode image config extras: %w", err)
	}

	conf := &CloudInitImageBuilder{
		BaseImageBuilder:            base,
		CloudInitImageBuilderExtras: extras,
		downloader:                  downloader,
		templateProcessor:           NewTemplateProcessor(base.configDir),
	}

	if conf.BaseImg == nil {
		return nil, fmt.Errorf("image config, missing base_img - you must provide an image base")
	}
	if strings.TrimSpace(conf.BaseImg.URL) == "" {
		return nil, fmt.Errorf("img.%s.base_img.url -- missing value", name)
	}
	if strings.TrimSpace(conf.BaseImg.SHA256Sum) == "" {
		return nil, fmt.Errorf("img.%s.base_img.sha256sum -- missing value", name)
	}
	// TODO: have to define qemu binary somehow
	if len(conf.BuildArgs) == 0 {
		return nil, fmt.Errorf("img.%s.build_args -- no build args provided, without these, the VM cannot be started and therefore cloud-init cannot configure it.", name)
	}
	if len(conf.Templates) < 2 {
		return nil, fmt.Errorf("img.%s.templates - a cloud-init image MUST define at least two templates; one for user-data, another for meta-data", name)
	}

	qemuBin, err := argparse.RenderStrings([]string{conf.QemuBin}, conf.GetEnv(conf.globalVars))
	if err != nil {
		return nil, fmt.Errorf("img.%s.qemu_bin - failed to expand vars: %w", name, err)
	}
	conf.QemuBin = qemuBin[0]
	if (strings.TrimSpace(conf.QemuBin)) == "" {
		return nil, fmt.Errorf("img.%s.qemu_bin -- missing value, must define which qemu binary to use when starting the VM to customize the image", name)
	}

	return conf, nil
}

// Build creates a cloud-init image through the multi-stage process
func (c *CloudInitImageBuilder) Build(ctx context.Context, vars map[string]any) error {
	debug.Info("starting cloud-init image build (stateDir: %s)\n", c.stateDir)

	env := c.GetEnv(vars)

	if err := c.ensureStateDir(); err != nil {
		return fmt.Errorf("failed to create state directory: %w", err)
	}

	// Stage 1: Download base image
	debug.Info("Stage 1: Downloading base image\n")
	if err := c.downloadBaseImage(); err != nil {
		return fmt.Errorf("failed to download base image: %w", err)
	}

	// Stage 2: Prepare base image (resize and create overlay)
	debug.Info("Stage 2: Preparing base image\n")
	if err := c.prepareBaseImage(); err != nil {
		return fmt.Errorf("failed to prepare base image: %w", err)
	}

	// Stage 3: Generate cloud-init files
	debug.Info("Stage 3: Generating cloud-init files\n")
	if err := c.generateCloudInitFiles(env); err != nil {
		return fmt.Errorf("failed to generate cloud-init files: %w", err)
	}

	// Stage 4: Create cloud-init ISO
	debug.Info("Stage 4: Creating cloud-init ISO\n")
	if err := c.createCloudInitISO(); err != nil {
		return fmt.Errorf("failed to create cloud-init ISO: %w", err)
	}

	// Stage 5: Run VM for customization
	debug.Info("Stage 5: Running VM for customization\n")
	if err := c.runVMForCustomization(env); err != nil {
		return fmt.Errorf("failed to run VM for customization: %w", err)
	}

	debug.Info("Cloud-init image build completed successfully\n")
	return nil
}

// GetManifest returns the current manifest for this image
func (c *CloudInitImageBuilder) GetManifest() (map[string]string, error) {
	return c.calculateManifest()
}

// downloadBaseImage downloads the base image if needed
func (c *CloudInitImageBuilder) downloadBaseImage() error {
	debug.Info("Checking base image download\n")
	debug.Dbg("  url: %s\n  sha256: %s\n", c.BaseImg.URL, c.BaseImg.SHA256Sum)

	manifestPath := filepath.Join(c.stateDir, "stage1.img.checksum")

	// Check if we need to download
	if _, err := os.Stat(manifestPath); err == nil {
		// Check if checksum matches
		data, err := os.ReadFile(manifestPath)
		if err == nil && strings.TrimSpace(string(data)) == c.BaseImg.SHA256Sum {
			// Already downloaded and checksum matches
			debug.Info("Base image already downloaded and checksum matches\n")
			return nil
		}
	}

	// Download the base image
	debug.Info("Base image missing, downloading...\n")
	downloadedPath, err := c.downloader.Download(c.BaseImg.URL, c.BaseImg.SHA256Sum)
	if err != nil {
		return fmt.Errorf("failed to download base image: %w", err)
	}

	// Copy to stage1.img
	stage1Path := filepath.Join(c.stateDir, "stage1.img")
	debug.Dbg("Copying downloaded image to stage1\n  from: %s\n   to: %s\n", downloadedPath, stage1Path)
	if err := c.copyFile(downloadedPath, stage1Path); err != nil {
		return fmt.Errorf("failed to copy downloaded image: %w", err)
	}

	// Save checksum
	if err := os.WriteFile(manifestPath, []byte(c.BaseImg.SHA256Sum), 0644); err != nil {
		return fmt.Errorf("failed to save checksum: %w", err)
	}

	debug.Info("Base image download completed\n")
	return nil
}

// prepareBaseImage prepares the base image (resize and create overlay)
func (c *CloudInitImageBuilder) prepareBaseImage() error {
	debug.Info("Preparing base image (target size: %s)\n", c.config.ImgSize)

	stage1Path := filepath.Join(c.stateDir, "stage1.img")
	stage2Path := filepath.Join(c.stateDir, "stage2.img")
	stage3Path := filepath.Join(c.stateDir, "image")

	// Calculate manifest for this stage
	manifest := map[string]string{
		"base_img_hash": c.BaseImg.SHA256Sum,
		"img_size":      c.config.ImgSize,
	}

	// Check if we need to rebuild
	manifestPath := filepath.Join(c.stateDir, "stage2.manifest.json")
	if c.manifestMatches(manifestPath, manifest) {
		debug.Info("Prepared image is already up-to-date, skipping\n")
		return nil
	}

	// Copy stage1 to stage2
	debug.Info("Copying stage1 image to stage2 ahead of further work")
	debug.Dbg("  stage1: %s\n  stage2: %s\n", stage1Path, stage2Path)
	if err := c.copyFile(stage1Path, stage2Path); err != nil {
		return fmt.Errorf("failed to copy stage1 to stage2: %w", err)
	}

	// Resize stage2
	debug.Info("Resizing stage2 image to target size\n")
	if err := c.resizeImage(stage2Path, c.config.ImgSize); err != nil {
		return fmt.Errorf("failed to resize image: %w", err)
	}

	// Create overlay (stage3)
	debug.Info("Creating the overlay (stage3) image\n")
	debug.Dbg("  stage2: %s\n  stage3: %s\n", stage2Path, stage3Path)
	if err := c.createOverlay(stage2Path, stage3Path); err != nil {
		return fmt.Errorf("failed to create overlay: %w", err)
	}

	// Save manifest
	debug.Info("Saving manifest of inputs to the image\n")
	if err := c.saveStageManifest(manifestPath, manifest); err != nil {
		return fmt.Errorf("failed to save stage2 manifest: %w", err)
	}

	debug.Info("Base image preparation completed successfully\n")
	return nil
}

// generateCloudInitFiles generates cloud-init files from templates
func (c *CloudInitImageBuilder) generateCloudInitFiles(env map[string]any) error {
	if len(c.Templates) == 0 {
		debug.Info("Warning: no templates configured, skipping (won't you be missing a user-data and meta-data file?).\n")
		return nil
	}

	debug.Info("Generating %d resources for the cloud-init ISO\n", len(c.Templates))

	// Calculate template manifest
	templateManifest, err := c.templateProcessor.CalculateTemplateHashes(c.Templates, env)
	if err != nil {
		return fmt.Errorf("failed to calculate template manifest: %w", err)
	}

	// Check if we need to rebuild
	manifestPath := filepath.Join(c.stateDir, "templates.manifest.json")
	if c.manifestMatches(manifestPath, templateManifest) {
		debug.Dbg("generated files are up-to-date, skipping\n")
		return nil
	}

	// Process templates
	debug.Trace("Processing templates, writing out to '%s'\n", c.stateDir)
	if err := c.templateProcessor.ProcessTemplates(c.Templates, env, c.stateDir); err != nil {
		return fmt.Errorf("failed to process templates: %w", err)
	}

	// Save manifest
	if err := c.saveStageManifest(manifestPath, templateManifest); err != nil {
		return fmt.Errorf("failed to save template manifest: %w", err)
	}

	debug.Info("Successfully generated templated files\n")
	return nil
}

// createCloudInitISO creates the cloud-init ISO
func (c *CloudInitImageBuilder) createCloudInitISO() error {
	isoPath := filepath.Join(c.stateDir, "cloud-init.iso")

	// Calculate manifest for this stage
	manifest := make(map[string]string)

	// Add template file hashes
	for _, tmpl := range c.Templates {
		outputPath := filepath.Join(c.stateDir, tmpl.Output)
		if hash, err := c.calculateFileHash(outputPath); err == nil {
			manifest[tmpl.Output] = hash
		}
	}

	// Download and prepare additional sources
	if err := c.prepareAdditionalSources(); err != nil {
		return fmt.Errorf("failed to prepare additional sources: %w", err)
	}

	// Add additional sources to manifest
	for _, source := range c.Sources {
		manifest[source.Filename] = source.SHA256Sum
	}

	// Check if we need to rebuild
	manifestPath := filepath.Join(c.stateDir, "cloud-init.iso.manifest.json")
	if c.manifestMatches(manifestPath, manifest) {
		return nil
	}

	// Create ISO using genisoimage
	if err := c.createISO(isoPath, manifest); err != nil {
		return fmt.Errorf("failed to create ISO: %w", err)
	}

	// Save manifest
	if err := c.saveStageManifest(manifestPath, manifest); err != nil {
		return fmt.Errorf("failed to save ISO manifest: %w", err)
	}

	return nil
}

// runVMForCustomization runs the VM for image customization
func (c *CloudInitImageBuilder) runVMForCustomization(env map[string]any) error {
	debug.Info("Booting VM for cloud-init configuration")

	if len(c.BuildArgs) == 0 {
		return fmt.Errorf("No `build_args` defined, cannot apply the cloud-init configuration without booting a VM!")
	}

	// Calculate manifest for this stage
	manifest := map[string]string{
		"build_args": c.calculateBuildArgsHash(env),
	}
	debug.Dbg("Calculated build args hash: %s\n", manifest["build_args"])

	// Add ISO hash
	isoPath := filepath.Join(c.stateDir, "cloud-init.iso")
	debug.Trace("Calculating hash of generated cloud-init ISO\n\t( %s )\n", isoPath)
	if hash, err := c.calculateFileHash(isoPath); err == nil {
		manifest["cloud_init_iso"] = hash
		debug.Trace("cloud-init ISO hash: %s\n", hash)
	} else {
		return fmt.Errorf("Failed to calculate hash of cloud-init ISO: %w", err)
	}

	debug.Trace("Calculated VM manifest: %+v\n", manifest)

	// Check if we need to rebuild
	manifestPath := filepath.Join(c.stateDir, "vm.manifest.json")
	debug.Trace("Checking manifest '%s'\n", manifestPath)
	if c.manifestMatches(manifestPath, manifest) {
		debug.Info("VM manifest matches -> image is already customized, skipping\n")
		return nil
	}

	debug.Trace("VM manifest changed, running QEMU for cloud-init to configure the image\n")

	// Run QEMU
	if err := c.runQEMU(env); err != nil {
		return fmt.Errorf("failed to run QEMU: %w", err)
	}

	// Save manifest
	debug.Trace("Saving updated image manifest to '%s'\n", manifestPath)
	if err := c.saveStageManifest(manifestPath, manifest); err != nil {
		return fmt.Errorf("failed to save VM manifest: %w", err)
	}

	debug.Info("VM customization completed successfully")
	return nil
}

// Helper methods

func (c *CloudInitImageBuilder) copyFile(src, dst string) error {
	debug.Trace("Copying file '%s' -> '%s'\n", src, dst)
	cmd := exec.Command("cp", src, dst)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("Failed to copy file: %w", err)
	}
	return nil
}

func (c *CloudInitImageBuilder) resizeImage(imagePath, size string) error {
	debug.Dbg("Resizing image '%s' to size %s\n", imagePath, size)
	debug.Trace("  %s resize %s %s\n", c.qemuImg, imagePath, size)
	cmd := exec.Command(c.qemuImg, "resize", imagePath, size)
	if err := cmd.Run(); err != nil {
		debug.Info("qemu-img image resize failed: %s", err.Error())
		return fmt.Errorf("QEMU image resize failed: %w", err)
	}
	return nil
}

func (c *CloudInitImageBuilder) createOverlay(basePath, overlayPath string) error {
	debug.Dbg("Creating image overlay '%s' on top of '%s'\n", overlayPath, basePath)
	cmd := exec.Command(c.qemuImg, "create", "-f", "qcow2", "-F", "qcow2", "-b", basePath, overlayPath)
	if err := cmd.Run(); err != nil {
		debug.Info("Image overlay creation failed: %s\n", err.Error())
		return fmt.Errorf("Image overlay creation failed: %w", err)
	}
	return nil
}

// prepareAdditionalSources downloads additional sources (no copying needed)
func (c *CloudInitImageBuilder) prepareAdditionalSources() error {
	if len(c.Sources) == 0 {
		debug.Info("Image references no additional sources, skipping\n")
		return nil
	}

	for _, source := range c.Sources {
		debug.Trace("Downloading source '%s' from '%s'\n", source.Filename, source.URL)

		// Download the source file (this ensures it's in the cache)
		_, err := c.downloader.Download(source.URL, source.SHA256Sum)
		if err != nil {
			return fmt.Errorf("failed to download source %s: %w", source.Filename, err)
		}
		debug.Trace("  Source downloaded successfully\n")
	}

	return nil
}

func (c *CloudInitImageBuilder) createISO(isoPath string, manifest map[string]string) error {
	debug.Dbg("Creating cloud-init ISO at '%s'\n", isoPath)

	// Build genisoimage command
	args := []string{
		"-output", isoPath,
		"-volid", "cidata",
		"-joliet",
		"-input-charset", "utf-8",
		"-graft-points",
	}

	// Add template files from state directory
	for filename := range manifest {
		if filename != "cloud_init_iso" { // Skip the ISO itself
			// Check if this is a template file (exists in state directory)
			stateFilePath := filepath.Join(c.stateDir, filename)
			if _, err := os.Stat(stateFilePath); err == nil {
				// Template file exists in state directory
				args = append(args, fmt.Sprintf("%s=%s", filename, stateFilePath))
				debug.Trace("Adding '%s' from '%s' to ISO\n", filename, stateFilePath)
			} else {
				// This might be a source file - check if it's in our sources config
				for _, source := range c.Sources {
					if source.Filename == filename {
						// Use the cached file directly
						cachedPath := c.downloader.GetCachedPath(source.SHA256Sum)
						args = append(args, fmt.Sprintf("%s=%s", filename, cachedPath))
						debug.Trace("Adding source file '%s' from '%s' to ISO\n", filename, cachedPath)
						break
					}
				}
			}
		}
	}

	// Check if we have any files to add
	if len(args) <= 5 { // Only the base args, no files
		return fmt.Errorf("no files found to add to ISO")
	}

	debug.Trace("Generating ISO (genisoimage %v)\n", args)
	cmd := exec.Command("genisoimage", args...)

	// Capture stderr for debugging
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		debug.Info("generating ISO failed:\n\tError: %s\n\tStderr: %s\n", err.Error(), stderr.String())
		return fmt.Errorf("genisoimage failed: %w, stderr: %s", err, stderr.String())
	}

	return nil
}

func (c *CloudInitImageBuilder) runQEMU(env_ map[string]any) error {
	// Provide the full environment for template rendering
	// create a copy, because we modify it
	env := make(map[string]any)
	for key, val := range env_ {
		env[key] = val
	}

	// Add build-specific variables to environment
	env["img_self"] = filepath.Join(c.stateDir, "image")
	env["cloud_init_iso"] = filepath.Join(c.stateDir, "cloud-init.iso")
	fmt.Printf("DEBUG: Final env = %+v\n", env)

	args, err := argparse.RenderStrings(c.BuildArgs, env)
	if err != nil {
		return fmt.Errorf("failed to resolve args in image build args: %w", err)
	}

	debug.Dbg("QEMU VM Working dir: %s\n", c.stateDir)

	cmdArgs := argparse.SplitCmdArgs(args)
	debug.Dbg("VM Command: %s %v\n", c.QemuBin, cmdArgs)
	if debug.IsTrace() {
		for n, arg := range cmdArgs {
			fmt.Printf("  [%d]='%s'\n", n, arg)
		}
		fmt.Printf("\n")
	}
	cmd := exec.Command(c.QemuBin, cmdArgs...)
	cmd.Dir = c.stateDir

	// Let QEMU write directly to stdout/stderr for better output handling
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	// Start the command
	debug.Dbg("Starting QEMU process...\n")
	if err := cmd.Start(); err != nil {
		debug.Info("Failed to start QEMU: %v\n", err)
		return fmt.Errorf("failed to start QEMU: %w", err)
	}

	fmt.Printf("QEMU VM started (PID: %d). Waiting for boot and cloud-init completion...\n", cmd.Process.Pid)

	// Create channel for process completion
	doneCh := make(chan error, 1)

	// Wait for process completion
	go func() {
		fmt.Printf("DEBUG: Starting process wait goroutine\n")
		err := cmd.Wait()
		fmt.Printf("DEBUG: Process wait returned: %v\n", err)
		doneCh <- err
	}()

	// Wait for completion or timeout
	fmt.Printf("DEBUG: Waiting for QEMU completion or timeout...\n")
	select {
	case err := <-doneCh:
		fmt.Printf("DEBUG: QEMU process completed with error: %v\n", err)
		if err != nil {
			return fmt.Errorf("QEMU process failed: %w", err)
		}
	case <-time.After(10 * time.Minute): // 10 minute timeout for VM boot and shutdown
		fmt.Printf("QEMU process timed out, killing\n")
		cmd.Process.Kill()
		return fmt.Errorf("QEMU process timed out")
	}

	fmt.Printf("VM process ended successfully\n")

	return nil
}

func (c *CloudInitImageBuilder) calculateFileHash(filePath string) (string, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		debug.Trace("Failed to read file: %v\n", err)
		return "", err
	}
	hash := sha256.Sum256(data)
	return fmt.Sprintf("%x", hash), nil
}

func (c *CloudInitImageBuilder) calculateBuildArgsHash(env_ map[string]any) string {
	// Build the full environment for hash calculation
	// copy, because we modify it.
	env := make(map[string]any)
	for key, val := range env_ {
		env[key] = val
	}

	// Add build-specific variables to environment
	env["img_self"] = filepath.Join(c.stateDir, "image")
	env["cloud_init_iso"] = filepath.Join(c.stateDir, "cloud-init.iso")

	// Create a combined hash of build args and environment
	buildArgsData := strings.Join(c.BuildArgs, "|")
	envData, _ := json.Marshal(env)

	combinedData := buildArgsData + "|" + string(envData)
	hash := sha256.Sum256([]byte(combinedData))
	return fmt.Sprintf("%x", hash)
}

func (c *CloudInitImageBuilder) manifestMatches(manifestPath string, currentManifest map[string]string) bool {
	if _, err := os.Stat(manifestPath); err != nil {
		return false
	}

	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return false
	}

	var storedManifest map[string]string
	if err := json.Unmarshal(data, &storedManifest); err != nil {
		return false
	}

	if len(currentManifest) != len(storedManifest) {
		return false
	}

	for k, v := range currentManifest {
		if storedManifest[k] != v {
			return false
		}
	}

	return true
}

func (c *CloudInitImageBuilder) saveStageManifest(manifestPath string, manifest map[string]string) error {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(manifestPath, data, 0644)
}

func (c *CloudInitImageBuilder) calculateManifest() (map[string]string, error) {
	// This would calculate the overall manifest for the entire build
	// For now, return a simple manifest
	return map[string]string{
		"builder": "cloud-init",
		"version": "1.0",
	}, nil
}
