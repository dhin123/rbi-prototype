.PHONY: help build docker-build deploy clean test run

help:
	@echo "RBI Service - Available targets:"
	@echo "  build        - Build the Go binary"
	@echo "  docker-build - Build Docker image"
	@echo "  run          - Run locally"
	@echo "  test         - Run tests"
	@echo "  deploy       - Deploy to Kubernetes"
	@echo "  clean        - Clean build artifacts"

build:
	go mod download
	go build -o rbi-service main.go

docker-build:
	docker build -t rbi-service:latest .

run:
	go run main.go

test:
	go test -v ./...

deploy:
	kubectl apply -f k8s/crd.yaml
	kubectl apply -f k8s/deployment.yaml
	kubectl apply -f k8s/monitoring.yaml

deploy-helm:
	helm install rbi-service ./helm

undeploy:
	kubectl delete -f k8s/deployment.yaml
	kubectl delete -f k8s/monitoring.yaml
	kubectl delete -f k8s/crd.yaml

clean:
	rm -f rbi-service
	go clean

logs:
	kubectl logs -f deployment/rbi-service -n default

status:
	kubectl get all -n default -l app=rbi-service
	kubectl get rbisessions

port-forward:
	kubectl port-forward svc/rbi-service 8080:80
