# qqmgr - Quick QEMU Manager

A CLI tool for managing QEMU virtual machines in development contexts.

**Features:**

- Manage VM configurations with template-based variable substitution
- Build and cache VM images (raw disks and cloud-init images)
- Control VM lifecycle: start, stop, status
- SSH/SCP operations with connection caching
- Monitor VM serial console and QEMU logs
- Debug QEMU with integrated GDB support
- Scriptable via HTTP/JSON API

## Commands Overview

### VM Management
- `qqmgr start <vm-name>` - Start a configured VM
- `qqmgr stop <vm-name>` - Stop a running VM  
- `qqmgr list` - List configured VMs
- `qqmgr status <vm-name>` - Show VM status (supports JSON output)

### VM Communication
- `qqmgr ssh <vm-name> [command]` - SSH into VM (with connection caching)
- `qqmgr put <vm-name> <local-path> <remote-path>` - Upload files
- `qqmgr get <vm-name> <remote-path> <local-path>` - Download files

### VM Monitoring
- `qqmgr serial <vm-name>` - Connect to VM serial console
- `qqmgr stdout <vm-name>` - Monitor QEMU stdout
- `qqmgr stderr <vm-name>` - Monitor QEMU stderr

### Image Management
- `qqmgr img list` - List available images
- `qqmgr img build <image-name>` - Build VM images

### QEMU Debugging
- `qqmgr gdb <vm-name> [-- gdb-args]` - Debug QEMU with GDB

## HTTP/JSON API

qqmgr exposes VM and image management over HTTP with JSON request/response format.

See [HTTP API documentation](docs/http_api.md) for details.

## Configuration
See [configuration documentation](docs/config.md) for details.

## Building Images
See [image documentation](docs/images.md) for details.

## Debugging QEMU

GDB integration for debugging QEMU during development:

```bash
# Launch VM with GDB attached to QEMU process
qqmgr gdb myvm

# Pass additional GDB arguments
qqmgr gdb myvm -- -ex "break nvme_admin_cmd" -ex "run"
```

The command loads GDB with:
- QEMU binary from your VM configuration
- VM's QEMU arguments (config + auto-injected runtime args)
- Signal handling configured for QEMU (SIGUSR1 passthrough)
