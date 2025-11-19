SPDX-License-Identifier: CC0-1.0
SPDX-FileCopyrightText: NONE

# qqmgr - Quick QEMU Manager Design Document

## Overview

A CLI tool for managing QEMU virtual machines in development contexts. Provides simple commands to start, stop, and manage VMs defined in TOML configuration files.

## Core Features

- **VM Lifecycle**: start, stop, status
- **SSH/SCP convenience**: ssh, put, get commands  
- **JSON output**: All commands support `--json` flag for scripting
- **Template-based config**: Variable substitution in VM commands

## Configuration

### Config File Locations & Runtime Directories

| Config Location | Runtime Directory |
|-----------------------------|----------------------------------------|
| `./qqmgr.toml`              | `./.qqmgr/qqmgr.toml/`                 |
| `~/.config/qqmgr/conf.toml` | `~/.config/qqmgr/qqmgr/`               |
| Custom path via `-c` flag   | `<dir>/.qqmgr/<basename>/`             |

Each VM gets its own subdirectory: `$RUNTIME_DIR/vm.<vm-name>/`

### Config Structure

```toml
[qemu]
img = "qemu-img"  # Global qemu-img binary

[vars]
home = "/home/user"
data_dir = "/data"

[vm.test-vm]
qemu_bin = "qemu-system-x86_64"  # Required: per-VM QEMU binary
cmd = [
    "-nodefaults -machine q35,accel=kvm,kernel-irqchip=split",
    "-cpu host -smp 2 -m 4096",
    "-netdev user,id=net0,hostfwd=tcp::{{.vm.ssh_host}}-:{{.vm.ssh_vm}}",
    "-device virtio-net-pci,netdev=net0",
    "-drive id=boot,file={{.img.boot}},format=qcow2,if=virtio",
]

[vm.test-vm.vars]
ssh_host = 2089
ssh_vm = 22

[vm.test-vm.ssh]
port = 2089      # Required: host SSH port
vm_port = 22     # Optional: defaults to 22

[img.boot]
builder = "cloud-init"  # or "raw"
img_size = "20G"
# ... builder-specific options in Extra field
```

**Important Configuration Requirements:**
- Each VM **must** specify `qemu_bin` - there is no global QEMU binary setting
- SSH configuration is required: `[vm.name.ssh]` section with `port` field is mandatory
- `vm_port` defaults to 22 if not specified
- This per-VM QEMU binary design allows mixing different architectures (x86_64, aarch64, etc.)

### Image Configuration

Images are defined in `[img.<name>]` sections and can be referenced in VM configurations via `{{.img.<name>}}`:

```toml
[img.boot]
builder = "cloud-init"    # Required: "raw" or "cloud-init"
img_size = "20G"          # Required: image size
env = { ... }             # Optional: environment variables for builder
# ... builder-specific options stored in Extra field
```

**Image Builders:**
- **raw**: Basic disk image creation
- **cloud-init**: Cloud-init enabled images with additional configuration

Images are managed via:
- `qqmgr img list`: List all configured images
- `qqmgr img build <name>`: Build a specific image

### SSH Configuration

SSH configuration is generated from a combination of global and VM-specific options:

```toml
[ssh]
ServerAliveInterval = 300
ServerAliveCountMax = 3
UserKnownHostsFile = "/dev/null"
StrictHostKeyChecking = "no"

[vm.test-vm.ssh]
port = 2089
vm_port = 22
ServerAliveInterval = 60  # Override global setting
```

The SSH config generation:
1. Starts with global `[ssh]` options
2. Merges VM-specific `[vm.name.ssh]` options (excluding `port` and `vm_port`)
3. Generates a temporary SSH config file for each VM connection
4. Uses the generated config for SSH/SCP operations

### Template Resolution

Templates are resolved with access to the following data:

1. **Global variables**: `{{.home}}` from `[vars]` section at root level
2. **VM variables**: `{{.vm.ssh_host}}`, `{{.vm.ssh_vm}}` from `[vm.name.vars]`
3. **VM SSH config**: `{{.vm.ssh.port}}`, `{{.vm.ssh.vm_port}}`
4. **Image paths**: `{{.img.boot}}` resolves to the built path of image named "boot"

Template resolution happens in `ResolveVM()` which builds a data map with:
- Root level: Global `[vars]`
- `vm.*`: VM-specific variables and SSH configuration
- `img.*`: Built image paths (managed by image manager)

## Runtime Management

### VM Runtime Directory Structure

For VM named "test-vm":
```
$RUNTIME_DIR/vm.test-vm/
├── pid                 # QEMU process ID
├── monitor.socket      # QEMU monitor socket
├── serial              # QEMU serial console output
├── qmp.socket          # QEMU QMP socket
├── ssh.conf            # Generated SSH config for this VM
├── qemu-stdout.log     # QEMU stdout log
└── qemu-stderr.log     # QEMU stderr log
```

### Auto-Injected QEMU Arguments

qqmgr automatically appends these arguments to resolved VM commands:

```bash
-pidfile
$RUNTIME_DIR/vm.$VM_NAME/pid

-monitor
unix:$RUNTIME_DIR/vm.$VM_NAME/monitor.socket,server,nowait

-serial
file:$RUNTIME_DIR/vm.$VM_NAME/serial

-qmp
unix:$RUNTIME_DIR/vm.$VM_NAME/qmp.socket,server,nowait
```

