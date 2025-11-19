<!--
SPDX-License-Identifier: GPL-3.0-or-later
SPDX-FileCopyrightText: 2025 Jesper Devantier <jwd@defmacro.it>
-->

# HTTP API Design

This document describes the HTTP API for qqmgr, providing JSON-based programmatic access to VM and image management functionality.

## Design Principles

1. **No external dependencies** - stdlib `net/http` only
2. **Simple for development use** - not designed for production/multi-user scenarios
3. **Pragmatic async handling** - blocking where reasonable, async with polling where necessary
4. **Byte-based pagination** - for reading logs/output from files being actively written
5. **Standardized responses** - consistent JSON envelope for all endpoints
6. ALL ENDPPOINTS AT THIS POINT ARE NESTED UNDER /v1 !!

## Starting the Server

```bash
qqmgr [-c path/to/config.toml] serve [--port 8080] [--host localhost]
```

The config file is specified at server startup and used for all subsequent requests.

## Response Format

All responses follow a standardized envelope format:

### Success Response
```json
{
  "ok": true,
  "data": { /* endpoint-specific response data */ }
}
```

### Error Response
```json
{
  "ok": false,
  "error": {
    "message": "Human readable error description",
    "code": "OPTIONAL_ERROR_CODE"
  }
}
```
Inside .error, in addition to `message` and `code`, there may be additional entries which
enable programmatic interaction - we don't want the client to parse strings to extract e.g. vm name or PID.


HTTP status codes are used appropriately:
- `200 OK` - successful operation
- `202 Accepted` - async operation started
- `400 Bad Request` - invalid request parameters
- `404 Not Found` - VM/image not found
- `409 Conflict` - resource conflict (e.g., VM already running, build already in progress)
- `500 Internal Server Error` - server error

## API Endpoints

### VM Management

#### List VMs
```
GET /v1/vms
```

**Response (200 OK):**
```json
{
  "ok": true,
  "data": {
    "vms": [
      {
        "name": "dev-vm",
      }
    ]
  }
}
```

#### Get VM Status
```
GET /v1/vms/:name/status
```

**Response (200 OK):**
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
      "config": "<actual contents of ssh config at /path/to/ssh/config>"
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

#### Start VM
```
POST /v1/vms/:name/start
```

Blocks for ~6 seconds waiting for QMP socket to confirm VM started.

**Response (200 OK):**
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

**Response (409 Conflict):**
```json
{
  "ok": false,
  "error": {
    "message": "VM 'dev-vm' is already running (PID: 12345)",
    "code": "VM_ALREADY_RUNNING",
    "vm": "dev-vm",
    "pid": 12345
  }
}
```

#### Stop VM
```
POST /v1/vms/:name/stop?timeout=20&force=true
```

**Query Parameters:**
- `timeout` (optional, default: 20) - timeout in seconds for graceful shutdown
- `force` (optional, default: true) - force kill if graceful shutdown fails

Blocks until VM stops or timeout is reached.

**Response (200 OK):**
```json
{
  "ok": true,
  "data": {
    "message": "VM 'dev-vm' stopped successfully",
    "vm": "dev-vm"
  }
}
```

IF the VM isn't running, that's also a success.
```json
{
  "ok": true,
  "data": {
    "message": "VM 'dev-vm' not running",
    "vm": "dev-vm"
  }
}
```

### VM Logs

All log endpoints use byte-based pagination for reading from files that may be actively written.

#### Read Serial Output
```
GET /v1/vms/:name/serial?offset=0&limit=4096
```

**Query Parameters:**
- `offset` (optional, default: 0) - byte offset to start reading from
- `limit` (optional, default: 4096) - maximum bytes to read

**Response (200 OK):**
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
- `content` - raw text content read from file
- `offset` - byte offset where reading started
- `bytes_read` - actual number of bytes read (may be less than `limit`)
- `next_offset` - byte offset for next read (offset + bytes_read)
- `file_size` - current total file size in bytes
- `eof` - true if we've read all available data

**Response (409 Conflict):**
```json
{
  "ok": false,
  "error": {
    "message": "VM 'dev-vm' is not running",
    "code": "VM_NOT_RUNNING",
    "vm": "dev-vm",
  }
}
```

#### Read QEMU Stdout
```
GET /v1/vms/:name/stdout?offset=0&limit=4096
```

Same format as serial output.

#### Read QEMU Stderr
```
GET /v1/vms/:name/stderr?offset=0&limit=4096
```

Same format as serial output.

### Image Management

#### List Images
```
GET /v1/images
```

**Response (200 OK):**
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

#### Build Image
```
POST /v1/images/:name/build
```

Starts an async build process. Only one build per image is allowed at a time.

**Response (202 Accepted):**
```json
{
  "ok": true,
  "data": {
    "status": "running",
    "started_at": "2025-11-19T11:30:00Z"
  }
}
```

**Response (409 Conflict):**
```json
{
  "ok": false,
  "error": {
    "message": "Build already in progress for image 'alpine-base'",
    "code": "BUILD_IN_PROGRESS"
  }
}
```

#### Get Build Status
```
GET /v1/images/:name/build/status
```

**Response (200 OK - Running):**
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

**Response (200 OK - Completed):**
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

**Response (200 OK - Failed):**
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

**Response (404 Not Found):**
```json
{
  "ok": false,
  "error": {
    "message": "No build found for image 'alpine-base'",
    "code": "BUILD_NOT_FOUND"
  }
}
```

