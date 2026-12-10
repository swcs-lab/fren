# dlib and jpeg-turbo are in /opt/homebrew/include; openblas is keg-only.
export CGO_CXXFLAGS = -I/opt/homebrew/include
export CGO_LDFLAGS = -L/opt/homebrew/lib -L/opt/homebrew/opt/openblas/lib

IMAGE ?= dataset/raffi-ahmad-1.png
MODELS = dlib_face_recognition_resnet_model_v1.dat mmod_human_face_detector.dat shape_predictor_5_face_landmarks.dat

models: $(addprefix models/,$(MODELS))

models/%:
	curl -fL -o $@ https://github.com/Kagami/go-face-testdata/raw/master/models/$*

test:
	test -z "$$(gofmt -l .)"
	golangci-lint run ./...
	go vet ./...
	go test ./...
	cd web && ([ -d node_modules ] || deno install) && node node_modules/vitest/vitest.mjs run

.PHONY: models test build dev lint check trigger web e2e swagger verify backup restore

# dev: hot reload via air; .air.toml sudah ada dan TIDAK boleh diubah
build:
	CGO_ENABLED=1 go build -o bin/sawangfr ./cmd/sawangfr

dev:
	air

# lint: konfigurasi .golangci.yml sudah ada dan TIDAK boleh diubah
lint:
	golangci-lint run ./...

check: lint test

web:
	cd web && deno install && deno task build

e2e:
	[ -e node_modules ] || ln -s web/node_modules node_modules
	cd web && deno task e2e

swagger:
	swag init -g cmd/sawangfr/main.go -o docs --parseInternal

verify: test e2e

backup: build
	./bin/sawangfr backup $(DIR)

restore: build
	./bin/sawangfr restore $(DIR) $(if $(FORCE),--force,)

# trigger: sentuh file pemicu supaya air restart backend
trigger:
	bash .agents/scripts/touch_trigger.sh
