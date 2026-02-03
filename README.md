# RBI (Remote Browser Isolation) Service Prototype

## Overview
This is a working prototype of a Remote Browser Isolation (RBI) service built with the tech stack mentioned in the Versa Networks job description.

## Tech Stack
- **Language**: Go 1.21
- **Container Orchestration**: Kubernetes
- **Monitoring**: Prometheus + Grafana
- **Custom Resources**: Kubernetes CRDs and Controllers
- **Package Management**: Helm Charts

## Architecture
The RBI service consists of:
1. **RBI API Service**: REST API for managing isolated browser sessions
2. **Custom Controller**: Watches RBI session CRDs and manages browser pods
3. **Browser Pods**: Isolated containerized browsers (using browserless/chrome)

## Features Implemented
- ✅ Session management API (create, get, list, terminate)
- ✅ Prometheus metrics integration
- ✅ Kubernetes Custom Resource Definition (CRD)
- ✅ Custom controller for automated session lifecycle
- ✅ Health checks and graceful shutdown
- ✅ RBAC configuration
- ✅ Helm chart for deployment
- ✅ Monitoring and alerting setup

## Building and Running

### Prerequisites
- Go 1.21+
- Docker
- Kubernetes cluster (minikube, kind, or cloud provider)
- kubectl configured
- Helm 3+

### Build the Service
```bash
cd rbi-prototype
go mod download
go build -o rbi-service main.go
```

### Build Docker Image
```bash
docker build -t rbi-service:latest .
```

### Deploy to Kubernetes
```bash
# Install CRD
kubectl apply -f k8s/crd.yaml

# Deploy service and controller
kubectl apply -f k8s/deployment.yaml

# Deploy monitoring
kubectl apply -f k8s/monitoring.yaml
```

### Using Helm
```bash
helm install rbi-service ./helm
```

## API Usage

### Create a Session
```bash
curl -X POST http://localhost:8080/api/v1/sessions/create \
  -H "Content-Type: application/json" \
  -d '{
    "user_id": "user123",
    "target_url": "https://example.com"
  }'
```

### Get Session Details
```bash
curl "http://localhost:8080/api/v1/sessions/get?session_id=<session-id>"
```

### List All Sessions
```bash
curl http://localhost:8080/api/v1/sessions/list
```

### Terminate Session
```bash
curl -X DELETE "http://localhost:8080/api/v1/sessions/terminate?session_id=<session-id>"
```

### Health Check
```bash
curl http://localhost:8080/health
```

### Metrics
```bash
curl http://localhost:8080/metrics
```

## Using Custom Resources

### Create an RBI Session via CRD
```bash
kubectl apply -f k8s/example-session.yaml
```

### Check Session Status
```bash
kubectl get rbisessions
kubectl describe rbisession example-session
```

### Delete Session
```bash
kubectl delete rbisession example-session
```

## Monitoring

### Prometheus Metrics
- `rbi_sessions_total`: Total sessions created/terminated
- `rbi_active_sessions`: Current active sessions
- `rbi_request_duration_seconds`: HTTP request latency

### Access Grafana Dashboard
```bash
kubectl port-forward svc/grafana 3000:3000
# Open http://localhost:3000
```

## Testing

### Unit Tests
```bash
go test ./... -v
```

### Load Testing
```bash
# Using hey or similar tool
hey -n 1000 -c 10 -m POST \
  -H "Content-Type: application/json" \
  -d '{"user_id":"test","target_url":"https://example.com"}' \
  http://localhost:8080/api/v1/sessions/create
```

## Key Design Decisions

1. **Session Isolation**: Each session gets its own pod with resource limits
2. **Custom Controller**: Automates pod lifecycle management
3. **Metrics-First**: Built-in Prometheus metrics for observability
4. **Declarative API**: Uses Kubernetes CRDs for session management
5. **Graceful Shutdown**: Proper cleanup of resources on termination

## Production Considerations

### Security
- [ ] Implement OIDC/SAML authentication
- [ ] Add TLS/mTLS for service communication
- [ ] Network policies for pod isolation
- [ ] Pod security policies

### Scalability
- [ ] Horizontal Pod Autoscaler configured
- [ ] Node affinity/anti-affinity rules
- [ ] Pod disruption budgets
- [ ] Resource quotas per namespace

### Observability
- [ ] Distributed tracing (Jaeger/Zipkin)
- [ ] Centralized logging (ELK stack)
- [ ] Custom dashboards for business metrics
- [ ] SLO/SLI definitions

## Next Steps for Production
1. Add authentication/authorization layer
2. Implement session persistence (Redis/PostgreSQL)
3. Add rate limiting and quotas
4. Implement browser session recording
5. Add content filtering policies
6. Implement multi-tenancy support

## License
Proprietary - Versa Networks Interview Project
