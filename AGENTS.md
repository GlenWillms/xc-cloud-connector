# AGENTS.md - Project Guidance

This project creates F5 Distributed Cloud Load Balancers based on labels assigned to resources in AWS, Azure, or GCP.

## Architecture

The project consists of three main modules:

1. **Cloud Connector** - Discovers cloud resources and their labels from AWS, Azure, and GCP
2. **F5 Distributed Cloud Manager** - Manages F5 XC load balancer configurations
3. **F5 XC to Cloud Subscription Mapping** - Maps cloud subscriptions to F5 XC sites with credential tracking

---

## Build/Lint/Test Commands

### Running the Application

```bash
# Development
go run main.go

# Build
go build -o bin/xc-cloud-connector

# Run binary
./bin/xc-cloud-connector
```

### Running Tests

```bash
# Run all tests
go test ./...

# Run a single test file
go test -v ./internal/label/label_parser_test.go

# Run tests matching a pattern
go test -v -run "TestParseLabel" ./...

# Run with coverage
go test -cover ./...

# CI mode
CI=true go test ./...
```

### Linting and Formatting

```bash
# Format code
go fmt ./...

# Run golangci-lint
golangci-lint run

# Run staticcheck
go run honnef.co/go/tools/cmd/staticcheck@latest ./...

# Type check
go vet ./...
```

---

## Code Style Guidelines

### General Conventions

- **Language**: Go
- **Formatting**: gofmt (standard Go formatting)
- **Indentation**: Tab-based (Go standard)
- **Line length**: No hard limit, but keep functions reasonably sized
- **Error handling**: Always handle errors explicitly, never ignore with `_`

### Naming Conventions

| Type | Convention | Example |
|------|------------|---------|
| Files | snake_case | `label_parser.go`, `xc_client.go` |
| Functions | PascalCase | `ParseLabels()`, `CreateLoadBalancer()` |
| Variables | camelCase | `awsClient`, `lbConfig` |
| Constants | UPPER_SNAKE_CASE | `DEFAULT_REGION`, `MAX_RETRIES` |
| Types/Interfaces | PascalCase | `LoadBalancerConfig`, `CloudClient` |
| Packages | short, lowercase | `label`, `xc`, `aws` |

### Project Structure

```
xc-cloud-connector/
├── cmd/
│   └── xc-cloud-connector/
│       └── main.go
├── internal/
│   ├── connector/           # Cloud Connector module
│   │   ├── discovery.go    # Resource discovery
│   │   └── watcher.go      # Label/change watching
│   ├── xcmanager/          # F5 Distributed Cloud Manager
│   │   ├── lb.go           # Load balancer management
│   │   └── pool.go         # Pool management
│   ├── mapping/            # XC to Cloud mapping
│   │   ├── subscription.go # Subscription tracking
│   │   └── credentials.go  # Credential management
│   ├── label/
│   │   └── label_parser.go
│   ├── xc/
│   │   └── client.go
│   ├── aws/
│   │   └── client.go
│   ├── azure/
│   │   └── client.go
│   └── gcp/
│       └── client.go
├── pkg/
│   └── types/
│       └── types.go
├── configs/
│   └── config.yaml
├── go.mod
├── go.sum
└── Makefile
```

### Go Specific Guidelines

- **Always use explicit types** for function parameters and return types
- **Avoid `any`**, use interface{} or generics when needed
- **Use interfaces** for abstractions (e.g., CloudClient interface)
- **Group imports**: standard lib → external → internal
- **Use context.Context** for all async/cancellable operations

```go
// Good
func ParseLabels(labels map[string]string) ([]LoadBalancerConfig, error) {
    var configs []LoadBalancerConfig
    for key, value := range labels {
        // parsing logic
    }
    return configs, nil
}

// Avoid
func ParseLabels(labels map[string]string) []LoadBalancerConfig {
    // implicit empty slice return
}
```

### Module Design

#### 1. Cloud Connector Module (`internal/connector/`)
Discovers cloud resources and their labels from AWS, Azure, and GCP.

**Components:**
- `discovery.go` - Resource discovery across cloud providers
- `watcher.go` - Watches for label/change events on cloud resources

**Responsibilities:**
- Discover EC2 instances, Azure VMs, GCP compute instances
- Discover load balancers (AWS ALB/NLB, Azure LB, GCP CLB)
- Discover Kubernetes clusters (EKS, AKS, GKE)
- Poll or subscribe to label changes on resources
- Publish discovered labels to internal channel/queue

**Interface:**
```go
type CloudClient interface {
    DiscoverResources(ctx context.Context, region string) ([]DiscoveredResource, error)
    WatchLabelChanges(ctx context.Context, region string, updates chan<- LabelUpdate) error
    GetCredentials() *CloudCredentials
}
```

