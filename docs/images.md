# Images

qqmgr can build images needed for your VMs to run. Images are defined in `[img.<name>]` sections
in your configuration file and can be referenced in VM configurations using template variables
like `{{.img.name}}` or `{{index .img "name"}}`.

## Overview

To build an image, you must add the appropriate configuration section to your config file.
qqmgr currently supports two types of image builders:

1. **raw** - Empty disk images (useful for data disks)
2. **cloud-init** - Customized OS images using cloud-init

**Important**: Images are not uniquely associated with a single VM. This means image
configuration can only use global variables defined in the `[vars]` section, not VM-specific
variables.

## Building Images

Use the following commands to manage images:

```bash
# List all configured images
qqmgr img list

# Build a specific image
qqmgr img build <image-name>
```

Images are built in the runtime directory under `.qqmgr/img.<name>/`. The final image path
is `.qqmgr/img.<name>/image`.

## Caching

qqmgr uses a manifest-based caching system to avoid unnecessary rebuilds. For each build stage,
it calculates a hash of inputs (configuration, templates, source files, etc.) and only rebuilds
when changes are detected.

---

## Raw Image Builder

The raw image builder creates empty disk images using `qemu-img create`.

### Configuration

```toml
[img.test-disk]
builder = "raw"
img_size = "1G"     # Required: size (supports K, M, G, T suffixes)
```

### Required Fields

- `builder = "raw"` - Specifies the raw image builder
- `img_size` - Image size (e.g., "1G", "500M", "2T")

### Example: Data Disk

```toml
[img.data-disk]
builder = "raw"
img_size = "100G"
```

### Usage in VM Configuration

```toml
[vm.test-vm]
cmd = [
    # ... other QEMU args
    "-drive id=data,file={{.img.data-disk}},format=raw,if=virtio",
]
```

The template variable `{{.img.data-disk}}` will resolve to the absolute path of the built image.

---

## Cloud-Init Image Builder

The cloud-init builder creates customized OS images through a multi-stage process: downloads a base cloud image, resizes it, generates cloud-init configuration from templates, and boots the VM to apply the customization.

### Configuration

```toml
[img.fedora]
qemu_bin = "/usr/bin/qemu-system-x86_64"    # Required: QEMU binary for running VM
builder = "cloud-init"                       # Required: builder type
img_size = "20G"                            # Required: final image size

# QEMU arguments for running the VM during customization
# Must include at least: disk (-drive), boot device, and network
build_args = [
    "-m", "2048",                           # Memory
    "-smp", "2",                            # CPUs
    "-cpu", "host",
    "-enable-kvm",
    "-drive", "file={{.img_self}},if=virtio",          # Boot disk (stage3 overlay)
    "-cdrom", "{{.cloud_init_iso}}",                   # Cloud-init ISO
    "-boot", "order=c",                                # Boot from disk
    "-nographic",                                      # No graphical output
    "-device", "virtio-net-pci,netdev=net0",
    "-netdev", "user,id=net0",                         # Network for cloud-init
    "-serial", "mon:stdio"                             # Serial console output
]

# Base image to download
[img.fedora.base_img]
url = "https://download.fedoraproject.org/pub/fedora/linux/releases/41/Cloud/x86_64/images/Fedora-Cloud-Base-Generic-41-1.4.x86_64.qcow2"
sha256sum = "6205ae0c524b4d1816dbd3573ce29b5c44ed26c9fbc874fbe48c41c89dd0bac2"

# Template files (minimum 2 required: user-data and meta-data)
[[img.fedora.templates]]
template = "templates/user-data.tpl"        # Path relative to config file
output = "user-data"                        # Filename in cloud-init ISO

[[img.fedora.templates]]
template = "templates/meta-data.tpl"
output = "meta-data"

# Environment variables for templates
[img.fedora.env]
hostname = "test-vm"
# ... additional template variables
```

### Required Fields

- `qemu_bin` - Path to QEMU binary (required to boot the VM for customization)
- `builder = "cloud-init"` - Specifies the cloud-init builder
- `img_size` - Final image size
- `build_args` - QEMU arguments for running the VM (must boot the system and enable networking)
- `base_img.url` - URL to download the base cloud image
- `base_img.sha256sum` - SHA256 checksum for verification
- `templates` - At least 2 templates (user-data and meta-data minimum)

### Optional Fields

- `env` - Environment variables passed to templates
- `env_hook` - Script to dynamically generate additional environment variables
- `sources` - Additional files to include in the cloud-init ISO

### Build Process Stages

The cloud-init builder executes five stages:

1. **Download Base Image**: Downloads the base image if not cached, verifies SHA256
2. **Prepare Base Image**: Copies base to stage2, resizes to target size, creates qcow2 overlay (stage3)
3. **Generate Cloud-Init Files**: Processes templates with environment variables
4. **Create Cloud-Init ISO**: Packages generated files and sources into `cloud-init.iso`
5. **Run VM for Customization**: Boots the VM with cloud-init ISO attached (10 minute timeout)

Each stage is cached independently based on input hashes.

---

### Templates

Templates use Go's `text/template` syntax and receive environment variables for rendering.

