.PHONY: up-pg up-infra up-ha down test-backend build-frontend dev-gov dev-node1 dev-node2 dev-frontend

# 0. 极简治理模式：仅启动 PostgreSQL 16 (零 VM / 零 NATS 负担)
up-pg:
	docker compose -f deploy/docker-compose.yml up -d postgres

dev-gov:
	cd backend && ENABLE_TELEMETRY=false ENABLE_SIMULATOR=false SEED_DEMO=true LISTEN_ADDR=:8081 go run ./cmd/server

# 1. 启动完整监控底层基础设施 (PostgreSQL 16 + VictoriaMetrics + NATS JetStream)
up-infra:
	docker compose -f deploy/docker-compose.yml up -d postgres victoriametrics nats

# 2. 一键全容器化启动双节点高可用集群 + Nginx 负载均衡 (端口 8080)
up-ha:
	docker compose -f deploy/docker-compose.yml --profile ha up -d --build

down:
	docker compose -f deploy/docker-compose.yml --profile ha down

# 本地开发双节点互检调试 (配合 make up-infra 使用)
dev-node1:
	cd backend && ENABLE_SIMULATOR=true SEED_DEMO=true NODE_ID=dcim-node-1 LISTEN_ADDR=:8081 NODE_ADVERTISE_URL=http://127.0.0.1:8081 PEER_URLS=http://127.0.0.1:8082 go run ./cmd/server

dev-node2:
	cd backend && ENABLE_SIMULATOR=true SEED_DEMO=true NODE_ID=dcim-node-2 LISTEN_ADDR=:8082 NODE_ADVERTISE_URL=http://127.0.0.1:8082 PEER_URLS=http://127.0.0.1:8081 go run ./cmd/server

dev-frontend:
	cd frontend && VITE_API_TARGET=http://127.0.0.1:8081 npm run dev

test-backend:
	cd backend && go test -v ./... && go vet ./...

build-frontend:
	cd frontend && npm run typecheck && npm run build