Note: Arguments are split into separate flag and value pairs as required by QEMU.

## CLI Commands

### Basic Operations

```bash
qqmgr start <vm-name>     # Start VM
qqmgr stop <vm-name>      # Graceful stop, kill after timeout
qqmgr status <vm-name>    # Show running status, ports, sockets
qqmgr list                # List configured VMs
```

### SSH/SCP Operations

```bash
qqmgr ssh <vm-name>                    # Interactive SSH
qqmgr ssh <vm-name> "command"          # Run command via SSH
qqmgr put <vm-name> <local> <remote>   # Copy file to VM
qqmgr get <vm-name> <remote> <local>   # Copy file from VM
```

### Debugging & Monitoring

```bash
qqmgr serial <vm-name>             # Display VM serial console output
qqmgr serial <vm-name> -f          # Follow serial output (tail -f style)
qqmgr stdout <vm-name>             # Display QEMU stdout log
qqmgr stdout <vm-name> -f          # Follow QEMU stdout
qqmgr stderr <vm-name>             # Display QEMU stderr log
qqmgr stderr <vm-name> -f          # Follow QEMU stderr
qqmgr gdb <vm-name>                # Start GDB debugging session
```

### Image Management

```bash
qqmgr img list                     # List configured images
qqmgr img build <image-name>       # Build a specific image
```

### Global Flags

```bash
qqmgr -c <config-file> <command>       # Use custom configuration file
```

### JSON Output

All commands support `--json` flag for machine-readable output:

```bash
qqmgr status vm-name --json
# {
#   "name": "vm-name",
#   "pid": 12345,
#   "pid_file": "/absolute/path/to/vm.vm-name/pid",
#   "running": true,
#   "alive": true,
#   "qmp_connected": true,
#   "ssh": {
#     "port": 2089,
#     "config": "/absolute/path/to/vm.vm-name/ssh.conf"
#   },
#   "serial_file": "/absolute/path/to/vm.vm-name/serial",
#   "qmp_socket": "/absolute/path/to/vm.vm-name/qmp.socket",
#   "monitor_socket": "/absolute/path/to/vm.vm-name/monitor.socket",
#   "qemu_stdout": "/absolute/path/to/vm.vm-name/qemu-stdout.log",
#   "qemu_stderr": "/absolute/path/to/vm.vm-name/qemu-stderr.log",
#   "status_details": { ... }  # Optional QMP status details
# }
```

## Architecture

### Package Structure

```
qqmgr/
├── cmd/                    # CLI commands (cobra)
│   ├── start.go           # VM start command
│   ├── stop.go            # VM stop command
│   ├── status.go          # VM status command
│   ├── ssh.go, put.go, get.go  # SSH/SCP operations
│   ├── serial.go, stdout.go, stderr.go  # Output monitoring
│   ├── gdb.go             # GDB debugging
│   └── img*.go            # Image management commands
├── internal/
│   ├── config/            # Configuration management
│   │   ├── config.go      # Config loading, validation, VM resolution
│   │   └── config_test.go
│   ├── vm/                # VM lifecycle management
│   │   └── manager.go     # Process management, status, QMP
│   ├── img/               # Image building & management
│   ├── tail/              # File tailing utilities (serial/logs)
│   ├── ssh.go             # SSH config generation
│   ├── appcontext.go      # Application context (config + runtime)
│   └── argparse/          # Template rendering & arg parsing
└── design.md              # This document
```

### Key Components

1. **AppContext**: Combines Config, ConfigPath, and ImgManager for VM operations
2. **VmEntry**: Resolved VM configuration with template variables expanded
3. **VM Manager**: Handles process lifecycle, QMP communication, status checks
4. **Config**: TOML parsing, validation, and template resolution
5. **Image Manager**: Builds and manages VM disk images

## Implementation Notes

### Port Management
- SSH ports manually assigned in VM config via `[vm.name.ssh]` section
- Port validation occurs during config loading
- TODO: Consider auto-allocation with conflict detection

### Error Handling
- Graceful handling of stale PID files
- Socket cleanup on VM termination
- Config validation on load (SSH configuration required)

### Dependencies
- `github.com/BurntSushi/toml` v1.5.0 - TOML configuration parsing
- `github.com/spf13/cobra` v1.9.1 - CLI framework
- `github.com/google/shlex` v0.0.0-20191202100458 - Shell-style argument parsing
- Go 1.23.10

## Open Questions & Future Improvements

1. **Stop timeout**: Currently configurable via flag, defaults to 20 seconds
2. **SSH authentication**: ✓ Implemented - SSH config generated from global + VM-specific options
3. **Cleanup strategy**: Runtime files currently left for debugging purposes
4. **Port conflicts**: Manual port assignment only - consider auto-allocation with conflict detection
5. **Config validation**: ✓ Partially implemented - validates SSH config, qemu_bin requirement, image config
6. **Image builders**: Currently supports "raw" and "cloud-init" - consider adding more builder types
7. **Multi-architecture**: ✓ Supported via per-VM `qemu_bin` - allows mixing x86_64, aarch64, etc.
