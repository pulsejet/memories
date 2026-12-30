# 1. Misc
bin-ext:
	sh scripts/get-bin-ext.sh

patch-external:
	bash scripts/patch-external.sh

.PHONY: bin-ext patch-external

# 2. PHP
php-init:
	composer install

php-format:
	vendor/bin/php-cs-fixer fix --quiet

php-format-check:
	vendor/bin/php-cs-fixer fix --dry-run --diff

psalm:
	vendor/bin/psalm --no-cache --show-info=true

php-test:
	vendor/bin/phpunit

.PHONY: php-format php-format-check psalm php-test

# 3. Vue
js-init:
	npm ci
	bash scripts/patch-external.sh

js-lint:
	npx vue-tsc --noEmit

PRETTIER_PATHS = src e2e scripts/*.ts webpack*.ts playwright.config.ts

js-format:
	npx prettier --write --log-level=warn $(PRETTIER_PATHS)

js-format-check:
	npx prettier --check $(PRETTIER_PATHS)

build-js:
	npm run dev

build-js-production:
	npm run build

watch-js:
	npm run watch

.PHONY: js-lint js-format js-format-check build-js build-js-production watch-js

# 4. Lint
format: php-format js-format

format-check: php-format-check js-format-check

lint: format psalm js-lint

.PHONY: format format-check lint

# 5. E2E
e2e:
	bash scripts/e2e.sh

e2e-headed:
	npx playwright test --headed

.PHONY: e2e e2e-headed

# 6. Dev & Cleaning
init: bin-ext php-init js-init

dev-setup: clean clean-dev init

clean:
	rm -f js/*

clean-dev:
	rm -rf node_modules

.PHONY: init dev-setup clean clean-dev

# Isolated playback qualification. Supply the application assets and images
# used by the instance being qualified.
PLAYBACK_SCRATCH ?= $(CURDIR)/.cache/playback
PLAYBACK_PG_IMAGE ?= postgres:15-alpine

.PHONY: playback-team-session-check playback-bridge-check
playback-bridge-check: PLAYBACK_BRIDGE_ARGS = --bridge --bridge-smoke
playback-bridge-check: playback-team-session-check
playback-team-session-check:
	@test -n "$(PLAYBACK_APP)" && test -n "$(PLAYBACK_TEAM_APP)" && test -n "$(PLAYBACK_NC_IMAGE)" && test -n "$(PLAYBACK_WEB_IMAGE)" && test -n "$(PLAYBACK_VOD_IMAGE)" || { echo 'Set PLAYBACK_APP, PLAYBACK_TEAM_APP, PLAYBACK_NC_IMAGE, PLAYBACK_WEB_IMAGE and PLAYBACK_VOD_IMAGE'; exit 1; }
	install -d -m 700 "$(PLAYBACK_SCRATCH)/tmp" "$(PLAYBACK_SCRATCH)/gocache" "$(PLAYBACK_SCRATCH)/modules"
	cd go-vod && TMPDIR="$(PLAYBACK_SCRATCH)/tmp" GOCACHE="$(PLAYBACK_SCRATCH)/gocache" GOMODCACHE="$(PLAYBACK_SCRATCH)/modules" go build -p 2 -o "$(PLAYBACK_SCRATCH)/go-vod-candidate" .
	scripts/check-playback-access --app "$(PLAYBACK_APP)" --nc-image "$(PLAYBACK_NC_IMAGE)" --vod-image "$(PLAYBACK_VOD_IMAGE)" --scratch "$(PLAYBACK_SCRATCH)" --vod-binary "$(PLAYBACK_SCRATCH)/go-vod-candidate" --check-grant-api --integration-web-image "$(PLAYBACK_WEB_IMAGE)" --teamfolders-app "$(PLAYBACK_TEAM_APP)" --teamfolders-policy --postgres-image "$(PLAYBACK_PG_IMAGE)" $(PLAYBACK_BRIDGE_ARGS)