#### 2. F5 Distributed Cloud Manager Module (`internal/xcmanager/`)
Manages F5 XC load balancer configurations.

**Components:**
- `lb.go` - Load balancer CRUD operations
- `pool.go` - Pool and origin management
- `site.go` - Site/namespace management

**Responsibilities:**
- Create/Update/Delete load balancers via F5 XC API
- Create/Update/Delete pools and origins
- Reconcile desired state (from labels) with actual XC state
- Handle load balancer type mapping (HTTP/HTTPS/TCP)
- Manage pool health checks and load balancing algorithms

**Interface:**
```go
type XCManager interface {
    CreateLoadBalancer(ctx context.Context, config LoadBalancerConfig) error
    UpdateLoadBalancer(ctx context.Context, name string, config LoadBalancerConfig) error
    DeleteLoadBalancer(ctx context.Context, name string) error
    GetLoadBalancer(ctx context.Context, name string) (*LoadBalancer, error)
    CreatePool(ctx context.Context, pool PoolConfig) error
    DeletePool(ctx context.Context, name string) error
}
```

#### 3. F5 XC to Cloud Subscription Mapping Module (`internal/mapping/`)
Maps cloud subscriptions to F5 XC sites with credential tracking.

**Components:**
- `subscription.go` - Subscription-to-site mapping
- `credentials.go` - Secure credential storage and rotation
- `store.go` - Persistence layer for mappings

**Responsibilities:**
- Maintain mapping of cloud subscription IDs to XC sites
- Securely store cloud provider credentials (encrypted at rest)
- Track credential expiration and trigger rotation
- Support multiple accounts per cloud provider
- Resolve which XC site should be used for a given subscription

**Data Model:**
```go
type SubscriptionMapping struct {
    Cloud          CloudProvider  // aws, azure, gcp
    SubscriptionID string
    XCSite         string
    Namespace      string
    Region         string
    CredentialsRef string         // Reference to secret store
}

type CredentialMetadata struct {
    ID            string
    CloudProvider CloudProvider
    ExpiryDate    time.Time
    RotatedAt     time.Time
}
```

### Error Handling

- **Return errors**, never log and continue unless truly recoverable
- **Use wrapped errors** with `fmt.Errorf("context: %w", err)`
- **Custom error types** for domain-specific errors
- **Log errors with context** before returning

```go
type LabelParseError struct {
    Label   string
    Message string
}

func (e *LabelParseError) Error() string {
    return fmt.Sprintf("failed to parse label %s: %s", e.Label, e.Message)
}

func ParseLabels(labels map[string]string) ([]LoadBalancerConfig, error) {
    configs := make([]LoadBalancerConfig, 0)
    for key, value := range labels {
        config, err := parseLabel(key, value)
        if err != nil {
            return nil, fmt.Errorf("parsing label %s: %w", key, err)
        }
        configs = append(configs, config)
    }
    return configs, nil
}
```

### Configuration

- Use YAML/TOML for configuration files
- Environment variables for secrets
- Use viper or standard JSON decoding for config
- Never hardcode credentials

```yaml
# configs/config.yaml
f5xc:
  api_url: "https://api.f5xc.example.com"
  tenant: "your-tenant"
  # credentials loaded from env: F5XC_CLIENT_ID, F5XC_CLIENT_SECRET

cloud:
  aws:
    regions: ["us-east-1", "us-west-2"]
  azure:
    subscription_id: "${AZURE_SUBSCRIPTION_ID}"
  gcp:
    project_id: "${GCP_PROJECT_ID}"

mapping:
  # Subscription to XC site mapping
  subscriptions:
    - cloud: aws
      subscription_id: "123456789012"
      xc_site: "aws-us-east-1"
      credentials_secret: "aws-creds-us-east-1"
    - cloud: azure
      subscription_id: "sub-id"
      xc_site: "azure-eastus"
```

### Label Convention

Use a standard label format for defining load balancers:

```
xc-lb-enabled: "true"
xc-lb-name: "my-app-lb"
xc-lb-type: "http" | "https" | "tcp"
xc-lb-pool-selector: "app=frontend"
xc-lb-ttl: "300"
xc-lb-site: "aws-us-east-1"  # Optional: specify XC site
```

### Security

- **Never commit secrets** - use environment variables or secrets managers
- **Validate all inputs** - especially label values
- **Use minimal IAM permissions** for cloud clients
- **Encrypt credentials at rest** - use proper encryption for stored cloud credentials
- **Store credentials in vault** or cloud secret managers (AWS Secrets Manager, Azure Key Vault, GCP Secret Manager)
- **Enable TLS** for all external connections
- **Rotate credentials** - implement credential expiration tracking

---

## Testing Guidelines

### Test File Naming

- Unit tests: `filename_test.go`
- Place tests in same package as implementation