#### Get Build Output
```
GET /v1/images/:name/build/output?offset=0&limit=4096
```

Same pagination format as log endpoints.

**Response (200 OK):**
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

## Implementation Details

### Build State Tracking

Build state is tracked in-memory using a simple map:

```go
type BuildState struct {
    Status      string     // "running", "completed", "failed"
    StartedAt   time.Time
    CompletedAt *time.Time
    Pid         int        // Process ID of build command
    OutputFile  string     // Path to build output log
    ImagePath   string     // Path to built image (set on completion)
    Error       string     // Error message (set on failure)
}

var buildStates = map[string]*BuildState{} // keyed by image name
var buildMutex sync.RWMutex
```

Build output is written to: `<datadir>/images/<name>/build.log`

### File Reading

Log/output endpoints read from files using `os.Open()` + `file.Seek()` + `file.Read()`:
- Seek to requested byte offset
- Read up to `limit` bytes
- Return actual content read
- Calculate next_offset for subsequent reads

This works correctly even while the file is being actively written.

### Error Codes

Standardized error codes for programmatic handling:

- `VM_NOT_FOUND` - VM not configured
- `VM_ALREADY_RUNNING` - Attempt to start already-running VM
- `VM_NOT_RUNNING` - Operation requires running VM
- `IMAGE_NOT_FOUND` - Image not configured
- `BUILD_IN_PROGRESS` - Build already running for this image
- `BUILD_NOT_FOUND` - No build status available
- `INVALID_OFFSET` - Invalid byte offset parameter
- `FILE_NOT_FOUND` - Log file doesn't exist

## Out of Scope (v1)

The following features are explicitly NOT supported in the initial HTTP API:

1. **SSH Command Execution** - use SSH directly
2. **File Transfer (get/put)** - use SCP/SFTP directly
3. **GDB Integration** - not suitable for HTTP
4. **Authentication** - local development use only
5. **Multiple Concurrent Builds** - one build per image at a time
6. **WebSocket/SSE Streaming** - use byte-offset pagination instead

## Implementation Plan

### Phase 1: Core Infrastructure
- [ ] Create `cmd/serve.go` command with port/host flags
- [ ] Implement response wrapper helpers (`okResponse()`, `errorResponse()`)
- [ ] Set up HTTP router (stdlib `http.ServeMux`)
- [ ] Add request logging middleware

### Phase 2: VM Endpoints
- [ ] GET /v1/vms (reuse existing list logic)
- [ ] GET /v1/vms/:name/status (reuse existing status logic)
- [ ] POST /v1/vms/:name/start (reuse existing start logic)
- [ ] POST /v1/vms/:name/stop (reuse existing stop logic)
- [ ] GET /v1/vms/:name/ssh (generate SSH config + return connection info)

### Phase 3: Log Endpoints
- [ ] Implement byte-offset file reading helper
- [ ] GET /v1/vms/:name/serial
- [ ] GET /v1/vms/:name/stdout
- [ ] GET /v1/vms/:name/stderr

### Phase 4: Image Endpoints
- [ ] GET /v1/images (reuse existing list logic)
- [ ] POST /v1/images/:name/build (start async build)
- [ ] GET /v1/images/:name/build/status
- [ ] GET /v1/images/:name/build/output
- [ ] Implement build state tracking (in-memory map)
- [ ] Capture build output to log file

### Phase 5: Testing & Documentation
- [ ] Integration tests for each endpoint
- [ ] Example client code (curl, Python, Go)
- [ ] Update main README with HTTP API usage

## Example Usage

### Start a VM and wait for it to be ready
```bash
# Start the VM (blocks ~6s)
curl -X POST http://localhost:8080/v1/vms/dev-vm/start

# Check status
curl http://localhost:8080/v1/vms/dev-vm/status
```

### Tail serial output
```bash
# Initial read
OFFSET=0
while true; do
  RESP=$(curl "http://localhost:8080/v1/vms/dev-vm/serial?offset=$OFFSET&limit=4096")
  echo "$RESP" | jq -r '.data.content'
  OFFSET=$(echo "$RESP" | jq -r '.data.next_offset')
  EOF=$(echo "$RESP" | jq -r '.data.eof')

  if [ "$EOF" = "true" ]; then
    sleep 1  # Wait a bit before checking for new data
  fi
done
```

### Build an image and monitor progress
```bash
# Start build
curl -X POST http://localhost:8080/v1/images/alpine-base/build

# Poll status
while true; do
  STATUS=$(curl http://localhost:8080/v1/images/alpine-base/build/status | jq -r '.data.status')
  echo "Build status: $STATUS"
  [ "$STATUS" != "running" ] && break
  sleep 2
done

# Read full build output
curl "http://localhost:8080/v1/images/alpine-base/build/output?offset=0&limit=1048576"
```

### Connect via SSH
```bash
# Get SSH connection info
SSH_INFO=$(curl http://localhost:8080/v1/vms/dev-vm/ssh)
PORT=$(echo "$SSH_INFO" | jq -r '.data.port')
CONFIG=$(echo "$SSH_INFO" | jq -r '.data.config_file')

# Connect using SSH directly
ssh -F "$CONFIG" -p "$PORT" localhost

# Or use SCP for file transfer
scp -F "$CONFIG" -P "$PORT" local-file localhost:/remote/path
```
