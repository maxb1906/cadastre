# Cadastre — build et cross-compilation (CGO désactivé : binaires statiques).
# Convention commune de la suite (Arpent, Aplomb, Jalon, Géomètre) : go build
# avec les balises Wails, version injectée par -X main.version, ressources
# Windows (icône, manifeste, version) générées par tools/winres, archives
# cadastre_<version>_windows_<arch>.zip publiées par GoReleaser.

BINARY   := cadastre
PKG      := .
DIST     := dist
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//' || echo dev)
LDFLAGS  := -s -w -X main.version=$(VERSION)
# Exe du sous-système graphique (comme « wails build ») : la ligne de commande
# se rattache à la console parente.
WINLDFLAGS := $(LDFLAGS) -H windowsgui
GOFLAGS  := -trimpath
PLATFORMS := windows/amd64 windows/arm64
# Balises exigées par Wails pour une fenêtre de production (sans le CLI Wails).
WINTAGS  := desktop,production

export CGO_ENABLED := 0

.PHONY: build-all windows frontend winres release-check suite-check $(PLATFORMS)

## windows : cible prioritaire (windows/amd64)
windows: windows/amd64

## build-all : windows/amd64 et windows/arm64 dans dist/
build-all: $(PLATFORMS)

$(PLATFORMS): frontend winres
	$(eval OS := $(word 1,$(subst /, ,$@)))
	$(eval ARCH := $(word 2,$(subst /, ,$@)))
	GOOS=$(OS) GOARCH=$(ARCH) go build $(GOFLAGS) -tags $(WINTAGS) -ldflags "$(WINLDFLAGS)" \
		-o $(DIST)/$(BINARY)-$(OS)-$(ARCH).exe $(PKG)

## frontend : interface graphique compilée dans frontend/dist (embarquée dans l'exe)
frontend:
	cd frontend && npm ci --no-audit --no-fund && npm run build

## winres : icône, manifeste et version de l'exe (rsrc_windows_*.syso)
winres:
	go run ./tools/winres -version $(VERSION) -name "Cadastre" -exe cadastre -desc "Cadastre - disk footprint and ghost files analyzer (read-only scan)"
