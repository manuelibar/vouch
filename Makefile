BINARY ?= bin/vouch
CODEX_HOME ?= $(HOME)/.codex
CODEX_SKILLS_DIR ?= $(HOME)/.codex/skills
SKILL_VALIDATOR ?= $(CODEX_HOME)/skills/.system/skill-creator/scripts/quick_validate.py
VOUCH_SKILLS = teacher reviewer knowledge-transfer
LEGACY_VOUCH_SKILLS = vouch-learning-roadmap vouch-review-session vouch-transfer-roadmap

.PHONY: build test vet race install install-skills validate-skills test-skills clean

build:
	go build -buildvcs=false -o $(BINARY) ./cmd/vouch

test:
	go test ./...

vet:
	go vet ./...

race:
	go test -race ./...

install:
	go install -buildvcs=false ./cmd/vouch

install-skills:
	mkdir -p $(CODEX_SKILLS_DIR)
	find skills -type d -name __pycache__ -prune -exec rm -rf {} +
	for skill in $(LEGACY_VOUCH_SKILLS); do rm -rf $(CODEX_SKILLS_DIR)/$$skill; done
	for skill in $(VOUCH_SKILLS); do rm -rf $(CODEX_SKILLS_DIR)/$$skill; cp -R skills/$$skill $(CODEX_SKILLS_DIR)/; done

validate-skills:
	python3 $(SKILL_VALIDATOR) skills/teacher
	python3 $(SKILL_VALIDATOR) skills/reviewer
	python3 $(SKILL_VALIDATOR) skills/knowledge-transfer
	go test ./scripts
	find skills -type d -name __pycache__ -prune -exec rm -rf {} +

test-skills:
	go test ./scripts

clean:
	rm -rf bin