### Test Structure

```go
func TestParseLabels(t *testing.T) {
    tests := []struct {
        name     string
        labels   map[string]string
        wantErr  bool
        wantLen  int
    }{
        {
            name:    "valid label",
            labels:  map[string]string{"xc-lb-enabled": "true"},
            wantErr: false,
            wantLen: 1,
        },
        {
            name:    "invalid label format",
            labels:  map[string]string{"invalid": "value"},
            wantErr: true,
            wantLen: 0,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            configs, err := ParseLabels(tt.labels)
            if (err != nil) != tt.wantErr {
                t.Errorf("ParseLabels() error = %v, wantErr %v", err, tt.wantErr)
                return
            }
            if len(configs) != tt.wantLen {
                t.Errorf("ParseLabels() got %v configs, want %v", len(configs), tt.wantLen)
            }
        })
    }
}
```

### Testing Best Practices

- **Test behavior, not implementation**
- **Use table-driven tests** for multiple scenarios
- **Mock external dependencies** (cloud APIs, F5 XC API)
- **Test edge cases and error paths**
- **Use testify/assert** for assertions

---

## Git Conventions

- **Conventional commits**: `feat:`, `fix:`, `docs:`, `refactor:`, `test:`
- **Branch naming**: `feature/description`, `fix/description`, `hotfix/description`
- **PR title**: Clear, concise description of changes
- **Never force push** to main/master

---

## Documentation

- **Document public APIs** with Go doc comments
- **Keep README.md** updated with setup and usage instructions
- **Add code comments** for complex logic
- **Document label format** in README

---

## Deployment Options

This solution is designed for **platform-agnostic deployment**. Avoid platform-specific automation tools (e.g., Azure Logic Apps, AWS Step Functions). The application is a single Go binary that can run anywhere.

### Supported Deployment Models

#### 1. Kubernetes (Recommended)
Deploy as a Deployment with CronJob for periodic reconciliation:
```yaml
# Kubernetes manifests in deploy/kubernetes/
apiVersion: batch/v1
kind: CronJob
metadata:
  name: xc-cloud-connector
spec:
  schedule: "*/5 * * * *"  # Every 5 minutes
  jobTemplate:
    spec:
      template:
        spec:
          containers:
          - name: connector
            image: xc-cloud-connector:latest
            env:
            - name: F5XC_CLIENT_ID
              valueFrom:
                secretKeyRef:
                  name: xc-credentials
                  key: client-id
          restartPolicy: OnFailure
```

#### 2. Docker Standalone
```bash
# Run as Docker container
docker run -d \
  --name xc-cloud-connector \
  -v /path/to/config.yaml:/app/config.yaml \
  -e F5XC_CLIENT_ID \
  -e F5XC_CLIENT_SECRET \
  xc-cloud-connector:latest

# Or Docker Compose
docker-compose up -d
```

#### 3. Virtual Machine / Bare Metal
Run as a systemd service:
```ini
# /etc/systemd/system/xc-cloud-connector.service
[Unit]
Description=F5 XC Cloud Connector

[Service]
Type=simple
ExecStart=/usr/local/bin/xc-cloud-connector
EnvironmentFile=/etc/xc-connector/env
Restart=always

[Install]
WantedBy=multi-user.target
```

#### 4. Scheduled Execution (Polling Mode)
For environments without continuous orchestration, run on a schedule:
```bash
# Linux cron (every 5 minutes)
*/5 * * * * /usr/local/bin/xc-cloud-connector >> /var/log/xc-connector.log 2>&1

# AWS EventBridge Scheduler
# GCP Cloud Scheduler
# Azure Container Apps (Timer trigger)
```

#### 5. F5 Distributed Cloud SaaS
Deploy as a F5 XC workload using the F5 XC CE (Customer Edge) or VES (Virtual Edition).

### Configuration Sources

The application should support configuration from (in order of precedence):
1. Environment variables (highest priority)
2. Config file (`config.yaml`)
3. Cloud secret managers (AWS Secrets Manager, Azure Key Vault, GCP Secret Manager)
4. Kubernetes Secrets (when running in K8s)

### Health and Observability

- Expose `/health` endpoint for liveness probes
- Expose `/metrics` endpoint for Prometheus scraping
- Structured JSON logging to stdout
- Support for tracing via OpenTelemetry

---

## External Dependencies

- F5 Distributed Cloud API
- AWS SDK (github.com/aws/aws-sdk-go-v2)
- Azure SDK (github.com/Azure/azure-sdk-for-go)
- GCP SDK (cloud.google.com/go)
- Viper for config (github.com/spf13/viper)

---

## When Unsure

- Look at existing code in the project for patterns
- Check Makefile for available commands
- Ask user before making architectural decisions
- Start small and iterate
