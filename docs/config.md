# Configuration Files

## Configuration File Discovery

qqmgr searches for configuration files in the following order:

1. **Explicitly specified file** (via `-c/--config` flag)
2. **Current directory**: `./qqmgr.toml`
3. **Global config**: `~/.config/qqmgr/conf.toml`

The first file found in this order will be used.

### Specifying a Configuration File

To explicitly specify a configuration file, use the `-c` or `--config` flag:

```bash
qqmgr -c /path/to/my-config.toml start myvm
qqmgr --config ~/projects/dev-vms.toml list
```

If the specified file doesn't exist, qqmgr will exit with an error.

### Runtime Directory

The runtime directory (where VM state, logs, and sockets are stored) is determined by the configuration file location:

- **Global config** (`~/.config/qqmgr/conf.toml`): Runtime dir is `~/.config/qqmgr/qqmgr/`
- **Local/custom config**: Runtime dir is `.qqmgr/<config-basename>/` relative to the config file

Each VM gets its own subdirectory: `<runtime-dir>/vm.<vm-name>/`

---

## SSH Configuration

Keys in the `[ssh]` section are inserted directly into the generated SSH config file for each VM. Use the same key names as `~/.ssh/config`.

**Required:** Include `IdentityFile = "<path to ssh key>"` for passwordless authentication. The `ssh`, `get`, and `put` commands require this.

## VM Configuration

qqmgr uses TOML configuration files to define VMs with a template system for managing complex QEMU arguments.

### Basic VM Definition

```toml
[vm.myvm]
cmd = [
    "-machine q35,accel=kvm",
    "-cpu host -smp 2 -m 4096",
    "-netdev user,id=net0,hostfwd=tcp::{{.vm.ssh.port}}-:{{.vm.ssh.vm_port}}",
    "-drive id=boot,file=/path/to/image.qcow2,format=qcow2,if=virtio"
]

[vm.myvm.ssh]
port = 2222        # Required for SSH commands
vm_port = 22       # Optional, defaults to 22
```

### Global Variables

Define reusable variables in `[vars]`:

```toml
[vars]
q35_base = "-machine q35,accel=kvm -device virtio-rng-pci"
imgs_dir = "/data/images"

[vm.test]
cmd = [
    "{{.q35_base}}",                                    # Reference global vars
    "-drive id=boot,file={{.imgs_dir}}/test.qcow2,format=qcow2,if=virtio"
]
```

### VM-Specific Variables

```toml
# put VM-specific vars in [vm.<vm name>.vars] section
[vm.test.vars]
custom_device = "-device nvme,serial=test123"
# ... additional variables

[vm.test]
cmd = [
    "{{.q35_base}}",
    "{{.vm.custom_device}}"     # Reference with .vm prefix
]
```

### Special Variables

- `{{.vm.ssh.port}}`
    - required, HOST port to map VM SSH port to
    - from `[vm.<vm-name>.ssh].port` in config
- `{{.vm.ssh.vm_port}}`
    - optional, defaults to port 22
    - from `[vm.<vm-name>.ssh].vm_port` in config

- `{{.img.image-name}}` - Path to the image defined by `[img.<image name>]`
    - `{{index .img "<image-name>"}}` - if image name uses dashes or similar characters