#### Example: meta-data.tpl

```yaml
instance-id: {{.instance_id}}
local-hostname: {{.hostname}}
```

#### Example: user-data.tpl (simplified)

```yaml
#cloud-config

hostname: {{.hostname}}

users:
  - name: root
    lock_passwd: false
    hashed_passwd: {{.root_password_hash}}
    ssh_authorized_keys:
      - {{.ssh_public_key}}

# Shutdown after cloud-init completes
power_state:
  mode: poweroff
  timeout: 30
  condition: True
```

**Important**: Your user-data template should include a `power_state` section to shut down
the VM after cloud-init completes. Without this, the build will wait for the 10-minute timeout.

---

### Environment Variables

The `env` section provides variables to templates:

```toml
[img.fedora.env]
hostname = "fedora-dev"
timezone = "America/New_York"
```

These become available in templates as `{{.hostname}}` and `{{.timezone}}`.

---

### Environment Hooks

Environment hooks are scripts that dynamically generate additional environment variables.
They're useful for reading system state (like SSH keys) or generating dynamic values.

#### Configuration

```toml
[img.fedora.env_hook]
interpreter = "bash"                        # Optional: shell interpreter
script = "scripts/generate_env.sh"          # Path relative to config file
```

#### Hook Contract

The script:
1. Receives existing environment as JSON on stdin
2. Outputs merged environment as JSON on stdout (last line)
3. Can print debug output to stderr

#### Example Hook (scripts/generate_env.sh)

```bash
#!/bin/bash
# Read input JSON from stdin
read -r input_json

# Read SSH public key from user's home
ssh_public_key=$(cat ~/.ssh/id_rsa.pub)

# Generate password hash
password_hash='$6$rounds=4096$...'

# Generate instance ID
instance_id="vm-$(date +%s)"

# Output merged JSON (requires jq)
echo "$input_json" | jq -c \
  --arg ssh_key "$ssh_public_key" \
  --arg password_hash "$password_hash" \
  --arg instance_id "$instance_id" \
  '. + {
    ssh_public_key: $ssh_key,
    root_password_hash: $password_hash,
    instance_id: $instance_id
  }'
```

The hook enriches the environment with system-specific values that templates can then use.

---

### Additional Sources

You can include additional files (e.g., scripts, binaries) in the cloud-init ISO:

```toml
[[img.fedora.sources]]
url = "https://example.com/setup-script.sh"
sha256sum = "abc123..."
filename = "setup.sh"                       # Filename in cloud-init ISO
```

Sources are downloaded, verified, and included in the ISO. They can be referenced in
cloud-init's `write_files` or `runcmd` sections.

---

### Special Build Variables

When rendering `build_args`, two special variables are automatically provided:

- `{{.img_self}}` - Path to the stage3 overlay image being customized
- `{{.cloud_init_iso}}` - Path to the generated cloud-init ISO

These are used in the `build_args` to attach the correct disk and ISO to the VM.

---

### Complete Cloud-Init Example

```toml
[img.ubuntu-dev]
qemu_bin = "/usr/bin/qemu-system-x86_64"
builder = "cloud-init"
img_size = "30G"

build_args = [
    "-m", "4096",
    "-smp", "4",
    "-cpu", "host",
    "-enable-kvm",
    "-drive", "file={{.img_self}},if=virtio",
    "-cdrom", "{{.cloud_init_iso}}",
    "-boot", "order=c",
    "-nographic",
    "-device", "virtio-net-pci,netdev=net0",
    "-netdev", "user,id=net0",
    "-serial", "mon:stdio"
]

[img.ubuntu-dev.base_img]
url = "https://cloud-images.ubuntu.com/releases/22.04/release/ubuntu-22.04-server-cloudimg-amd64.img"
sha256sum = "de5e632e17b8965f2baf4ea6d2b824788e154d9a65df4fd419ec4019898e15cd"

[[img.ubuntu-dev.templates]]
template = "templates/user-data.tpl"
output = "user-data"

[[img.ubuntu-dev.templates]]
template = "templates/meta-data.tpl"
output = "meta-data"

[img.ubuntu-dev.env]
hostname = "ubuntu-dev"
packages = "vim,git,build-essential"

[img.ubuntu-dev.env_hook]
interpreter = "bash"
script = "scripts/generate_env.sh"
```

---

## Using Images in VM Configuration

Reference built images in your VM configuration using template variables:

```toml
[vm.my-vm]
cmd = [
    # Single image reference
    "-drive id=boot,file={{.img.ubuntu-dev}},format=qcow2,if=virtio",

    # Using index for names with special characters
    "-drive id=data,file={{index .img \"data-disk\"}},format=raw,if=virtio",
]
```

---

## Developing New Builders

qqmgr's builder system is extensible. Image builders are defined in `./internal/img/`
and extend the base builder in `./internal/img/builder.go`.

### Builder Interface

```go
type ImageBuilder interface {
    Build(ctx context.Context, vars map[string]any) error
    GetEnv(vars map[string]any) map[string]any
    GetStateDir() string
    GetManifest() (map[string]string, error)
}
```

See `raw.go` and `cloud_init.go` for implementation examples. PRs welcome!
