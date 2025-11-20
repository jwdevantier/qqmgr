# qqmgr HTTP API

The HTTP API provides JSON-based programmatic access to VM and image management functionality.

## Starting the Server

```bash
qqmgr [-c path/to/config.toml] serve [--port 8080] [--host localhost]
```

## Response Format

All endpoints return responses in a standardized envelope format:

**Success Response:**
```json
{
  "ok": true,
  "data": { /* endpoint-specific data */ }
}
```

**Error Response:**
```json
{
  "ok": false,
  "error": {
    "message": "Human readable error description",
    "code": "OPTIONAL_ERROR_CODE"
    /* additional context fields may be present */
  }
}
```

---

## GET /v1/vms

List all configured VMs.

**Example Response (200 OK):**
```json
{
  "ok": true,
  "data": {
    "vms": [
      {"name": "dev-vm"},
      {"name": "test-vm"}
    ]
  }
}
```

---

## GET /v1/vms/:name/status

Get detailed status information for a specific VM.

**URI Parameters:**
* `name` - Name of the VM (e.g., `dev-vm`)

**Example Response (200 OK):**
```json
{
  "ok": true,
  "data": {
    "name": "dev-vm",
    "pid": 12345,
    "pid_file": "/path/to/vm.pid",
    "running": true,
    "alive": true,
    "qmp_connected": true,
    "ssh": {
      "port": 2222,
      "config": "# SSH config file contents"
    },
    "serial_file": "/path/to/serial.log",
    "qmp_socket": "/path/to/qmp.sock",
    "monitor_socket": "/path/to/monitor.sock",
    "qemu_stdout": "/path/to/stdout.log",
    "qemu_stderr": "/path/to/stderr.log",
    "status_details": {}
  }
}
```

**Response Codes:**
- `200 OK` - Status retrieved successfully
- `404 Not Found` - VM not found (code: `VM_NOT_FOUND`)
- `500 Internal Server Error` - Error getting status

---

## POST /v1/vms/:name/start

Start a VM. Blocks for approximately 6 seconds waiting for QMP socket confirmation.

**URI Parameters:**
* `name` - Name of the VM to start (e.g., `dev-vm`)

**Example Response (200 OK):**
```json
{
  "ok": true,
  "data": {
    "message": "VM 'dev-vm' started successfully",
    "vm": "dev-vm",
    "pid": 12345
  }
}
```

**Example Response - Already Running (200 OK):**
```json
{
  "ok": true,
  "data": {
    "message": "VM 'dev-vm' is already running",
    "vm": "dev-vm",
    "pid": 12345
  }
}
```

**Response Codes:**
- `200 OK` - VM started successfully or already running
- `404 Not Found` - VM not found (code: `VM_NOT_FOUND`)
- `500 Internal Server Error` - Error starting VM

---

## POST /v1/vms/:name/stop

Stop a running VM. Blocks until VM stops or timeout is reached.

**URI Parameters:**
* `name` - Name of the VM to stop (e.g., `dev-vm`)

**Query Parameters:**
* `timeout` (optional, default: 20) - Timeout in seconds for graceful shutdown
  * Example: `?timeout=30`
* `force` (optional, default: true) - Force kill if graceful shutdown fails
  * Example: `?force=false`

**Example Response (200 OK):**
```json
{
  "ok": true,
  "data": {
    "message": "VM 'dev-vm' stopped successfully",
    "vm": "dev-vm"
  }
}
```

**Example Response - Not Running (200 OK):**
```json
{
  "ok": true,
  "data": {
    "message": "VM 'dev-vm' not running",
    "vm": "dev-vm"
  }
}
```

**Response Codes:**
- `200 OK` - VM stopped successfully or was not running (idempotent)
- `404 Not Found` - VM not found (code: `VM_NOT_FOUND`)
- `500 Internal Server Error` - Error stopping VM

---

## GET /v1/vms/:name/serial

Read VM serial output using byte-based pagination.

**URI Parameters:**
* `name` - Name of the VM (e.g., `dev-vm`)

**Query Parameters:**
* `offset` (optional, default: 0) - Byte offset to start reading from
  * Example: `?offset=2048`
* `limit` (optional, default: 4096) - Maximum bytes to read
  * Example: `?limit=8192`

**Example Response (200 OK):**
```json
{
  "ok": true,
  "data": {
    "content": "raw serial output text...\nwith newlines\n...",
    "offset": 0,
    "bytes_read": 2048,
    "next_offset": 2048,
    "file_size": 5120,
    "eof": false
  }
}
```

**Response Fields:**
* `content` - Raw text content read from file (JSON-escaped)
* `offset` - Byte offset where reading started
* `bytes_read` - Actual number of bytes read (may be less than `limit`)
* `next_offset` - Byte offset for next read (`offset + bytes_read`)
* `file_size` - Current total file size in bytes
* `eof` - `true` if all available data has been read

**Response Codes:**
- `200 OK` - Content read successfully
- `400 Bad Request` - Invalid offset/limit (code: `INVALID_OFFSET`)
- `404 Not Found` - VM not found (code: `VM_NOT_FOUND`) or file not found (code: `FILE_NOT_FOUND`)
- `409 Conflict` - VM not running (code: `VM_NOT_RUNNING`)
- `500 Internal Server Error` - Error reading file

