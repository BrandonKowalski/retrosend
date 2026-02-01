FROM ghcr.io/brandonkowalski/quasimodo:latest

WORKDIR /build

ARG USE_LOCAL_GABAGOOL=false

COPY go*.mod go*.sum* go*.work* ./
COPY . .

RUN if [ -d "retrosend" ] && [ "$USE_LOCAL_GABAGOOL" = "true" ]; then \
        echo "=== Reorganizing for workspace build ==="; \
        cd /; \
        mv /build /workspace-temp; \
        mkdir -p /workspace; \
        mv /workspace-temp /workspace/parent; \
        ln -s /workspace/parent/retrosend /build; \
        cd /build; \
    fi

RUN if [ "$USE_LOCAL_GABAGOOL" = "true" ]; then \
        if [ ! -f "go.work" ]; then \
            echo "ERROR: go.work not found!"; \
            echo "When USE_LOCAL_GABAGOOL=true, build context must be parent dir containing go.work"; \
            ls -la; \
            exit 1; \
        fi; \
        echo "=== Building with local gabagool workspace ==="; \
        cat go.work; \
        go work sync; \
    else \
        echo "=== Building with remote gabagool from go.mod ==="; \
        rm -f go.work go.work.sum; \
        GOWORK=off go mod download; \
    fi

ARG GITHUB_ACTIONS=false

RUN BUILD_TYPE="Dev"; \
    if [ "$GITHUB_ACTIONS" = "true" ]; then BUILD_TYPE="Release"; fi; \
    VERSION="1.0.0"; \
    GIT_COMMIT=$(git rev-parse --short HEAD 2>/dev/null || echo "unknown"); \
    BUILD_DATE=$(date -u +%Y-%m-%dT%H:%M:%SZ); \
    if [ "$USE_LOCAL_GABAGOOL" = "true" ]; then \
        go build -ldflags "-s -w" -v -o retrosend ./app; \
    else \
        GOWORK=off go build -ldflags "-s -w" -v -o retrosend ./app; \
    fi

CMD ["/bin/bash"]