---

## GET /v1/vms/:name/stdout

Read QEMU stdout using byte-based pagination. Same format as `/v1/vms/:name/serial`.

**URI Parameters:**
* `name` - Name of the VM (e.g., `dev-vm`)

**Query Parameters:**
* `offset` (optional, default: 0) - Byte offset to start reading from
* `limit` (optional, default: 4096) - Maximum bytes to read

---

## GET /v1/vms/:name/stderr

Read QEMU stderr using byte-based pagination. Same format as `/v1/vms/:name/serial`.

**URI Parameters:**
* `name` - Name of the VM (e.g., `dev-vm`)

**Query Parameters:**
* `offset` (optional, default: 0) - Byte offset to start reading from
* `limit` (optional, default: 4096) - Maximum bytes to read

---

## GET /v1/images

List all configured images.

**Example Response (200 OK):**
```json
{
  "ok": true,
  "data": {
    "images": [
      {
        "name": "alpine-base",
        "builder": "alpine",
        "img_size": "2G"
      }
    ]
  }
}
```

---

## POST /v1/images/:name/build

Start an asynchronous image build process. Only one build per image is allowed at a time.

**URI Parameters:**
* `name` - Name of the image to build (e.g., `alpine-base`)

**Example Response (202 Accepted):**
```json
{
  "ok": true,
  "data": {
    "status": "running",
    "started_at": "2025-11-19T11:30:00Z"
  }
}
```

**Example Response - Build In Progress (409 Conflict):**
```json
{
  "ok": false,
  "error": {
    "message": "Build already in progress for image 'alpine-base'",
    "code": "BUILD_IN_PROGRESS",
    "image": "alpine-base"
  }
}
```

**Response Codes:**
- `202 Accepted` - Build started successfully
- `404 Not Found` - Image not found (code: `IMAGE_NOT_FOUND`)
- `409 Conflict` - Build already in progress (code: `BUILD_IN_PROGRESS`)

---

## GET /v1/images/:name/build/status

Get the status of an image build.

**URI Parameters:**
* `name` - Name of the image (e.g., `alpine-base`)

**Example Response - Running (200 OK):**
```json
{
  "ok": true,
  "data": {
    "status": "running",
    "started_at": "2025-11-19T11:30:00Z",
    "completed_at": null,
    "error": null
  }
}
```

**Example Response - Completed (200 OK):**
```json
{
  "ok": true,
  "data": {
    "status": "completed",
    "started_at": "2025-11-19T11:30:00Z",
    "completed_at": "2025-11-19T11:35:42Z",
    "image_path": "/path/to/built/image.qcow2",
    "error": null
  }
}
```

**Example Response - Failed (200 OK):**
```json
{
  "ok": true,
  "data": {
    "status": "failed",
    "started_at": "2025-11-19T11:30:00Z",
    "completed_at": "2025-11-19T11:31:15Z",
    "error": "Build failed: ..."
  }
}
```

**Response Codes:**
- `200 OK` - Build status retrieved successfully
- `404 Not Found` - No build found (code: `BUILD_NOT_FOUND`)

---

## GET /v1/images/:name/build/output

Read build output using byte-based pagination.

**URI Parameters:**
* `name` - Name of the image (e.g., `alpine-base`)

**Query Parameters:**
* `offset` (optional, default: 0) - Byte offset to start reading from
* `limit` (optional, default: 4096) - Maximum bytes to read

**Example Response (200 OK):**
```json
{
  "ok": true,
  "data": {
    "content": "build output...\n",
    "offset": 0,
    "bytes_read": 2048,
    "next_offset": 2048,
    "file_size": 5120,
    "eof": false
  }
}
```

**Response Fields:**
* `content` - Raw text content read from file (JSON-escaped)
* `offset` - Byte offset where reading started
* `bytes_read` - Actual number of bytes read (may be less than `limit`)
* `next_offset` - Byte offset for next read (`offset + bytes_read`)
* `file_size` - Current total file size in bytes
* `eof` - `true` if all available data has been read

**Response Codes:**
- `200 OK` - Content read successfully
- `400 Bad Request` - Invalid offset/limit (code: `INVALID_OFFSET`)
- `404 Not Found` - No build found (code: `BUILD_NOT_FOUND`) or file not found (code: `FILE_NOT_FOUND`)
- `500 Internal Server Error` - Error reading file

---

## Error Codes

Standardized error codes for programmatic handling:

- `VM_NOT_FOUND` - VM not configured
- `VM_ALREADY_RUNNING` - Attempt to start already-running VM
- `VM_NOT_RUNNING` - Operation requires running VM
- `IMAGE_NOT_FOUND` - Image not configured
- `BUILD_IN_PROGRESS` - Build already running for this image
- `BUILD_NOT_FOUND` - No build status available
- `INVALID_OFFSET` - Invalid byte offset parameter
- `FILE_NOT_FOUND` - Log file doesn't exist
